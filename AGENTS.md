# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

MonoStack is a multi-service AWS dashboard TUI written in Rust (Ratatui + Tokio + AWS SDK for Rust) covering S3, SQS, SNS, Secrets Manager, CloudWatch Logs, and EventBridge, and works against LocalStack/MiniStack as well as real AWS.

Read [`RULES.md`](./RULES.md) before making changes. When this repo sits inside the `~/dev` workspace, the parent `AGENTS.md` and `RULES.md` also apply.

## Commands

```bash
make build            # cargo build --release (opt-level=3, lto=true, strip=true)
make install-local    # clean uninstall + install to ~/.local/bin/monostack & cargo bin
make test             # cargo test
make lint             # cargo clippy --all-targets -- -D warnings
make fmt              # cargo fmt --all
```

Runtime flags: `--config <PATH>` (default `~/.config/monostack/config.json`), `--version`.

## Architecture

`adapters → usecase → domain`, dependencies inward only.

- `src/domain/` — `aws.rs` (service models + async port traits `S3Manager`, `SqsManager`, `SnsManager`, `SecretsManagerPort`, `CloudWatchLogsManager`, `EventBridgeManager`), `config.rs` (`AwsConfig`, `ConfigStore`, `SubscriptionStore`), `error.rs` (`DomainError`, `ServiceHealth`), `profile.rs` (`AppProfile` snapshots).
- `src/infra/` — `crypto.rs` (AES-256-GCM machine-key encryption), `retry.rs` (async exponential backoff with jitter).
- `src/adapters/aws/` — `client.rs` (dynamic endpoint routing for LocalStack/MiniStack), `cache.rs` (`ClientCache` keyed by SHA-256 of connection config), and one adapter per service (`s3.rs`, `sqs.rs`, `sns.rs`, `secrets.rs`, `cloudwatch.rs`, `eventbridge.rs`).
- `src/adapters/config/` — `store.rs` (`FileConfigStore` with atomic `0600` writes and encrypted credentials), `subscriptions.rs` (`FileSubscriptionStore`).
- `src/usecase/` — `aws.rs` (`AwsUseCase`), `config.rs` (`ConfigUseCase`), `snapshot.rs` (`SnapshotUseCase` supporting YAML, YAML.gz, and streaming `.tar.gz` archives).
- `src/adapters/tui/` — Ratatui TUI split by concern: `mod.rs`, `state.rs`, `theme.rs` (8 curated themes), `event.rs`, `update.rs`, `view.rs`.
- `tests/` — integration tests for use cases, snapshots, and TUI state transitions.

## Conventions

- Official AWS SDK for Rust only; honor custom `endpoint_url` and S3 `force_path_style(true)` for LocalStack/MiniStack.
- Never block the TUI thread on IO; spawn AWS calls on Tokio and return results via `AppEvent`.
- Every mutating action (delete bucket/object, purge/delete queue, delete topic/subscription, delete/restore secret, delete log group/bus) must go through `ModalState::Confirm`.
- Keep bottom footer shortcuts strictly contextual to the active tab.
- Keep `cargo test`, `cargo clippy --all-targets -- -D warnings`, and `cargo fmt --all -- --check` green.
