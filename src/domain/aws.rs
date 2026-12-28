use std::collections::BTreeMap;

use async_trait::async_trait;
use serde::{Deserialize, Serialize};
use url::Url;

use crate::domain::config::AwsConfig;
use crate::domain::error::DomainResult;

// ---------------------------------------------------------------------------
// S3
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct S3Bucket {
    pub name: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct S3Object {
    pub key: String,
    pub size: i64,
    #[serde(default)]
    pub last_modified: String,
    #[serde(default)]
    pub content_type: String,
    #[serde(default)]
    pub metadata: BTreeMap<String, String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct S3ObjectVersion {
    pub key: String,
    pub version_id: String,
    pub is_latest: bool,
    pub size: i64,
    #[serde(default)]
    pub last_modified: String,
}

#[async_trait]
pub trait S3Manager: Send + Sync {
    async fn list_buckets(&self, cfg: &AwsConfig) -> DomainResult<Vec<S3Bucket>>;
    async fn list_objects(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        prefix: &str,
    ) -> DomainResult<Vec<S3Object>>;
    async fn delete_object(&self, cfg: &AwsConfig, bucket: &str, key: &str) -> DomainResult<()>;
    async fn delete_bucket(&self, cfg: &AwsConfig, bucket: &str) -> DomainResult<()>;
    async fn create_bucket(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()>;
    async fn create_folder(&self, cfg: &AwsConfig, bucket: &str, key: &str) -> DomainResult<()>;
    async fn upload_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
    ) -> DomainResult<()>;
    async fn upload_object_with_metadata(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        file_path: &str,
        metadata: &BTreeMap<String, String>,
    ) -> DomainResult<()>;
    async fn get_presigned_url(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<String>;
    async fn download_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        dest_path: &str,
    ) -> DomainResult<()>;
    async fn head_object(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<(String, BTreeMap<String, String>)>;
    async fn list_object_versions(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
    ) -> DomainResult<Vec<S3ObjectVersion>>;
    async fn delete_object_version(
        &self,
        cfg: &AwsConfig,
        bucket: &str,
        key: &str,
        version_id: &str,
    ) -> DomainResult<()>;
}

// ---------------------------------------------------------------------------
// SQS
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SqsQueue {
    pub url: String,
    pub arn: String,
    pub name: String,
    pub messages_available: i32,
    pub messages_delayed: i32,
    pub messages_not_visible: i32,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SqsMessage {
    pub id: String,
    pub body: String,
    #[serde(default)]
    pub receipt_handle: String,
}

#[async_trait]
pub trait SqsManager: Send + Sync {
    async fn list_queues(&self, cfg: &AwsConfig) -> DomainResult<Vec<SqsQueue>>;
    async fn send_message(&self, cfg: &AwsConfig, queue_url: &str, body: &str) -> DomainResult<()>;
    async fn receive_messages(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<Vec<SqsMessage>>;
    async fn delete_message(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        receipt_handle: &str,
    ) -> DomainResult<()>;
    async fn purge_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()>;
    async fn delete_queue(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<()>;
    async fn create_queue(&self, cfg: &AwsConfig, name: &str) -> DomainResult<String>;
    async fn get_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attribute_names: &[String],
    ) -> DomainResult<BTreeMap<String, String>>;
    async fn set_queue_attributes(
        &self,
        cfg: &AwsConfig,
        queue_url: &str,
        attributes: &BTreeMap<String, String>,
    ) -> DomainResult<()>;
    async fn resolve_queue_url(&self, cfg: &AwsConfig, queue_ref: &str) -> DomainResult<String>;
    async fn resolve_queue_arn(&self, cfg: &AwsConfig, queue_url: &str) -> DomainResult<String>;
    async fn redrive_queue(
        &self,
        cfg: &AwsConfig,
        source_queue_url: &str,
        dest_queue_url: &str,
        max_messages: i32,
    ) -> DomainResult<usize>;
}

// ---------------------------------------------------------------------------
// SNS
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SnsTopic {
    pub arn: String,
    pub name: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SnsSubscription {
    #[serde(default)]
    pub arn: String,
    #[serde(default, alias = "topicarn")]
    pub topic_arn: String,
    #[serde(default)]
    pub protocol: String,
    #[serde(default)]
    pub endpoint: String,
    #[serde(
        default,
        alias = "filterpolicy",
        skip_serializing_if = "BTreeMap::is_empty"
    )]
    pub filter_policy: BTreeMap<String, Vec<String>>,
    #[serde(
        default,
        alias = "filterscope",
        skip_serializing_if = "String::is_empty"
    )]
    pub filter_scope: String,
}

#[async_trait]
pub trait SnsManager: Send + Sync {
    async fn list_topics(&self, cfg: &AwsConfig) -> DomainResult<Vec<SnsTopic>>;
    async fn publish_message(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        body: &str,
        subject: &str,
        message_attributes: &BTreeMap<String, String>,
    ) -> DomainResult<()>;
    async fn list_subscriptions(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
    ) -> DomainResult<Vec<SnsSubscription>>;
    async fn list_all_subscriptions(&self, cfg: &AwsConfig) -> DomainResult<Vec<SnsSubscription>>;
    async fn create_topic(&self, cfg: &AwsConfig, name: &str) -> DomainResult<SnsTopic>;
    async fn delete_topic(&self, cfg: &AwsConfig, topic_arn: &str) -> DomainResult<()>;
    async fn create_subscription(
        &self,
        cfg: &AwsConfig,
        topic_arn: &str,
        protocol: &str,
        endpoint: &str,
        filter_policy: &BTreeMap<String, Vec<String>>,
        filter_scope: &str,
    ) -> DomainResult<SnsSubscription>;
    async fn delete_subscription(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<()>;
    async fn get_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
    ) -> DomainResult<BTreeMap<String, String>>;
    async fn set_subscription_attributes(
        &self,
        cfg: &AwsConfig,
        subscription_arn: &str,
        attribute_name: &str,
        attribute_value: &str,
    ) -> DomainResult<()>;
}

// ---------------------------------------------------------------------------
// Secrets Manager
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct Secret {
    pub arn: String,
    pub name: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub created_date: String,
    #[serde(default)]
    pub last_changed_date: String,
    #[serde(default)]
    pub deleted_date: String,
    #[serde(default)]
    pub primary_region: String,
    #[serde(default)]
    pub kms_key_id: String,
    #[serde(default)]
    pub rotation_enabled: bool,
    #[serde(default)]
    pub rotation_lambda_arn: String,
    #[serde(default)]
    pub version_count: usize,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SecretVersion {
    pub version_id: String,
    #[serde(default)]
    pub stages: Vec<String>,
    #[serde(default)]
    pub created_date: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq, Default)]
pub struct SecretValue {
    #[serde(default)]
    pub version_id: String,
    #[serde(default)]
    pub secret_string: String,
    #[serde(default)]
    pub secret_binary_base64: String,
}

#[async_trait]
pub trait SecretsManagerPort: Send + Sync {
    async fn list_secrets(&self, cfg: &AwsConfig) -> DomainResult<Vec<Secret>>;
    async fn describe_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<Secret>;
    async fn get_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_id: &str,
        version_stage: &str,
    ) -> DomainResult<SecretValue>;
    async fn list_secret_versions(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
    ) -> DomainResult<Vec<SecretVersion>>;
    async fn create_secret(
        &self,
        cfg: &AwsConfig,
        name: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<Secret>;
    async fn update_secret_value(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        value: &str,
        description: &str,
    ) -> DomainResult<SecretValue>;
    async fn update_secret_version_stage(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        version_stage: &str,
        move_to_version_id: &str,
        remove_from_version_id: &str,
    ) -> DomainResult<()>;
    async fn delete_secret(
        &self,
        cfg: &AwsConfig,
        secret_id: &str,
        recovery_window_days: i64,
        force_delete_without_recovery: bool,
    ) -> DomainResult<()>;
    async fn restore_secret(&self, cfg: &AwsConfig, secret_id: &str) -> DomainResult<()>;
}

// ---------------------------------------------------------------------------
// CloudWatch Logs
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CloudWatchLogGroup {
    pub name: String,
    #[serde(default)]
    pub arn: String,
    #[serde(default)]
    pub stored_bytes: i64,
    #[serde(default)]
    pub retention_days: i32,
    #[serde(default)]
    pub creation_time: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CloudWatchLogStream {
    pub name: String,
    #[serde(default)]
    pub arn: String,
    #[serde(default)]
    pub last_event_time: String,
    #[serde(default)]
    pub stored_bytes: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CloudWatchLogEvent {
    #[serde(default)]
    pub timestamp: String,
    #[serde(default)]
    pub message: String,
    #[serde(default)]
    pub stream_name: String,
}

#[async_trait]
pub trait CloudWatchLogsManager: Send + Sync {
    async fn list_log_groups(&self, cfg: &AwsConfig) -> DomainResult<Vec<CloudWatchLogGroup>>;
    async fn list_log_streams(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
    ) -> DomainResult<Vec<CloudWatchLogStream>>;
    async fn get_log_events(
        &self,
        cfg: &AwsConfig,
        group_name: &str,
        stream_name: &str,
        limit: i32,
    ) -> DomainResult<Vec<CloudWatchLogEvent>>;
    async fn create_log_group(&self, cfg: &AwsConfig, group_name: &str) -> DomainResult<()>;
    async fn delete_log_group(&self, cfg: &AwsConfig, group_name: &str) -> DomainResult<()>;
}

// ---------------------------------------------------------------------------
// EventBridge
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct EventBridgeBus {
    pub name: String,
    #[serde(default)]
    pub arn: String,
    #[serde(default)]
    pub policy: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct EventBridgeRule {
    pub name: String,
    #[serde(default)]
    pub arn: String,
    #[serde(default)]
    pub bus_name: String,
    #[serde(default)]
    pub state: String,
    #[serde(default)]
    pub schedule_expression: String,
    #[serde(default)]
    pub event_pattern: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub targets: Vec<String>,
}

#[async_trait]
pub trait EventBridgeManager: Send + Sync {
    async fn list_event_buses(&self, cfg: &AwsConfig) -> DomainResult<Vec<EventBridgeBus>>;
    async fn list_rules(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
    ) -> DomainResult<Vec<EventBridgeRule>>;
    async fn put_event(
        &self,
        cfg: &AwsConfig,
        bus_name: &str,
        source: &str,
        detail_type: &str,
        detail_json: &str,
    ) -> DomainResult<()>;
    async fn create_event_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()>;
    async fn delete_event_bus(&self, cfg: &AwsConfig, name: &str) -> DomainResult<()>;
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

/// Derives an SQS queue ARN from its URL and a fallback region hint.
pub fn queue_arn_from_url(queue_url: &str, region_hint: &str) -> String {
    let Ok(parsed) = Url::parse(queue_url) else {
        return String::new();
    };

    let path_parts: Vec<&str> = parsed
        .path()
        .trim_matches('/')
        .split('/')
        .filter(|s| !s.is_empty())
        .collect();
    if path_parts.len() < 2 {
        return String::new();
    }

    let mut region = region_hint.trim().to_string();
    if let Some(host) = parsed.host_str() {
        let host_parts: Vec<&str> = host.split('.').collect();
        if host_parts.len() >= 3 && host_parts[0] == "sqs" {
            region = host_parts[1].to_string();
        }
    }

    let account_id = path_parts[0];
    let queue_name = path_parts[1];
    if queue_name.is_empty() || region.is_empty() || account_id.is_empty() {
        return String::new();
    }

    format!("arn:aws:sqs:{region}:{account_id}:{queue_name}")
}

pub fn sns_subscription_key(topic_arn: &str, protocol: &str, endpoint: &str) -> String {
    format!("{topic_arn}|{protocol}|{endpoint}")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn queue_arn_from_aws_url() {
        let arn = queue_arn_from_url(
            "https://sqs.eu-west-1.amazonaws.com/123456789012/orders-queue",
            "us-east-1",
        );
        assert_eq!(arn, "arn:aws:sqs:eu-west-1:123456789012:orders-queue");
    }

    #[test]
    fn queue_arn_from_localstack_url_uses_hint() {
        let arn = queue_arn_from_url(
            "http://localhost:4566/000000000000/orders-queue",
            "us-east-1",
        );
        assert_eq!(arn, "arn:aws:sqs:us-east-1:000000000000:orders-queue");
    }

    #[test]
    fn queue_arn_from_invalid_url_returns_empty() {
        assert_eq!(queue_arn_from_url("not-a-url", "us-east-1"), "");
        assert_eq!(
            queue_arn_from_url("http://localhost:4566/only-one", "us-east-1"),
            ""
        );
    }

    #[test]
    fn sns_subscription_key_joins_fields() {
        assert_eq!(
            sns_subscription_key("arn:topic", "sqs", "arn:queue"),
            "arn:topic|sqs|arn:queue"
        );
    }
}
