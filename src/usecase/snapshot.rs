use std::collections::BTreeMap;
use std::fs::{self, File};
use std::io::{BufReader, BufWriter, Read, Seek, SeekFrom, Write};
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant, SystemTime};

use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use flate2::Compression;
use flate2::read::GzDecoder;
use flate2::write::GzEncoder;

use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::domain::profile::{
    AppProfile, S3BucketSnapshot, S3ObjectSnapshot, SecretSnapshot, SnsTopicSnapshot,
    SqsQueueSnapshot,
};
use crate::usecase::aws::AwsUseCase;
use crate::usecase::config::ConfigUseCase;

const SNAPSHOT_FILE_NAME: &str = "monostack-snapshot.yaml";
const SNAPSHOT_MANIFEST_NAME: &str = "manifest.yaml";

#[derive(Debug, Clone, Copy)]
pub struct SnapshotExportOptions {
    pub include_s3: bool,
    pub include_s3_content: bool,
    pub include_sqs: bool,
    pub include_sns: bool,
    pub include_secrets: bool,
    pub compress: bool,
    pub archive: bool,
}

impl Default for SnapshotExportOptions {
    fn default() -> Self {
        Self {
            include_s3: true,
            include_s3_content: true,
            include_sqs: true,
            include_sns: true,
            include_secrets: true,
            compress: false,
            archive: false,
        }
    }
}

impl SnapshotExportOptions {
    pub fn structure_only() -> Self {
        Self {
            include_s3_content: false,
            ..Self::default()
        }
    }

    pub fn archive_full() -> Self {
        Self {
            compress: true,
            archive: true,
            ..Self::default()
        }
    }
}

#[derive(Debug, Clone)]
pub struct SnapshotProgress {
    pub stage: String,
    pub detail: String,
    pub completed: usize,
    pub total: usize,
}

#[derive(Debug, Clone)]
pub struct SnapshotStats {
    pub path: String,
    pub bytes: u64,
    pub compressed: bool,
    pub buckets: usize,
    pub objects: usize,
    pub queues: usize,
    pub topics: usize,
    pub subscriptions: usize,
    pub secrets: usize,
    pub duration: Duration,
}

#[derive(Debug, Clone, Default)]
pub struct SnapshotFileInfo {
    pub path: String,
    pub exists: bool,
    pub size: u64,
    pub mod_time: Option<SystemTime>,
    pub compressed: bool,
    pub archive: bool,
    pub format: String,
    pub is_dir: bool,
}

pub fn inspect_snapshot_file(raw_path: &str) -> SnapshotFileInfo {
    let trimmed = raw_path.trim();
    if trimmed.is_empty() {
        return SnapshotFileInfo::default();
    }
    let target = normalize_snapshot_path(trimmed);
    let mut info = SnapshotFileInfo {
        path: target.to_string_lossy().into_owned(),
        format: "yaml".to_string(),
        ..Default::default()
    };

    let Ok(meta) = fs::metadata(&target) else {
        return info;
    };
    info.exists = true;
    info.size = meta.len();
    info.mod_time = meta.modified().ok();
    info.is_dir = meta.is_dir();
    if info.is_dir {
        return info;
    }

    if let Ok(mut f) = File::open(&target) {
        let mut magic = [0u8; 2];
        if f.read_exact(&mut magic).is_ok() && magic == [0x1f, 0x8b] {
            info.compressed = true;
            info.format = "yaml.gz".to_string();
            if f.seek(SeekFrom::Start(0)).is_ok() {
                let mut gz = GzDecoder::new(f);
                let mut hdr = [0u8; 512];
                if gz.read_exact(&mut hdr).is_ok() && &hdr[257..262] == b"ustar" {
                    info.archive = true;
                    info.format = "tar.gz".to_string();
                }
            }
        }
    }

    info
}

fn normalize_snapshot_path(raw: &str) -> PathBuf {
    let trimmed = raw.trim();
    if let Some(rest) = trimmed.strip_prefix("~/") {
        let home = dirs::home_dir().unwrap_or_else(|| PathBuf::from("."));
        return home.join(rest);
    }
    PathBuf::from(trimmed)
}

