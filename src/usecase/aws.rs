use std::collections::BTreeMap;
use std::sync::Arc;

use futures::future::join_all;
use serde::{Deserialize, Serialize};

use crate::domain::aws::{
    CloudWatchLogEvent, CloudWatchLogGroup, CloudWatchLogStream, CloudWatchLogsManager,
    EventBridgeBus, EventBridgeManager, EventBridgeRule, S3Bucket, S3Manager, S3Object,
    S3ObjectVersion, Secret, SecretValue, SecretVersion, SecretsManagerPort, SnsManager,
    SnsSubscription, SnsTopic, SqsManager, SqsMessage, SqsQueue,
};
use crate::domain::config::{
    AwsConfig, SERVICE_CLOUDWATCH, SERVICE_EVENTBRIDGE, SERVICE_S3, SERVICE_SECRETS, SERVICE_SNS,
    SERVICE_SQS, normalize_enabled_services,
};
use crate::domain::error::{DomainError, DomainResult, ServiceHealth};

#[derive(Clone)]
pub struct AwsUseCase {
    s3: Arc<dyn S3Manager>,
    sqs: Arc<dyn SqsManager>,
    sns: Arc<dyn SnsManager>,
    secrets: Arc<dyn SecretsManagerPort>,
    cloudwatch: Option<Arc<dyn CloudWatchLogsManager>>,
    eventbridge: Option<Arc<dyn EventBridgeManager>>,
}

impl AwsUseCase {
    pub fn new(
        s3: Arc<dyn S3Manager>,
        sqs: Arc<dyn SqsManager>,
        sns: Arc<dyn SnsManager>,
        secrets: Arc<dyn SecretsManagerPort>,
    ) -> Self {
        Self {
            s3,
            sqs,
            sns,
            secrets,
            cloudwatch: None,
            eventbridge: None,
        }
    }

    pub fn with_cloudwatch(mut self, cw: Arc<dyn CloudWatchLogsManager>) -> Self {
        self.cloudwatch = Some(cw);
        self
    }

    pub fn with_eventbridge(mut self, eb: Arc<dyn EventBridgeManager>) -> Self {
        self.eventbridge = Some(eb);
        self
    }

    // -----------------------------------------------------------------------
    // S3
    // -----------------------------------------------------------------------

    pub async fn list_s3_buckets(&self, cfg: &AwsConfig) -> DomainResult<Vec<S3Bucket>> {
        self.s3.list_buckets(cfg).await
    }

    pub async fn list_s3_objects(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        prefix: &str,
    ) -> DomainResult<Vec<S3Object>> {
        self.s3.list_objects(cfg, bucket, prefix).await
    }

    pub async fn delete_s3_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<()> {
        self.s3.delete_object(cfg, bucket, key).await
    }

    pub async fn delete_s3_bucket(&self, cfg: &AwsConfig, bucket: &str) -> DomainResult<()> {
        self.s3.delete_bucket(cfg, bucket).await
    }

    pub async fn create_s3_bucket(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        self.s3.create_bucket(cfg, name).await
    }

    pub async fn create_s3_folder(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<()> {
        self.s3.create_folder(cfg, bucket, key).await
    }

    pub async fn upload_s3_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
    ) -> DomainResult<()> {
        self.s3.upload_object(cfg, bucket, key, file_path).await
    }

    pub async fn upload_s3_object_with_metadata(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
        metadata: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        self.s3
            .upload_object_with_metadata(cfg, bucket, key, file_path, metadata)
            .await
    }

    pub async fn head_s3_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<(String, BTreeMap<String, String>)> {
        self.s3.head_object(cfg, bucket, key).await
    }

