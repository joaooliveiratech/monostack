use std::collections::BTreeMap;
use std::sync::Arc;

use monostack::adapters::aws::{
    ClientCache, CloudWatchAdapter, EventBridgeAdapter, S3Adapter, SecretsAdapter, SnsAdapter,
    SqsAdapter,
};
use monostack::adapters::config::{FileConfigStore, FileSubscriptionStore};
use monostack::domain::config::AwsConfig;
use monostack::usecase::{
    AwsUseCase, ConfigUseCase, SnapshotExportOptions, SnapshotUseCase, inspect_snapshot_file,
};
use tempfile::TempDir;

fn build_mock_stack(dir: &TempDir) -> (AwsUseCase, ConfigUseCase, SnapshotUseCase, AwsConfig) {
    let cfg_store = FileConfigStore::from_path(dir.path().join("config.json"));
    let sub_store = FileSubscriptionStore::from_path(dir.path().join("subscriptions.json"));
    let cfg_uc = ConfigUseCase::with_subscriptions(Arc::new(cfg_store), Arc::new(sub_store));

    let cfg = AwsConfig {
        use_mock: true,
        ..Default::default()
    };
    cfg_uc.save_config(&cfg).unwrap();

    let cache = ClientCache::new();
    let aws_uc = AwsUseCase::new(
        Arc::new(S3Adapter::new(cache.clone())),
        Arc::new(SqsAdapter::new(cache.clone())),
        Arc::new(SnsAdapter::new(cache.clone())),
        Arc::new(SecretsAdapter::new(cache.clone())),
    )
    .with_cloudwatch(Arc::new(CloudWatchAdapter::new(cache.clone())))
    .with_eventbridge(Arc::new(EventBridgeAdapter::new(cache)));

    let snap_uc = SnapshotUseCase::new(aws_uc.clone(), cfg_uc.clone());
    (aws_uc, cfg_uc, snap_uc, cfg)
}

#[tokio::test]
async fn aws_usecase_mock_mode_lists_all_six_services() {
    let dir = TempDir::new().unwrap();
    let (aws, _, _, cfg) = build_mock_stack(&dir);

    assert!(!aws.list_s3_buckets(&cfg).await.unwrap().is_empty());
    assert!(
        !aws.list_s3_objects(&cfg, "mock-photos-bucket", "")
            .await
            .unwrap()
            .is_empty()
    );
    assert!(!aws.list_sqs_queues(&cfg).await.unwrap().is_empty());
    assert!(!aws.list_sns_topics(&cfg).await.unwrap().is_empty());
    assert!(!aws.list_secrets(&cfg).await.unwrap().is_empty());
    assert!(
        !aws.list_cloudwatch_log_groups(&cfg)
            .await
            .unwrap()
            .is_empty()
    );
    assert!(!aws.list_eventbridge_buses(&cfg).await.unwrap().is_empty());

    let health = aws.health_check_all(&cfg).await;
    assert!(health.all_ok());
    assert!(health.cloudwatch);
    assert!(health.eventbridge);
}

#[tokio::test]
async fn sns_subscription_rejects_topic_to_topic_and_allows_sqs() {
    let dir = TempDir::new().unwrap();
    let (aws, _, _, cfg) = build_mock_stack(&dir);

    let err = aws
        .create_sns_subscription(
            &cfg,
            "arn:aws:sns:us-east-1:123456789012:topic-a",
            "sns",
            "arn:aws:sns:us-east-1:123456789012:topic-b",
            &BTreeMap::new(),
            "",
        )
        .await;
    assert!(err.is_err());

    let sub = aws
        .create_sns_subscription(
            &cfg,
            "arn:aws:sns:us-east-1:123456789012:topic-a",
            "sqs",
            "mock-orders-queue",
            &BTreeMap::new(),
            "message_body",
        )
        .await
        .unwrap();
    assert_eq!(sub.protocol, "sqs");
    assert_eq!(sub.filter_scope, "message_body");
    assert!(sub.endpoint.starts_with("arn:aws:sqs:"));
}

