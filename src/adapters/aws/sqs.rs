use std::collections::BTreeMap;

use async_trait::async_trait;
use aws_sdk_sqs::types::QueueAttributeName;
use futures::stream::{self, StreamExt};
use url::Url;

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{SqsManager, SqsMessage, SqsQueue, queue_arn_from_url};
use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

#[derive(Clone)]
pub struct SqsAdapter {
    cache: ClientCache,
}

impl SqsAdapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }
}

fn queue_name_from_ref(queue_ref: &str) -> String {
    let trimmed = queue_ref.trim();
    if trimmed.is_empty() {
        return String::new();
    }
    if trimmed.starts_with("arn:aws:sqs:") {
        let parts: Vec<&str> = trimmed.split(':').collect();
        if parts.len() >= 6 {
            return parts[5].to_string();
        }
    }
    if trimmed.contains("://")
        && let Ok(parsed) = Url::parse(trimmed)
    {
        let parts: Vec<&str> = parsed
            .path()
            .trim_matches('/')
            .split('/')
            .filter(|s| !s.is_empty())
            .collect();
        if parts.len() >= 2 {
            return parts[1].to_string();
        }
    }
    trimmed.to_string()
}

#[async_trait]
impl SqsManager for SqsAdapter {
    async fn list_queues(&self, cfg: &AwsConfig) -> DomainResult<Vec<SqsQueue>> {
        if cfg.use_mock {
            return Ok(vec![
                SqsQueue {
                    url: "https://sqs.us-east-1.amazonaws.com/123456789012/mock-orders-queue"
                        .into(),
                    arn: "arn:aws:sqs:us-east-1:123456789012:mock-orders-queue".into(),
                    name: "mock-orders-queue".into(),
                    messages_available: 15,
                    messages_delayed: 2,
                    messages_not_visible: 1,
                },
                SqsQueue {
                    url: "https://sqs.us-east-1.amazonaws.com/123456789012/mock-dead-letter-queue"
                        .into(),
                    arn: "arn:aws:sqs:us-east-1:123456789012:mock-dead-letter-queue".into(),
                    name: "mock-dead-letter-queue".into(),
                    messages_available: 3,
                    messages_delayed: 0,
                    messages_not_visible: 0,
                },
            ]);
        }

        let client = self.cache.sqs(cfg).await?;
        let mut queues = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_queues();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::connection("SQS", e))
                }
            })
            .await?;

            let urls: Vec<String> = out.queue_urls().to_vec();
            let region = cfg.region.clone();

            let page_queues: Vec<SqsQueue> = stream::iter(urls.into_iter().map(|url_str| {
                let client = client.clone();
                let region = region.clone();
                async move {
                    let name = url_str.rsplit('/').next().unwrap_or(&url_str).to_string();

                    let attr_out = retry_async(RetryConfig::default(), || {
                        let client = client.clone();
                        let url_str = url_str.clone();
                        async move {
                            client
                                .get_queue_attributes()
                                .queue_url(&url_str)
                                .attribute_names(QueueAttributeName::QueueArn)
                                .attribute_names(QueueAttributeName::ApproximateNumberOfMessages)
                                .attribute_names(
                                    QueueAttributeName::ApproximateNumberOfMessagesDelayed,
                                )
                                .attribute_names(
                                    QueueAttributeName::ApproximateNumberOfMessagesNotVisible,
                                )
                                .send()
                                .await
                        }
                    })
                    .await;

                    let mut avail = 0;
                    let mut delayed = 0;
                    let mut not_vis = 0;
                    let mut arn = queue_arn_from_url(&url_str, &region);

                    if let Ok(out) = attr_out
                        && let Some(attrs) = out.attributes()
                    {
                        if let Some(v) = attrs.get(&QueueAttributeName::ApproximateNumberOfMessages)
                        {
                            avail = v.parse().unwrap_or(0);
                        }
                        if let Some(v) =
                            attrs.get(&QueueAttributeName::ApproximateNumberOfMessagesDelayed)
                        {
                            delayed = v.parse().unwrap_or(0);
                        }
                        if let Some(v) =
                            attrs.get(&QueueAttributeName::ApproximateNumberOfMessagesNotVisible)
                        {
                            not_vis = v.parse().unwrap_or(0);
                        }
                        if let Some(v) = attrs.get(&QueueAttributeName::QueueArn)
                            && !v.trim().is_empty()
                        {
                            arn = v.trim().to_string();
                        }
                    }

                    SqsQueue {
                        url: url_str,
                        arn,
                        name,
                        messages_available: avail,
                        messages_delayed: delayed,
                        messages_not_visible: not_vis,
                    }
                }
            }))
            .buffered(10)
            .collect()
            .await;

            queues.extend(page_queues);

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(queues)
    }

    async fn send_message(&self, cfg: &AwsConfig, queue_url: &str, body: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sqs(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .send_message()
                .queue_url(queue_url)
                .message_body(body)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to send SQS message: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn receive_messages(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<Vec<SqsMessage>> {
        if cfg.use_mock {
            return Ok(vec![
                SqsMessage {
                    id: "msg-1111".into(),
                    body: r#"{"order_id": 9942, "item": "Mechanical keyboard", "amount": 129.99}"#
                        .into(),
                    receipt_handle: "rh-1111".into(),
                },
                SqsMessage {
                    id: "msg-2222".into(),
                    body: r#"{"order_id": 9943, "item": "Custom USB-C cable", "amount": 25.50}"#
                        .into(),
                    receipt_handle: "rh-2222".into(),
                },
            ]);
        }

        let client = self.cache.sqs(cfg).await?;
        let count = max_messages.clamp(1, 10);
        let out = retry_async(RetryConfig::default(), || async {
            client
                .receive_message()
                .queue_url(queue_url)
                .max_number_of_messages(count)
                .visibility_timeout(5)
                .wait_time_seconds(1)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to receive messages: {e}")))
        })
        .await?;

        Ok(out
            .messages()
            .iter()
            .map(|m| SqsMessage {
                id: m.message_id().unwrap_or_default().to_string(),
                body: m.body().unwrap_or_default().to_string(),
                receipt_handle: m.receipt_handle().unwrap_or_default().to_string(),
            })
            .collect())
    }

    async fn delete_message(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        receipt_handle: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sqs(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_message()
                .queue_url(queue_url)
                .receipt_handle(receipt_handle)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete SQS message: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn purge_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sqs(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .purge_queue()
                .queue_url(queue_url)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to purge SQS queue: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn delete_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sqs(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_queue()
                .queue_url(queue_url)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete SQS queue: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn create_queue(&self, cfg: &AwsConfig, name: &str) -> DomainResult<String> {
        if cfg.use_mock {
            return Ok(format!(
                "https://sqs.us-east-1.amazonaws.com/123456789012/{name}"
            ));
        }
        let client = self.cache.sqs(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .create_queue()
                .queue_name(name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to create SQS queue: {e}")))
        })
        .await?;
        Ok(out.queue_url().unwrap_or_default().to_string())
    }

    async fn get_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attribute_names: &[String],
    ) -> DomainResult<BTreeMap<String, String>> {
        if cfg.use_mock {
            let mut map = BTreeMap::new();
            map.insert("VisibilityTimeout".into(), "30".into());
            return Ok(map);
        }

        let client = self.cache.sqs(cfg).await?;
        let names: Vec<QueueAttributeName> = if attribute_names.is_empty() {
            vec![QueueAttributeName::All]
        } else {
            attribute_names
                .iter()
                .filter(|n| !n.trim().is_empty())
                .map(|n| QueueAttributeName::from(n.as_str()))
                .collect()
        };

        let out = retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let names = names.clone();
            async move {
                client
                    .get_queue_attributes()
                    .queue_url(queue_url)
                    .set_attribute_names(Some(names))
                    .send()
                    .await
                    .map_err(|e| {
                        DomainError::operation(format!("failed to get queue attributes: {e}"))
                    })
            }
        })
        .await?;

        Ok(out
            .attributes()
            .map(|attrs| {
                attrs
                    .iter()
                    .map(|(k, v)| (k.as_str().to_string(), v.clone()))
                    .collect()
            })
            .unwrap_or_default())
    }

    async fn set_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attributes: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sqs(cfg).await?;
        let mapped: std::collections::HashMap<QueueAttributeName, String> = attributes
            .iter()
            .map(|(k, v)| (QueueAttributeName::from(k.as_str()), v.clone()))
            .collect();

        retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let mapped = mapped.clone();
            async move {
                client
                    .set_queue_attributes()
                    .queue_url(queue_url)
                    .set_attributes(Some(mapped))
                    .send()
                    .await
                    .map_err(|e| {
                        DomainError::operation(format!("failed to set queue attributes: {e}"))
                    })
            }
        })
        .await?;
        Ok(())
    }

    async fn resolve_queue_url(&self, cfg: &AwsConfig, queue_ref: &str) -> DomainResult<String> {
        let trimmed = queue_ref.trim();
        if trimmed.is_empty() {
            return Err(DomainError::Validation(
                "queue reference is required".into(),
            ));
        }
        if trimmed.starts_with("http://") || trimmed.starts_with("https://") {
            return Ok(trimmed.to_string());
        }
        let name = queue_name_from_ref(trimmed);
        if name.is_empty() {
            return Err(DomainError::Validation(format!(
                "failed to resolve queue url for {queue_ref:?}"
            )));
        }
        if cfg.use_mock {
            return Ok(format!(
                "https://sqs.us-east-1.amazonaws.com/123456789012/{name}"
            ));
        }

        let client = self.cache.sqs(cfg).await?;
        let out = retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let name = name.clone();
            async move {
                client
                    .get_queue_url()
                    .queue_name(&name)
                    .send()
                    .await
                    .map_err(|e| {
                        DomainError::operation(format!(
                            "failed to resolve queue url for {queue_ref:?}: {e}"
                        ))
                    })
            }
        })
        .await?;
        Ok(out.queue_url().unwrap_or_default().to_string())
    }

    async fn resolve_queue_arn(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<String> {
        let trimmed = queue_url.trim();
        if trimmed.is_empty() {
            return Err(DomainError::Validation("queue url is required".into()));
        }
        if trimmed.starts_with("arn:aws:sqs:") {
            return Ok(trimmed.to_string());
        }

        let mut queue_ref = trimmed.to_string();
        if !queue_ref.starts_with("http://")
            && !queue_ref.starts_with("https://")
            && let Ok(resolved) = self.resolve_queue_url(cfg, &queue_ref).await
        {
            queue_ref = resolved;
        }

        let parsed = queue_arn_from_url(&queue_ref, &cfg.region);
        if !parsed.is_empty() {
            return Ok(parsed);
        }

        if cfg.use_mock {
            let name = queue_name_from_ref(trimmed);
            if !name.is_empty() {
                return Ok(format!("arn:aws:sqs:us-east-1:123456789012:{name}"));
            }
        }

        if let Ok(attrs) = self
            .get_queue_attributes(cfg, &queue_ref, &["QueueArn".into()])
            .await
            && let Some(arn) = attrs.get("QueueArn")
            && !arn.trim().is_empty()
        {
            return Ok(arn.trim().to_string());
        }

        Err(DomainError::NotFound(format!(
            "failed to resolve queue arn for {queue_url}"
        )))
    }

    async fn redrive_queue(
        &self,
        cfg: &AwsConfig,
        source_queue_url: &str,
        dest_queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<usize> {
        if cfg.use_mock {
            return Ok(3);
        }
        let client = self.cache.sqs(cfg).await?;
        let limit = if max_messages <= 0 {
            100usize
        } else {
            max_messages as usize
        };
        let mut total_moved = 0usize;

        while total_moved < limit {
            let batch_size = (limit - total_moved).min(10) as i32;
            let recv_out = retry_async(RetryConfig::default(), || async {
                client
                    .receive_message()
                    .queue_url(source_queue_url)
                    .max_number_of_messages(batch_size.clamp(1, 10))
                    .message_attribute_names("All")
                    .visibility_timeout(30)
                    .wait_time_seconds(1)
                    .send()
                    .await
            })
            .await;

            let Ok(out) = recv_out else { break };
            if out.messages().is_empty() {
                break;
            }

            let mut moved_in_batch = 0usize;
            for msg in out.messages() {
                let send_res = retry_async(RetryConfig::default(), || async {
                    let mut req = client
                        .send_message()
                        .queue_url(dest_queue_url)
                        .set_message_body(msg.body().map(ToString::to_string));
                    if let Some(attrs) = msg.message_attributes() {
                        req = req.set_message_attributes(Some(attrs.clone()));
                    }
                    req.send().await
                })
                .await;

                if send_res.is_ok() {
                    if let Some(rh) = msg.receipt_handle() {
                        let _ = retry_async(RetryConfig::default(), || async {
                            client
                                .delete_message()
                                .queue_url(source_queue_url)
                                .receipt_handle(rh)
                                .send()
                                .await
                        })
                        .await;
                    }
                    moved_in_batch += 1;
                }
            }

            if moved_in_batch == 0 {
                break;
            }
            total_moved += moved_in_batch;
        }

        Ok(total_moved)
    }
}