    pub async fn list_s3_object_versions(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<Vec<S3ObjectVersion>> {
        self.s3.list_object_versions(cfg, bucket, key).await
    }

    pub async fn delete_s3_object_version(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        version_id: &str,
    ) -> DomainResult<()> {
        self.s3
            .delete_object_version(cfg, bucket, key, version_id)
            .await
    }

    pub async fn get_s3_presigned_url(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<String> {
        self.s3.get_presigned_url(cfg, bucket, key).await
    }

    pub async fn download_s3_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        dest_path: &str,
    ) -> DomainResult<()> {
        self.s3.download_object(cfg, bucket, key, dest_path).await
    }

    // -----------------------------------------------------------------------
    // SQS
    // -----------------------------------------------------------------------

    pub async fn list_sqs_queues(&self, cfg: &AwsConfig) -> DomainResult<Vec<SqsQueue>> {
        self.sqs.list_queues(cfg).await
    }

    pub async fn send_sqs_message(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        body: &str,
    ) -> DomainResult<()> {
        self.sqs.send_message(cfg, queue_url, body).await
    }

    pub async fn receive_sqs_messages(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<Vec<SqsMessage>> {
        self.sqs
            .receive_messages(cfg, queue_url, max_messages)
            .await
    }

    pub async fn purge_sqs_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()> {
        self.sqs.purge_queue(cfg, queue_url).await
    }

    pub async fn purge_sqs_queues(
        &self,
        cfg: &AwsConfig,
        queue_urls: &[String],
    ) -> DomainResult<()> {
        for url in queue_urls {
            self.sqs.purge_queue(cfg, url).await?;
        }
        Ok(())
    }

    pub async fn delete_sqs_messages(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        receipt_handles: &[String],
    ) -> DomainResult<()> {
        for handle in receipt_handles {
            self.sqs.delete_message(cfg, queue_url, handle).await?;
        }
        Ok(())
    }

    pub async fn redrive_sqs_queue(
        &self,
        cfg: &AwsConfig,
        source_queue_url: &str,
        dest_queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<usize> {
        self.sqs
            .redrive_queue(cfg, source_queue_url, dest_queue_url, max_messages)
            .await
    }

    pub async fn delete_sqs_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()> {
        self.sqs.delete_queue(cfg, queue_url).await
    }

    pub async fn create_sqs_queue(&self, cfg: &AwsConfig, name: &str) -> DomainResult<String> {
        self.sqs.create_queue(cfg, name).await
    }

    pub async fn get_sqs_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attribute_names: &[String],
    ) -> DomainResult<BTreeMap<String, String>> {
        self.sqs
            .get_queue_attributes(cfg, queue_url, attribute_names)
            .await
    }

    pub async fn set_sqs_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attributes: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        self.sqs
            .set_queue_attributes(cfg, queue_url, attributes)
            .await
    }

    // -----------------------------------------------------------------------
    // SNS
    // -----------------------------------------------------------------------

    pub async fn list_sns_topics(&self, cfg: &AwsConfig) -> DomainResult<Vec<SnsTopic>> {
        self.sns.list_topics(cfg).await
    }

    pub async fn publish_sns_message(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        body: &str,
        subject: &str,
        attrs: &BTreeMap<String, String>,
    ) -> DomainResult<()> {
        self.sns
            .publish_message(cfg, topic_arn, body, subject, attrs)
            .await
    }

    pub async fn list_sns_subscriptions(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
    ) -> DomainResult<Vec<SnsSubscription>> {
        self.sns.list_subscriptions(cfg, topic_arn).await
    }

    pub async fn list_all_sns_subscriptions(
        &self,
        cfg: &AwsConfig,
    ) -> DomainResult<Vec<SnsSubscription>> {
        self.sns.list_all_subscriptions(cfg).await
    }

    pub async fn create_sns_topic(&self, cfg: &AwsConfig, name: &str) -> DomainResult<SnsTopic> {
        self.sns.create_topic(cfg, name).await
    }

    pub async fn delete_sns_topic(&self, cfg: &AwsConfig, topic_arn: &str) -> DomainResult<()> {
        self.sns.delete_topic(cfg, topic_arn).await
    }

    pub async fn create_sns_subscription(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        protocol: &str,
        endpoint: &str,
        filter_policy: &BTreeMap<String, Vec<String>>,
        filter_scope: &str,
    ) -> DomainResult<SnsSubscription> {
        if protocol.eq_ignore_ascii_case("sns") {
            return Err(DomainError::Validation(
                "sns topic-to-topic subscriptions are not supported; subscribe the destination SQS queue directly".into(),
            ));
        }

        let mut final_endpoint = endpoint.to_string();
        if protocol.eq_ignore_ascii_case("sqs") {
            let resolved_arn = if endpoint.starts_with("arn:aws:sqs:") {
                endpoint.to_string()
            } else {
                self.sqs.resolve_queue_arn(cfg, endpoint).await?
            };
            let queue_url = self.sqs.resolve_queue_url(cfg, endpoint).await?;
            self.ensure_sqs_queue_policy(cfg, &queue_url, &resolved_arn, topic_arn)
                .await?;
            final_endpoint = resolved_arn;
        }

        self.sns
            .create_subscription(
                cfg,
                topic_arn,
                protocol,
                &final_endpoint,
                filter_policy,
                filter_scope,
            )
            .await
    }

    pub async fn delete_sns_subscription(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<()> {
        self.sns.delete_subscription(cfg, subscription_arn).await
    }

    pub async fn get_sns_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<BTreeMap<String, String>> {
        self.sns
            .get_subscription_attributes(cfg, subscription_arn)
            .await
    }

    pub async fn set_sns_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
        attribute_name: &str,
        attribute_value: &str,
    ) -> DomainResult<()> {
        self.sns
            .set_subscription_attributes(cfg, subscription_arn, attribute_name, attribute_value)
            .await
    }

    // -----------------------------------------------------------------------
    // Secrets Manager
    // -----------------------------------------------------------------------

    pub async fn list_secrets(&self, cfg: &AwsConfig) -> DomainResult<Vec<Secret>> {
        self.secrets.list_secrets(cfg).await
    }

    pub async fn describe_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<Secret> {
        self.secrets.describe_secret(cfg, secret_id).await
    }

    pub async fn get_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_id: &str,
        version_stage: &str,
    ) -> DomainResult<SecretValue> {
        self.secrets
            .get_secret_value(cfg, secret_id, version_id, version_stage)
            .await
    }