#[tokio::test]
async fn snapshot_export_and_import_yaml_gzip_and_tar_gz() {
    let dir = TempDir::new().unwrap();
    let (_, _, snap, _) = build_mock_stack(&dir);

    // 1. Plain YAML
    let yaml_path = dir.path().join("stack.yaml");
    let stats = snap
        .export_with_options(
            &yaml_path.to_string_lossy(),
            SnapshotExportOptions::default(),
        )
        .await
        .unwrap();
    assert!(!stats.compressed);
    assert!(stats.buckets >= 3);
    assert!(stats.queues >= 2);
    assert!(stats.topics >= 2);
    assert!(stats.secrets >= 2);

    let info = inspect_snapshot_file(&yaml_path.to_string_lossy());
    assert!(info.exists);
    assert_eq!(info.format, "yaml");

    let (profile, _) = snap.import(&yaml_path.to_string_lossy()).await.unwrap();
    assert_eq!(profile.s3.len(), stats.buckets);

    // 2. Gzip YAML
    let gz_path = dir.path().join("stack.yaml.gz");
    let gz_opts = SnapshotExportOptions {
        compress: true,
        ..SnapshotExportOptions::structure_only()
    };
    let gz_stats = snap
        .export_with_options(&gz_path.to_string_lossy(), gz_opts)
        .await
        .unwrap();
    assert!(gz_stats.compressed);
    let gz_info = inspect_snapshot_file(&gz_path.to_string_lossy());
    assert_eq!(gz_info.format, "yaml.gz");
    assert!(snap.import(&gz_path.to_string_lossy()).await.is_ok());

    // 3. Streaming tar.gz archive
    let tar_path = dir.path().join("stack.tar.gz");
    let tar_stats = snap
        .export_with_options(
            &tar_path.to_string_lossy(),
            SnapshotExportOptions::archive_full(),
        )
        .await
        .unwrap();
    assert!(tar_stats.compressed);
    let tar_info = inspect_snapshot_file(&tar_path.to_string_lossy());
    assert!(tar_info.archive);
    assert_eq!(tar_info.format, "tar.gz");
    let (imported, _) = snap.import(&tar_path.to_string_lossy()).await.unwrap();
    assert_eq!(imported.version, 3);
}

#[tokio::test]
async fn imports_legacy_go_yaml_snapshot_schema() {
    let dir = TempDir::new().unwrap();
    let (_, _, snap, _) = build_mock_stack(&dir);

    let legacy_yaml = r#"version: 2
config:
  servicename: MiniStack
  endpointurl: http://localhost:4566
  region: us-east-1
  usemock: true
  leftpanelratio: 0.44
  enabledservices:
    - s3
    - sqs
    - sns
    - secrets
  activeprofile: default
subscriptions:
  - name: dev-orders
    topicarn: arn:aws:sns:us-east-1:000000000000:orders-sns
    destinationarn: arn:aws:sqs:us-east-1:000000000000:orders-sqs
    destinationtype: sqs
    eventtypes:
      - order_created
    filterscope: message_body
sns:
  - name: orders-sns
    arn: arn:aws:sns:us-east-1:000000000000:orders-sns
    subscriptions:
      - arn: arn:aws:sns:us-east-1:000000000000:orders-sns:sub-1
        topicarn: arn:aws:sns:us-east-1:000000000000:orders-sns
        protocol: sqs
        endpoint: arn:aws:sqs:us-east-1:000000000000:orders-sqs
        filterpolicy:
          event_type:
            - order_created
        filterscope: message_body
"#;

    let path = dir.path().join("legacy-go-snapshot.yaml");
    std::fs::write(&path, legacy_yaml).unwrap();

    let (profile, stats) = snap.import(&path.to_string_lossy()).await.unwrap();
    assert_eq!(stats.topics, 1);
    assert_eq!(stats.subscriptions, 1);
    assert_eq!(profile.subscriptions.len(), 1);
    assert_eq!(
        profile.subscriptions[0].topic_arn,
        "arn:aws:sns:us-east-1:000000000000:orders-sns"
    );
    assert_eq!(profile.sns[0].subscriptions[0].filter_scope, "message_body");
    assert!(
        profile.sns[0].subscriptions[0]
            .filter_policy
            .contains_key("event_type")
    );
}