fn is_tar_gz_path(path: &Path) -> bool {
    let lower = path.to_string_lossy().to_ascii_lowercase();
    lower.ends_with(".tar.gz") || lower.ends_with(".tgz")
}

pub fn default_snapshot_path() -> String {
    let home = dirs::home_dir().unwrap_or_else(|| PathBuf::from("."));
    home.join(".config")
        .join("monostack")
        .join(SNAPSHOT_FILE_NAME)
        .to_string_lossy()
        .into_owned()
}

fn resolve_snapshot_target(raw_path: &str, cfg: &AwsConfig) -> DomainResult<PathBuf> {
    let chosen = if !raw_path.trim().is_empty() {
        raw_path.trim().to_string()
    } else if !cfg.snapshot_path.trim().is_empty() {
        cfg.snapshot_path.trim().to_string()
    } else {
        default_snapshot_path()
    };

    let mut path = normalize_snapshot_path(&chosen);
    if path.is_dir() {
        path = path.join(SNAPSHOT_FILE_NAME);
    }
    Ok(path)
}

#[derive(Clone)]
pub struct SnapshotUseCase {
    aws: AwsUseCase,
    config: ConfigUseCase,
}

impl SnapshotUseCase {
    pub fn new(aws: AwsUseCase, config: ConfigUseCase) -> Self {
        Self { aws, config }
    }

    pub async fn export(&self, raw_path: &str) -> DomainResult<String> {
        let stats = self
            .export_with_options(raw_path, SnapshotExportOptions::default())
            .await?;
        Ok(stats.path)
    }

    pub async fn export_with_options(
        &self,
        raw_path: &str,
        opts: SnapshotExportOptions,
    ) -> DomainResult<SnapshotStats> {
        let start = Instant::now();
        let cfg = self.config.get_config()?;
        let target_path = resolve_snapshot_target(raw_path, &cfg)?;

        if opts.archive || is_tar_gz_path(&target_path) {
            return self
                .export_tar_gz_archive(&target_path, &cfg, opts, start)
                .await;
        }

        let snapshot = self.collect_snapshot(&cfg, opts).await?;
        let (written_bytes, compressed) =
            write_yaml_snapshot(&target_path, &snapshot, opts.compress)?;

        Ok(build_stats(
            target_path.to_string_lossy().into_owned(),
            written_bytes,
            compressed,
            &snapshot,
            start.elapsed(),
        ))
    }

    pub async fn import(&self, raw_path: &str) -> DomainResult<(AppProfile, SnapshotStats)> {
        let start = Instant::now();
        let cfg_fallback = self.config.get_config()?;
        let target_path = resolve_snapshot_target(raw_path, &cfg_fallback)?;
        if !target_path.exists() {
            return Err(DomainError::NotFound(format!(
                "snapshot file not found: {}",
                target_path.display()
            )));
        }

        let file_info = inspect_snapshot_file(&target_path.to_string_lossy());
        if file_info.archive {
            return self
                .import_tar_gz_archive(&target_path, &cfg_fallback, start)
                .await;
        }

        let (mut snapshot, compressed, file_bytes) = decode_yaml_snapshot(&target_path)?;
        let cfg = snapshot.config.clone().unwrap_or(cfg_fallback);
        self.apply_snapshot(&cfg, &snapshot, None).await?;
        snapshot.config = Some(cfg);

        let stats = build_stats(
            target_path.to_string_lossy().into_owned(),
            file_bytes,
            compressed,
            &snapshot,
            start.elapsed(),
        );
        Ok((snapshot, stats))
    }

