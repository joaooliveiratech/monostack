use std::collections::BTreeMap;

use crossterm::event::{KeyCode, KeyEvent, KeyModifiers};
use tokio::sync::mpsc::UnboundedSender;

use crate::adapters::tui::event::AppEvent;
use crate::adapters::tui::state::{
    ActiveTab, AppState, ConfirmAction, ExportMode, FocusPane, InputAction, ModalState,
    SettingsActionKind, ToastKind, palette_commands,
};
use crate::domain::config::normalize_enabled_services;
use crate::usecase::{AwsUseCase, ConfigUseCase, SnapshotExportOptions, SnapshotUseCase};

/// Runtime services passed to async task spawners from `update`.
#[derive(Clone)]
pub struct TuiServices {
    pub aws: AwsUseCase,
    pub config: ConfigUseCase,
    pub snapshot: SnapshotUseCase,
    pub tx: UnboundedSender<AppEvent>,
}

impl TuiServices {
    pub fn spawn_refresh_active(&self, state: &mut AppState) {
        state.loading = true;
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();

        match state.active_tab {
            ActiveTab::S3 => {
                state.push_log("CMD", "s3:ListBuckets");
                tokio::spawn(async move {
                    let res = aws.list_s3_buckets(&cfg).await.map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::S3BucketsLoaded(res));
                });
            }
            ActiveTab::Sqs => {
                state.push_log("CMD", "sqs:ListQueues + sns:ListSubscriptions");
                let aws2 = aws.clone();
                let cfg2 = cfg.clone();
                let tx2 = tx.clone();
                tokio::spawn(async move {
                    let res = aws.list_sqs_queues(&cfg).await.map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::SqsQueuesLoaded(res));
                });
                tokio::spawn(async move {
                    let res = aws2
                        .list_all_sns_subscriptions(&cfg2)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx2.send(AppEvent::SnsAllSubscriptionsLoaded(res));
                });
            }
            ActiveTab::Sns => {
                state.push_log("CMD", "sns:ListTopics");
                tokio::spawn(async move {
                    let res = aws.list_sns_topics(&cfg).await.map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::SnsTopicsLoaded(res));
                });
            }
            ActiveTab::Secrets => {
                state.push_log("CMD", "secretsmanager:ListSecrets");
                tokio::spawn(async move {
                    let res = aws.list_secrets(&cfg).await.map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::SecretsLoaded(res));
                });
            }
            ActiveTab::CloudWatch => {
                state.push_log("CMD", "logs:DescribeLogGroups");
                tokio::spawn(async move {
                    let res = aws
                        .list_cloudwatch_log_groups(&cfg)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::CwLogGroupsLoaded(res));
                });
            }
            ActiveTab::EventBridge => {
                state.push_log("CMD", "events:ListEventBuses");
                tokio::spawn(async move {
                    let res = aws
                        .list_eventbridge_buses(&cfg)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::EbBusesLoaded(res));
                });
            }
            ActiveTab::Settings => {
                state.loading = false;
            }
        }
    }

    pub fn spawn_health_check(&self, state: &AppState) {
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let health = aws.health_check_all(&cfg).await;
            let _ = tx.send(AppEvent::HealthChecked(health));
        });
    }

    pub fn spawn_test_connection(&self, state: &mut AppState) {
        state.loading = true;
        state.push_log("CMD", "Testing AWS endpoint connectivity");
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let start = std::time::Instant::now();
            let health = aws.health_check_all(&cfg).await;
            let latency_ms = start.elapsed().as_millis();
            let enabled = normalize_enabled_services(&cfg.enabled_services);
            let any_up = enabled.iter().any(|svc| health.is_up(svc));
            let error = if any_up {
                None
            } else {
                Some("unreachable endpoint or credentials".to_string())
            };
            let _ = tx.send(AppEvent::HealthChecked(health));
            let _ = tx.send(AppEvent::ConnectionTested { latency_ms, error });
        });
    }

    pub fn spawn_load_s3_objects(&self, state: &mut AppState, bucket: String) {
        state.loading = true;
        state.push_log("CMD", format!("s3:ListObjectsV2 bucket={bucket}"));
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let result = aws
                .list_s3_objects(&cfg, &bucket, "")
                .await
                .map_err(|e| e.to_string());
            let _ = tx.send(AppEvent::S3ObjectsLoaded { bucket, result });
        });
    }

    pub fn spawn_load_sns_subscriptions(&self, state: &mut AppState, topic_arn: String) {
        state.loading = true;
        state.push_log(
            "CMD",
            format!("sns:ListSubscriptionsByTopic topic={topic_arn}"),
        );
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let result = aws
                .list_sns_subscriptions(&cfg, &topic_arn)
                .await
                .map_err(|e| e.to_string());
            let _ = tx.send(AppEvent::SnsSubscriptionsLoaded { topic_arn, result });
        });
    }

    pub fn spawn_load_secret_versions(&self, state: &mut AppState, secret_id: String) {
        state.loading = true;
        state.push_log(
            "CMD",
            format!("secretsmanager:ListSecretVersionIds id={secret_id}"),
        );
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let result = aws
                .list_secret_versions(&cfg, &secret_id)
                .await
                .map_err(|e| e.to_string());
            let _ = tx.send(AppEvent::SecretVersionsLoaded { secret_id, result });
        });
    }

    pub fn spawn_load_cw_streams(&self, state: &mut AppState, group_name: String) {
        state.loading = true;
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let result = aws
                .list_cloudwatch_log_streams(&cfg, &group_name)
                .await
                .map_err(|e| e.to_string());
            let _ = tx.send(AppEvent::CwLogStreamsLoaded { group_name, result });
        });
    }

    pub fn spawn_load_eb_rules(&self, state: &mut AppState, bus_name: String) {
        state.loading = true;
        let cfg = state.config.clone();
        let aws = self.aws.clone();
        let tx = self.tx.clone();
        tokio::spawn(async move {
            let result = aws
                .list_eventbridge_rules(&cfg, &bus_name)
                .await
                .map_err(|e| e.to_string());
            let _ = tx.send(AppEvent::EbRulesLoaded { bus_name, result });
        });
    }
}

