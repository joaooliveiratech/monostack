use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};

use crate::domain::aws::SnsSubscription;
use crate::domain::config::{AwsConfig, ManagedSubscription};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct S3ObjectSnapshot {
    pub key: String,
    #[serde(default, skip_serializing_if = "is_zero")]
    pub size: i64,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub last_modified: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub content_base64: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub content_type: String,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub metadata: BTreeMap<String, String>,
}

fn is_zero(v: &i64) -> bool {
    *v == 0
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct S3BucketSnapshot {
    pub name: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub objects: Vec<S3ObjectSnapshot>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SqsQueueSnapshot {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub arn: String,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub attributes: BTreeMap<String, String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SnsTopicSnapshot {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub arn: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub subscriptions: Vec<SnsSubscription>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SecretSnapshot {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub description: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kms_key_id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub secret_string: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub secret_binary_b64: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct AppProfile {
    #[serde(default = "default_profile_version")]
    pub version: i32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub config: Option<AwsConfig>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub subscriptions: Vec<ManagedSubscription>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub yaml_script: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub s3: Vec<S3BucketSnapshot>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub sqs: Vec<SqsQueueSnapshot>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub sns: Vec<SnsTopicSnapshot>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub secrets: Vec<SecretSnapshot>,
}

fn default_profile_version() -> i32 {
    2
}
