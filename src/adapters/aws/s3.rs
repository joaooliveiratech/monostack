use std::collections::BTreeMap;
use std::path::Path;
use std::time::Duration;

use async_trait::async_trait;
use aws_sdk_s3::error::{DisplayErrorContext, ProvideErrorMetadata, SdkError};
use aws_sdk_s3::presigning::PresigningConfig;
use aws_sdk_s3::primitives::ByteStream;
use aws_sdk_s3::types::{
    BucketLocationConstraint, CompletedMultipartUpload, CompletedPart, CreateBucketConfiguration,
    Delete, ObjectIdentifier,
};
use chrono::Utc;
use tokio::io::{AsyncReadExt, AsyncWriteExt};

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{S3Bucket, S3Manager, S3Object, S3ObjectVersion};
use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

const MULTIPART_THRESHOLD: u64 = 5 * 1024 * 1024;
const MULTIPART_PART_SIZE: usize = 5 * 1024 * 1024;

#[derive(Clone)]
pub struct S3Adapter {
    cache: ClientCache,
}

impl S3Adapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }

    async fn empty_bucket(&self, client: &aws_sdk_s3::Client, bucket: &str) -> DomainResult<()> {
        // 1. Delete all object versions & delete markers if versioning is supported.
        let mut key_marker: Option<String> = None;
        let mut version_marker: Option<String> = None;
        loop {
            let mut req = client.list_object_versions().bucket(bucket);
            if let Some(ref km) = key_marker {
                req = req.key_marker(km);
            }
            if let Some(ref vm) = version_marker {
                req = req.version_id_marker(vm);
            }
            let Ok(out) = req.send().await else {
                // Lightweight emulators may not support list_object_versions; fall back to list_objects_v2.
                break;
            };

            let mut to_delete: Vec<(String, Option<String>)> = Vec::new();
            for v in out.versions() {
                if let Some(key) = v.key() {
                    let vid = v.version_id().filter(|s| !s.is_empty() && *s != "null");
                    to_delete.push((key.to_string(), vid.map(ToString::to_string)));
                }
            }
            for dm in out.delete_markers() {
                if let Some(key) = dm.key() {
                    let vid = dm.version_id().filter(|s| !s.is_empty() && *s != "null");
                    to_delete.push((key.to_string(), vid.map(ToString::to_string)));
                }
            }

            if !to_delete.is_empty() {
                self.delete_keys_batch_or_single(client, bucket, &to_delete)
                    .await?;
            }

            if out.is_truncated().unwrap_or(false) {
                key_marker = out.next_key_marker().map(ToString::to_string);
                version_marker = out.next_version_id_marker().map(ToString::to_string);
            } else {
                break;
            }
        }

        // 2. Delete any remaining objects via list_objects_v2 (covers non-versioned emulators).
        let mut token: Option<String> = None;
        loop {
            let mut req = client.list_objects_v2().bucket(bucket);
            if let Some(ref tok) = token {
                req = req.continuation_token(tok);
            }
            let out = req.send().await.map_err(|e| {
                DomainError::operation(format!(
                    "failed to list objects while emptying bucket: {}",
                    format_s3_error(&e)
                ))
            })?;

            let keys: Vec<(String, Option<String>)> = out
                .contents()
                .iter()
                .filter_map(|obj| obj.key().map(|k| (k.to_string(), None)))
                .collect();

            if !keys.is_empty() {
                self.delete_keys_batch_or_single(client, bucket, &keys)
                    .await?;
            }

            match out.next_continuation_token() {
                Some(next) if !next.is_empty() => token = Some(next.to_string()),
                _ => break,
            }
        }

        Ok(())
    }

    async fn delete_keys_batch_or_single(
        &self,
        client: &aws_sdk_s3::Client,
        bucket: &str,
        items: &[(String, Option<String>)],
    ) -> DomainResult<()> {
        for chunk in items.chunks(1000) {
            let mut ids = Vec::with_capacity(chunk.len());
            for (key, vid) in chunk {
                let mut builder = ObjectIdentifier::builder().key(key);
                if let Some(v) = vid {
                    builder = builder.version_id(v);
                }
                if let Ok(id) = builder.build() {
                    ids.push(id);
                }
            }

            if !ids.is_empty()
                && let Ok(delete_payload) =
                    Delete::builder().set_objects(Some(ids)).quiet(true).build()
                && client
                    .delete_objects()
                    .bucket(bucket)
                    .delete(delete_payload)
                    .send()
                    .await
                    .is_ok()
            {
                continue;
            }

            // Fallback to individual delete_object calls for emulators that reject batch DeleteObjects.
            for (key, vid) in chunk {
                let mut req = client.delete_object().bucket(bucket).key(key);
                if let Some(v) = vid {
                    req = req.version_id(v);
                }
                req.send().await.map_err(|e| {
                    DomainError::operation(format!(
                        "failed to delete object '{key}': {}",
                        format_s3_error(&e)
                    ))
                })?;
            }
        }
        Ok(())
    }

    async fn upload_multipart(
        &self,
        client: &aws_sdk_s3::Client,
        bucket: &str,
        key: &str,
        file_path: &Path,
        metadata: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        let mut create = client.create_multipart_upload().bucket(bucket).key(key);
        if let Some(ct) = detect_content_type(key) {
            create = create.content_type(ct);
        }
        for (k, v) in metadata {
            create = create.metadata(k, v);
        }

        let create_out = create.send().await.map_err(|e| {
            DomainError::operation(format!("failed to create multipart upload: {e}"))
        })?;
        let upload_id = create_out
            .upload_id()
            .ok_or_else(|| DomainError::operation("missing multipart upload ID"))?
            .to_string();

        let mut file = tokio::fs::File::open(file_path).await?;
        let mut buf = vec![0u8; MULTIPART_PART_SIZE];
        let mut parts = Vec::new();
        let mut part_number = 1i32;

        loop {
            let mut filled = 0usize;
            while filled < MULTIPART_PART_SIZE {
                let n = file.read(&mut buf[filled..]).await?;
                if n == 0 {
                    break;
                }
                filled += n;
            }
            if filled == 0 {
                break;
            }

            let upload_res = client
                .upload_part()
                .bucket(bucket)
                .key(key)
                .upload_id(&upload_id)
                .part_number(part_number)
                .body(ByteStream::from(buf[..filled].to_vec()))
                .send()
                .await;

            match upload_res {
                Ok(out) => {
                    parts.push(
                        CompletedPart::builder()
                            .part_number(part_number)
                            .set_e_tag(out.e_tag().map(ToString::to_string))
                            .build(),
                    );
                    part_number += 1;
                }
                Err(err) => {
                    let _ = client
                        .abort_multipart_upload()
                        .bucket(bucket)
                        .key(key)
                        .upload_id(&upload_id)
                        .send()
                        .await;
                    return Err(DomainError::operation(format!(
                        "failed to upload part {part_number}: {err}"
                    )));
                }
            }
        }

        let completed = CompletedMultipartUpload::builder()
            .set_parts(Some(parts))
            .build();
        client
            .complete_multipart_upload()
            .bucket(bucket)
            .key(key)
            .upload_id(&upload_id)
            .multipart_upload(completed)
            .send()
            .await
            .map_err(|e| {
                DomainError::operation(format!("failed to complete multipart upload: {e}"))
            })?;

        Ok(())
    }
}

