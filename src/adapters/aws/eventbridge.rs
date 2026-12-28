use async_trait::async_trait;
use aws_sdk_eventbridge::types::PutEventsRequestEntry;

use crate::adapters::aws::cache::ClientCache;
use crate::domain::aws::{EventBridgeBus, EventBridgeManager, EventBridgeRule};
use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};
use crate::infra::retry::{RetryConfig, retry_async};

#[derive(Clone)]
pub struct EventBridgeAdapter {
    cache: ClientCache,
}

impl EventBridgeAdapter {
    pub fn new(cache: ClientCache) -> Self {
        Self { cache }
    }
}

#[async_trait]
impl EventBridgeManager for EventBridgeAdapter {
    async fn list_event_buses(&self, cfg: &AwsConfig) -> DomainResult<Vec<EventBridgeBus>> {
        if cfg.use_mock {
            return Ok(vec![
                EventBridgeBus {
                    name: "default".into(),
                    arn: "arn:aws:events:us-east-1:000000000000:event-bus/default".into(),
                    policy: String::new(),
                },
                EventBridgeBus {
                    name: "payments-bus".into(),
                    arn: "arn:aws:events:us-east-1:000000000000:event-bus/payments-bus".into(),
                    policy: String::new(),
                },
            ]);
        }

        let client = self.cache.eventbridge(cfg).await?;
        let mut buses = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_event_buses();
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::connection("EventBridge", e))
                }
            })
            .await?;

            for b in out.event_buses() {
                buses.push(EventBridgeBus {
                    name: b.name().unwrap_or_default().to_string(),
                    arn: b.arn().unwrap_or_default().to_string(),
                    policy: b.policy().unwrap_or_default().to_string(),
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(buses)
    }

    async fn list_rules(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
    ) -> DomainResult<Vec<EventBridgeRule>> {
        if cfg.use_mock {
            return Ok(vec![
                EventBridgeRule {
                    name: "order-created-to-sqs".into(),
                    arn: "arn:aws:events:us-east-1:000000000000:rule/order-created-to-sqs".into(),
                    bus_name: bus_name.to_string(),
                    state: "ENABLED".into(),
                    schedule_expression: String::new(),
                    event_pattern:
                        r#"{"source":["com.app.orders"],"detail-type":["OrderCreated"]}"#.into(),
                    description: "Route new orders to SQS".into(),
                    targets: vec!["arn:aws:sqs:us-east-1:000000000000:orders-queue".into()],
                },
                EventBridgeRule {
                    name: "nightly-reconciliation".into(),
                    arn: "arn:aws:events:us-east-1:000000000000:rule/nightly-reconciliation".into(),
                    bus_name: bus_name.to_string(),
                    state: "ENABLED".into(),
                    schedule_expression: "rate(1 day)".into(),
                    event_pattern: String::new(),
                    description: "Trigger daily reconciliation job".into(),
                    targets: Vec::new(),
                },
            ]);
        }

        let client = self.cache.eventbridge(cfg).await?;
        let mut rules = Vec::new();
        let mut next_token: Option<String> = None;

        loop {
            let tok = next_token.clone();
            let out = retry_async(RetryConfig::default(), || {
                let client = client.clone();
                let tok = tok.clone();
                async move {
                    let mut req = client.list_rules();
                    if !bus_name.trim().is_empty() {
                        req = req.event_bus_name(bus_name);
                    }
                    if let Some(t) = tok {
                        req = req.next_token(t);
                    }
                    req.send()
                        .await
                        .map_err(|e| DomainError::operation(format!("failed to list rules: {e}")))
                }
            })
            .await?;

            for r in out.rules() {
                let rule_name = r.name().unwrap_or_default().to_string();
                let mut targets = Vec::new();
                if let Ok(t_out) = client
                    .list_targets_by_rule()
                    .rule(&rule_name)
                    .event_bus_name(bus_name)
                    .send()
                    .await
                {
                    for t in t_out.targets() {
                        if !t.arn().is_empty() {
                            targets.push(t.arn().to_string());
                        }
                    }
                }

                rules.push(EventBridgeRule {
                    name: rule_name,
                    arn: r.arn().unwrap_or_default().to_string(),
                    bus_name: r.event_bus_name().unwrap_or_default().to_string(),
                    state: r
                        .state()
                        .map(|s| s.as_str().to_string())
                        .unwrap_or_default(),
                    schedule_expression: r.schedule_expression().unwrap_or_default().to_string(),
                    event_pattern: r.event_pattern().unwrap_or_default().to_string(),
                    description: r.description().unwrap_or_default().to_string(),
                    targets,
                });
            }

            match out.next_token() {
                Some(t) if !t.is_empty() => next_token = Some(t.to_string()),
                _ => break,
            }
        }

        Ok(rules)
    }

    async fn put_event(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
        source: &str,
        detail_type: &str,
        detail_json: &str,
    ) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.eventbridge(cfg).await?;
        let bus = if bus_name.trim().is_empty() {
            "default"
        } else {
            bus_name
        };
        let detail = if detail_json.trim().is_empty() {
            "{}"
        } else {
            detail_json
        };

        retry_async(RetryConfig::default(), || async {
            let entry = PutEventsRequestEntry::builder()
                .event_bus_name(bus)
                .source(source)
                .detail_type(detail_type)
                .detail(detail)
                .build();
            let out = client
                .put_events()
                .entries(entry)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to put event: {e}")))?;
            if out.failed_entry_count() > 0
                && let Some(first) = out.entries().first()
            {
                return Err(DomainError::operation(format!(
                    "event rejected: {}",
                    first.error_message().unwrap_or("unknown error")
                )));
            }
            Ok(())
        })
        .await
    }

    async fn create_event_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.eventbridge(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .create_event_bus()
                .name(name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to create event bus: {e}")))
        })
        .await?;
        Ok(())
    }

    async fn delete_event_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        if cfg.use_mock {
            return Ok(());
        }
        let client = self.cache.eventbridge(cfg).await?;
        retry_async(RetryConfig::default(), || async {
            client
                .delete_event_bus()
                .name(name)
                .send()
                .await
                .map_err(|e| DomainError::operation(format!("failed to delete event bus: {e}")))
        })
        .await?;
        Ok(())
    }
}