    pub async fn list_secret_versions(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
    ) -> DomainResult<Vec<SecretVersion>> {
        self.secrets.list_secret_versions(cfg, secret_id).await
    }

    pub async fn create_secret(
        &self,
        cfg: &AwsConfig,
        name: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<Secret> {
        self.secrets
            .create_secret(cfg, name, value, description)
            .await
    }

    pub async fn update_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<SecretValue> {
        self.secrets
            .update_secret_value(cfg, secret_id, value, description)
            .await
    }

    pub async fn update_secret_version_stage(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_stage: &str,
        move_to_version_id: &str,
        remove_from_version_id: &str,
    ) -> DomainResult<()> {
        self.secrets
            .update_secret_version_stage(
                cfg,
                secret_id,
                version_stage,
                move_to_version_id,
                remove_from_version_id,
            )
            .await
    }

    pub async fn delete_secret(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        recovery_window_days: i64,
        force_delete_without_recovery: bool,
    ) -> DomainResult<()> {
        self.secrets
            .delete_secret(
                cfg,
                secret_id,
                recovery_window_days,
                force_delete_without_recovery,
            )
            .await
    }

    pub async fn restore_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<()> {
        self.secrets.restore_secret(cfg, secret_id).await
    }

    // -----------------------------------------------------------------------
    // CloudWatch Logs
    // -----------------------------------------------------------------------

    pub async fn list_cloudwatch_log_groups(
        &self,
        cfg: &AwsConfig,
    ) -> DomainResult<Vec<CloudWatchLogGroup>> {
        let cw = self
            .cloudwatch
            .as_ref()
            .ok_or_else(|| DomainError::operation("CloudWatch Logs adapter is not configured"))?;
        cw.list_log_groups(cfg).await
    }

    pub async fn list_cloudwatch_log_streams(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
    ) -> DomainResult<Vec<CloudWatchLogStream>> {
        let cw = self
            .cloudwatch
            .as_ref()
            .ok_or_else(|| DomainError::operation("CloudWatch Logs adapter is not configured"))?;
        cw.list_log_streams(cfg, group_name).await
    }

    pub async fn get_cloudwatch_log_events(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
        stream_name: &str,
        limit: i32,
    ) -> DomainResult<Vec<CloudWatchLogEvent>> {
        let cw = self
            .cloudwatch
            .as_ref()
            .ok_or_else(|| DomainError::operation("CloudWatch Logs adapter is not configured"))?;
        cw.get_log_events(cfg, group_name, stream_name, limit).await
    }

    pub async fn create_cloudwatch_log_group(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
    ) -> DomainResult<()> {
        let cw = self
            .cloudwatch
            .as_ref()
            .ok_or_else(|| DomainError::operation("CloudWatch Logs adapter is not configured"))?;
        cw.create_log_group(cfg, group_name).await
    }

    pub async fn delete_cloudwatch_log_group(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
    ) -> DomainResult<()> {
        let cw = self
            .cloudwatch
            .as_ref()
            .ok_or_else(|| DomainError::operation("CloudWatch Logs adapter is not configured"))?;
        cw.delete_log_group(cfg, group_name).await
    }

    // -----------------------------------------------------------------------
    // EventBridge
    // -----------------------------------------------------------------------

    pub async fn list_eventbridge_buses(
        &self,
        cfg: &AwsConfig,
    ) -> DomainResult<Vec<EventBridgeBus>> {
        let eb = self
            .eventbridge
            .as_ref()
            .ok_or_else(|| DomainError::operation("EventBridge adapter is not configured"))?;
        eb.list_event_buses(cfg).await
    }

    pub async fn list_eventbridge_rules(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
    ) -> DomainResult<Vec<EventBridgeRule>> {
        let eb = self
            .eventbridge
            .as_ref()
            .ok_or_else(|| DomainError::operation("EventBridge adapter is not configured"))?;
        eb.list_rules(cfg, bus_name).await
    }

    pub async fn put_eventbridge_event(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
        source: &str,
        detail_type: &str,
        detail_json: &str,
    ) -> DomainResult<()> {
        let eb = self
            .eventbridge
            .as_ref()
            .ok_or_else(|| DomainError::operation("EventBridge adapter is not configured"))?;
        eb.put_event(cfg, bus_name, source, detail_type, detail_json)
            .await
    }

    pub async fn create_eventbridge_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        let eb = self
            .eventbridge
            .as_ref()
            .ok_or_else(|| DomainError::operation("EventBridge adapter is not configured"))?;
        eb.create_event_bus(cfg, name).await
    }

