use std::sync::Arc;

use clap::Parser;
use monostack::adapters::aws::{
    ClientCache, CloudWatchAdapter, EventBridgeAdapter, S3Adapter, SecretsAdapter, SnsAdapter,
    SqsAdapter,
};
use monostack::adapters::config::{FileConfigStore, FileSubscriptionStore};
use monostack::adapters::tui;
use monostack::usecase::{AwsUseCase, ConfigUseCase, SnapshotUseCase};

/// Multi-service AWS dashboard TUI for S3, SQS, SNS, Secrets Manager, CloudWatch Logs, and EventBridge.
#[derive(Debug, Parser)]
#[command(name = "monostack", version, about)]
struct Cli {
    /// Path to configuration file (default: ~/.config/monostack/config.json)
    #[arg(long, value_name = "PATH")]
    config: Option<String>,
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let cli = Cli::parse();

    let cfg_store = match cli.config {
        Some(path) if !path.trim().is_empty() => FileConfigStore::from_path(path),
        _ => FileConfigStore::new("config.json"),
    };
    let sub_store = FileSubscriptionStore::new("subscriptions.json");
    let config_uc = ConfigUseCase::with_subscriptions(Arc::new(cfg_store), Arc::new(sub_store));

    let cache = ClientCache::new();
    let aws_uc = AwsUseCase::new(
        Arc::new(S3Adapter::new(cache.clone())),
        Arc::new(SqsAdapter::new(cache.clone())),
        Arc::new(SnsAdapter::new(cache.clone())),
        Arc::new(SecretsAdapter::new(cache.clone())),
    )
    .with_cloudwatch(Arc::new(CloudWatchAdapter::new(cache.clone())))
    .with_eventbridge(Arc::new(EventBridgeAdapter::new(cache)));

    let snapshot_uc = SnapshotUseCase::new(aws_uc.clone(), config_uc.clone());

    tui::run_tui(aws_uc, config_uc, snapshot_uc).await
}
