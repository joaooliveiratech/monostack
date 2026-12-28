use std::collections::BTreeMap;
use std::fs;
use std::io::Write;
use std::path::{Path, PathBuf};

use crate::domain::config::{
    AwsConfig, ConfigStore, normalize_enabled_services, normalize_panel_ratio,
};
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::crypto;

/// Writes `data` atomically via a temp file in the same directory and sets 0600 permissions on Unix.
pub(crate) fn write_file_atomic(file_path: &Path, data: &[u8]) -> DomainResult<()> {
    let dir = file_path
        .parent()
        .filter(|p| !p.as_os_str().is_empty())
        .unwrap_or_else(|| Path::new("."));
    fs::create_dir_all(dir)?;

    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = fs::set_permissions(dir, fs::Permissions::from_mode(0o750));
    }

    let tmp_name = format!(
        ".monostack-{}-{}.tmp",
        std::process::id(),
        rand::random::<u64>()
    );
    let tmp_path = dir.join(tmp_name);

    let write_res = (|| -> std::io::Result<()> {
        let mut file = fs::OpenOptions::new()
            .create_new(true)
            .write(true)
            .open(&tmp_path)?;

        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            file.set_permissions(fs::Permissions::from_mode(0o600))?;
        }

        file.write_all(data)?;
        file.sync_all()?;
        Ok(())
    })();

    if let Err(err) = write_res {
        let _ = fs::remove_file(&tmp_path);
        return Err(DomainError::Io(err));
    }

    if let Err(err) = fs::rename(&tmp_path, file_path) {
        let _ = fs::remove_file(&tmp_path);
        return Err(DomainError::Io(err));
    }

    Ok(())
}

fn clone_panel_ratios(values: &BTreeMap<String, f64>) -> BTreeMap<String, f64> {
    values
        .iter()
        .map(|(k, v)| (k.clone(), normalize_panel_ratio(*v)))
        .collect()
}

fn encrypt_secret_fields(cfg: &mut AwsConfig) -> DomainResult<()> {
    if !cfg.access_key_id.is_empty() {
        cfg.access_key_id_enc = crypto::encrypt(cfg.access_key_id.as_bytes())?;
        cfg.access_key_id.clear();
    } else {
        cfg.access_key_id_enc.clear();
    }

    if !cfg.secret_access_key.is_empty() {
        cfg.secret_access_key_enc = crypto::encrypt(cfg.secret_access_key.as_bytes())?;
        cfg.secret_access_key.clear();
    } else {
        cfg.secret_access_key_enc.clear();
    }

    if !cfg.session_token.is_empty() {
        cfg.session_token_enc = crypto::encrypt(cfg.session_token.as_bytes())?;
        cfg.session_token.clear();
    } else {
        cfg.session_token_enc.clear();
    }

    Ok(())
}

fn decrypt_secret_fields(cfg: &mut AwsConfig) {
    if !cfg.access_key_id_enc.is_empty() {
        match crypto::decrypt(&cfg.access_key_id_enc)
            .ok()
            .and_then(|b| String::from_utf8(b).ok())
        {
            Some(v) => cfg.access_key_id = v,
            None => cfg.access_key_id_enc.clear(),
        }
    }

    if !cfg.secret_access_key_enc.is_empty() {
        match crypto::decrypt(&cfg.secret_access_key_enc)
            .ok()
            .and_then(|b| String::from_utf8(b).ok())
        {
            Some(v) => cfg.secret_access_key = v,
            None => cfg.secret_access_key_enc.clear(),
        }
    }

    if !cfg.session_token_enc.is_empty() {
        match crypto::decrypt(&cfg.session_token_enc)
            .ok()
            .and_then(|b| String::from_utf8(b).ok())
        {
            Some(v) => cfg.session_token = v,
            None => cfg.session_token_enc.clear(),
        }
    }
}

fn overlay_profile(cfg: &mut AwsConfig, profile: &AwsConfig) {
    if !profile.service_name.is_empty() {
        cfg.service_name = profile.service_name.clone();
    }
    // Always overlay endpoint_url so switching from LocalStack to real AWS clears it.
    cfg.endpoint_url = profile.endpoint_url.clone();
    if !profile.region.is_empty() {
        cfg.region = profile.region.clone();
    }
    cfg.aws_profile = profile.aws_profile.clone();
    cfg.access_key_id = profile.access_key_id.clone();
    cfg.secret_access_key = profile.secret_access_key.clone();
    cfg.session_token = profile.session_token.clone();
    cfg.access_key_id_enc = profile.access_key_id_enc.clone();
    cfg.secret_access_key_enc = profile.secret_access_key_enc.clone();
    cfg.session_token_enc = profile.session_token_enc.clone();
    cfg.use_mock = profile.use_mock;
    if profile.left_panel_ratio > 0.0 {
        cfg.left_panel_ratio = normalize_panel_ratio(profile.left_panel_ratio);
    }
    if !profile.panel_ratios.is_empty() {
        cfg.panel_ratios = clone_panel_ratios(&profile.panel_ratios);
    }
    if !profile.enabled_services.is_empty() {
        cfg.enabled_services = normalize_enabled_services(&profile.enabled_services);
    }
    if !profile.snapshot_path.is_empty() {
        cfg.snapshot_path = profile.snapshot_path.clone();
    }
    if !profile.theme.is_empty() {
        cfg.theme = profile.theme.clone();
    }
}