fn format_s3_error<E, R>(err: &SdkError<E, R>) -> String
where
    E: ProvideErrorMetadata + std::error::Error + 'static,
    R: std::fmt::Debug,
{
    match err {
        SdkError::ServiceError(se) => {
            let meta = se.err().meta();
            match (meta.code(), meta.message()) {
                (Some(code), Some(msg)) if !msg.is_empty() => format!("{code}: {msg}"),
                (Some(code), _) => code.to_string(),
                (None, Some(msg)) if !msg.is_empty() => msg.to_string(),
                _ => format!("{}", DisplayErrorContext(err)),
            }
        }
        SdkError::TimeoutError(_) => "request timed out".to_string(),
        SdkError::DispatchFailure(df) => {
            if df.is_timeout() {
                "connection timed out".to_string()
            } else if df.is_io() {
                "connection failed (check endpoint)".to_string()
            } else {
                format!("{}", DisplayErrorContext(err))
            }
        }
        _ => format!("{}", DisplayErrorContext(err)),
    }
}

fn validate_local_upload_path(file_path: &str) -> DomainResult<&Path> {
    let trimmed = file_path.trim();
    if trimmed.is_empty() {
        return Err(DomainError::Validation("file path is required".to_string()));
    }
    let path = Path::new(trimmed);
    for comp in path.components() {
        if matches!(comp, std::path::Component::ParentDir) {
            return Err(DomainError::Validation(format!(
                "invalid file path: {file_path}"
            )));
        }
    }
    Ok(path)
}

