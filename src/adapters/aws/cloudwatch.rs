use async_trait::async_trait;
use aws_sdk_cloudwatchlogs::types::OrderBy;
use chrono::{DateTime, Utc};

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{
    CloudWatchLogEvent, CloudWatchLogGroup, CloudWatchLogStream, CloudWatchLogsManager,
};
use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

#[derive(Clone)]
pub struct CloudWatchAdapter {
    cache: ClientCache,
}

impl CloudWatchAdapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }
}

fn format_millis(ms: Option<i64>) -> String {
    match ms {
        Some(v) if v > 0 => DateTime::from_timestamp_millis(v)
            .map(|dt| dt.to_rfc3339())
            .unwrap_or_default(),
        _ => String::new(),
    }
}

#[async_trait]
impl CloudWatchLogsManager for CloudWatchAdapter {
    async fn list_log_groups(&self, cfg: &AwsConfig) -> DomainResult<Vec<CloudWatchLogGroup>> {
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(vec![
                CloudWatchLogGroup {
                    name: "/aws/lambda/checkout-handler".into(),
                    arn:
                        "arn:aws:logs:us-east-1:000000000000:log-group:/aws/lambda/checkout-handler"
                            .into(),
                    stored_bytes: 18_432,
                    retention_days: 14,
                    creation_time: now.clone(),
                },
                CloudWatchLogGroup {
                    name: "/aws/ecs/payment-worker".into(),
                    arn: "arn:aws:logs:us-east-1:000000000000:log-group:/aws/ecs/payment-worker"
                        .into(),
                    stored_bytes: 65_536,
                    retention_days: 30,
                    creation_time: now,
                },
            ]);
        }

        let client = self.cache.cloudwatch(cfg).await?;
        let mut groups = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.describe_log_groups();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::connection("CloudWatch Logs", e))
                }
            })
            .await?;

            for g in out.log_groups() {
                groups.push(CloudWatchLogGroup {
                    name: g.log_group_name().unwrap_or_default().to_string(),
                    arn: g.arn().unwrap_or_default().to_string(),
                    stored_bytes: g.stored_bytes().unwrap_or(0),
                    retention_days: g.retention_in_days().unwrap_or(0),
                    creation_time: format_millis(g.creation_time()),
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(groups)
    }

    async fn list_log_streams(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
    ) -> DomainResult<Vec<CloudWatchLogStream>> {
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(vec![
                CloudWatchLogStream {
                    name: "2026/12/26/[$LATEST]a1b2c3d4".into(),
                    arn: String::new(),
                    last_event_time: now.clone(),
                    stored_bytes: 4_096,
                },
                CloudWatchLogStream {
                    name: "2026/12/25/[$LATEST]e5f6g7h8".into(),
                    arn: String::new(),
                    last_event_time: now,
                    stored_bytes: 2_048,
                },
            ]);
        }

        let client = self.cache.cloudwatch(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .describe_log_streams()
                .log_group_name(group_name)
                .order_by(OrderBy::LastEventTime)
                .descending(true)
                .limit(50)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to list log streams: {e}")))
        })
        .await?;

        Ok(out
            .log_streams()
            .iter()
            .map(|s| CloudWatchLogStream {
                name: s.log_stream_name().unwrap_or_default().to_string(),
                arn: s.arn().unwrap_or_default().to_string(),
                last_event_time: format_millis(s.last_event_timestamp()),
                stored_bytes: 0,
            })
            .collect())
    }

    async fn get_log_events(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
        stream_name: &str,
        limit: i32,
    ) -> DomainResult<Vec<CloudWatchLogEvent>> {
        let limit = if limit <= 0 { 50 } else { limit };
        if cfg.use_mock {
            let now = Utc::now().to_rfc3339();
            return Ok(vec![
                CloudWatchLogEvent {
                    timestamp: now.clone(),
                    stream_name: stream_name.to_string(),
                    message: "START RequestId: 9a1b2c3d Version: $LATEST".into(),
                },
                CloudWatchLogEvent {
                    timestamp: now.clone(),
                    stream_name: stream_name.to_string(),
                    message: r#"{"level":"info","msg":"order processed","order_id":"ord_123"}"#
                        .into(),
                },
                CloudWatchLogEvent {
                    timestamp: now,
                    stream_name: stream_name.to_string(),
                    message: "END RequestId: 9a1b2c3d Duration: 42.1 ms".into(),
                },
            ]);
        }

        let client = self.cache.cloudwatch(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .get_log_events()
                .log_group_name(group_name)
                .log_stream_name(stream_name)
                .limit(limit)
                .start_from_head(false)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to fetch log events: {e}")))
        })
        .await?;

        Ok(out
            .events()
            .iter()
            .map(|e| CloudWatchLogEvent {
                timestamp: format_millis(e.timestamp()),
                message: e
                    .message()
                    .unwrap_or_default()
                    .trim_end_matches(['\r', '\n'])
                    .to_string(),
                stream_name: stream_name.to_string(),
            })
            .collect())
    }

    async fn create_log_group(&self, cfg: &AwsConfig, group_name: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.cloudwatch(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .create_log_group()
                .log_group_name(group_name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to create log group: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn delete_log_group(&self, cfg: &AwsConfig, group_name: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.cloudwatch(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_log_group()
                .log_group_name(group_name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete log group: {e}")))
        })
        .await?;
        Ok(())
    }
}
