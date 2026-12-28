use crossterm::event::KeyEvent;

use crate::domain::aws::{
    CloudWatchLogEvent, CloudWatchLogGroup, CloudWatchLogStream, EventBridgeBus, EventBridgeRule,
    S3Bucket, S3Object, S3ObjectVersion, Secret, SecretValue, SecretVersion, SnsSubscription,
    SnsTopic, SqsMessage, SqsQueue,
};
use crate::domain::error::ServiceHealth;

/// All events processed by the TUI loop. Background AWS tasks send their
/// results back through this channel so the UI thread never blocks on IO.
#[derive(Debug)]
pub enum AppEvent {
    Key(KeyEvent),
    Resize(u16, u16),
    Tick,
    HealthTick,

    // Health & Connection test
    HealthChecked(ServiceHealth),
    ConnectionTested {
        latency_ms: u128,
        error: Option<String>,
    },

    // S3 results
    S3BucketsLoaded(Result<Vec<S3Bucket>, String>),
    S3ObjectsLoaded {
        bucket: String,
        result: Result<Vec<S3Object>, String>,
    },
    S3ObjectVersionsLoaded(Result<Vec<S3ObjectVersion>, String>),
    S3PresignedUrlReady(Result<String, String>),

    // SQS results
    SqsQueuesLoaded(Result<Vec<SqsQueue>, String>),
    SqsMessagesPeeked {
        queue_name: String,
        result: Result<Vec<SqsMessage>, String>,
    },

    // SNS results
    SnsTopicsLoaded(Result<Vec<SnsTopic>, String>),
    SnsSubscriptionsLoaded {
        topic_arn: String,
        result: Result<Vec<SnsSubscription>, String>,
    },
    SnsAllSubscriptionsLoaded(Result<Vec<SnsSubscription>, String>),

    // Secrets results
    SecretsLoaded(Result<Vec<Secret>, String>),
    SecretVersionsLoaded {
        secret_id: String,
        result: Result<Vec<SecretVersion>, String>,
    },
    SecretValueLoaded {
        secret_name: String,
        result: Result<SecretValue, String>,
    },

    // CloudWatch results
    CwLogGroupsLoaded(Result<Vec<CloudWatchLogGroup>, String>),
    CwLogStreamsLoaded {
        group_name: String,
        result: Result<Vec<CloudWatchLogStream>, String>,
    },
    CwLogEventsLoaded {
        stream_name: String,
        result: Result<Vec<CloudWatchLogEvent>, String>,
    },

    // EventBridge results
    EbBusesLoaded(Result<Vec<EventBridgeBus>, String>),
    EbRulesLoaded {
        bus_name: String,
        result: Result<Vec<EventBridgeRule>, String>,
    },

    // Generic mutation outcome
    ActionCompleted {
        message: String,
        is_error: bool,
        refresh_tab: bool,
    },
}