fn detect_content_type(key: &str) -> Option<&'static str> {
    let ext = Path::new(key)
        .extension()
        .and_then(|e| e.to_str())
        .map(|s| s.to_ascii_lowercase())?;
    match ext.as_str() {
        "html" => Some("text/html"),
        "css" => Some("text/css"),
        "js" => Some("application/javascript"),
        "json" => Some("application/json"),
        "png" => Some("image/png"),
        "jpg" | "jpeg" => Some("image/jpeg"),
        "gif" => Some("image/gif"),
        "svg" => Some("image/svg+xml"),
        "pdf" => Some("application/pdf"),
        "txt" => Some("text/plain"),
        "xml" => Some("application/xml"),
        "yaml" | "yml" => Some("application/x-yaml"),
        "csv" => Some("text/csv"),
        "zip" => Some("application/zip"),
        "gz" => Some("application/gzip"),
        _ => None,
    }
}

#[async_trait]
impl S3Manager for S3Adapter {
    async fn list_buckets(&self, cfg: &AwsConfig) -> DomainResult<Vec<S3Bucket>> {
        if cfg.use_mock {
            return Ok(vec![
                S3Bucket {
                    name: "mock-photos-bucket".into(),
                },
                S3Bucket {
                    name: "mock-billing-records".into(),
                },
                S3Bucket {
                    name: "mock-static-assets-local".into(),
                },
            ]);
        }

        let client = self.cache.s3(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .list_buckets()
                .send()
                .await
                .map_err(|e| DomainError::connection("S3", format_s3_error(&e)))
        })
        .await?;