fn sync_to_active_profile(cfg: &mut AwsConfig) {
    if cfg.active_profile.is_empty() {
        return;
    }
    let active = cfg.active_profile.clone();
    let entry = cfg.without_profiles();
    cfg.profiles.insert(active, entry);
}

fn apply_env_overrides(mut cfg: AwsConfig) -> AwsConfig {
    if let Ok(v) = std::env::var("AWS_REGION")
        && !v.is_empty()
        && cfg.region.is_empty()
    {
        cfg.region = v;
    }
    if let Ok(v) = std::env::var("AWS_PROFILE")
        && !v.is_empty()
        && cfg.aws_profile.is_empty()
    {
        cfg.aws_profile = v;
    }
    if let Ok(v) = std::env::var("MONOSTACK_ACCESS_KEY")
        && !v.is_empty()
    {
        cfg.access_key_id = v;
    }
    if let Ok(v) = std::env::var("MONOSTACK_SECRET_KEY")
        && !v.is_empty()
    {
        cfg.secret_access_key = v;
    }
    if let Ok(v) = std::env::var("AWS_ACCESS_KEY_ID")
        && !v.is_empty()
        && cfg.access_key_id.is_empty()
    {
        cfg.access_key_id = v;
    }
    if let Ok(v) = std::env::var("AWS_SECRET_ACCESS_KEY")
        && !v.is_empty()
        && cfg.secret_access_key.is_empty()
    {
        cfg.secret_access_key = v;
    }
    if let Ok(v) = std::env::var("AWS_SESSION_TOKEN")
        && !v.is_empty()
        && cfg.session_token.is_empty()
    {
        cfg.session_token = v;
    }
    cfg
}

/// JSON file-backed `ConfigStore` persisted under `~/.config/monostack/config.json` by default.
#[derive(Debug, Clone)]
pub struct FileConfigStore {
    file_path: PathBuf,
}

impl FileConfigStore {
    pub fn new(file_name: &str) -> Self {
        let home = dirs::home_dir().unwrap_or_else(|| PathBuf::from("."));
        let file_path = home.join(".config").join("monostack").join(file_name);
        Self { file_path }
    }

    pub fn from_path(path: impl Into<PathBuf>) -> Self {
        Self {
            file_path: path.into(),
        }
    }

    fn write_raw(&self, cfg: &AwsConfig) -> DomainResult<()> {
        let data = serde_json::to_vec_pretty(cfg)
            .map_err(|e| DomainError::operation(format!("failed to serialize config: {e}")))?;
        write_file_atomic(&self.file_path, &data)
    }
}

impl ConfigStore for FileConfigStore {
    fn load(&self) -> DomainResult<AwsConfig> {
        if !self.file_path.exists() {
            let default_cfg = AwsConfig::default();
            let _ = self.save(&default_cfg);
            return Ok(apply_env_overrides(default_cfg));
        }

        let data = fs::read(&self.file_path)?;
        let mut cfg: AwsConfig = serde_json::from_slice(&data)
            .map_err(|e| DomainError::InvalidConfig(format!("failed to parse config JSON: {e}")))?;

        cfg.left_panel_ratio = normalize_panel_ratio(cfg.left_panel_ratio);
        cfg.panel_ratios = clone_panel_ratios(&cfg.panel_ratios);
        cfg.enabled_services = normalize_enabled_services(&cfg.enabled_services);

        if cfg.profiles.is_empty() {
            let default_profile = cfg.without_profiles();
            cfg.profiles.insert("default".to_string(), default_profile);
            cfg.active_profile = "default".to_string();
            let _ = self.write_raw(&cfg);
        }

        if !cfg.active_profile.is_empty()
            && let Some(profile) = cfg.profiles.get(&cfg.active_profile).cloned()
        {
            overlay_profile(&mut cfg, &profile);
        }

        decrypt_secret_fields(&mut cfg);
        Ok(apply_env_overrides(cfg))
    }