    async fn collect_snapshot(
        &self,
        cfg: &AwsConfig,
        opts: SnapshotExportOptions,
    ) -> DomainResult<AppProfile> {
        let mut profile = AppProfile {
            version: 2,
            config: Some(cfg.redacted()),
            subscriptions: self.config.load_subscriptions().unwrap_or_default(),
            yaml_script: String::new(),
            s3: Vec::new(),
            sqs: Vec::new(),
            sns: Vec::new(),
            secrets: Vec::new(),
        };

        if opts.include_s3
            && let Ok(buckets) = self.aws.list_s3_buckets(cfg).await
        {
            for bucket in buckets {
                let mut objs_snap = Vec::new();
                if let Ok(objs) = self.aws.list_s3_objects(cfg, &bucket.name, "").await {
                    for obj in objs {
                        let mut content_base64 = String::new();
                        let mut content_type = obj.content_type.clone();
                        let mut metadata = obj.metadata.clone();

                        if opts.include_s3_content {
                            if let Ok((ct, md)) =
                                self.aws.head_s3_object(cfg, &bucket.name, &obj.key).await
                            {
                                content_type = ct;
                                metadata = md;
                            }
                            let tmp_path = std::env::temp_dir()
                                .join(format!("monostack-snap-{}.bin", rand::random::<u64>()));
                            if self
                                .aws
                                .download_s3_object(
                                    cfg,
                                    &bucket.name,
                                    &obj.key,
                                    &tmp_path.to_string_lossy(),
                                )
                                .await
                                .is_ok()
                            {
                                if let Ok(bytes) = fs::read(&tmp_path) {
                                    content_base64 = STANDARD.encode(bytes);
                                }
                                let _ = fs::remove_file(&tmp_path);
                            }
                        }

                        objs_snap.push(S3ObjectSnapshot {
                            key: obj.key,
                            size: obj.size,
                            last_modified: obj.last_modified,
                            content_base64,
                            content_type,
                            metadata,
                        });
                    }
                }
                profile.s3.push(S3BucketSnapshot {
                    name: bucket.name,
                    objects: objs_snap,
                });
            }
        }

        if opts.include_sqs
            && let Ok(queues) = self.aws.list_sqs_queues(cfg).await
        {
            for q in queues {
                let attributes = self
                    .aws
                    .get_sqs_queue_attributes(cfg, &q.url, &["All".into()])
                    .await
                    .unwrap_or_default();
                profile.sqs.push(SqsQueueSnapshot {
                    name: q.name,
                    url: q.url,
                    arn: q.arn,
                    attributes,
                });
            }
        }

        if opts.include_sns
            && let Ok(topics) = self.aws.list_sns_topics(cfg).await
        {
            for t in topics {
                let subs = self
                    .aws
                    .list_sns_subscriptions(cfg, &t.arn)
                    .await
                    .unwrap_or_default();
                profile.sns.push(SnsTopicSnapshot {
                    name: t.name,
                    arn: t.arn,
                    subscriptions: subs,
                });
            }
        }

        if opts.include_secrets
            && let Ok(secrets) = self.aws.list_secrets(cfg).await
        {
            for s in secrets {
                let mut snap = SecretSnapshot {
                    name: s.name,
                    description: s.description,
                    kms_key_id: s.kms_key_id,
                    secret_string: String::new(),
                    secret_binary_b64: String::new(),
                };
                if let Ok(val) = self.aws.get_secret_value(cfg, &s.arn, "", "").await {
                    snap.secret_string = val.secret_string;
                    snap.secret_binary_b64 = val.secret_binary_base64;
                }
                profile.secrets.push(snap);
            }
        }

        Ok(profile)
    }