/// Handles a single `AppEvent` and mutates `AppState` without blocking on IO.
pub fn handle_event(state: &mut AppState, event: AppEvent, services: &TuiServices) {
    match event {
        AppEvent::Tick => {
            let had_toast = state.toast.is_some();
            let was_splash = state.show_splash;
            state.clear_expired_toast();
            if state.show_splash || state.loading {
                state.splash_frame = state.splash_frame.wrapping_add(1);
                state.maybe_hide_splash();
                state.needs_redraw = true;
            } else if had_toast && state.toast.is_none() || was_splash != state.show_splash {
                state.needs_redraw = true;
            }
            return;
        }
        _ => {
            state.needs_redraw = true;
        }
    }

    match event {
        AppEvent::Tick => unreachable!(),
        AppEvent::HealthTick => {
            services.spawn_health_check(state);
        }
        AppEvent::Resize(_, _) => {}
        AppEvent::HealthChecked(health) => {
            state.health = health;
            state.health_checked = true;
        }
        AppEvent::ConnectionTested { latency_ms, error } => {
            state.loading = false;
            match error {
                None => {
                    state.last_conn_latency_ms = Some(latency_ms);
                    state.last_conn_error = None;
                    state.show_toast(
                        ToastKind::Success,
                        format!("Connection OK ({latency_ms} ms)"),
                    );
                }
                Some(err) => {
                    state.last_conn_latency_ms = None;
                    state.last_conn_error = Some(err.clone());
                    state.show_toast(ToastKind::Error, format!("Connection failed: {err}"));
                }
            }
        }
        AppEvent::S3BucketsLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(buckets) => {
                    state.buckets = buckets;
                    if state.bucket_idx >= state.buckets.len() {
                        state.bucket_idx = state.buckets.len().saturating_sub(1);
                    }
                    let loaded_still_exists = !state.s3_loaded_bucket.is_empty()
                        && state
                            .buckets
                            .iter()
                            .any(|b| b.name == state.s3_loaded_bucket);
                    if loaded_still_exists {
                        let name = state.s3_loaded_bucket.clone();
                        services.spawn_load_s3_objects(state, name);
                    } else {
                        state.s3_loaded_bucket.clear();
                        state.objects.clear();
                        state.object_idx = 0;
                        if let Some(first) = state.filtered_buckets().get(state.bucket_idx) {
                            let name = first.name.clone();
                            services.spawn_load_s3_objects(state, name);
                        }
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::S3ObjectsLoaded { bucket, result } => {
            state.loading = false;
            match result {
                Ok(objs) => {
                    state.s3_loaded_bucket = bucket;
                    state.objects = objs;
                    state.object_idx = 0;
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::S3ObjectVersionsLoaded(res) => {
            state.loading = false;
            match res {
                Ok(versions) => {
                    state.s3_versions = versions.clone();
                    let lines: Vec<String> = if versions.is_empty() {
                        vec!["No versions found.".into()]
                    } else {
                        versions
                            .iter()
                            .map(|v| {
                                let badge = if v.is_latest { "[LATEST]" } else { "        " };
                                format!(
                                    "{badge} {}  ({} bytes)  {}",
                                    v.version_id, v.size, v.last_modified
                                )
                            })
                            .collect()
                    };
                    state.modal = ModalState::Detail {
                        title: "S3 Object Versions".into(),
                        lines,
                        scroll: 0,
                        masked: false,
                        raw_secret: None,
                    };
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::S3PresignedUrlReady(res) => {
            state.loading = false;
            match res {
                Ok(url) => {
                    copy_to_clipboard(&url);
                    state.show_toast(ToastKind::Success, format!("Presigned URL copied: {url}"));
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SqsQueuesLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(queues) => {
                    state.queues = queues;
                    if state.queue_idx >= state.queues.len() {
                        state.queue_idx = 0;
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SqsMessagesPeeked { queue_name, result } => {
            state.loading = false;
            match result {
                Ok(msgs) => {
                    state.peeked_messages = msgs.clone();
                    let lines: Vec<String> = if msgs.is_empty() {
                        vec!["Queue has no visible messages.".into()]
                    } else {
                        msgs.iter()
                            .enumerate()
                            .flat_map(|(i, m)| {
                                let mut out =
                                    vec![format!("── Message #{} (ID: {}) ──", i + 1, m.id)];
                                for line in pretty_json_or_raw(&m.body).lines() {
                                    out.push(line.to_string());
                                }
                                out.push(String::new());
                                out
                            })
                            .collect()
                    };
                    state.modal = ModalState::Detail {
                        title: format!("SQS Peek: {queue_name} ({} msgs)", msgs.len()),
                        lines,
                        scroll: 0,
                        masked: false,
                        raw_secret: None,
                    };
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SnsTopicsLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(topics) => {
                    state.topics = topics;
                    if state.topic_idx >= state.topics.len() {
                        state.topic_idx = 0;
                    }
                    if let Some(first) = state.filtered_topics().get(state.topic_idx) {
                        let arn = first.arn.clone();
                        services.spawn_load_sns_subscriptions(state, arn);
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SnsSubscriptionsLoaded { result, .. } => {
            state.loading = false;
            match result {
                Ok(subs) => {
                    state.subscriptions = subs;
                    state.sub_idx = 0;
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SnsAllSubscriptionsLoaded(res) => {
            if let Ok(subs) = res {
                state.all_subscriptions = subs;
            }
        }
        AppEvent::SecretsLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(secrets) => {
                    state.secrets = secrets;
                    if state.secret_idx >= state.secrets.len() {
                        state.secret_idx = 0;
                    }
                    if let Some(first) = state.filtered_secrets().get(state.secret_idx) {
                        let id = first.arn.clone();
                        services.spawn_load_secret_versions(state, id);
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SecretVersionsLoaded { result, .. } => {
            state.loading = false;
            match result {
                Ok(versions) => {
                    state.secret_versions = versions;
                    state.secret_version_idx = 0;
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::SecretValueLoaded {
            secret_name,
            result,
        } => {
            state.loading = false;
            match result {
                Ok(val) => {
                    let raw = if !val.secret_string.is_empty() {
                        val.secret_string.clone()
                    } else {
                        format!("<binary base64: {}>", val.secret_binary_base64)
                    };
                    state.secret_value = Some(val);
                    state.modal = ModalState::Detail {
                        title: format!("Secret: {secret_name} (press 'v' to toggle mask)"),
                        lines: vec!["••••••••••••••••••••••••••••••".into()],
                        scroll: 0,
                        masked: true,
                        raw_secret: Some(raw),
                    };
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::CwLogGroupsLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(groups) => {
                    state.log_groups = groups;
                    state.log_group_idx = 0;
                    if let Some(first) = state.log_groups.first() {
                        let name = first.name.clone();
                        services.spawn_load_cw_streams(state, name);
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::CwLogStreamsLoaded { result, .. } => {
            state.loading = false;
            match result {
                Ok(streams) => {
                    state.log_streams = streams;
                    state.log_stream_idx = 0;
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::CwLogEventsLoaded {
            stream_name,
            result,
        } => {
            state.loading = false;
            match result {
                Ok(events) => {
                    state.log_events = events.clone();
                    let lines: Vec<String> = if events.is_empty() {
                        vec!["No log events found.".into()]
                    } else {
                        events
                            .iter()
                            .map(|e| format!("[{}] {}", e.timestamp, e.message))
                            .collect()
                    };
                    state.modal = ModalState::Detail {
                        title: format!("CloudWatch Stream: {stream_name}"),
                        lines,
                        scroll: 0,
                        masked: false,
                        raw_secret: None,
                    };
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::EbBusesLoaded(res) => {
            state.loading = false;
            state.mark_splash_ready();
            match res {
                Ok(buses) => {
                    state.event_buses = buses;
                    state.event_bus_idx = 0;
                    if let Some(first) = state.event_buses.first() {
                        let name = first.name.clone();
                        services.spawn_load_eb_rules(state, name);
                    }
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::EbRulesLoaded { result, .. } => {
            state.loading = false;
            match result {
                Ok(rules) => {
                    state.event_rules = rules;
                    state.event_rule_idx = 0;
                }
                Err(err) => state.show_toast(ToastKind::Error, err),
            }
        }
        AppEvent::ActionCompleted {
            message,
            is_error,
            refresh_tab,
        } => {
            state.loading = false;
            state.show_toast(
                if is_error {
                    ToastKind::Error
                } else {
                    ToastKind::Success
                },
                message,
            );
            if refresh_tab && !is_error {
                services.spawn_refresh_active(state);
            }
        }
        AppEvent::Key(key) => {
            handle_key(state, key, services);
        }
    }
}

fn handle_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    if key.modifiers.contains(KeyModifiers::CONTROL) && key.code == KeyCode::Char('c') {
        state.should_quit = true;
        return;
    }

    // Dismiss splash immediately on any key if ready
    if state.show_splash {
        if key.code == KeyCode::Char('q') {
            state.should_quit = true;
        }
        return;
    }

    // 1. Handle active modal first
    if !matches!(state.modal, ModalState::None) {
        handle_modal_key(state, key, services);
        return;
    }

    // 1b. Handle inline editing in Settings before global shortcuts
    if state.active_tab == ActiveTab::Settings && state.settings_editing {
        handle_settings_inline_edit(state, key, services);
        return;
    }

    // 2. Handle live filter typing mode
    if state.filtering {
        match key.code {
            KeyCode::Esc => {
                state.filtering = false;
                state.filter_query.clear();
            }
            KeyCode::Enter => {
                state.filtering = false;
            }
            KeyCode::Backspace => {
                state.filter_query.pop();
            }
            KeyCode::Char(c) => {
                state.filter_query.push(c);
            }
            _ => {}
        }
        return;
    }

    // 3. Global shortcuts
    if key.modifiers.contains(KeyModifiers::CONTROL) {
        match key.code {
            KeyCode::Char('p') => {
                state.modal = ModalState::CommandPalette {
                    query: String::new(),
                    selected: 0,
                };
                return;
            }
            KeyCode::Char('s') => {
                state.sort_order = state.sort_order.next();
                state.show_toast(
                    ToastKind::Info,
                    format!("Sort order: {:?}", state.sort_order),
                );
                return;
            }
            KeyCode::Char('y') => {
                if let Some(arn) = state.selected_arn() {
                    copy_to_clipboard(&arn);
                    state.show_toast(ToastKind::Success, format!("Copied ARN: {arn}"));
                } else {
                    state.show_toast(ToastKind::Warning, "No resource selected to copy ARN");
                }
                return;
            }
            _ => {}
        }
    }

    match key.code {
        KeyCode::Char('q') => {
            state.should_quit = true;
            return;
        }
        KeyCode::Char('?') => {
            state.modal = ModalState::Help;
            return;
        }
        KeyCode::Char('o') => {
            state.modal = ModalState::Logs { scroll: 0 };
            return;
        }
        KeyCode::Char('/') => {
            state.filtering = true;
            return;
        }
        KeyCode::Char('T') => {
            state.theme = state.theme.next();
            state.config.theme = state.theme.as_str().to_string();
            let _ = services.config.save_config(&state.config);
            state.show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
            return;
        }
        KeyCode::Char('<') => {
            state.adjust_panel_ratio(-0.04);
            let _ = services.config.save_config(&state.config);
            return;
        }
        KeyCode::Char('>') => {
            state.adjust_panel_ratio(0.04);
            let _ = services.config.save_config(&state.config);
            return;
        }
        KeyCode::Tab => {
            state.focus = match state.focus {
                FocusPane::Left => FocusPane::Right,
                FocusPane::Right => FocusPane::Left,
            };
            return;
        }
        KeyCode::Char('p') => {
            let profiles = services.config.list_profiles().unwrap_or_default();
            state.modal = ModalState::ProfileSwitcher {
                profiles,
                selected: 0,
            };
            return;
        }
        KeyCode::Char('E') => {
            open_export_modal(state);
            return;
        }
        KeyCode::Char('L') => {
            open_import_modal(state);
            return;
        }
        KeyCode::Char('1'..='7') => {
            if let KeyCode::Char(c) = key.code {
                let idx = (c as usize) - ('1' as usize);
                let tabs = state.visible_tabs();
                if let Some(&tab) = tabs.get(idx) {
                    switch_tab(state, tab, services);
                }
            }
            return;
        }
        _ => {}
    }

    // 4. Tab-specific keys
    match state.active_tab {
        ActiveTab::S3 => handle_s3_key(state, key, services),
        ActiveTab::Sqs => handle_sqs_key(state, key, services),
        ActiveTab::Sns => handle_sns_key(state, key, services),
        ActiveTab::Secrets => handle_secrets_key(state, key, services),
        ActiveTab::CloudWatch => handle_cw_key(state, key, services),
        ActiveTab::EventBridge => handle_eb_key(state, key, services),
        ActiveTab::Settings => handle_settings_key(state, key, services),
    }
}

fn switch_tab(state: &mut AppState, tab: ActiveTab, services: &TuiServices) {
    state.active_tab = tab;
    state.focus = FocusPane::Left;
    state.filter_query.clear();
    services.spawn_refresh_active(state);
}

fn active_s3_bucket(state: &AppState) -> Option<String> {
    if state.focus == FocusPane::Right && !state.s3_loaded_bucket.is_empty() {
        return Some(state.s3_loaded_bucket.clone());
    }
    state
        .filtered_buckets()
        .get(state.bucket_idx)
        .map(|b| b.name.clone())
        .or_else(|| {
            if state.s3_loaded_bucket.is_empty() {
                None
            } else {
                Some(state.s3_loaded_bucket.clone())
            }
        })
}

fn handle_s3_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                let len = state.filtered_buckets().len();
                if len > 0 {
                    state.bucket_idx = (state.bucket_idx + 1).min(len - 1);
                }
            }
            FocusPane::Right => {
                let len = state.filtered_objects().len();
                if len > 0 {
                    state.object_idx = (state.object_idx + 1).min(len - 1);
                }
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.bucket_idx = state.bucket_idx.saturating_sub(1),
            FocusPane::Right => state.object_idx = state.object_idx.saturating_sub(1),
        },
        KeyCode::Enter | KeyCode::Right | KeyCode::Char('l') => {
            if state.focus == FocusPane::Left
                && let Some(bucket) = state.filtered_buckets().get(state.bucket_idx)
            {
                let name = bucket.name.clone();
                state.focus = FocusPane::Right;
                services.spawn_load_s3_objects(state, name);
            }
        }
        KeyCode::Esc | KeyCode::Left | KeyCode::Char('h') => {
            state.focus = FocusPane::Left;
        }
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create S3 Bucket".into(),
                prompt: "Bucket name:".into(),
                value: String::new(),
                action: InputAction::CreateS3Bucket,
            };
        }
        KeyCode::Char('f') => {
            if let Some(bucket) = active_s3_bucket(state) {
                state.modal = ModalState::Input {
                    title: "Create S3 Folder".into(),
                    prompt: format!("Folder prefix in {bucket}:"),
                    value: String::new(),
                    action: InputAction::CreateS3Folder { bucket },
                };
            }
        }
        KeyCode::Char('u') => {
            if let Some(bucket) = active_s3_bucket(state) {
                state.modal = ModalState::Input {
                    title: "Upload File to S3".into(),
                    prompt: format!("Local file path to upload to {bucket}:"),
                    value: String::new(),
                    action: InputAction::UploadS3Object { bucket },
                };
            }
        }
        KeyCode::Char('w') => {
            if let (Some(bucket), Some(obj)) = (
                active_s3_bucket(state),
                state.filtered_objects().get(state.object_idx),
            ) {
                let default_dest = format!("./{}", obj.key.rsplit('/').next().unwrap_or(&obj.key));
                state.modal = ModalState::Input {
                    title: "Download S3 Object".into(),
                    prompt: format!("Destination path for s3://{bucket}/{}:", obj.key),
                    value: default_dest,
                    action: InputAction::DownloadS3Object {
                        bucket,
                        key: obj.key.clone(),
                    },
                };
            }
        }
        KeyCode::Char('b') => {
            if let (Some(b), Some(obj)) = (
                active_s3_bucket(state),
                state.filtered_objects().get(state.object_idx),
            ) {
                let k = obj.key.clone();
                let cfg = state.config.clone();
                let aws = services.aws.clone();
                let tx = services.tx.clone();
                state.loading = true;
                tokio::spawn(async move {
                    let res = aws
                        .get_s3_presigned_url(&cfg, &b, &k)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::S3PresignedUrlReady(res));
                });
            }
        }
        KeyCode::Char('V') => {
            if let (Some(b), Some(obj)) = (
                active_s3_bucket(state),
                state.filtered_objects().get(state.object_idx),
            ) {
                let k = obj.key.clone();
                let cfg = state.config.clone();
                let aws = services.aws.clone();
                let tx = services.tx.clone();
                state.loading = true;
                tokio::spawn(async move {
                    let res = aws
                        .list_s3_object_versions(&cfg, &b, &k)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::S3ObjectVersionsLoaded(res));
                });
            }
        }
        KeyCode::Char('d') => match state.focus {
            FocusPane::Left => {
                if let Some(bucket) = state.filtered_buckets().get(state.bucket_idx) {
                    let name = bucket.name.clone();
                    state.modal = ModalState::Confirm {
                        title: "Delete S3 Bucket".into(),
                        body: format!(
                            "Delete bucket '{name}' and all objects inside?\nThis action cannot be undone."
                        ),
                        action: ConfirmAction::DeleteS3Bucket { bucket: name },
                    };
                }
            }
            FocusPane::Right => {
                if let (Some(b), Some(obj)) = (
                    active_s3_bucket(state),
                    state.filtered_objects().get(state.object_idx),
                ) {
                    let k = obj.key.clone();
                    state.modal = ModalState::Confirm {
                        title: "Delete S3 Object".into(),
                        body: format!("Permanently delete s3://{b}/{k}?"),
                        action: ConfirmAction::DeleteS3Object { bucket: b, key: k },
                    };
                }
            }
        },
        _ => {}
    }
}

fn handle_sqs_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => {
            let len = state.filtered_queues().len();
            if len > 0 {
                state.queue_idx = (state.queue_idx + 1).min(len - 1);
            }
        }
        KeyCode::Up | KeyCode::Char('k') => {
            state.queue_idx = state.queue_idx.saturating_sub(1);
        }
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create SQS Queue".into(),
                prompt: "Queue name:".into(),
                value: String::new(),
                action: InputAction::CreateSqsQueue,
            };
        }
        KeyCode::Char('v') => {
            if let Some(q) = state.filtered_queues().get(state.queue_idx) {
                let url = q.url.clone();
                let name = q.name.clone();
                let cfg = state.config.clone();
                let aws = services.aws.clone();
                let tx = services.tx.clone();
                state.loading = true;
                tokio::spawn(async move {
                    let result = aws
                        .receive_sqs_messages(&cfg, &url, 10)
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::SqsMessagesPeeked {
                        queue_name: name,
                        result,
                    });
                });
            }
        }
        KeyCode::Char('s') => {
            if let Some(q) = state.filtered_queues().get(state.queue_idx) {
                state.modal = ModalState::Input {
                    title: format!("Send Message to {}", q.name),
                    prompt: "Message body (JSON or plain text):".into(),
                    value: String::new(),
                    action: InputAction::SendSqsMessage {
                        queue_url: q.url.clone(),
                        queue_name: q.name.clone(),
                    },
                };
            }
        }
        KeyCode::Char('m') => {
            if let Some(q) = state.filtered_queues().get(state.queue_idx) {
                state.modal = ModalState::Confirm {
                    title: "Purge SQS Queue".into(),
                    body: format!("Purge all messages in '{}'?", q.name),
                    action: ConfirmAction::PurgeSqsQueue {
                        queue_url: q.url.clone(),
                        queue_name: q.name.clone(),
                    },
                };
            }
        }
        KeyCode::Char('M') => {
            if !state.queues.is_empty() {
                state.modal = ModalState::Confirm {
                    title: "Purge ALL SQS Queues".into(),
                    body: format!("Purge all {} loaded queues?", state.queues.len()),
                    action: ConfirmAction::PurgeAllSqsQueues,
                };
            }
        }
        KeyCode::Char('d') => {
            if let Some(q) = state.filtered_queues().get(state.queue_idx) {
                state.modal = ModalState::Confirm {
                    title: "Delete SQS Queue".into(),
                    body: format!("Permanently delete queue '{}'?", q.name),
                    action: ConfirmAction::DeleteSqsQueue {
                        queue_url: q.url.clone(),
                        queue_name: q.name.clone(),
                    },
                };
            }
        }
        _ => {}
    }
}

fn handle_sns_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                let len = state.filtered_topics().len();
                if len > 0 {
                    state.topic_idx = (state.topic_idx + 1).min(len - 1);
                }
            }
            FocusPane::Right => {
                if !state.subscriptions.is_empty() {
                    state.sub_idx = (state.sub_idx + 1).min(state.subscriptions.len() - 1);
                }
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.topic_idx = state.topic_idx.saturating_sub(1),
            FocusPane::Right => state.sub_idx = state.sub_idx.saturating_sub(1),
        },
        KeyCode::Enter | KeyCode::Right | KeyCode::Char('l') => {
            if state.focus == FocusPane::Left
                && let Some(t) = state.filtered_topics().get(state.topic_idx)
            {
                let arn = t.arn.clone();
                state.focus = FocusPane::Right;
                services.spawn_load_sns_subscriptions(state, arn);
            }
        }
        KeyCode::Esc | KeyCode::Left | KeyCode::Char('h') => {
            state.focus = FocusPane::Left;
        }
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create SNS Topic".into(),
                prompt: "Topic name:".into(),
                value: String::new(),
                action: InputAction::CreateSnsTopic,
            };
        }
        KeyCode::Char('s') => {
            if let Some(t) = state.filtered_topics().get(state.topic_idx) {
                state.modal = ModalState::Input {
                    title: format!("Publish to {}", t.name),
                    prompt: "Event payload:".into(),
                    value: String::new(),
                    action: InputAction::PublishSnsMessage {
                        topic_arn: t.arn.clone(),
                        topic_name: t.name.clone(),
                    },
                };
            }
        }
        KeyCode::Char('d') => match state.focus {
            FocusPane::Left => {
                if let Some(t) = state.filtered_topics().get(state.topic_idx) {
                    state.modal = ModalState::Confirm {
                        title: "Delete SNS Topic".into(),
                        body: format!("Delete topic '{}'?", t.name),
                        action: ConfirmAction::DeleteSnsTopic {
                            topic_arn: t.arn.clone(),
                            topic_name: t.name.clone(),
                        },
                    };
                }
            }
            FocusPane::Right => {
                if let Some(sub) = state.subscriptions.get(state.sub_idx) {
                    state.modal = ModalState::Confirm {
                        title: "Unsubscribe".into(),
                        body: format!("Delete subscription {}?", sub.arn),
                        action: ConfirmAction::DeleteSnsSubscription {
                            subscription_arn: sub.arn.clone(),
                        },
                    };
                }
            }
        },
        _ => {}
    }
}

fn handle_secrets_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                let len = state.filtered_secrets().len();
                if len > 0 {
                    state.secret_idx = (state.secret_idx + 1).min(len - 1);
                }
            }
            FocusPane::Right => {
                if !state.secret_versions.is_empty() {
                    state.secret_version_idx =
                        (state.secret_version_idx + 1).min(state.secret_versions.len() - 1);
                }
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.secret_idx = state.secret_idx.saturating_sub(1),
            FocusPane::Right => {
                state.secret_version_idx = state.secret_version_idx.saturating_sub(1)
            }
        },
        KeyCode::Enter | KeyCode::Right | KeyCode::Char('l') => {
            if state.focus == FocusPane::Left
                && let Some(s) = state.filtered_secrets().get(state.secret_idx)
            {
                let id = s.arn.clone();
                state.focus = FocusPane::Right;
                services.spawn_load_secret_versions(state, id);
            }
        }
        KeyCode::Esc | KeyCode::Left | KeyCode::Char('h') => {
            state.focus = FocusPane::Left;
        }
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('v') => {
            if let Some(s) = state.filtered_secrets().get(state.secret_idx) {
                let id = s.arn.clone();
                let name = s.name.clone();
                let cfg = state.config.clone();
                let aws = services.aws.clone();
                let tx = services.tx.clone();
                state.loading = true;
                tokio::spawn(async move {
                    let result = aws
                        .get_secret_value(&cfg, &id, "", "")
                        .await
                        .map_err(|e| e.to_string());
                    let _ = tx.send(AppEvent::SecretValueLoaded {
                        secret_name: name,
                        result,
                    });
                });
            }
        }
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create Secret".into(),
                prompt: "Enter 'name=value' (e.g. app/api-key=supersecret):".into(),
                value: String::new(),
                action: InputAction::CreateSecret,
            };
        }
        KeyCode::Char('u') => {
            if let Some(s) = state.filtered_secrets().get(state.secret_idx) {
                state.modal = ModalState::Input {
                    title: format!("Update Secret '{}'", s.name),
                    prompt: "New secret value:".into(),
                    value: String::new(),
                    action: InputAction::UpdateSecret {
                        secret_id: s.arn.clone(),
                        secret_name: s.name.clone(),
                    },
                };
            }
        }
        KeyCode::Char('d') => {
            if let Some(s) = state.filtered_secrets().get(state.secret_idx) {
                state.modal = ModalState::Confirm {
                    title: "Delete Secret".into(),
                    body: format!("Schedule deletion of secret '{}'?", s.name),
                    action: ConfirmAction::DeleteSecret {
                        secret_id: s.arn.clone(),
                        secret_name: s.name.clone(),
                    },
                };
            }
        }
        KeyCode::Char('R') => {
            if let Some(s) = state.filtered_secrets().get(state.secret_idx) {
                state.modal = ModalState::Confirm {
                    title: "Restore Secret".into(),
                    body: format!("Restore deleted secret '{}'?", s.name),
                    action: ConfirmAction::RestoreSecret {
                        secret_id: s.arn.clone(),
                        secret_name: s.name.clone(),
                    },
                };
            }
        }
        _ => {}
    }
}

fn handle_cw_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                if !state.log_groups.is_empty() {
                    state.log_group_idx = (state.log_group_idx + 1).min(state.log_groups.len() - 1);
                }
            }
            FocusPane::Right => {
                if !state.log_streams.is_empty() {
                    state.log_stream_idx =
                        (state.log_stream_idx + 1).min(state.log_streams.len() - 1);
                }
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.log_group_idx = state.log_group_idx.saturating_sub(1),
            FocusPane::Right => state.log_stream_idx = state.log_stream_idx.saturating_sub(1),
        },
        KeyCode::Enter | KeyCode::Right | KeyCode::Char('l') => match state.focus {
            FocusPane::Left => {
                if let Some(g) = state.log_groups.get(state.log_group_idx) {
                    let name = g.name.clone();
                    state.focus = FocusPane::Right;
                    services.spawn_load_cw_streams(state, name);
                }
            }
            FocusPane::Right => {
                if let (Some(g), Some(s)) = (
                    state.log_groups.get(state.log_group_idx),
                    state.log_streams.get(state.log_stream_idx),
                ) {
                    let gname = g.name.clone();
                    let sname = s.name.clone();
                    let cfg = state.config.clone();
                    let aws = services.aws.clone();
                    let tx = services.tx.clone();
                    state.loading = true;
                    tokio::spawn(async move {
                        let result = aws
                            .get_cloudwatch_log_events(&cfg, &gname, &sname, 50)
                            .await
                            .map_err(|e| e.to_string());
                        let _ = tx.send(AppEvent::CwLogEventsLoaded {
                            stream_name: sname,
                            result,
                        });
                    });
                }
            }
        },
        KeyCode::Esc | KeyCode::Left | KeyCode::Char('h') => state.focus = FocusPane::Left,
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create Log Group".into(),
                prompt: "Log group name:".into(),
                value: String::new(),
                action: InputAction::CreateCwLogGroup,
            };
        }
        KeyCode::Char('d') => {
            if let Some(g) = state.log_groups.get(state.log_group_idx) {
                state.modal = ModalState::Confirm {
                    title: "Delete Log Group".into(),
                    body: format!("Delete log group '{}'?", g.name),
                    action: ConfirmAction::DeleteCwLogGroup {
                        group_name: g.name.clone(),
                    },
                };
            }
        }
        _ => {}
    }
}

fn handle_eb_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                if !state.event_buses.is_empty() {
                    state.event_bus_idx =
                        (state.event_bus_idx + 1).min(state.event_buses.len() - 1);
                }
            }
            FocusPane::Right => {
                if !state.event_rules.is_empty() {
                    state.event_rule_idx =
                        (state.event_rule_idx + 1).min(state.event_rules.len() - 1);
                }
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.event_bus_idx = state.event_bus_idx.saturating_sub(1),
            FocusPane::Right => state.event_rule_idx = state.event_rule_idx.saturating_sub(1),
        },
        KeyCode::Enter | KeyCode::Right | KeyCode::Char('l') => {
            if state.focus == FocusPane::Left
                && let Some(b) = state.event_buses.get(state.event_bus_idx)
            {
                let name = b.name.clone();
                state.focus = FocusPane::Right;
                services.spawn_load_eb_rules(state, name);
            }
        }
        KeyCode::Esc | KeyCode::Left | KeyCode::Char('h') => state.focus = FocusPane::Left,
        KeyCode::Char('r') => services.spawn_refresh_active(state),
        KeyCode::Char('c') => {
            state.modal = ModalState::Input {
                title: "Create EventBridge Bus".into(),
                prompt: "Event bus name:".into(),
                value: String::new(),
                action: InputAction::CreateEbBus,
            };
        }
        KeyCode::Char('d') => {
            if let Some(b) = state.event_buses.get(state.event_bus_idx) {
                state.modal = ModalState::Confirm {
                    title: "Delete EventBridge Bus".into(),
                    body: format!("Delete event bus '{}'?", b.name),
                    action: ConfirmAction::DeleteEbBus {
                        bus_name: b.name.clone(),
                    },
                };
            }
        }
        _ => {}
    }
}

fn open_export_modal(state: &mut AppState) {
    let default_path = state.effective_snapshot_path();
    let lower = default_path.to_ascii_lowercase();
    let mode = if lower.ends_with(".tar.gz") || lower.ends_with(".tgz") {
        ExportMode::FullArchive
    } else {
        ExportMode::StructureYaml
    };
    state.modal = ModalState::ExportSnapshot {
        path: default_path,
        mode,
    };
}

fn open_import_modal(state: &mut AppState) {
    let path = state.effective_snapshot_path();
    let info = AppState::inspect_import_path(&path);
    state.modal = ModalState::ImportSnapshot { path, info };
}

fn open_services_modal(state: &mut AppState) {
    let items = state.build_services_toggle_list();
    state.modal = ModalState::ServicesPicker {
        items,
        cursor: 0,
        error: None,
    };
}

fn run_settings_action(state: &mut AppState, kind: SettingsActionKind, services: &TuiServices) {
    match kind {
        SettingsActionKind::Test => services.spawn_test_connection(state),
        SettingsActionKind::Save => match services.config.save_config(&state.config) {
            Ok(()) => {
                state.settings_dirty = false;
                state.show_toast(ToastKind::Success, "Configuration saved");
                services.spawn_health_check(state);
            }
            Err(err) => state.show_toast(ToastKind::Error, err.to_string()),
        },
        SettingsActionKind::Preset => {
            let preset = state.next_preset();
            state.config.service_name = preset.service_name.to_string();
            state.config.endpoint_url = preset.endpoint_url.to_string();
            state.config.region = preset.region.to_string();
            state.config.use_mock = preset.use_mock;
            state.settings_dirty = true;
            state.show_toast(
                ToastKind::Info,
                format!("Preset: {} (press 's' to save)", preset.name),
            );
        }
        SettingsActionKind::Profiles => {
            let profiles = services.config.list_profiles().unwrap_or_default();
            state.modal = ModalState::ProfileSwitcher {
                profiles,
                selected: 0,
            };
        }
        SettingsActionKind::Theme => {
            state.theme = state.theme.next();
            state.config.theme = state.theme.as_str().to_string();
            let _ = services.config.save_config(&state.config);
            state.show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
        }
        SettingsActionKind::Export => open_export_modal(state),
        SettingsActionKind::Import => open_import_modal(state),
    }
}

fn apply_preset(state: &mut AppState, preset: &crate::adapters::tui::state::ConnectionPreset) {
    state.config.service_name = preset.service_name.to_string();
    state.config.endpoint_url = preset.endpoint_url.to_string();
    state.config.region = preset.region.to_string();
    state.config.use_mock = preset.use_mock;
    state.settings_dirty = true;
    state.show_toast(
        ToastKind::Info,
        format!("Preset: {} (press 's' to save)", preset.name),
    );
}

fn handle_settings_inline_edit(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    match key.code {
        KeyCode::Esc => {
            state.settings_editing = false;
            state.settings_edit_buf.clear();
        }
        KeyCode::Enter => {
            let trimmed = state.settings_edit_buf.trim().to_string();
            match state.settings_idx {
                1 => state.config.service_name = trimmed,
                2 => state.config.endpoint_url = trimmed,
                3 => state.config.region = trimmed,
                4 => state.config.access_key_id = trimmed,
                5 => state.config.secret_access_key = trimmed,
                9 => state.config.snapshot_path = trimmed,
                10 => state.config.aws_profile = trimmed,
                _ => {}
            }
            state.settings_editing = false;
            state.settings_edit_buf.clear();
            state.settings_dirty = false;
            if let Err(err) = services.config.save_config(&state.config) {
                state.show_toast(ToastKind::Error, err.to_string());
            } else {
                state.show_toast(ToastKind::Success, "Setting saved");
                services.spawn_health_check(state);
            }
        }
        _ => {
            apply_text_edit_key(&mut state.settings_edit_buf, key);
        }
    }
}

fn handle_settings_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    let field_count = state.settings_fields().len();
    let action_count = state.settings_quick_actions().len();

    match key.code {
        KeyCode::Left | KeyCode::Char('h') => {
            if state.focus == FocusPane::Left {
                match state.settings_idx {
                    0 => {
                        let preset = state.prev_preset();
                        apply_preset(state, preset);
                    }
                    3 => {
                        state.cycle_region(false);
                        state.show_toast(
                            ToastKind::Info,
                            format!("Region: {} (press 's' to save)", state.config.region),
                        );
                    }
                    6 => {
                        state.config.use_mock = !state.config.use_mock;
                        state.settings_dirty = true;
                        state.show_toast(
                            ToastKind::Info,
                            format!("Mock Mode: {} (press 's' to save)", state.config.use_mock),
                        );
                    }
                    8 => {
                        state.prev_theme();
                        let _ = services.config.save_config(&state.config);
                        state
                            .show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
                    }
                    _ => {}
                }
            } else {
                state.focus = FocusPane::Left;
            }
        }
        KeyCode::Right | KeyCode::Char('l') => {
            if state.focus == FocusPane::Left {
                match state.settings_idx {
                    0 => {
                        let preset = state.next_preset();
                        apply_preset(state, preset);
                    }
                    3 => {
                        state.cycle_region(true);
                        state.show_toast(
                            ToastKind::Info,
                            format!("Region: {} (press 's' to save)", state.config.region),
                        );
                    }
                    6 => {
                        state.config.use_mock = !state.config.use_mock;
                        state.settings_dirty = true;
                        state.show_toast(
                            ToastKind::Info,
                            format!("Mock Mode: {} (press 's' to save)", state.config.use_mock),
                        );
                    }
                    8 => {
                        state.theme = state.theme.next();
                        state.config.theme = state.theme.as_str().to_string();
                        let _ = services.config.save_config(&state.config);
                        state
                            .show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
                    }
                    _ => {
                        state.focus = FocusPane::Right;
                    }
                }
            }
        }
        KeyCode::Down | KeyCode::Char('j') => match state.focus {
            FocusPane::Left => {
                state.settings_idx = (state.settings_idx + 1).min(field_count.saturating_sub(1));
            }
            FocusPane::Right => {
                state.settings_action_idx =
                    (state.settings_action_idx + 1).min(action_count.saturating_sub(1));
            }
        },
        KeyCode::Up | KeyCode::Char('k') => match state.focus {
            FocusPane::Left => state.settings_idx = state.settings_idx.saturating_sub(1),
            FocusPane::Right => {
                state.settings_action_idx = state.settings_action_idx.saturating_sub(1);
            }
        },
        KeyCode::Char('t') => run_settings_action(state, SettingsActionKind::Test, services),
        KeyCode::Char('s') => run_settings_action(state, SettingsActionKind::Save, services),
        KeyCode::Char('P') => run_settings_action(state, SettingsActionKind::Preset, services),
        KeyCode::Char(' ') if state.focus == FocusPane::Left => match state.settings_idx {
            0 => {
                let preset = state.next_preset();
                apply_preset(state, preset);
            }
            3 => {
                state.cycle_region(true);
                state.show_toast(
                    ToastKind::Info,
                    format!("Region: {} (press 's' to save)", state.config.region),
                );
            }
            6 => {
                state.config.use_mock = !state.config.use_mock;
                state.settings_dirty = true;
                state.show_toast(
                    ToastKind::Info,
                    format!("Mock Mode: {} (press 's' to save)", state.config.use_mock),
                );
            }
            7 => open_services_modal(state),
            8 => {
                state.theme = state.theme.next();
                state.config.theme = state.theme.as_str().to_string();
                let _ = services.config.save_config(&state.config);
                state.show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
            }
            _ => {}
        },
        KeyCode::Enter => {
            if state.focus == FocusPane::Right {
                let actions = state.settings_quick_actions();
                if let Some(act) = actions.get(state.settings_action_idx) {
                    run_settings_action(state, act.kind, services);
                }
                return;
            }

            let idx = state.settings_idx;
            match idx {
                0 => {
                    let preset = state.next_preset();
                    apply_preset(state, preset);
                }
                6 => {
                    state.config.use_mock = !state.config.use_mock;
                    state.settings_dirty = true;
                    state.show_toast(
                        ToastKind::Info,
                        format!("Mock Mode: {} (press 's' to save)", state.config.use_mock),
                    );
                }
                7 => {
                    open_services_modal(state);
                }
                8 => {
                    state.theme = state.theme.next();
                    state.config.theme = state.theme.as_str().to_string();
                    let _ = services.config.save_config(&state.config);
                    state.show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
                }
                _ => {
                    let current = match idx {
                        1 => state.config.service_name.clone(),
                        2 => state.config.endpoint_url.clone(),
                        3 => state.config.region.clone(),
                        4 => state.config.access_key_id.clone(),
                        5 => state.config.secret_access_key.clone(),
                        9 => state.effective_snapshot_path(),
                        10 => state.config.aws_profile.clone(),
                        _ => return,
                    };
                    state.settings_editing = true;
                    state.settings_edit_buf = current;
                }
            }
        }
        _ => {}
    }
}

fn handle_modal_key(state: &mut AppState, key: KeyEvent, services: &TuiServices) {
    let modal = std::mem::replace(&mut state.modal, ModalState::None);
    match modal {
        ModalState::Confirm {
            title,
            body,
            action,
        } => match key.code {
            KeyCode::Char('y') | KeyCode::Char('Y') | KeyCode::Enter => {
                execute_confirm_action(state, action, services);
            }
            KeyCode::Char('n') | KeyCode::Char('N') | KeyCode::Esc => {}
            _ => {
                state.modal = ModalState::Confirm {
                    title,
                    body,
                    action,
                };
            }
        },
        ModalState::Input {
            title,
            prompt,
            mut value,
            action,
        } => match key.code {
            KeyCode::Esc => {}
            KeyCode::Enter => {
                execute_input_action(state, value, action, services);
            }
            _ => {
                apply_text_edit_key(&mut value, key);
                state.modal = ModalState::Input {
                    title,
                    prompt,
                    value,
                    action,
                };
            }
        },
        ModalState::ServicesPicker {
            mut items,
            mut cursor,
            mut error,
        } => match key.code {
            KeyCode::Esc => {}
            KeyCode::Down | KeyCode::Char('j') => {
                if !items.is_empty() {
                    cursor = (cursor + 1).min(items.len() - 1);
                }
                state.modal = ModalState::ServicesPicker {
                    items,
                    cursor,
                    error,
                };
            }
            KeyCode::Up | KeyCode::Char('k') => {
                cursor = cursor.saturating_sub(1);
                state.modal = ModalState::ServicesPicker {
                    items,
                    cursor,
                    error,
                };
            }
            KeyCode::Char(' ') => {
                if let Some(item) = items.get_mut(cursor) {
                    item.checked = !item.checked;
                    error = None;
                }
                state.modal = ModalState::ServicesPicker {
                    items,
                    cursor,
                    error,
                };
            }
            KeyCode::Char('a') => {
                let all_checked = items.iter().all(|i| i.checked);
                for item in &mut items {
                    item.checked = !all_checked;
                }
                error = None;
                state.modal = ModalState::ServicesPicker {
                    items,
                    cursor,
                    error,
                };
            }
            KeyCode::Enter => {
                let selected: Vec<String> = items
                    .iter()
                    .filter(|i| i.checked)
                    .map(|i| i.key.to_string())
                    .collect();
                if selected.is_empty() {
                    state.modal = ModalState::ServicesPicker {
                        items,
                        cursor,
                        error: Some("Select at least one AWS service".into()),
                    };
                } else {
                    state.config.enabled_services = normalize_enabled_services(&selected);
                    state.settings_dirty = false;
                    if let Err(err) = services.config.save_config(&state.config) {
                        state.show_toast(ToastKind::Error, err.to_string());
                    } else {
                        state.show_toast(
                            ToastKind::Success,
                            format!("Enabled services: {}", state.format_enabled_services()),
                        );
                        services.spawn_health_check(state);
                    }
                }
            }
            _ => {
                state.modal = ModalState::ServicesPicker {
                    items,
                    cursor,
                    error,
                };
            }
        },
        ModalState::ExportSnapshot { mut path, mut mode } => match key.code {
            KeyCode::Esc => {}
            KeyCode::Tab => {
                mode = match mode {
                    ExportMode::StructureYaml => {
                        if let Some(base) = path.strip_suffix(".yaml") {
                            path = format!("{base}.tar.gz");
                        } else if let Some(base) = path.strip_suffix(".yaml.gz") {
                            path = format!("{base}.tar.gz");
                        }
                        ExportMode::FullArchive
                    }
                    ExportMode::FullArchive => {
                        if let Some(base) = path.strip_suffix(".tar.gz") {
                            path = format!("{base}.yaml");
                        } else if let Some(base) = path.strip_suffix(".tgz") {
                            path = format!("{base}.yaml");
                        }
                        ExportMode::StructureYaml
                    }
                };
                state.modal = ModalState::ExportSnapshot { path, mode };
            }
            KeyCode::Enter => {
                let opts = match mode {
                    ExportMode::StructureYaml => SnapshotExportOptions::structure_only(),
                    ExportMode::FullArchive => SnapshotExportOptions::archive_full(),
                };
                let snap = services.snapshot.clone();
                let tx = services.tx.clone();
                let target = path.trim().to_string();
                state.loading = true;
                tokio::spawn(async move {
                    match snap.export_with_options(&target, opts).await {
                        Ok(stats) => {
                            let _ = tx.send(AppEvent::ActionCompleted {
                                message: format!(
                                    "Snapshot exported to {} ({} buckets, {} queues, {} topics, {} secrets)",
                                    stats.path,
                                    stats.buckets,
                                    stats.queues,
                                    stats.topics,
                                    stats.secrets
                                ),
                                is_error: false,
                                refresh_tab: false,
                            });
                        }
                        Err(err) => {
                            let _ = tx.send(AppEvent::ActionCompleted {
                                message: err.to_string(),
                                is_error: true,
                                refresh_tab: false,
                            });
                        }
                    }
                });
            }
            _ => {
                apply_text_edit_key(&mut path, key);
                state.modal = ModalState::ExportSnapshot { path, mode };
            }
        },
        ModalState::ImportSnapshot { mut path, mut info } => match key.code {
            KeyCode::Esc => {}
            KeyCode::Enter => {
                let target = path.trim().to_string();
                let snap = services.snapshot.clone();
                let tx = services.tx.clone();
                state.loading = true;
                tokio::spawn(async move {
                    match snap.import(&target).await {
                        Ok((_, stats)) => {
                            let _ = tx.send(AppEvent::ActionCompleted {
                                message: format!(
                                    "Imported snapshot ({} buckets, {} queues, {} topics, {} secrets)",
                                    stats.buckets, stats.queues, stats.topics, stats.secrets
                                ),
                                is_error: false,
                                refresh_tab: true,
                            });
                        }
                        Err(err) => {
                            let _ = tx.send(AppEvent::ActionCompleted {
                                message: err.to_string(),
                                is_error: true,
                                refresh_tab: false,
                            });
                        }
                    }
                });
            }
            _ => {
                if apply_text_edit_key(&mut path, key) {
                    info = AppState::inspect_import_path(&path);
                }
                state.modal = ModalState::ImportSnapshot { path, info };
            }
        },
        ModalState::Detail {
            title,
            mut lines,
            mut scroll,
            mut masked,
            raw_secret,
        } => match key.code {
            KeyCode::Esc | KeyCode::Char('q') => {}
            KeyCode::Down | KeyCode::Char('j') => {
                scroll = scroll.saturating_add(1).min(lines.len().saturating_sub(1));
                state.modal = ModalState::Detail {
                    title,
                    lines,
                    scroll,
                    masked,
                    raw_secret,
                };
            }
            KeyCode::Up | KeyCode::Char('k') => {
                scroll = scroll.saturating_sub(1);
                state.modal = ModalState::Detail {
                    title,
                    lines,
                    scroll,
                    masked,
                    raw_secret,
                };
            }
            KeyCode::Char('v') if raw_secret.is_some() => {
                masked = !masked;
                if masked {
                    lines = vec!["••••••••••••••••••••••••••••••".into()];
                } else if let Some(ref secret) = raw_secret {
                    lines = pretty_json_or_raw(secret)
                        .lines()
                        .map(ToString::to_string)
                        .collect();
                }
                state.modal = ModalState::Detail {
                    title,
                    lines,
                    scroll: 0,
                    masked,
                    raw_secret,
                };
            }
            _ => {
                state.modal = ModalState::Detail {
                    title,
                    lines,
                    scroll,
                    masked,
                    raw_secret,
                };
            }
        },
        ModalState::CommandPalette {
            mut query,
            mut selected,
        } => {
            let cmds: Vec<_> = palette_commands()
                .into_iter()
                .filter(|c| {
                    query.trim().is_empty()
                        || c.label
                            .to_ascii_lowercase()
                            .contains(&query.to_ascii_lowercase())
                        || c.category
                            .to_ascii_lowercase()
                            .contains(&query.to_ascii_lowercase())
                })
                .collect();

            match key.code {
                KeyCode::Esc => {}
                KeyCode::Down => {
                    if !cmds.is_empty() {
                        selected = (selected + 1).min(cmds.len() - 1);
                    }
                    state.modal = ModalState::CommandPalette { query, selected };
                }
                KeyCode::Up => {
                    selected = selected.saturating_sub(1);
                    state.modal = ModalState::CommandPalette { query, selected };
                }
                KeyCode::Backspace => {
                    query.pop();
                    state.modal = ModalState::CommandPalette { query, selected: 0 };
                }
                KeyCode::Char(c) => {
                    query.push(c);
                    state.modal = ModalState::CommandPalette { query, selected: 0 };
                }
                KeyCode::Enter => {
                    if let Some(cmd) = cmds.get(selected) {
                        execute_palette_command(state, cmd.id, services);
                    }
                }
                _ => {
                    state.modal = ModalState::CommandPalette { query, selected };
                }
            }
        }
        ModalState::ProfileSwitcher {
            profiles,
            mut selected,
        } => match key.code {
            KeyCode::Esc => {}
            KeyCode::Down | KeyCode::Char('j') => {
                if !profiles.is_empty() {
                    selected = (selected + 1).min(profiles.len() - 1);
                }
                state.modal = ModalState::ProfileSwitcher { profiles, selected };
            }
            KeyCode::Up | KeyCode::Char('k') => {
                selected = selected.saturating_sub(1);
                state.modal = ModalState::ProfileSwitcher { profiles, selected };
            }
            KeyCode::Enter => {
                if let Some(name) = profiles.get(selected) {
                    match services
                        .config
                        .switch_profile(name)
                        .and_then(|()| services.config.get_config())
                    {
                        Ok(cfg) => {
                            state.config = cfg;
                            state.show_toast(
                                ToastKind::Success,
                                format!("Switched to profile '{name}'"),
                            );
                            services.spawn_refresh_active(state);
                            services.spawn_health_check(state);
                        }
                        Err(err) => state.show_toast(ToastKind::Error, err.to_string()),
                    }
                }
            }
            _ => {
                state.modal = ModalState::ProfileSwitcher { profiles, selected };
            }
        },
        ModalState::Help => match key.code {
            KeyCode::Esc | KeyCode::Char('?') | KeyCode::Char('q') => {}
            _ => state.modal = ModalState::Help,
        },
        ModalState::Logs { mut scroll } => match key.code {
            KeyCode::Esc | KeyCode::Char('o') | KeyCode::Char('q') => {}
            KeyCode::Down | KeyCode::Char('j') => {
                scroll = scroll
                    .saturating_add(1)
                    .min(state.logs.len().saturating_sub(1));
                state.modal = ModalState::Logs { scroll };
            }
            KeyCode::Up | KeyCode::Char('k') => {
                scroll = scroll.saturating_sub(1);
                state.modal = ModalState::Logs { scroll };
            }
            _ => state.modal = ModalState::Logs { scroll },
        },
        ModalState::None => {}
    }
}

fn execute_palette_command(state: &mut AppState, id: &str, services: &TuiServices) {
    match id {
        "tab_s3" => switch_tab(state, ActiveTab::S3, services),
        "tab_sqs" => switch_tab(state, ActiveTab::Sqs, services),
        "tab_sns" => switch_tab(state, ActiveTab::Sns, services),
        "tab_secrets" => switch_tab(state, ActiveTab::Secrets, services),
        "tab_cloudwatch" => switch_tab(state, ActiveTab::CloudWatch, services),
        "tab_eventbridge" => switch_tab(state, ActiveTab::EventBridge, services),
        "tab_settings" => switch_tab(state, ActiveTab::Settings, services),
        "test_connection" => services.spawn_test_connection(state),
        "toggle_mock" => {
            state.config.use_mock = !state.config.use_mock;
            let _ = services.config.save_config(&state.config);
            state.show_toast(
                ToastKind::Info,
                format!(
                    "Mock Mode: {}",
                    if state.config.use_mock { "ON" } else { "OFF" }
                ),
            );
            services.spawn_health_check(state);
            services.spawn_refresh_active(state);
        }
        "cycle_theme" => {
            state.theme = state.theme.next();
            state.config.theme = state.theme.as_str().to_string();
            let _ = services.config.save_config(&state.config);
            state.show_toast(ToastKind::Info, format!("Theme: {}", state.theme.label()));
        }
        "profile_switcher" => {
            let profiles = services.config.list_profiles().unwrap_or_default();
            state.modal = ModalState::ProfileSwitcher {
                profiles,
                selected: 0,
            };
        }
        "export_snapshot" => open_export_modal(state),
        "import_snapshot" => open_import_modal(state),
        "refresh" => services.spawn_refresh_active(state),
        "logs" => state.modal = ModalState::Logs { scroll: 0 },
        "help" => state.modal = ModalState::Help,
        _ => {}
    }
}

fn execute_confirm_action(state: &mut AppState, action: ConfirmAction, services: &TuiServices) {
    let cfg = state.config.clone();
    let aws = services.aws.clone();
    let tx = services.tx.clone();
    state.loading = true;

    match action {
        ConfirmAction::DeleteS3Bucket { bucket } => {
            tokio::spawn(async move {
                let res = aws.delete_s3_bucket(&cfg, &bucket).await;
                send_outcome(&tx, res, format!("Deleted bucket '{bucket}'"), true);
            });
        }
        ConfirmAction::DeleteS3Object { bucket, key } => {
            tokio::spawn(async move {
                let res = aws.delete_s3_object(&cfg, &bucket, &key).await;
                send_outcome(&tx, res, format!("Deleted s3://{bucket}/{key}"), true);
            });
        }
        ConfirmAction::PurgeSqsQueue {
            queue_url,
            queue_name,
        } => {
            tokio::spawn(async move {
                let res = aws.purge_sqs_queue(&cfg, &queue_url).await;
                send_outcome(&tx, res, format!("Purged queue '{queue_name}'"), true);
            });
        }
        ConfirmAction::PurgeAllSqsQueues => {
            let urls: Vec<String> = state.queues.iter().map(|q| q.url.clone()).collect();
            let count = urls.len();
            tokio::spawn(async move {
                let res = aws.purge_sqs_queues(&cfg, &urls).await;
                send_outcome(&tx, res, format!("Purged {count} queues"), true);
            });
        }
        ConfirmAction::DeleteSqsQueue {
            queue_url,
            queue_name,
        } => {
            tokio::spawn(async move {
                let res = aws.delete_sqs_queue(&cfg, &queue_url).await;
                send_outcome(&tx, res, format!("Deleted queue '{queue_name}'"), true);
            });
        }
        ConfirmAction::DeleteSnsTopic {
            topic_arn,
            topic_name,
        } => {
            tokio::spawn(async move {
                let res = aws.delete_sns_topic(&cfg, &topic_arn).await;
                send_outcome(&tx, res, format!("Deleted topic '{topic_name}'"), true);
            });
        }
        ConfirmAction::DeleteSnsSubscription { subscription_arn } => {
            tokio::spawn(async move {
                let res = aws.delete_sns_subscription(&cfg, &subscription_arn).await;
                send_outcome(&tx, res, "Deleted subscription".into(), true);
            });
        }
        ConfirmAction::DeleteSecret {
            secret_id,
            secret_name,
        } => {
            tokio::spawn(async move {
                let res = aws.delete_secret(&cfg, &secret_id, 7, false).await;
                send_outcome(&tx, res, format!("Deleted secret '{secret_name}'"), true);
            });
        }
        ConfirmAction::RestoreSecret {
            secret_id,
            secret_name,
        } => {
            tokio::spawn(async move {
                let res = aws.restore_secret(&cfg, &secret_id).await;
                send_outcome(&tx, res, format!("Restored secret '{secret_name}'"), true);
            });
        }
        ConfirmAction::DeleteCwLogGroup { group_name } => {
            tokio::spawn(async move {
                let res = aws.delete_cloudwatch_log_group(&cfg, &group_name).await;
                send_outcome(&tx, res, format!("Deleted log group '{group_name}'"), true);
            });
        }
        ConfirmAction::DeleteEbBus { bus_name } => {
            tokio::spawn(async move {
                let res = aws.delete_eventbridge_bus(&cfg, &bus_name).await;
                send_outcome(&tx, res, format!("Deleted event bus '{bus_name}'"), true);
            });
        }
    }
}

fn execute_input_action(
    state: &mut AppState,
    value: String,
    action: InputAction,
    services: &TuiServices,
) {
    let trimmed = value.trim().to_string();
    let cfg = state.config.clone();
    let aws = services.aws.clone();
    let snap = services.snapshot.clone();
    let tx = services.tx.clone();

    match action {
        InputAction::EditSettingField { field_index } => {
            match field_index {
                0 => state.config.service_name = trimmed,
                1 => state.config.endpoint_url = trimmed,
                2 => state.config.region = trimmed,
                3 => state.config.access_key_id = trimmed,
                4 => state.config.secret_access_key = trimmed,
                6 => state.config.snapshot_path = trimmed,
                8 => state.config.aws_profile = trimmed,
                _ => {}
            }
            state.settings_dirty = false;
            if let Err(err) = services.config.save_config(&state.config) {
                state.show_toast(ToastKind::Error, err.to_string());
            } else {
                state.show_toast(ToastKind::Success, "Setting updated and saved");
                services.spawn_health_check(state);
            }
        }
        InputAction::CreateS3Bucket => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_s3_bucket(&cfg, &trimmed).await;
                send_outcome(&tx, res, format!("Created bucket '{trimmed}'"), true);
            });
        }
        InputAction::CreateS3Folder { bucket } => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_s3_folder(&cfg, &bucket, &trimmed).await;
                send_outcome(&tx, res, format!("Created folder '{trimmed}'"), true);
            });
        }
        InputAction::UploadS3Object { bucket } => {
            if trimmed.is_empty() {
                return;
            }
            let key = std::path::Path::new(&trimmed)
                .file_name()
                .map(|n| n.to_string_lossy().into_owned())
                .unwrap_or_else(|| trimmed.clone());
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.upload_s3_object(&cfg, &bucket, &key, &trimmed).await;
                send_outcome(&tx, res, format!("Uploaded '{key}' to '{bucket}'"), true);
            });
        }
        InputAction::DownloadS3Object { bucket, key } => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.download_s3_object(&cfg, &bucket, &key, &trimmed).await;
                send_outcome(&tx, res, format!("Downloaded to '{trimmed}'"), false);
            });
        }
        InputAction::CreateSqsQueue => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_sqs_queue(&cfg, &trimmed).await.map(|_| ());
                send_outcome(&tx, res, format!("Created queue '{trimmed}'"), true);
            });
        }
        InputAction::SendSqsMessage {
            queue_url,
            queue_name,
        } => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.send_sqs_message(&cfg, &queue_url, &trimmed).await;
                send_outcome(&tx, res, format!("Sent message to '{queue_name}'"), true);
            });
        }
        InputAction::CreateSnsTopic => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_sns_topic(&cfg, &trimmed).await.map(|_| ());
                send_outcome(&tx, res, format!("Created topic '{trimmed}'"), true);
            });
        }
        InputAction::PublishSnsMessage {
            topic_arn,
            topic_name,
        } => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws
                    .publish_sns_message(&cfg, &topic_arn, &trimmed, "", &BTreeMap::new())
                    .await;
                send_outcome(
                    &tx,
                    res,
                    format!("Published event to '{topic_name}'"),
                    false,
                );
            });
        }
        InputAction::CreateSecret => {
            let Some((name, secret_val)) = trimmed.split_once('=') else {
                state.show_toast(ToastKind::Warning, "Expected format: name=value");
                return;
            };
            let name = name.trim().to_string();
            let secret_val = secret_val.trim().to_string();
            state.loading = true;
            tokio::spawn(async move {
                let res = aws
                    .create_secret(&cfg, &name, &secret_val, "")
                    .await
                    .map(|_| ());
                send_outcome(&tx, res, format!("Created secret '{name}'"), true);
            });
        }
        InputAction::UpdateSecret {
            secret_id,
            secret_name,
        } => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws
                    .update_secret_value(&cfg, &secret_id, &trimmed, "")
                    .await
                    .map(|_| ());
                send_outcome(&tx, res, format!("Updated secret '{secret_name}'"), true);
            });
        }
        InputAction::CreateCwLogGroup => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_cloudwatch_log_group(&cfg, &trimmed).await;
                send_outcome(&tx, res, format!("Created log group '{trimmed}'"), true);
            });
        }
        InputAction::CreateEbBus => {
            if trimmed.is_empty() {
                return;
            }
            state.loading = true;
            tokio::spawn(async move {
                let res = aws.create_eventbridge_bus(&cfg, &trimmed).await;
                send_outcome(&tx, res, format!("Created event bus '{trimmed}'"), true);
            });
        }
        InputAction::ExportSnapshot => {
            state.loading = true;
            tokio::spawn(async move {
                match snap.export(&trimmed).await {
                    Ok(path) => {
                        let _ = tx.send(AppEvent::ActionCompleted {
                            message: format!("Snapshot exported to {path}"),
                            is_error: false,
                            refresh_tab: false,
                        });
                    }
                    Err(err) => {
                        let _ = tx.send(AppEvent::ActionCompleted {
                            message: err.to_string(),
                            is_error: true,
                            refresh_tab: false,
                        });
                    }
                }
            });
        }
        InputAction::ImportSnapshot => {
            state.loading = true;
            tokio::spawn(async move {
                match snap.import(&trimmed).await {
                    Ok((_, stats)) => {
                        let _ = tx.send(AppEvent::ActionCompleted {
                            message: format!(
                                "Imported snapshot ({} buckets, {} queues, {} topics, {} secrets)",
                                stats.buckets, stats.queues, stats.topics, stats.secrets
                            ),
                            is_error: false,
                            refresh_tab: true,
                        });
                    }
                    Err(err) => {
                        let _ = tx.send(AppEvent::ActionCompleted {
                            message: err.to_string(),
                            is_error: true,
                            refresh_tab: false,
                        });
                    }
                }
            });
        }
    }
}

