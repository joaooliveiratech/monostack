use std::collections::{BTreeMap, HashSet};

use serde::{Deserialize, Serialize};

use crate::domain::error::{DomainError, DomainResult};

pub const SERVICE_S3: &str = "s3";
pub const SERVICE_SQS: &str = "sqs";
pub const SERVICE_SNS: &str = "sns";
pub const SERVICE_SECRETS: &str = "secrets";
pub const SERVICE_CLOUDWATCH: &str = "cloudwatch";
pub const SERVICE_EVENTBRIDGE: &str = "eventbridge";

pub const SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES: &str = "message_attributes";
pub const SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY: &str = "message_body";

pub const DEFAULT_PANEL_RATIO: f64 = 0.44;

/// Core AWS connection and UI preference configuration.
/// Field names match the legacy JSON/YAML schema for seamless migration.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct AwsConfig {
    #[serde(default, alias = "servicename")]
    pub service_name: String,
    #[serde(default, alias = "endpointurl")]
    pub endpoint_url: String,
    #[serde(default)]
    pub region: String,
    #[serde(
        default,
        alias = "awsprofile",
        skip_serializing_if = "String::is_empty"
    )]
    pub aws_profile: String,
    #[serde(
        default,
        alias = "accesskeyid",
        skip_serializing_if = "String::is_empty"
    )]
    pub access_key_id: String,
    #[serde(
        default,
        alias = "secretaccesskey",
        skip_serializing_if = "String::is_empty"
    )]
    pub secret_access_key: String,
    #[serde(
        default,
        alias = "sessiontoken",
        skip_serializing_if = "String::is_empty"
    )]
    pub session_token: String,
    #[serde(
        default,
        alias = "accesskeyidenc",
        skip_serializing_if = "String::is_empty"
    )]
    pub access_key_id_enc: String,
    #[serde(
        default,
        alias = "secretaccesskeyenc",
        skip_serializing_if = "String::is_empty"
    )]
    pub secret_access_key_enc: String,
    #[serde(
        default,
        alias = "sessiontokenenc",
        skip_serializing_if = "String::is_empty"
    )]
    pub session_token_enc: String,
    #[serde(default, alias = "usemock")]
    pub use_mock: bool,
    #[serde(default = "default_panel_ratio", alias = "leftpanelratio")]
    pub left_panel_ratio: f64,
    #[serde(
        default,
        alias = "panelratios",
        skip_serializing_if = "BTreeMap::is_empty"
    )]
    pub panel_ratios: BTreeMap<String, f64>,
    #[serde(
        default,
        alias = "enabledservices",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub enabled_services: Vec<String>,
    #[serde(
        default,
        alias = "snapshotpath",
        skip_serializing_if = "String::is_empty"
    )]
    pub snapshot_path: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub theme: String,

    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub profiles: BTreeMap<String, AwsConfig>,
    #[serde(
        default,
        alias = "activeprofile",
        skip_serializing_if = "String::is_empty"
    )]
    pub active_profile: String,
}

fn default_panel_ratio() -> f64 {
    DEFAULT_PANEL_RATIO
}

impl Default for AwsConfig {
    fn default() -> Self {
        Self {
            service_name: "MiniStack".to_string(),
            endpoint_url: "http://localhost:4566".to_string(),
            region: "us-east-1".to_string(),
            aws_profile: String::new(),
            access_key_id: String::new(),
            secret_access_key: String::new(),
            session_token: String::new(),
            access_key_id_enc: String::new(),
            secret_access_key_enc: String::new(),
            session_token_enc: String::new(),
            use_mock: false,
            left_panel_ratio: DEFAULT_PANEL_RATIO,
            panel_ratios: BTreeMap::new(),
            enabled_services: default_enabled_services(),
            snapshot_path: String::new(),
            theme: "dark".to_string(),
            profiles: BTreeMap::new(),
            active_profile: String::new(),
        }
    }
}

impl AwsConfig {
    /// Returns a copy with credentials stripped, suitable for snapshots/exports.
    pub fn redacted(&self) -> Self {
        let mut copy = self.clone();
        copy.access_key_id.clear();
        copy.secret_access_key.clear();
        copy.session_token.clear();
        copy.access_key_id_enc.clear();
        copy.secret_access_key_enc.clear();
        copy.session_token_enc.clear();
        copy.profiles.clear();
        copy
    }

    /// Returns a single-profile copy without nested profiles map.
    pub fn without_profiles(&self) -> Self {
        let mut copy = self.clone();
        copy.profiles.clear();
        copy.active_profile.clear();
        copy
    }
}

pub fn default_enabled_services() -> Vec<String> {
    vec![
        SERVICE_S3.to_string(),
        SERVICE_SQS.to_string(),
        SERVICE_SNS.to_string(),
        SERVICE_SECRETS.to_string(),
    ]
}

pub fn all_services() -> Vec<String> {
    vec![
        SERVICE_S3.to_string(),
        SERVICE_SQS.to_string(),
        SERVICE_SNS.to_string(),
        SERVICE_SECRETS.to_string(),
        SERVICE_CLOUDWATCH.to_string(),
        SERVICE_EVENTBRIDGE.to_string(),
    ]
}

