use std::collections::BTreeMap;

use async_trait::async_trait;
use aws_sdk_sns::types::MessageAttributeValue;
use futures::stream::{self, StreamExt};

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{SnsManager, SnsSubscription, SnsTopic, queue_arn_from_url};
use crate::domain::config::{
    AwsConfig, SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES,
    SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY, normalize_filter_scope_strict,
};
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

const FILTER_POLICY_SCOPE_ATTR: &str = "FilterPolicyScope";

#[derive(Clone)]
pub struct SnsAdapter {
    cache: ClientCache,
}

impl SnsAdapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }

    async fn enrich_subscriptions(
        &self,
        client: &aws_sdk_sns::Client,
        subs: Vec<SnsSubscription>,
    ) -> Vec<SnsSubscription> {
        stream::iter(subs.into_iter().map(|mut sub| {
            let client = client.clone();
            async move {
                let arn = sub.arn.trim().to_string();
                if arn.is_empty()
                    || arn.eq_ignore_ascii_case("PendingConfirmation")
                    || arn.eq_ignore_ascii_case("Deleted")
                {
                    return sub;
                }

                if let Ok(out) = retry_async(RetryConfig::default(), || {
                    let client = client.clone();
                    let arn = arn.clone();
                    async move {
                        client
                            .get_subscription_attributes()
                            .subscription_arn(&arn)
                            .send()
                            .await
                    }
                })
                .await
                    && let Some(attrs) = out.attributes()
                {
                    if let Some(fp_json) = attrs.get("FilterPolicy")
                        && !fp_json.is_empty()
                        && let Ok(parsed) =
                            serde_json::from_str::<BTreeMap<String, Vec<String>>>(fp_json)
                    {
                        sub.filter_policy = parsed;
                        if sub.filter_scope.is_empty() {
                            sub.filter_scope =
                                SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES.to_string();
                        }
                    }

                    if let Some(scope) = attrs.get(FILTER_POLICY_SCOPE_ATTR)
                        && !scope.is_empty()
                    {
                        sub.filter_scope = if scope == "MessageBody" {
                            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY.to_string()
                        } else {
                            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES.to_string()
                        };
                    }
                }

                sub
            }
        }))
        .buffered(8)
        .collect()
        .await
    }
}