    pub async fn delete_eventbridge_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()> {
        let eb = self
            .eventbridge
            .as_ref()
            .ok_or_else(|| DomainError::operation("EventBridge adapter is not configured"))?;
        eb.delete_event_bus(cfg, name).await
    }

    // -----------------------------------------------------------------------
    // Health Checks
    // -----------------------------------------------------------------------

    pub async fn health_check_all(&self, cfg: &AwsConfig) -> ServiceHealth {
        if cfg.use_mock {
            return ServiceHealth {
                s3: true,
                sqs: true,
                sns: true,
                secrets: true,
                cloudwatch: true,
                eventbridge: true,
            };
        }

        let enabled = normalize_enabled_services(&cfg.enabled_services);
        let checks = enabled.into_iter().map(|service| async move {
            let up = match service.as_str() {
                SERVICE_S3 => self.s3.list_buckets(cfg).await.is_ok(),
                SERVICE_SQS => self.sqs.list_queues(cfg).await.is_ok(),
                SERVICE_SNS => self.sns.list_topics(cfg).await.is_ok(),
                SERVICE_SECRETS => self.secrets.list_secrets(cfg).await.is_ok(),
                SERVICE_CLOUDWATCH => match &self.cloudwatch {
                    Some(cw) => cw.list_log_groups(cfg).await.is_ok(),
                    None => false,
                },
                SERVICE_EVENTBRIDGE => match &self.eventbridge {
                    Some(eb) => eb.list_event_buses(cfg).await.is_ok(),
                    None => false,
                },
                _ => false,
            };
            (service, up)
        });

        let results = join_all(checks).await;
        let mut health = ServiceHealth::default();
        for (service, up) in results {
            match service.as_str() {
                SERVICE_S3 => health.s3 = up,
                SERVICE_SQS => health.sqs = up,
                SERVICE_SNS => health.sns = up,
                SERVICE_SECRETS => health.secrets = up,
                SERVICE_CLOUDWATCH => health.cloudwatch = up,
                SERVICE_EVENTBRIDGE => health.eventbridge = up,
                _ => {}
            }
        }
        health
    }

