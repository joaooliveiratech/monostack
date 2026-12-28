use async_trait::async_trait;
use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use chrono::{Duration, Utc};

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{Secret, SecretValue, SecretVersion, SecretsManagerPort};
use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

#[derive(Clone)]
pub struct SecretsAdapter {
    cache: ClientCache,
}

impl SecretsAdapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }
}

#[async_trait]
impl SecretsManagerPort for SecretsAdapter {
    async fn list_secrets(&self, cfg: &AwsConfig) -> DomainResult<Vec<Secret>> {
        if cfg.use_mock {
            let now = Utc::now();
            return Ok(vec![
                Secret {
                    arn: "arn:aws:secretsmanager:us-east-1:123456789012:secret:mock/payment-api"
                        .into(),
                    name: "payment-api".into(),
                    description: "Mock payment API secret".into(),
                    created_date: (now - Duration::hours(48)).to_rfc3339(),
                    last_changed_date: (now - Duration::hours(4)).to_rfc3339(),
                    deleted_date: String::new(),
                    primary_region: "us-east-1".into(),
                    kms_key_id: "alias/aws/secrets".into(),
                    rotation_enabled: false,
                    rotation_lambda_arn: String::new(),
                    version_count: 2,
                },
                Secret {
                    arn:
                        "arn:aws:secretsmanager:us-east-1:123456789012:secret:mock/sqs-credentials"
                            .into(),
                    name: "sqs-credentials".into(),
                    description: "Mock queue credentials".into(),
                    created_date: (now - Duration::hours(72)).to_rfc3339(),
                    last_changed_date: (now - Duration::hours(24)).to_rfc3339(),
                    deleted_date: String::new(),
                    primary_region: "us-east-1".into(),
                    kms_key_id: "alias/aws/secrets".into(),
                    rotation_enabled: false,
                    rotation_lambda_arn: String::new(),
                    version_count: 1,
                },
            ]);
        }

        let client = self.cache.secrets(cfg).await?;
        let mut secrets = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_secrets();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::connection("Secrets Manager", e))
                }
            })
            .await?;

            for item in out.secret_list() {
                let version_count = item
                    .secret_versions_to_stages()
                    .map(|m| m.len())
                    .unwrap_or(0)
                    .max(1);
                secrets.push(Secret {
                    arn: item.arn().unwrap_or_default().to_string(),
                    name: item.name().unwrap_or_default().to_string(),
                    description: item.description().unwrap_or_default().to_string(),
                    created_date: item
                        .created_date()
                        .map(|t| t.to_string())
                        .unwrap_or_default(),
                    last_changed_date: item
                        .last_changed_date()
                        .map(|t| t.to_string())
                        .unwrap_or_default(),
                    deleted_date: item
                        .deleted_date()
                        .map(|t| t.to_string())
                        .unwrap_or_default(),
                    primary_region: item.primary_region().unwrap_or_default().to_string(),
                    kms_key_id: item.kms_key_id().unwrap_or_default().to_string(),
                    rotation_enabled: item.rotation_enabled().unwrap_or(false),
                    rotation_lambda_arn: item.rotation_lambda_arn().unwrap_or_default().to_string(),
                    version_count,
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(secrets)
    }

    async fn describe_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<Secret> {
        if cfg.use_mock {
            let now = Utc::now();
            return Ok(Secret {
                arn: "arn:aws:secretsmanager:us-east-1:123456789012:secret:mock/payment-api".into(),
                name: secret_id.to_string(),
                description: "Mock payment API secret".into(),
                created_date: (now - Duration::hours(48)).to_rfc3339(),
                last_changed_date: (now - Duration::hours(4)).to_rfc3339(),
                deleted_date: String::new(),
                primary_region: "us-east-1".into(),
                kms_key_id: "alias/aws/secrets".into(),
                rotation_enabled: false,
                rotation_lambda_arn: String::new(),
                version_count: 2,
            });
        }

        let client = self.cache.secrets(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .describe_secret()
                .secret_id(secret_id)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to describe secret: {e}")))
        })
        .await?;

        Ok(Secret {
            arn: out.arn().unwrap_or_default().to_string(),
            name: out.name().unwrap_or_default().to_string(),
            description: out.description().unwrap_or_default().to_string(),
            created_date: out
                .created_date()
                .map(|t| t.to_string())
                .unwrap_or_default(),
            last_changed_date: out
                .last_changed_date()
                .map(|t| t.to_string())
                .unwrap_or_default(),
            deleted_date: out
                .deleted_date()
                .map(|t| t.to_string())
                .unwrap_or_default(),
            primary_region: out.primary_region().unwrap_or_default().to_string(),
            kms_key_id: out.kms_key_id().unwrap_or_default().to_string(),
            rotation_enabled: out.rotation_enabled().unwrap_or(false),
            rotation_lambda_arn: out.rotation_lambda_arn().unwrap_or_default().to_string(),
            version_count: out.version_ids_to_stages().map(|m| m.len()).unwrap_or(0),
        })
    }

    async fn get_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_id: &str,
        version_stage: &str,
    ) -> DomainResult<SecretValue> {
        if cfg.use_mock {
            return Ok(SecretValue {
                version_id: "mock-version-1".into(),
                secret_string: r#"{"token":"mock-secret-value","env":"local"}"#.into(),
                secret_binary_base64: String::new(),
            });
        }

        let client = self.cache.secrets(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            let mut req = client.get_secret_value().secret_id(secret_id);
            if !version_id.trim().is_empty() {
                req = req.version_id(version_id);
            }
            if !version_stage.trim().is_empty() {
                req = req.version_stage(version_stage);
            }
            req.send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to get secret value: {e}")))
        })
        .await?;

        let secret_binary_base64 = out
            .secret_binary()
            .map(|b| STANDARD.encode(b.as_ref()))
            .unwrap_or_default();

        Ok(SecretValue {
            version_id: out.version_id().unwrap_or_default().to_string(),
            secret_string: out.secret_string().unwrap_or_default().to_string(),
            secret_binary_base64,
        })
    }

    async fn list_secret_versions(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
    ) -> DomainResult<Vec<SecretVersion>> {
        if cfg.use_mock {
            let now = Utc::now();
            return Ok(vec![
                SecretVersion {
                    version_id: "mock-version-1".into(),
                    stages: vec!["AWSCURRENT".into()],
                    created_date: (now - Duration::hours(4)).to_rfc3339(),
                },
                SecretVersion {
                    version_id: "mock-version-0".into(),
                    stages: vec!["AWSPREVIOUS".into()],
                    created_date: (now - Duration::hours(48)).to_rfc3339(),
                },
            ]);
        }

        let client = self.cache.secrets(cfg).await?;
        let mut versions = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client
                        .list_secret_version_ids()
                        .secret_id(secret_id)
                        .include_deprecated(true);
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send().await.map_err(|e| {
                        DomainError::operation(format!("failed to list secret versions: {e}"))
                    })
                }
            })
            .await?;

            for v in out.versions() {
                versions.push(SecretVersion {
                    version_id: v.version_id().unwrap_or_default().to_string(),
                    stages: v.version_stages().to_vec(),
                    created_date: v.created_date().map(|t| t.to_string()).unwrap_or_default(),
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(versions)
    }

    async fn create_secret(
        &self,
        cfg: &AwsConfig,
        name: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<Secret> {
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(Secret {
                arn: format!("arn:aws:secretsmanager:us-east-1:123456789012:secret:mock/{name}"),
                name: name.to_string(),
                description: description.to_string(),
                created_date: now.clone(),
                last_changed_date: now,
                deleted_date: String::new(),
                primary_region: "us-east-1".into(),
                kms_key_id: "alias/aws/secrets".into(),
                rotation_enabled: false,
                rotation_lambda_arn: String::new(),
                version_count: 1,
            });
        }

        let client = self.cache.secrets(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            let mut req = client.create_secret().name(name).secret_string(value);
            if !description.trim().is_empty() {
                req = req.description(description);
            }
            req.send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to create secret: {e}")))
        })
        .await?;

        let now = Utc::now().to_rfc3339();
        Ok(Secret {
            arn: out.arn().unwrap_or_default().to_string(),
            name: name.to_string(),
            description: description.to_string(),
            created_date: now.clone(),
            last_changed_date: now,
            deleted_date: String::new(),
            primary_region: String::new(),
            kms_key_id: String::new(),
            rotation_enabled: false,
            rotation_lambda_arn: String::new(),
            version_count: 1,
        })
    }

    async fn update_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<SecretValue> {
        if cfg.use_mock {
            return Ok(SecretValue {
                version_id: "mock-version-2".into(),
                secret_string: value.to_string(),
                secret_binary_base64: String::new(),
            });
        }

        let client = self.cache.secrets(cfg).await?;
        if !description.trim().is_empty() {
            retry_async(RetryConfig::default(), || async {
                client
                    .update_secret()
                    .secret_id(secret_id)
                    .description(description)
                    .send()
                    .await
                    .map_err(|e| {
                        DomainError::operation(format!("failed to update secret metadata: {e}"))
                    })
            })
            .await?;
        }

        let out = retry_async(RetryConfig::default(), || async {
            client
                .put_secret_value()
                .secret_id(secret_id)
                .secret_string(value)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to update secret value: {e}")))
        })
        .await?;

        Ok(SecretValue {
            version_id: out.version_id().unwrap_or_default().to_string(),
            secret_string: value.to_string(),
            secret_binary_base64: String::new(),
        })
    }

    async fn update_secret_version_stage(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_stage: &str,
        move_to_version_id: &str,
        remove_from_version_id: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.secrets(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            let mut req = client
                .update_secret_version_stage()
                .secret_id(secret_id)
                .version_stage(version_stage)
                .move_to_version_id(move_to_version_id);
            if !remove_from_version_id.trim().is_empty() {
                req = req.remove_from_version_id(remove_from_version_id);
            }
            req.send().await.map_err(|e| {
                DomainError::operation(format!("failed to update secret version stage: {e}"))
            })
        })
        .await?;
        Ok(())
    }

    async fn delete_secret(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        recovery_window_days: i64,
        force_delete_without_recovery: bool,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.secrets(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            let mut req = client.delete_secret().secret_id(secret_id);
            if force_delete_without_recovery {
                req = req.force_delete_without_recovery(true);
            } else if recovery_window_days > 0 {
                req = req.recovery_window_in_days(recovery_window_days);
            }
            req.send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete secret: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn restore_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.secrets(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .restore_secret()
                .secret_id(secret_id)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to restore secret: {e}")))
        })
        .await?;
        Ok(())
    }
}
