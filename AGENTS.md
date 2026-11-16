# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

MonoStack is a multi-service AWS dashboard TUI covering S3, SQS, SNS, and Secrets Manager, and works against LocalStack as well as real AWS.

Read [`RULES.md`](./RULES.md) before making changes. When this repo sits inside the `~/dev` workspace, the parent `AGENTS.md` and `RULES.md` also apply.

## Commands

```bash
make build            # -> ./monostack (uses -buildvcs=false)
make install-local    # -> ~/bin/monostack
make test
make test-cover       # coverage.out + coverage.html
make lint             # golangci-lint
go test -race -count=1 ./...
go test ./internal/adapters/aws -run TestName    # single test
```

Runtime flags: `-config` (default `~/.config/monostack/config.json`), `-version`.

## Architecture

`adapters → usecase → domain`, dependencies inward only.

- `internal/domain/` — `aws.go` holds the ports `S3Manager`, `SQSManager`, `SNSManager`, `SecretsManager`; `config.go` holds `ConfigStore` and `SubscriptionStore`; `errors.go` holds the typed errors the TUI renders as styled banners; `profile.go` holds profile entities.
- `internal/adapters/aws/` — one adapter per service over AWS SDK for Go v2, sharing `client_cache.go` so clients are built once per profile/endpoint. `aws_client.go` wires dynamic endpoint routing for LocalStack.
- `internal/usecase/` — `aws_usecase.go` (service orchestration), `config_usecase.go`, `snapshot_usecase.go` (point-in-time captures of stack state).
- `internal/adapters/tui/` — the largest TUI in the workspace, split per concern: `model.go`, `state.go`, `messages.go`, `commands.go`, `update.go`, `view.go`, `view_panels.go`, plus feature files (`command_palette.go`, `multi_select.go`, `filter.go`, `sort.go`, `inspection.go`, `secrets.go`, `logs.go`, `progress.go`, `toast.go`, `theme.go`, `splash.go`).
- `internal/pkg/` — `config/` (config + `subscriptions.json`), `crypto/`, `retry/`, `ui/`, `testutil/`.

The theme system here is **not** the one the sibling projects use. `internal/adapters/tui/theme.go` defines a `Theme` string type (`dark` default, `nord`, `ember`, `light`) and a `ThemeColors` struct with extra `Surface`/`Raised` layers, instead of the `Themes []Theme` slice plus `ui.ApplyTheme(name)` pattern in `internal/pkg/ui/styles.go` elsewhere. Add themes in `tui/theme.go`.

`main.go` redirects `os.Stderr` and the stdlib logger into a pipe drained by a goroutine into `m.LogCh()`, so AWS SDK log noise shows up in the in-app log panel instead of corrupting the alt-screen render. Keep that intact when touching startup.

## Conventions

- AWS SDK for Go v2 only. Every client must honor `aws.EndpointResolverWithOptionsFunc` so LocalStack keeps working.
- Pass an explicit `context.Context` from adapter into every SDK call for cancellation and timeouts.
- Return typed/wrapped domain errors from adapters; the TUI decides how to display them.
- `Update` never performs IO. Every mutating action (purge queue, delete object, delete secret, publish) needs a confirmation modal.
- Bump the version in **both** `cmd/monostack/main.go` (`version`, goreleaser ldflags target) and `internal/adapters/tui/model.go` (`var Version`), plus the README tag and Homebrew badges.
- Release: `.goreleaser.yaml` via `.github/workflows/release.yml` or `goreleaser release --clean`.