    async fn ensure_sqs_queue_policy(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        queue_arn: &str,
        topic_arn: &str,
    ) -> DomainResult<()> {
        let attrs = self
            .sqs
            .get_queue_attributes(cfg, queue_url, &["Policy".into()])
            .await
            .unwrap_or_default();

        let mut policy = attrs
            .get("Policy")
            .filter(|raw| !raw.is_empty())
            .and_then(|raw| serde_json::from_str::<SqsQueuePolicy>(raw).ok())
            .unwrap_or_else(|| SqsQueuePolicy {
                version: "2012-10-17".into(),
                statement: Vec::new(),
            });

        if has_topic_policy(&policy, topic_arn) {
            return Ok(());
        }

        let mut principal = BTreeMap::new();
        principal.insert("Service".into(), "sns.amazonaws.com".into());

        let mut arn_equals = BTreeMap::new();
        arn_equals.insert("aws:SourceArn".into(), topic_arn.to_string());

        let mut condition = BTreeMap::new();
        condition.insert("ArnEquals".into(), arn_equals);

        policy.statement.push(SqsQueuePolicyStatement {
            sid: sanitize_policy_sid(topic_arn),
            effect: "Allow".into(),
            principal,
            action: "SQS:SendMessage".into(),
            resource: queue_arn.to_string(),
            condition,
        });

        let payload = serde_json::to_string(&policy).map_err(|e| {
            DomainError::operation(format!("failed to serialize SQS queue policy: {e}"))
        })?;
        let mut update = BTreeMap::new();
        update.insert("Policy".into(), payload);
        self.sqs.set_queue_attributes(cfg, queue_url, &update).await
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct SqsQueuePolicy {
    #[serde(rename = "Version")]
    version: String,
    #[serde(rename = "Statement", default)]
    statement: Vec<SqsQueuePolicyStatement>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct SqsQueuePolicyStatement {
    #[serde(rename = "Sid")]
    sid: String,
    #[serde(rename = "Effect")]
    effect: String,
    #[serde(rename = "Principal")]
    principal: BTreeMap<String, String>,
    #[serde(rename = "Action")]
    action: String,
    #[serde(rename = "Resource")]
    resource: String,
    #[serde(
        rename = "Condition",
        default,
        skip_serializing_if = "BTreeMap::is_empty"
    )]
    condition: BTreeMap<String, BTreeMap<String, String>>,
}

fn has_topic_policy(policy: &SqsQueuePolicy, topic_arn: &str) -> bool {
    policy.statement.iter().any(|stmt| {
        stmt.condition
            .get("ArnEquals")
            .and_then(|m| m.get("aws:SourceArn"))
            .is_some_and(|v| v == topic_arn)
    })
}

fn sanitize_policy_sid(value: &str) -> String {
    let clean: String = value
        .chars()
        .map(|c| match c {
            ':' | '/' | '.' | '_' => '-',
            other => other,
        })
        .take(64)
        .collect();
    format!("Allow{clean}")
}