pub fn normalize_enabled_services<S: AsRef<str>>(values: &[S]) -> Vec<String> {
    let allowed: HashSet<&str> = [
        SERVICE_S3,
        SERVICE_SQS,
        SERVICE_SNS,
        SERVICE_SECRETS,
        SERVICE_CLOUDWATCH,
        SERVICE_EVENTBRIDGE,
    ]
    .into_iter()
    .collect();

    let mut ordered = Vec::with_capacity(allowed.len());
    let mut seen = HashSet::new();

    for candidate in values {
        let value = candidate.as_ref().trim().to_ascii_lowercase();
        if value.is_empty() || !allowed.contains(value.as_str()) {
            continue;
        }
        if seen.insert(value.clone()) {
            ordered.push(value);
        }
    }

    if ordered.is_empty() {
        default_enabled_services()
    } else {
        ordered
    }
}

pub fn service_enabled<S: AsRef<str>>(values: &[S], service: &str) -> bool {
    let target = service.trim();
    values
        .iter()
        .any(|v| v.as_ref().eq_ignore_ascii_case(target))
}

pub fn normalize_panel_ratio(value: f64) -> f64 {
    if !value.is_finite() || value <= 0.05 || value >= 0.95 {
        DEFAULT_PANEL_RATIO
    } else {
        value
    }
}

pub fn normalize_filter_scope_strict(scope: &str) -> DomainResult<String> {
    match scope.trim().to_ascii_lowercase().as_str() {
        "" | SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES => {
            Ok(SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES.to_string())
        }
        SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY => {
            Ok(SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY.to_string())
        }
        _ => Err(DomainError::Validation(format!(
            "invalid filter_scope {:?}",
            scope
        ))),
    }
}

pub fn normalize_filter_scope(scope: &str) -> String {
    match scope.trim().to_ascii_lowercase().as_str() {
        SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY => {
            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY.to_string()
        }
        _ => SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES.to_string(),
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct ManagedSubscription {
    pub name: String,
    #[serde(default, alias = "topicarn")]
    pub topic_arn: String,
    #[serde(default, alias = "destinationarn")]
    pub destination_arn: String,
    #[serde(default, alias = "destinationtype")]
    pub destination_type: String,
    #[serde(default, alias = "eventtypes")]
    pub event_types: Vec<String>,
    #[serde(
        default,
        alias = "filterscope",
        skip_serializing_if = "String::is_empty"
    )]
    pub filter_scope: String,
    #[serde(
        default,
        alias = "subscriptionarn",
        skip_serializing_if = "String::is_empty"
    )]
    pub subscription_arn: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SubscriptionScript {
    #[serde(default = "default_script_version")]
    pub version: i32,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub default_queue: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub default_filter_scope: String,
    #[serde(default)]
    pub subscriptions: Vec<SubscriptionScriptEntry>,
}

fn default_script_version() -> i32 {
    1
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct SubscriptionScriptEntry {
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub topic: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub queue: String,
    #[serde(default)]
    pub event_type: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub filter_scope: String,
}

/// Port for persistent configuration storage.
pub trait ConfigStore: Send + Sync {
    fn load(&self) -> DomainResult<AwsConfig>;
    fn save(&self, cfg: &AwsConfig) -> DomainResult<()>;
    fn list_profiles(&self) -> DomainResult<Vec<String>>;
    fn switch_profile(&self, name: &str) -> DomainResult<()>;
    fn save_profile(&self, name: &str, cfg: &AwsConfig) -> DomainResult<()>;
    fn delete_profile(&self, name: &str) -> DomainResult<()>;
    fn path(&self) -> Option<String> {
        None
    }
}

/// Port for persistent managed subscription storage.
pub trait SubscriptionStore: Send + Sync {
    fn load_all(&self) -> DomainResult<Vec<ManagedSubscription>>;
    fn save_all(&self, subs: &[ManagedSubscription]) -> DomainResult<()>;
    fn path(&self) -> Option<String> {
        None
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalize_enabled_services_dedups_and_falls_back() {
        assert_eq!(
            normalize_enabled_services(&["S3", " sqs ", "s3", "invalid", "eventbridge"]),
            vec!["s3", "sqs", "eventbridge"]
        );
        assert_eq!(
            normalize_enabled_services(&["unknown", ""]),
            default_enabled_services()
        );
    }

    #[test]
    fn service_enabled_is_case_insensitive() {
        let services = default_enabled_services();
        assert!(service_enabled(&services, "S3"));
        assert!(service_enabled(&services, "sqs"));
        assert!(!service_enabled(&services, "cloudwatch"));
    }

    #[test]
    fn normalize_filter_scope_validates_strictly() {
        assert_eq!(
            normalize_filter_scope_strict("").unwrap(),
            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES
        );
        assert_eq!(
            normalize_filter_scope_strict("message_body").unwrap(),
            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_BODY
        );
        assert!(normalize_filter_scope_strict("invalid").is_err());
        assert_eq!(
            normalize_filter_scope("invalid"),
            SUBSCRIPTION_FILTER_SCOPE_MESSAGE_ATTRIBUTES
        );
    }

    #[test]
    fn normalize_panel_ratio_clamps_invalid_values() {
        assert_eq!(normalize_panel_ratio(0.5), 0.5);
        assert_eq!(normalize_panel_ratio(0.01), DEFAULT_PANEL_RATIO);
        assert_eq!(normalize_panel_ratio(0.99), DEFAULT_PANEL_RATIO);
        assert_eq!(normalize_panel_ratio(f64::NAN), DEFAULT_PANEL_RATIO);
    }
}
