# Monostack Rules

These are project-specific rules for Monostack. For shared workspace rules, see [../RULES.md](../RULES.md).

## AWS-specific
- Use the official AWS SDK for Rust (`aws-config`, `aws-sdk-s3`, `aws-sdk-sqs`, `aws-sdk-sns`, `aws-sdk-secretsmanager`, `aws-sdk-cloudwatchlogs`, `aws-sdk-eventbridge`) exclusively.
- All AWS clients must support dynamic endpoint routing (`endpoint_url`) and S3 path-style addressing (`force_path_style(true)`) for LocalStack/MiniStack compatibility.
- Return typed `DomainError` values from adapters so the TUI layer can display styled error toasts/banners.

## Project-specific
- Clean Architecture layout (`adapters → usecase → domain`, dependencies inward only):
  - `src/domain/` — entities, traits (ports), and typed domain errors.
  - `src/infra/` — AES-256-GCM machine-key encryption and exponential-backoff retry helpers.
  - `src/usecase/` — `AwsUseCase`, `ConfigUseCase`, `SnapshotUseCase`.
  - `src/adapters/aws/` — cached AWS SDK clients + 6 service adapters (with Mock Mode).
  - `src/adapters/config/` — atomic `0600` JSON stores for config and subscriptions.
  - `src/adapters/tui/` — async Ratatui + Crossterm TUI (never block UI on IO; every mutating action behind a confirmation modal).
  - `tests/` — integration tests.
- Build: `make build` (`cargo build --release` with LTO + strip).
- Install locally: `make install-local` (clean uninstall + install to `~/.local/bin/monostack` and `~/.cargo/bin/monostack`).
- Verify: `make test && make lint && make fmt-check`.
