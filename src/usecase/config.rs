use std::sync::Arc;

use crate::domain::config::{AwsConfig, ConfigStore, ManagedSubscription, SubscriptionStore};
use crate::domain::error::DomainResult;

#[derive(Clone)]
pub struct ConfigUseCase {
    store: Arc<dyn ConfigStore>,
    subscription_store: Option<Arc<dyn SubscriptionStore>>,
}

impl ConfigUseCase {
    pub fn new(store: Arc<dyn ConfigStore>) -> Self {
        Self {
            store,
            subscription_store: None,
        }
    }

    pub fn with_subscriptions(
        store: Arc<dyn ConfigStore>,
        subscription_store: Arc<dyn SubscriptionStore>,
    ) -> Self {
        Self {
            store,
            subscription_store: Some(subscription_store),
        }
    }

    pub fn get_config(&self) -> DomainResult<AwsConfig> {
        self.store.load()
    }

    pub fn save_config(&self, cfg: &AwsConfig) -> DomainResult<()> {
        self.store.save(cfg)
    }

    pub fn list_profiles(&self) -> DomainResult<Vec<String>> {
        self.store.list_profiles()
    }

    pub fn switch_profile(&self, name: &str) -> DomainResult<()> {
        self.store.switch_profile(name)
    }

    pub fn save_profile(&self, name: &str, cfg: &AwsConfig) -> DomainResult<()> {
        self.store.save_profile(name, cfg)
    }

    pub fn delete_profile(&self, name: &str) -> DomainResult<()> {
        self.store.delete_profile(name)
    }

    pub fn load_subscriptions(&self) -> DomainResult<Vec<ManagedSubscription>> {
        match &self.subscription_store {
            Some(store) => store.load_all(),
            None => Ok(Vec::new()),
        }
    }

    pub fn save_subscriptions(&self, subs: &[ManagedSubscription]) -> DomainResult<()> {
        match &self.subscription_store {
            Some(store) => store.save_all(subs),
            None => Ok(()),
        }
    }

    pub fn config_path(&self) -> Option<String> {
        self.store.path()
    }

    pub fn subscriptions_path(&self) -> Option<String> {
        self.subscription_store.as_ref().and_then(|s| s.path())
    }
}