        Ok(out
            .buckets()
            .iter()
            .filter_map(|b| {
                b.name().map(|name| S3Bucket {
                    name: name.to_string(),
                })
            })
            .collect())
    }

    async fn list_objects(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        prefix: &str,
    ) -> DomainResult<Vec<S3Object>> {
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(vec![
                S3Object {
                    key: "images/logo.png".into(),
                    size: 45_600,
                    last_modified: now.clone(),
                    content_type: "image/png".into(),
                    metadata: BTreeMap::new(),
                },
                S3Object {
                    key: "images/bg.jpg".into(),
                    size: 120_500,
                    last_modified: now.clone(),
                    content_type: "image/jpeg".into(),
                    metadata: BTreeMap::new(),
                },
                S3Object {
                    key: "index.html".into(),
                    size: 1_045,
                    last_modified: now.clone(),
                    content_type: "text/html".into(),
                    metadata: BTreeMap::new(),
                },
                S3Object {
                    key: "notes.txt".into(),
                    size: 245,
                    last_modified: now,
                    content_type: "text/plain".into(),
                    metadata: BTreeMap::new(),
                },
            ]);
        }

        let client = self.cache.s3(cfg).await?;
        let mut objects = Vec::new();
        let mut token: Option<String> = None;

        loop {
            let tok = token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let tok = tok.clone();
                let client = client.clone();
                async move {
                    let mut req = client.list_objects_v2().bucket(bucket).prefix(prefix);
                    if let Some(t) = tok {
                        req = req.continuation_token(t);
                    }
                    req.send().await.map_err(|e| {
                        DomainError::operation(format!(
                            "failed to list objects: {}",
                            format_s3_error(&e)
                        ))
                    })
                }
            })
            .await?;

            for obj in out.contents() {
                objects.push(S3Object {
                    key: obj.key().unwrap_or_default().to_string(),
                    size: obj.size().unwrap_or(0),
                    last_modified: obj
                        .last_modified()
                        .map(|t| t.to_string())
                        .unwrap_or_default(),
                    content_type: String::new(),
                    metadata: BTreeMap::new(),
                });
            }

            match out.next_continuation_token() {
                Some(next) if !next.is_empty() => token = Some(next.to_string()),
                _ => break,
            }
        }

        Ok(objects)
    }

    async fn delete_object(&self, cfg: &AwsConfig, bucket: &str, key: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.s3(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_object()
                .bucket(bucket)
                .key(key)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!(
                        "failed to delete object: {}",
                        format_s3_error(&e)
                    ))
                })
        })
        .await?;
        Ok(())
    }

    async fn delete_bucket(&self, cfg: &AwsConfig, bucket: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.s3(cfg).await?;

        // Fast path: try deleting directly (succeeds immediately for empty buckets).
        if client.delete_bucket().bucket(bucket).send().await.is_ok() {
            return Ok(());
        }

        // Bucket is likely non-empty (or has versions/delete markers): empty it first, then delete.
        self.empty_bucket(&client, bucket).await?;

        retry_async(RetryConfig::default(), || async {
            client
                .delete_bucket()
                .bucket(bucket)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!(
                        "failed to delete bucket '{bucket}': {}",
                        format_s3_error(&e)
                    ))
                })
        })
        .await?;
        Ok(())
    }

    async fn create_bucket(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.s3(cfg).await?;
        let region = cfg.region.trim().to_string();
        let needs_constraint =
            cfg.endpoint_url.trim().is_empty() && !region.is_empty() && region != "us-east-1";

        retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let region = region.clone();
            async move {
                let mut req = client.create_bucket().bucket(name);
                if needs_constraint {
                    let constraint = BucketLocationConstraint::from(region.as_str());
                    let bcfg = CreateBucketConfiguration::builder()
                        .location_constraint(constraint)
                        .build();
                    req = req.create_bucket_configuration(bcfg);
                }
                req.send().await.map_err(|e| {
                    DomainError::operation(format!(
                        "failed to create bucket: {}",
                        format_s3_error(&e)
                    ))
                })
            }
        })
        .await?;
        Ok(())
    }

    async fn create_folder(&self, cfg: &AwsConfig, bucket: &str, key: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let trimmed = key.trim();
        if trimmed.is_empty() {
            return Err(DomainError::Validation("folder key is required".into()));
        }
        let folder_key = if trimmed.ends_with('/') {
            trimmed.to_string()
        } else {
            format!("{trimmed}/")
        };

        let client = self.cache.s3(cfg).await?;
        retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let folder_key = folder_key.clone();
            async move {
                client
                    .put_object()
                    .bucket(bucket)
                    .key(&folder_key)
                    .body(ByteStream::from_static(b""))
                    .send()
                    .await
                    .map_err(|e| {
                        DomainError::operation(format!(
                            "failed to create folder: {}",
                            format_s3_error(&e)
                        ))
                    })
            }
        })
        .await?;
        Ok(())
    }

    async fn upload_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
    ) -> DomainResult<()> {
        self.upload_object_with_metadata(cfg, bucket, key, file_path, &BTreeMap::new())
            .await
    }

    async fn upload_object_with_metadata(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
        metadata: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let path = validate_local_upload_path(file_path)?;
        let meta = tokio::fs::metadata(path).await?;
        if meta.is_dir() {
            return Err(DomainError::Validation(format!(
                "path is a directory, not a file: {file_path}"
            )));
        }

        let client = self.cache.s3(cfg).await?;
        if meta.len() >= MULTIPART_THRESHOLD {
            return self
                .upload_multipart(&client, bucket, key, path, metadata)
                .await;
        }

        let data = tokio::fs::read(path).await?;
        let ct = detect_content_type(key);
        retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let data = data.clone();
            async move {
                let mut req = client
                    .put_object()
                    .bucket(bucket)
                    .key(key)
                    .body(ByteStream::from(data));
                if let Some(content_type) = ct {
                    req = req.content_type(content_type);
                }
                for (k, v) in metadata {
                    req = req.metadata(k, v);
                }
                req.send().await.map_err(|e| {
                    DomainError::operation(format!(
                        "failed to upload object: {}",
                        format_s3_error(&e)
                    ))
                })
            }
        })
        .await?;
        Ok(())
    }

    async fn get_presigned_url(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<String> {
        if cfg.use_mock {
            return Ok(format!("https://mock-s3-presigned-url.com/{bucket}/{key}"));
        }
        let client = self.cache.s3(cfg).await?;
        let presigning = PresigningConfig::expires_in(Duration::from_secs(15 * 60))
            .map_err(|e| DomainError::operation(format!("invalid presign config: {e}")))?;

        let presigned = client
            .get_object()
            .bucket(bucket)
            .key(key)
            .presigned(presigning)
            .await
            .map_err(|e| {
                DomainError::operation(format!("failed to presign object: {}", format_s3_error(&e)))
            })?;
        Ok(presigned.uri().to_string())
    }

    async fn download_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        dest_path: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            let path = Path::new(dest_path);
            if let Some(parent) = path.parent()
                && !parent.as_os_str().is_empty()
            {
                tokio::fs::create_dir_all(parent).await?;
            }
            tokio::fs::write(path, b"Mock file content").await?;
            return Ok(());
        }

        let client = self.cache.s3(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .get_object()
                .bucket(bucket)
                .key(key)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!("failed to get object: {}", format_s3_error(&e)))
                })
        })
        .await?;

        let path = Path::new(dest_path);
        if let Some(parent) = path.parent()
            && !parent.as_os_str().is_empty()
        {
            tokio::fs::create_dir_all(parent).await?;
        }

        let mut file = tokio::fs::File::create(path).await?;
        let mut reader = out.body.into_async_read();
        tokio::io::copy(&mut reader, &mut file).await?;
        file.flush().await?;
        Ok(())
    }

    async fn head_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<(String, BTreeMap<String, String>)> {
        if cfg.use_mock {
            return Ok((
                detect_content_type(key)
                    .unwrap_or("application/octet-stream")
                    .into(),
                BTreeMap::new(),
            ));
        }
        let client = self.cache.s3(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .head_object()
                .bucket(bucket)
                .key(key)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!(
                        "failed to head object: {}",
                        format_s3_error(&e)
                    ))
                })
        })
        .await?;

        let content_type = out.content_type().unwrap_or_default().to_string();
        let metadata = out
            .metadata()
            .map(|m| m.iter().map(|(k, v)| (k.clone(), v.clone())).collect())
            .unwrap_or_default();
        Ok((content_type, metadata))
    }

    async fn list_object_versions(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<Vec<S3ObjectVersion>> {
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(vec![
                S3ObjectVersion {
                    key: key.to_string(),
                    version_id: "v-latest".into(),
                    is_latest: true,
                    size: 45_600,
                    last_modified: now.clone(),
                },
                S3ObjectVersion {
                    key: key.to_string(),
                    version_id: "v-prev-001".into(),
                    is_latest: false,
                    size: 45_200,
                    last_modified: now,
                },
            ]);
        }

        let client = self.cache.s3(cfg).await?;
        let mut versions = Vec::new();
        let mut key_marker: Option<String> = None;
        let mut version_marker: Option<String> = None;

        loop {
            let km = key_marker.clone();
            let vm = version_marker.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let km = km.clone();
                let vm = vm.clone();
                async move {
                    let mut req = client.list_object_versions().bucket(bucket).prefix(key);
                    if let Some(m) = km {
                        req = req.key_marker(m);
                    }
                    if let Some(m) = vm {
                        req = req.version_id_marker(m);
                    }
                    req.send().await.map_err(|e| {
                        DomainError::operation(format!(
                            "failed to list object versions: {}",
                            format_s3_error(&e)
                        ))
                    })
                }
            })
            .await?;

            for v in out.versions() {
                if v.key() == Some(key) {
                    versions.push(S3ObjectVersion {
                        key: key.to_string(),
                        version_id: v.version_id().unwrap_or_default().to_string(),
                        is_latest: v.is_latest().unwrap_or(false),
                        size: v.size().unwrap_or(0),
                        last_modified: v.last_modified().map(|t| t.to_string()).unwrap_or_default(),
                    });
                }
            }

            if out.is_truncated().unwrap_or(false) {
                key_marker = out.next_key_marker().map(ToString::to_string);
                version_marker = out.next_version_id_marker().map(ToString::to_string);
            } else {
                break;
            }
        }

        Ok(versions)
    }

    async fn delete_object_version(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        version_id: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.s3(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_object()
                .bucket(bucket)
                .key(key)
                .version_id(version_id)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!(
                        "failed to delete object version: {}",
                        format_s3_error(&e)
                    ))
                })
        })
        .await?;
        Ok(())
    }
}