    fn save(&self, cfg: &AwsConfig) -> DomainResult<()> {
        let mut persist = cfg.clone();
        persist.left_panel_ratio = normalize_panel_ratio(persist.left_panel_ratio);
        persist.panel_ratios = clone_panel_ratios(&persist.panel_ratios);
        persist.enabled_services = normalize_enabled_services(&persist.enabled_services);

        encrypt_secret_fields(&mut persist)?;
        sync_to_active_profile(&mut persist);

        for profile in persist.profiles.values_mut() {
            if !profile.access_key_id.is_empty()
                || !profile.secret_access_key.is_empty()
                || !profile.session_token.is_empty()
            {
                encrypt_secret_fields(profile)?;
            }
        }

        self.write_raw(&persist)
    }

    fn list_profiles(&self) -> DomainResult<Vec<String>> {
        let cfg = self.load()?;
        Ok(cfg.profiles.keys().cloned().collect())
    }

    fn switch_profile(&self, name: &str) -> DomainResult<()> {
        let mut cfg = self.load()?;
        let Some(profile) = cfg.profiles.get(name).cloned() else {
            return Ok(());
        };
        cfg.active_profile = name.to_string();
        overlay_profile(&mut cfg, &profile);
        decrypt_secret_fields(&mut cfg);
        self.save(&cfg)
    }

    fn save_profile(&self, name: &str, profile_cfg: &AwsConfig) -> DomainResult<()> {
        let mut cfg = self.load()?;
        let entry = profile_cfg.without_profiles();
        cfg.profiles.insert(name.to_string(), entry.clone());
        cfg.active_profile = name.to_string();
        overlay_profile(&mut cfg, &entry);
        self.save(&cfg)
    }

    fn delete_profile(&self, name: &str) -> DomainResult<()> {
        let mut cfg = self.load()?;
        cfg.profiles.remove(name);
        if cfg.active_profile == name {
            cfg.active_profile.clear();
            if let Some((next_name, next_profile)) = cfg.profiles.iter().next() {
                let next_name = next_name.clone();
                let next_profile = next_profile.clone();
                cfg.active_profile = next_name;
                overlay_profile(&mut cfg, &next_profile);
                decrypt_secret_fields(&mut cfg);
            }
        }
        self.save(&cfg)
    }

    fn path(&self) -> Option<String> {
        Some(self.file_path.to_string_lossy().into_owned())
    }
}

#[cfg(test)]
mod tests {
    use tempfile::TempDir;

    use super::*;

    #[test]
    fn saves_encrypted_credentials_and_loads_decrypted() {
        let dir = TempDir::new().unwrap();
        let path = dir.path().join("config.json");
        let store = FileConfigStore::from_path(&path);

        let cfg = AwsConfig {
            access_key_id: "AKIA-TEST-KEY".to_string(),
            secret_access_key: "SUPER-SECRET".to_string(),
            endpoint_url: "http://localhost:4566".to_string(),
            ..Default::default()
        };
        store.save(&cfg).unwrap();

        let raw = fs::read_to_string(&path).unwrap();
        assert!(!raw.contains("AKIA-TEST-KEY"));
        assert!(!raw.contains("SUPER-SECRET"));
        assert!(raw.contains("access_key_id_enc"));

        let loaded = store.load().unwrap();
        assert_eq!(loaded.access_key_id, "AKIA-TEST-KEY");
        assert_eq!(loaded.secret_access_key, "SUPER-SECRET");
    }

    #[test]
    fn switches_and_deletes_profiles_cleanly() {
        let dir = TempDir::new().unwrap();
        let path = dir.path().join("config.json");
        let store = FileConfigStore::from_path(&path);

        let local = AwsConfig {
            service_name: "LocalStack".to_string(),
            endpoint_url: "http://localhost:4566".to_string(),
            region: "us-east-1".to_string(),
            ..Default::default()
        };
        store.save_profile("local", &local).unwrap();

        let prod = AwsConfig {
            service_name: "AWS".to_string(),
            endpoint_url: String::new(),
            region: "eu-west-1".to_string(),
            ..Default::default()
        };
        store.save_profile("prod", &prod).unwrap();

        let profiles = store.list_profiles().unwrap();
        assert!(profiles.contains(&"local".to_string()));
        assert!(profiles.contains(&"prod".to_string()));

        store.switch_profile("prod").unwrap();
        let loaded = store.load().unwrap();
        assert_eq!(loaded.active_profile, "prod");
        assert_eq!(loaded.endpoint_url, "");
        assert_eq!(loaded.region, "eu-west-1");

        store.delete_profile("prod").unwrap();
        let after = store.load().unwrap();
        assert_ne!(after.active_profile, "prod");
    }
}