    async fn export_tar_gz_archive(
        &self,
        target_path: &Path,
        cfg: &AwsConfig,
        opts: SnapshotExportOptions,
        start: Instant,
    ) -> DomainResult<SnapshotStats> {
        let mut meta_opts = opts;
        meta_opts.include_s3_content = false;
        let mut snapshot = self.collect_snapshot(cfg, meta_opts).await?;
        snapshot.version = 3;

        if let Some(parent) = target_path.parent()
            && !parent.as_os_str().is_empty()
        {
            fs::create_dir_all(parent)?;
        }

        let file = File::create(target_path)?;
        let bw = BufWriter::new(file);
        let gz = GzEncoder::new(bw, Compression::fast());
        let mut tar = tar::Builder::new(gz);

        let manifest_bytes = serde_yaml::to_string(&snapshot)
            .map_err(|e| DomainError::operation(format!("failed to encode manifest: {e}")))?
            .into_bytes();

        let mut header = tar::Header::new_gnu();
        header.set_size(manifest_bytes.len() as u64);
        header.set_mode(0o600);
        header.set_cksum();
        tar.append_data(
            &mut header,
            SNAPSHOT_MANIFEST_NAME,
            manifest_bytes.as_slice(),
        )?;

        if opts.include_s3 && opts.include_s3_content {
            for bucket in &snapshot.s3 {
                for obj in &bucket.objects {
                    let tmp_path = std::env::temp_dir()
                        .join(format!("monostack-arc-{}.bin", rand::random::<u64>()));
                    if self
                        .aws
                        .download_s3_object(
                            cfg,
                            &bucket.name,
                            &obj.key,
                            &tmp_path.to_string_lossy(),
                        )
                        .await
                        .is_ok()
                    {
                        if let Ok(bytes) = fs::read(&tmp_path) {
                            let entry_path = format!("s3/{}/{}", bucket.name, obj.key);
                            let mut obj_hdr = tar::Header::new_gnu();
                            obj_hdr.set_size(bytes.len() as u64);
                            obj_hdr.set_mode(0o600);
                            obj_hdr.set_cksum();
                            let _ = tar.append_data(&mut obj_hdr, &entry_path, bytes.as_slice());
                        }
                        let _ = fs::remove_file(&tmp_path);
                    }
                }
            }
        }

        let gz = tar.into_inner()?;
        let mut bw = gz.finish()?;
        bw.flush()?;

        let bytes = fs::metadata(target_path).map(|m| m.len()).unwrap_or(0);
        Ok(build_stats(
            target_path.to_string_lossy().into_owned(),
            bytes,
            true,
            &snapshot,
            start.elapsed(),
        ))
    }

    async fn import_tar_gz_archive(
        &self,
        target_path: &Path,
        cfg_fallback: &AwsConfig,
        start: Instant,
    ) -> DomainResult<(AppProfile, SnapshotStats)> {
        let file = File::open(target_path)?;
        let file_bytes = file.metadata().map(|m| m.len()).unwrap_or(0);
        let gz = GzDecoder::new(BufReader::new(file));
        let mut archive = tar::Archive::new(gz);

        let mut manifest: Option<AppProfile> = None;
        let mut s3_blobs: BTreeMap<String, Vec<u8>> = BTreeMap::new();

        for entry in archive.entries()? {
            let mut entry = entry?;
            let path = entry.path()?.to_string_lossy().into_owned();
            let mut buf = Vec::new();
            entry.read_to_end(&mut buf)?;
            if path == SNAPSHOT_MANIFEST_NAME {
                let parsed: AppProfile = serde_yaml::from_slice(&buf).map_err(|e| {
                    DomainError::InvalidConfig(format!("failed to parse manifest.yaml: {e}"))
                })?;
                manifest = Some(parsed);
            } else if path.starts_with("s3/") {
                s3_blobs.insert(path, buf);
            }
        }

        let mut snapshot = manifest.ok_or_else(|| {
            DomainError::InvalidConfig("archive missing manifest.yaml".to_string())
        })?;
        let cfg = snapshot
            .config
            .clone()
            .unwrap_or_else(|| cfg_fallback.clone());
        self.apply_snapshot(&cfg, &snapshot, Some(&s3_blobs))
            .await?;
        snapshot.config = Some(cfg);

        let stats = build_stats(
            target_path.to_string_lossy().into_owned(),
            file_bytes,
            true,
            &snapshot,
            start.elapsed(),
        );
        Ok((snapshot, stats))
    }