#[async_trait]
impl SnsManager for SnsAdapter {
    async fn list_topics(&self, cfg: &AwsConfig) -> DomainResult<Vec<SnsTopic>> {
        if cfg.use_mock {
            return Ok(vec![
                SnsTopic {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-user-registrations".into(),
                    name: "mock-user-registrations".into(),
                },
                SnsTopic {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-payment-events".into(),
                    name: "mock-payment-events".into(),
                },
            ]);
        }

        let client = self.cache.sns(cfg).await?;
        let mut topics = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_topics();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::connection("SNS", e))
                }
            })
            .await?;

            for t in out.topics() {
                if let Some(arn) = t.topic_arn() {
                    let name = arn.rsplit(':').next().unwrap_or(arn).to_string();
                    topics.push(SnsTopic {
                        arn: arn.to_string(),
                        name,
                    });
                }
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(topics)
    }

    async fn publish_message(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        body: &str,
        subject: &str,
        message_attributes: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }

        let client = self.cache.sns(cfg).await?;
        retry_async(RetryConfig::default(), || {
            let client = client.clone();
            async move {
                let mut req = client.publish().topic_arn(topic_arn).message(body);
                if !subject.is_empty() {
                    req = req.subject(subject);
                }
                for (k, v) in message_attributes {
                    if let Ok(attr) = MessageAttributeValue::builder()
                        .data_type("String")
                        .string_value(v)
                        .build()
                    {
                        req = req.message_attributes(k, attr);
                    }
                }
                req.send().await.map_err(|e| {
                    DomainError::operation(format!("failed to publish to SNS topic: {e}"))
                })
            }
        })
        .await?;
        Ok(())
    }

    async fn list_subscriptions(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
    ) -> DomainResult<Vec<SnsSubscription>> {
        if cfg.use_mock {
            let mut fp = BTreeMap::new();
            fp.insert(
                "event_type".into(),
                vec!["pix_received".into(), "pix_sent".into()],
            );
            return Ok(vec![
                SnsSubscription {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-user-registrations:sub-1".into(),
                    topic_arn: topic_arn.to_string(),
                    protocol: "sqs".into(),
                    endpoint: "arn:aws:sqs:us-east-1:123456789012:mock-orders-queue".into(),
                    filter_policy: fp,
                    filter_scope: SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY.into(),
                },
                SnsSubscription {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-user-registrations:sub-2".into(),
                    topic_arn: topic_arn.to_string(),
                    protocol: "email".into(),
                    endpoint: "admin@mock-company.com".into(),
                    filter_policy: BTreeMap::new(),
                    filter_scope: String::new(),
                },
            ]);
        }

        let client = self.cache.sns(cfg).await?;
        let mut subs = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_subscriptions_by_topic().topic_arn(topic_arn);
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send().await.map_err(|e| {
                        DomainError::operation(format!(
                            "failed to list subscriptions for {topic_arn}: {e}"
                        ))
                    })
                }
            })
            .await?;

            for s in out.subscriptions() {
                subs.push(SnsSubscription {
                    arn: s.subscription_arn().unwrap_or_default().to_string(),
                    topic_arn: s.topic_arn().unwrap_or_default().to_string(),
                    protocol: s.protocol().unwrap_or_default().to_string(),
                    endpoint: s.endpoint().unwrap_or_default().to_string(),
                    filter_policy: BTreeMap::new(),
                    filter_scope: String::new(),
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(self.enrich_subscriptions(&client, subs).await)
    }

    async fn list_all_subscriptions(&self, cfg: &AwsConfig) -> DomainResult<Vec<SnsSubscription>> {
        if cfg.use_mock {
            let mut fp = BTreeMap::new();
            fp.insert(
                "event_type".into(),
                vec!["pix_received".into(), "pix_sent".into()],
            );
            return Ok(vec![
                SnsSubscription {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-user-registrations:sub-1".into(),
                    topic_arn: "arn:aws:sns:us-east-1:123456789012:mock-user-registrations".into(),
                    protocol: "sqs".into(),
                    endpoint: "arn:aws:sqs:us-east-1:123456789012:mock-orders-queue".into(),
                    filter_policy: fp,
                    filter_scope: SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY.into(),
                },
                SnsSubscription {
                    arn: "arn:aws:sns:us-east-1:123456789012:mock-payment-events:sub-3".into(),
                    topic_arn: "arn:aws:sns:us-east-1:123456789012:mock-payment-events".into(),
                    protocol: "sqs".into(),
                    endpoint: "arn:aws:sqs:us-east-1:123456789012:mock-orders-queue".into(),
                    filter_policy: BTreeMap::new(),
                    filter_scope: String::new(),
                },
            ]);
        }

        let client = self.cache.sns(cfg).await?;
        let mut all_subs = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_subscriptions();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send().await.map_err(|e| {
                        DomainError::operation(format!("failed to list all SNS subscriptions: {e}"))
                    })
                }
            })
            .await?;

            for s in out.subscriptions() {
                all_subs.push(SnsSubscription {
                    arn: s.subscription_arn().unwrap_or_default().to_string(),
                    topic_arn: s.topic_arn().unwrap_or_default().to_string(),
                    protocol: s.protocol().unwrap_or_default().to_string(),
                    endpoint: s.endpoint().unwrap_or_default().to_string(),
                    filter_policy: BTreeMap::new(),
                    filter_scope: String::new(),
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(self.enrich_subscriptions(&client, all_subs).await)
    }

    async fn create_topic(&self, cfg: &AwsConfig, name: &str) -> DomainResult<SnsTopic> {
        if cfg.use_mock {
            return Ok(SnsTopic {
                arn: format!("arn:aws:sns:us-east-1:123456789012:{name}"),
                name: name.to_string(),
            });
        }
        let client = self.cache.sns(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .create_topic()
                .name(name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to create SNS topic: {e}")))
        })
        .await?;

        Ok(SnsTopic {
            arn: out.topic_arn().unwrap_or_default().to_string(),
            name: name.to_string(),
        })
    }

    async fn delete_topic(&self, cfg: &AwsConfig, topic_arn: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sns(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_topic()
                .topic_arn(topic_arn)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete SNS topic: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn create_subscription(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        protocol: &str,
        endpoint: &str,
        filter_policy: &BTreeMap<String, Vec<String>>,
        filter_scope: &str,
    ) -> DomainResult<SnsSubscription> {
        let normalized_scope = normalize_filter_scope_strict(filter_scope)?;

        if cfg.use_mock {
            return Ok(SnsSubscription {
                arn: format!("{topic_arn}:sub-mock-{}", filter_policy.len()),
                topic_arn: topic_arn.to_string(),
                protocol: protocol.to_string(),
                endpoint: endpoint.to_string(),
                filter_policy: filter_policy.clone(),
                filter_scope: normalized_scope,
            });
        }

        let mut resolved_endpoint = endpoint.to_string();
        if protocol.eq_ignore_ascii_case("sqs") {
            if resolved_endpoint.starts_with("http://") || resolved_endpoint.starts_with("https://")
            {
                resolved_endpoint = queue_arn_from_url(&resolved_endpoint, &cfg.region);
            }
            if resolved_endpoint.is_empty() {
                return Err(DomainError::Validation(
                    "failed to resolve SQS endpoint ARN".into(),
                ));
            }
        }

        let mut attributes = std::collections::HashMap::new();
        if !filter_policy.is_empty() {
            let fp_json = serde_json::to_string(filter_policy).map_err(|e| {
                DomainError::operation(format!("failed to marshal filter policy: {e}"))
            })?;
            attributes.insert("FilterPolicy".to_string(), fp_json);
            if normalized_scope == SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY {
                attributes.insert(FILTER_POLICY_SCOPE_ATTR.to_string(), "MessageBody".into());
            }
        }

        let client = self.cache.sns(cfg).await?;
        let out = retry_async(RetryConfig::default(), || {
            let client = client.clone();
            let resolved_endpoint = resolved_endpoint.clone();
            let attributes = attributes.clone();
            async move {
                let mut req = client
                    .subscribe()
                    .topic_arn(topic_arn)
                    .protocol(protocol)
                    .endpoint(&resolved_endpoint)
                    .return_subscription_arn(true);
                if !attributes.is_empty() {
                    req = req.set_attributes(Some(attributes));
                }
                req.send().await.map_err(|e| {
                    DomainError::operation(format!("failed to subscribe to SNS topic: {e}"))
                })
            }
        })
        .await?;

        Ok(SnsSubscription {
            arn: out.subscription_arn().unwrap_or_default().to_string(),
            topic_arn: topic_arn.to_string(),
            protocol: protocol.to_string(),
            endpoint: resolved_endpoint,
            filter_policy: filter_policy.clone(),
            filter_scope: normalized_scope,
        })
    }

    async fn delete_subscription(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sns(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .unsubscribe()
                .subscription_arn(subscription_arn)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!("failed to delete SNS subscription: {e}"))
                })
        })
        .await?;
        Ok(())
    }

    async fn get_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<BTreeMap<String, String>> {
        if cfg.use_mock {
            let mut attrs = BTreeMap::new();
            attrs.insert(
                "FilterPolicy".into(),
                r#"{"event_type":["pix_received","pix_sent"]}"#.into(),
            );
            attrs.insert("FilterPolicyScope".into(), "MessageBody".into());
            return Ok(attrs);
        }
        let client = self.cache.sns(cfg).await?;
        let out = retry_async(RetryConfig::default(), || async {
            client
                .get_subscription_attributes()
                .subscription_arn(subscription_arn)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!("failed to get subscription attributes: {e}"))
                })
        })
        .await?;

        Ok(out
            .attributes()
            .map(|m| m.iter().map(|(k, v)| (k.clone(), v.clone())).collect())
            .unwrap_or_default())
    }

    async fn set_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
        attribute_name: &str,
        attribute_value: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.sns(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .set_subscription_attributes()
                .subscription_arn(subscription_arn)
                .attribute_name(attribute_name)
                .attribute_value(attribute_value)
                .send()
                .await
                .map_err(|e| {
                    DomainError::operation(format!("failed to set subscription attribute: {e}"))
                })
        })
        .await?;
        Ok(())
    }
}
