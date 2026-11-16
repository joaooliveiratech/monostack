# Keybindings

Current release: [0.1.6](https://github.com/joaooliveiratech/monostack)

## Global

| Key | Action |
|-----|--------|
| `1` | S3 Explorer tab |
| `2` | SQS Queues tab |
| `3` | SNS Topics tab |
| `4` | Secrets Manager tab |
| `5` | Settings tab |
| `j` / `↓` | Move cursor down |
| `k` / `↑` | Move cursor up |
| `←` / `h` | Switch to left panel |
| `→` / `l` | Switch to right panel |
| `<` / `>` | Resize split panels |
| `tab` | Cycle between visible panels |
| `q` / `Ctrl+C` | Quit |
| `Ctrl+P` | Open command palette |
| `?` | Open shortcuts/help |
| `o` | Toggle command logs |
| `/` | Filter active list |
| `Ctrl+S` | Cycle sort field/direction |
| `space` | Start or extend text selection |
| `y` | Copy selected text |
| `Ctrl+Y` | Copy selected resource ARN |
| `e` | Export selected resource snapshot |
| `T` | Cycle Midnight, Nord, Ember, and Light themes |
| `esc` | Back / Cancel / Close |

## S3 Explorer

| Key | Action |
|-----|--------|
| `Enter` / `→` | Select bucket / enter object view |
| `Esc` / `←` | Back to bucket list |
| `b` | Open file in browser (presigned URL) |
| `u` | Upload object |
| `v` | Preview object |
| `V` | List object versions |
| `w` | Download file to `~/Downloads/monostack/` |
| `d` | Delete file or bucket |
| `c` | Create bucket |
| `f` | Create folder prefix |

## SQS Queues

| Key | Action |
|-----|--------|
| `Enter` | Inspect selected queue |
| `→` / `l` | Open queue routes (SNS subscriptions) |
| `v` | Peek messages |
| `s` | Send message |
| `r` | Redrive DLQ messages |
| `m` | Purge queue (confirmation required) |
| `M` | Purge all loaded queues (confirmation required) |
| `b` | Subscribe topics |
| `c` | Create queue |
| `d` | Delete queue |

## SNS Topics

| Key | Action |
|-----|--------|
| `Enter` | Inspect selected topic or route |
| `→` / `l` | Open subscriptions |
| `s` | Publish event |
| `i` | Import subscription YAML |
| `c` | Create topic |
| `b` | Batch subscribe SNS to SQS |
| `e` | Edit filter |
| `d` | Delete topic |

## Secrets Manager

### Secrets List

| Key | Action |
|-----|--------|
| `Enter` / `v` | Reveal/Inspect selected secret value |
| `l` / `→` | Switch focus to versions list |
| `c` | Create secret |
| `u` | Update secret value |
| `R` | Recover/Restore deleted secret |
| `d` | Delete secret |

### Secret Versions List

| Key | Action |
|-----|--------|
| `Enter` / `v` | Reveal/Inspect selected version value |
| `r` | Promote selected version |
| `h` / `←` / `Esc` | Switch focus back to secrets list |

## Settings

| Key | Action |
|-----|--------|
| `Enter` | Edit selected field |
| `Esc` | Stop editing |
| `Tab` | Next field |
| `Shift+Tab` | Previous field |
| `s` | Save profile |

## Profile Actions

| Key | Action |
|-----|--------|
| `E` | Export profile snapshot |
| `L` | Load/import profile snapshot |

## Message editors

SQS/SNS message bodies support multiple lines. `Enter` inserts a newline; `Ctrl+S` publishes; `Esc` cancels. In SNS attributes field, `Enter` also publishes. In SNS publish modal, `Ctrl+1` through `Ctrl+5` (or `Alt+1` through `Alt+5`) insert payload template presets.

## YAML Import

YAML imports are topic-scoped. When a subscription entry includes `queue`, Monostack creates an `SNS → SQS` subscription. When `queue` is omitted, Monostack uses `default_queue` if one is provided, then falls back to the sibling queue inferred from the topic name. Use `default_filter_scope: message_body` when the event type lives inside the message JSON body, or omit it and let Monostack default it for you.
