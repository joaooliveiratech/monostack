use std::sync::Arc;

use aws_config::SdkConfig;
use sha2::{Digest, Sha256};
use tokio::sync::RwLock;

use crate::adapters::aws::client::build_sdk_config;
use crate::domain::config::AwsConfig;
use crate::domain::error::DomainResult;

#[derive(Default)]
struct CacheInner {
    key: String,
    sdk_config: Option<SdkConfig>,
    s3: Option<aws_sdk_s3::Client>,
    sqs: Option<aws_sdk_sqs::Client>,
    sns: Option<aws_sdk_sns::Client>,
    secrets: Option<aws_sdk_secretsmanager::Client>,
    cloudwatch: Option<aws_sdk_cloudwatchlogs::Client>,
    eventbridge: Option<aws_sdk_eventbridge::Client>,
}

/// Thread-safe cache for AWS SDK clients keyed by connection parameters.
/// Rebuilds clients automatically when profile, region, endpoint, or credentials change.
#[derive(Clone, Default)]
pub struct ClientCache {
    inner: Arc<RwLock<CacheInner>>,
}

impl ClientCache {
    pub fn new() -> Self {
        Self::default()
    }

    pub async fn invalidate(&self) {
        let mut guard = self.inner.write().await;
        *guard = CacheInner::default();
    }

    fn config_key(cfg: &AwsConfig) -> String {
        let mut hasher = Sha256::new();
        hasher.update(cfg.endpoint_url.as_bytes());
        hasher.update(b"|");
        hasher.update(cfg.region.as_bytes());
        hasher.update(b"|");
        hasher.update(cfg.aws_profile.as_bytes());
        hasher.update(b"|");
        hasher.update(cfg.access_key_id.as_bytes());
        hasher.update(b"|");
        hasher.update(cfg.secret_access_key.as_bytes());
        hasher.update(b"|");
        hasher.update(cfg.session_token.as_bytes());
        format!("{:x}", hasher.finalize())
    }

    async fn sdk_config(&self, cfg: &AwsConfig, key: &str) -> DomainResult<SdkConfig> {
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(sdk_cfg) = &guard.sdk_config
            {
                return Ok(sdk_cfg.clone());
            }
        }

        let sdk_cfg = build_sdk_config(cfg).await?;
        let mut guard = self.inner.write().await;
        if guard.key != key {
            *guard = CacheInner {
                key: key.to_string(),
                sdk_config: Some(sdk_cfg.clone()),
                ..Default::default()
            };
        } else {
            guard.sdk_config = Some(sdk_cfg.clone());
        }
        Ok(sdk_cfg)
    }

    pub async fn s3(&self, cfg: &AwsConfig) -> DomainResult<aws_sdk_s3::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.s3
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let use_path_style = !cfg.endpoint_url.trim().is_empty();
        let mut builder = aws_sdk_s3::config::Builder::from(&sdk_cfg);
        if use_path_style {
            builder = builder.force_path_style(true);
        }
        let client = aws_sdk_s3::Client::from_conf(builder.build());

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.s3 = Some(client.clone());
        }
        Ok(client)
    }

    pub async fn sqs(&self, cfg: &AwsConfig) -> DomainResult<aws_sdk_sqs::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.sqs
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let client = aws_sdk_sqs::Client::new(&sdk_cfg);

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.sqs = Some(client.clone());
        }
        Ok(client)
    }

    pub async fn sns(&self, cfg: &AwsConfig) -> DomainResult<aws_sdk_sns::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.sns
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let client = aws_sdk_sns::Client::new(&sdk_cfg);

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.sns = Some(client.clone());
        }
        Ok(client)
    }

    pub async fn secrets(&self, cfg: &AwsConfig) -> DomainResult<aws_sdk_secretsmanager::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.secrets
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let client = aws_sdk_secretsmanager::Client::new(&sdk_cfg);

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.secrets = Some(client.clone());
        }
        Ok(client)
    }

    pub async fn cloudwatch(
        &self,
        cfg: &AwsConfig,
    ) -> DomainResult<aws_sdk_cloudwatchlogs::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.cloudwatch
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let client = aws_sdk_cloudwatchlogs::Client::new(&sdk_cfg);

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.cloudwatch = Some(client.clone());
        }
        Ok(client)
    }

    pub async fn eventbridge(&self, cfg: &AwsConfig) -> DomainResult<aws_sdk_eventbridge::Client> {
        let key = Self::config_key(cfg);
        {
            let guard = self.inner.read().await;
            if guard.key == key
                && let Some(client) = &guard.eventbridge
            {
                return Ok(client.clone());
            }
        }

        let sdk_cfg = self.sdk_config(cfg, &key).await?;
        let client = aws_sdk_eventbridge::Client::new(&sdk_cfg);

        let mut guard = self.inner.write().await;
        if guard.key == key {
            guard.eventbridge = Some(client.clone());
        }
        Ok(client)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn config_key_changes_when_endpoint_or_region_changes() {
        let a = AwsConfig {
            endpoint_url: "http://localhost:4566".into(),
            region: "us-east-1".into(),
            ..Default::default()
        };
        let b = AwsConfig {
            endpoint_url: "http://localhost:4566".into(),
            region: "eu-west-1".into(),
            ..Default::default()
        };
        assert_ne!(ClientCache::config_key(&a), ClientCache::config_key(&b));
    }
}