fn send_outcome(
    tx: &UnboundedSender<AppEvent>,
    res: Result<(), crate::domain::DomainError>,
    success_msg: String,
    refresh_tab: bool,
) {
    let event = match res {
        Ok(()) => AppEvent::ActionCompleted {
            message: success_msg,
            is_error: false,
            refresh_tab,
        },
        Err(err) => AppEvent::ActionCompleted {
            message: err.to_string(),
            is_error: true,
            refresh_tab: false,
        },
    };
    let _ = tx.send(event);
}

fn copy_to_clipboard(text: &str) {
    if let Ok(mut cb) = arboard::Clipboard::new() {
        let _ = cb.set_text(text.to_string());
    }
}

fn pretty_json_or_raw(raw: &str) -> String {
    let trimmed = raw.trim();
    if (trimmed.starts_with('{') || trimmed.starts_with('['))
        && let Ok(val) = serde_json::from_str::<serde_json::Value>(trimmed)
        && let Ok(pretty) = serde_json::to_string_pretty(&val)
    {
        return pretty;
    }
    raw.to_string()
}

fn apply_text_edit_key(buf: &mut String, key: KeyEvent) -> bool {
    if key.modifiers.contains(KeyModifiers::CONTROL) {
        match key.code {
            KeyCode::Char('u') => {
                if !buf.is_empty() {
                    buf.clear();
                    return true;
                }
                return false;
            }
            KeyCode::Char('w') => {
                let trimmed_len = buf.trim_end().len();
                if trimmed_len == 0 {
                    if !buf.is_empty() {
                        buf.clear();
                        return true;
                    }
                    return false;
                }
                buf.truncate(trimmed_len);
                if let Some(pos) = buf.rfind(|c: char| c.is_whitespace() || c == '/' || c == '-') {
                    buf.truncate(pos);
                } else {
                    buf.clear();
                }
                return true;
            }
            _ => return false,
        }
    }

    match key.code {
        KeyCode::Backspace => buf.pop().is_some(),
        KeyCode::Char(c) => {
            buf.push(c);
            true
        }
        _ => false,
    }
}
