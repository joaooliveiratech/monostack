use std::fs;
use std::path::PathBuf;

use crate::adapters::config::store::write_file_atomic;
use crate::domain::config::{ManagedSubscription, SubscriptionStore};
use crate::domain::error::{DomainError, DomainResult};

/// JSON file-backed `SubscriptionStore` persisted under `~/.config/monostack/subscriptions.json`.
#[derive(Debug, Clone)]
pub struct FileSubscriptionStore {
    file_path: PathBuf,
}

impl FileSubscriptionStore {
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
}

impl SubscriptionStore for FileSubscriptionStore {
    fn load_all(&self) -> DomainResult<Vec<ManagedSubscription>> {
        if !self.file_path.exists() {
            return Ok(Vec::new());
        }
        let data = fs::read(&self.file_path)?;
        let subs: Vec<ManagedSubscription> = serde_json::from_slice(&data).map_err(|e| {
            DomainError::InvalidConfig(format!("failed to parse subscriptions JSON: {e}"))
        })?;
        Ok(subs)
    }

    fn save_all(&self, subs: &[ManagedSubscription]) -> DomainResult<()> {
        let data = serde_json::to_vec_pretty(subs).map_err(|e| {
            DomainError::operation(format!("failed to serialize subscriptions: {e}"))
        })?;
        write_file_atomic(&self.file_path, &data)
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
    fn round_trip_subscriptions() {
        let dir = TempDir::new().unwrap();
        let store = FileSubscriptionStore::from_path(dir.path().join("subscriptions.json"));
        assert!(store.load_all().unwrap().is_empty());

        let subs = vec![ManagedSubscription {
            name: "orders".to_string(),
            topic_arn: "arn:aws:sns:us-east-1:000000000000:orders-sns".to_string(),
            destination_arn: "arn:aws:sqs:us-east-1:000000000000:orders-sqs".to_string(),
            destination_type: "sqs".to_string(),
            event_types: vec!["order_created".to_string()],
            filter_scope: "message_body".to_string(),
            subscription_arn: String::new(),
        }];

        store.save_all(&subs).unwrap();
        assert_eq!(store.load_all().unwrap(), subs);
    }
}