    async fn apply_snapshot(
        &self,
        cfg: &AwsConfig,
        snapshot: &AppProfile,
        archive_blobs: Option<&BTreeMap<String, Vec<u8>>>,
    ) -> DomainResult<()> {
        for bucket in &snapshot.s3 {
            let _ = self.aws.create_s3_bucket(cfg, &bucket.name).await;
            for obj in &bucket.objects {
                let raw_bytes = if let Some(blobs) = archive_blobs {
                    blobs
                        .get(&format!("s3/{}/{}", bucket.name, obj.key))
                        .cloned()
                } else if !obj.content_base64.is_empty() {
                    STANDARD.decode(&obj.content_base64).ok()
                } else {
                    None
                };

                if let Some(bytes) = raw_bytes {
                    let tmp_path = std::env::temp_dir()
                        .join(format!("monostack-imp-{}.bin", rand::random::<u64>()));
                    if fs::write(&tmp_path, &bytes).is_ok() {
                        let _ = self
                            .aws
                            .upload_s3_object_with_metadata(
                                cfg,
                                &bucket.name,
                                &obj.key,
                                &tmp_path.to_string_lossy(),
                                &obj.metadata,
                            )
                            .await;
                        let _ = fs::remove_file(&tmp_path);
                    }
                }
            }
        }

        for q in &snapshot.sqs {
            let _ = self.aws.create_sqs_queue(cfg, &q.name).await;
        }

        for t in &snapshot.sns {
            let created = self.aws.create_sns_topic(cfg, &t.name).await;
            let topic_arn = created.map(|c| c.arn).unwrap_or_else(|_| t.arn.clone());
            for sub in &t.subscriptions {
                let _ = self
                    .aws
                    .create_sns_subscription(
                        cfg,
                        &topic_arn,
                        &sub.protocol,
                        &sub.endpoint,
                        &sub.filter_policy,
                        &sub.filter_scope,
                    )
                    .await;
            }
        }

        for secret in &snapshot.secrets {
            if self
                .aws
                .create_secret(
                    cfg,
                    &secret.name,
                    &secret.secret_string,
                    &secret.description,
                )
                .await
                .is_err()
            {
                let _ = self
                    .aws
                    .update_secret_value(
                        cfg,
                        &secret.name,
                        &secret.secret_string,
                        &secret.description,
                    )
                    .await;
            }
        }

        if !snapshot.subscriptions.is_empty() {
            let _ = self.config.save_subscriptions(&snapshot.subscriptions);
        }

        Ok(())
    }
}

fn write_yaml_snapshot(
    target_path: &Path,
    snapshot: &AppProfile,
    compress: bool,
) -> DomainResult<(u64, bool)> {
    if let Some(parent) = target_path.parent()
        && !parent.as_os_str().is_empty()
    {
        fs::create_dir_all(parent)?;
    }

    let use_gzip = compress
        || target_path
            .to_string_lossy()
            .to_ascii_lowercase()
            .ends_with(".gz");

    let yaml = serde_yaml::to_string(snapshot)
        .map_err(|e| DomainError::operation(format!("failed to encode snapshot YAML: {e}")))?;

    let file = File::create(target_path)?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = file.set_permissions(fs::Permissions::from_mode(0o600));
    }

    if use_gzip {
        let mut gz = GzEncoder::new(BufWriter::new(file), Compression::fast());
        gz.write_all(yaml.as_bytes())?;
        gz.finish()?.flush()?;
    } else {
        let mut bw = BufWriter::new(file);
        bw.write_all(yaml.as_bytes())?;
        bw.flush()?;
    }

    let bytes = fs::metadata(target_path).map(|m| m.len()).unwrap_or(0);
    Ok((bytes, use_gzip))
}

fn decode_yaml_snapshot(target_path: &Path) -> DomainResult<(AppProfile, bool, u64)> {
    let raw = fs::read(target_path)?;
    let size = raw.len() as u64;
    let is_gzip = raw.len() >= 2 && raw[0] == 0x1f && raw[1] == 0x8b;

    let yaml_bytes = if is_gzip {
        let mut gz = GzDecoder::new(raw.as_slice());
        let mut out = Vec::new();
        gz.read_to_end(&mut out)?;
        out
    } else {
        raw
    };

    let snapshot: AppProfile = serde_yaml::from_slice(&yaml_bytes)
        .map_err(|e| DomainError::InvalidConfig(format!("failed to parse snapshot YAML: {e}")))?;
    Ok((snapshot, is_gzip, size))
}

fn build_stats(
    path: String,
    bytes: u64,
    compressed: bool,
    snapshot: &AppProfile,
    duration: Duration,
) -> SnapshotStats {
    let objects = snapshot.s3.iter().map(|b| b.objects.len()).sum();
    let subscriptions = snapshot.sns.iter().map(|t| t.subscriptions.len()).sum();
    SnapshotStats {
        path,
        bytes,
        compressed,
        buckets: snapshot.s3.len(),
        objects,
        queues: snapshot.sqs.len(),
        topics: snapshot.sns.len(),
        subscriptions,
        secrets: snapshot.secrets.len(),
        duration,
    }
}
