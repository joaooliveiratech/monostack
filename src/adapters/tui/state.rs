use std::collections::VecDeque;
use std::time::{Duration, Instant};

use chrono::Local;

use crate::adapters::tui::theme::ThemeKind;
use crate::domain::aws::{
    CloudWatchLogEvent, CloudWatchLogGroup, CloudWatchLogStream, EventBridgeBus, EventBridgeRule,
    S3Bucket, S3Object, S3ObjectVersion, Secret, SecretValue, SecretVersion, SnsSubscription,
    SnsTopic, SqsMessage, SqsQueue,
};
use crate::domain::config::{
    AwsConfig, SERVICE_CLOUDWATCH, SERVICE_EVENTBRIDGE, SERVICE_S3, SERVICE_SECRETS, SERVICE_SNS,
    SERVICE_SQS, normalize_enabled_services, normalize_panel_ratio,
};
use crate::domain::error::ServiceHealth;
use crate::usecase::{SnapshotFileInfo, inspect_snapshot_file};

pub const VERSION: &str = env!("CARGO_PKG_VERSION");
const MAX_LOGS: usize = 300;
const SPLASH_MIN_DURATION: Duration = Duration::from_millis(500);

pub const COMMON_AWS_REGIONS: [&str; 9] = [
    "us-east-1",
    "us-east-2",
    "us-west-1",
    "us-west-2",
    "sa-east-1",
    "eu-west-1",
    "eu-central-1",
    "ap-southeast-1",
    "ap-northeast-1",
];

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ActiveTab {
    S3,
    Sqs,
    Sns,
    Secrets,
    CloudWatch,
    EventBridge,
    Settings,
}

impl ActiveTab {
    pub fn label(&self) -> &'static str {
        match self {
            Self::S3 => "S3",
            Self::Sqs => "SQS",
            Self::Sns => "SNS",
            Self::Secrets => "Secrets",
            Self::CloudWatch => "CloudWatch",
            Self::EventBridge => "EventBridge",
            Self::Settings => "Settings",
        }
    }

    pub fn service_key(&self) -> Option<&'static str> {
        match self {
            Self::S3 => Some(SERVICE_S3),
            Self::Sqs => Some(SERVICE_SQS),
            Self::Sns => Some(SERVICE_SNS),
            Self::Secrets => Some(SERVICE_SECRETS),
            Self::CloudWatch => Some(SERVICE_CLOUDWATCH),
            Self::EventBridge => Some(SERVICE_EVENTBRIDGE),
            Self::Settings => None,
        }
    }

    pub fn from_service_key(key: &str) -> Option<Self> {
        match key {
            SERVICE_S3 => Some(Self::S3),
            SERVICE_SQS => Some(Self::Sqs),
            SERVICE_SNS => Some(Self::Sns),
            SERVICE_SECRETS => Some(Self::Secrets),
            SERVICE_CLOUDWATCH => Some(Self::CloudWatch),
            SERVICE_EVENTBRIDGE => Some(Self::EventBridge),
            _ => None,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FocusPane {
    Left,
    Right,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ToastKind {
    Info,
    Success,
    Warning,
    Error,
}

#[derive(Debug, Clone)]
pub struct Toast {
    pub message: String,
    pub kind: ToastKind,
    pub expires_at: Instant,
}

#[derive(Debug, Clone)]
pub struct LogEntry {
    pub timestamp: String,
    pub level: &'static str,
    pub message: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SortOrder {
    None,
    NameAsc,
    NameDesc,
}

impl SortOrder {
    pub fn next(&self) -> Self {
        match self {
            Self::None => Self::NameAsc,
            Self::NameAsc => Self::NameDesc,
            Self::NameDesc => Self::None,
        }
    }

    pub fn badge(&self) -> &'static str {
        match self {
            Self::None => "",
            Self::NameAsc => " ↑",
            Self::NameDesc => " ↓",
        }
    }
}

/// Every mutating action requires explicit user confirmation before running.
#[derive(Debug, Clone)]
pub enum ConfirmAction {
    DeleteS3Bucket {
        bucket: String,
    },
    DeleteS3Object {
        bucket: String,
        key: String,
    },
    PurgeSqsQueue {
        queue_url: String,
        queue_name: String,
    },
    PurgeAllSqsQueues,
    DeleteSqsQueue {
        queue_url: String,
        queue_name: String,
    },
    DeleteSnsTopic {
        topic_arn: String,
        topic_name: String,
    },
    DeleteSnsSubscription {
        subscription_arn: String,
    },
    DeleteSecret {
        secret_id: String,
        secret_name: String,
    },
    RestoreSecret {
        secret_id: String,
        secret_name: String,
    },
    DeleteCwLogGroup {
        group_name: String,
    },
    DeleteEbBus {
        bus_name: String,
    },
}

#[derive(Debug, Clone)]
pub enum InputAction {
    CreateS3Bucket,
    CreateS3Folder {
        bucket: String,
    },
    UploadS3Object {
        bucket: String,
    },
    DownloadS3Object {
        bucket: String,
        key: String,
    },
    CreateSqsQueue,
    SendSqsMessage {
        queue_url: String,
        queue_name: String,
    },
    CreateSnsTopic,
    PublishSnsMessage {
        topic_arn: String,
        topic_name: String,
    },
    CreateSecret,
    UpdateSecret {
        secret_id: String,
        secret_name: String,
    },
    CreateCwLogGroup,
    CreateEbBus,
    ExportSnapshot,
    ImportSnapshot,
    EditSettingField {
        field_index: usize,
    },
}

#[derive(Debug, Clone)]
pub struct ServiceToggleItem {
    pub key: &'static str,
    pub name: &'static str,
    pub description: &'static str,
    pub checked: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ExportMode {
    StructureYaml,
    FullArchive,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SettingsActionKind {
    Test,
    Save,
    Preset,
    Profiles,
    Theme,
    Export,
    Import,
}

#[derive(Debug, Clone)]
pub struct SettingsQuickAction {
    pub kind: SettingsActionKind,
    pub key: &'static str,
    pub label: &'static str,
    pub hint: String,
}

#[derive(Debug, Clone)]
pub struct ConnectionPreset {
    pub name: &'static str,
    pub service_name: &'static str,
    pub endpoint_url: &'static str,
    pub region: &'static str,
    pub use_mock: bool,
}

pub const CONNECTION_PRESETS: [ConnectionPreset; 4] = [
    ConnectionPreset {
        name: "MiniStack (local)",
        service_name: "MiniStack",
        endpoint_url: "http://localhost:4566",
        region: "us-east-1",
        use_mock: false,
    },
    ConnectionPreset {
        name: "LocalStack (local)",
        service_name: "LocalStack",
        endpoint_url: "http://localhost:4566",
        region: "us-east-1",
        use_mock: false,
    },
    ConnectionPreset {
        name: "AWS Cloud",
        service_name: "AWS",
        endpoint_url: "",
        region: "us-east-1",
        use_mock: false,
    },
    ConnectionPreset {
        name: "Mock (offline)",
        service_name: "Mock",
        endpoint_url: "",
        region: "us-east-1",
        use_mock: true,
    },
];

#[derive(Debug, Clone)]
pub enum ModalState {
    None,
    Confirm {
        title: String,
        body: String,
        action: ConfirmAction,
    },
    Input {
        title: String,
        prompt: String,
        value: String,
        action: InputAction,
    },
    ServicesPicker {
        items: Vec<ServiceToggleItem>,
        cursor: usize,
        error: Option<String>,
    },
    ExportSnapshot {
        path: String,
        mode: ExportMode,
    },
    ImportSnapshot {
        path: String,
        info: SnapshotFileInfo,
    },
    Detail {
        title: String,
        lines: Vec<String>,
        scroll: usize,
        masked: bool,
        raw_secret: Option<String>,
    },
    CommandPalette {
        query: String,
        selected: usize,
    },
    ProfileSwitcher {
        profiles: Vec<String>,
        selected: usize,
    },
    Help,
    Logs {
        scroll: usize,
    },
}

#[derive(Debug, Clone)]
pub struct PaletteCommand {
    pub category: &'static str,
    pub label: &'static str,
    pub shortcut: &'static str,
    pub id: &'static str,
}

pub fn palette_commands() -> Vec<PaletteCommand> {
    vec![
        PaletteCommand {
            category: "Navigation",
            label: "Go to S3 Explorer",
            shortcut: "1",
            id: "tab_s3",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to SQS Queues",
            shortcut: "2",
            id: "tab_sqs",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to SNS Topics",
            shortcut: "3",
            id: "tab_sns",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to Secrets Manager",
            shortcut: "4",
            id: "tab_secrets",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to CloudWatch Logs",
            shortcut: "5",
            id: "tab_cloudwatch",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to EventBridge",
            shortcut: "6",
            id: "tab_eventbridge",
        },
        PaletteCommand {
            category: "Navigation",
            label: "Go to Settings",
            shortcut: "S",
            id: "tab_settings",
        },
        PaletteCommand {
            category: "Connection",
            label: "Test AWS Connection",
            shortcut: "t",
            id: "test_connection",
        },
        PaletteCommand {
            category: "Connection",
            label: "Toggle Mock Mode",
            shortcut: "M",
            id: "toggle_mock",
        },
        PaletteCommand {
            category: "Appearance",
            label: "Cycle Theme",
            shortcut: "T",
            id: "cycle_theme",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Switch AWS Profile",
            shortcut: "p",
            id: "profile_switcher",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Export Snapshot",
            shortcut: "E",
            id: "export_snapshot",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Import Snapshot",
            shortcut: "L",
            id: "import_snapshot",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Refresh Active Service",
            shortcut: "r",
            id: "refresh",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Open Command Logs",
            shortcut: "o",
            id: "logs",
        },
        PaletteCommand {
            category: "Workspace",
            label: "Show Shortcuts Help",
            shortcut: "?",
            id: "help",
        },
    ]
}

pub struct AppState {
    pub config: AwsConfig,
    pub theme: ThemeKind,
    pub active_tab: ActiveTab,
    pub focus: FocusPane,
    pub should_quit: bool,

    // Splash & Health
    pub show_splash: bool,
    pub splash_ready: bool,
    pub splash_started_at: Instant,
    pub splash_frame: usize,
    pub health_checked: bool,
    pub health: ServiceHealth,

    // Filter & Sort
    pub filtering: bool,
    pub filter_query: String,
    pub sort_order: SortOrder,

    // S3
    pub buckets: Vec<S3Bucket>,
    pub bucket_idx: usize,
    pub objects: Vec<S3Object>,
    pub object_idx: usize,
    pub s3_loaded_bucket: String,
    pub s3_versions: Vec<S3ObjectVersion>,

    // SQS
    pub queues: Vec<SqsQueue>,
    pub queue_idx: usize,
    pub peeked_messages: Vec<SqsMessage>,

    // SNS
    pub topics: Vec<SnsTopic>,
    pub topic_idx: usize,
    pub subscriptions: Vec<SnsSubscription>,
    pub all_subscriptions: Vec<SnsSubscription>,
    pub sub_idx: usize,

    // Secrets
    pub secrets: Vec<Secret>,
    pub secret_idx: usize,
    pub secret_versions: Vec<SecretVersion>,
    pub secret_version_idx: usize,
    pub secret_value: Option<SecretValue>,

    // CloudWatch
    pub log_groups: Vec<CloudWatchLogGroup>,
    pub log_group_idx: usize,
    pub log_streams: Vec<CloudWatchLogStream>,
    pub log_stream_idx: usize,
    pub log_events: Vec<CloudWatchLogEvent>,

    // EventBridge
    pub event_buses: Vec<EventBridgeBus>,
    pub event_bus_idx: usize,
    pub event_rules: Vec<EventBridgeRule>,
    pub event_rule_idx: usize,

    // Settings
    pub settings_idx: usize,
    pub settings_action_idx: usize,
    pub settings_dirty: bool,
    pub settings_editing: bool,
    pub settings_edit_buf: String,
    pub last_conn_latency_ms: Option<u128>,
    pub last_conn_error: Option<String>,
    pub config_path: String,
    pub subscriptions_path: String,

    // Overlays, Toasts, Logs
    pub modal: ModalState,
    pub toast: Option<Toast>,
    pub logs: VecDeque<LogEntry>,
    pub loading: bool,
    pub needs_redraw: bool,
}

impl AppState {
    pub fn new(config: AwsConfig) -> Self {
        let theme = ThemeKind::from_name(&config.theme);
        let enabled = normalize_enabled_services(&config.enabled_services);
        let first_tab = enabled
            .first()
            .and_then(|s| ActiveTab::from_service_key(s))
            .unwrap_or(ActiveTab::S3);

        Self {
            config,
            theme,
            active_tab: first_tab,
            focus: FocusPane::Left,
            should_quit: false,
            show_splash: true,
            splash_ready: false,
            splash_started_at: Instant::now(),
            splash_frame: 0,
            health_checked: false,
            health: ServiceHealth::default(),
            filtering: false,
            filter_query: String::new(),
            sort_order: SortOrder::None,
            buckets: Vec::new(),
            bucket_idx: 0,
            objects: Vec::new(),
            object_idx: 0,
            s3_loaded_bucket: String::new(),
            s3_versions: Vec::new(),
            queues: Vec::new(),
            queue_idx: 0,
            peeked_messages: Vec::new(),
            topics: Vec::new(),
            topic_idx: 0,
            subscriptions: Vec::new(),
            all_subscriptions: Vec::new(),
            sub_idx: 0,
            secrets: Vec::new(),
            secret_idx: 0,
            secret_versions: Vec::new(),
            secret_version_idx: 0,
            secret_value: None,
            log_groups: Vec::new(),
            log_group_idx: 0,
            log_streams: Vec::new(),
            log_stream_idx: 0,
            log_events: Vec::new(),
            event_buses: Vec::new(),
            event_bus_idx: 0,
            event_rules: Vec::new(),
            event_rule_idx: 0,
            settings_idx: 0,
            settings_action_idx: 0,
            settings_dirty: false,
            settings_editing: false,
            settings_edit_buf: String::new(),
            last_conn_latency_ms: None,
            last_conn_error: None,
            config_path: "~/.config/monostack/config.json".into(),
            subscriptions_path: "~/.config/monostack/subscriptions.json".into(),
            modal: ModalState::None,
            toast: None,
            logs: VecDeque::with_capacity(MAX_LOGS),
            loading: false,
            needs_redraw: true,
        }
    }

    pub fn visible_tabs(&self) -> Vec<ActiveTab> {
        let mut tabs: Vec<ActiveTab> = normalize_enabled_services(&self.config.enabled_services)
            .iter()
            .filter_map(|s| ActiveTab::from_service_key(s))
            .collect();
        tabs.push(ActiveTab::Settings);
        tabs
    }

    pub fn current_panel_ratio(&self) -> f64 {
        if let Some(key) = self.active_tab.service_key()
            && let Some(ratio) = self.config.panel_ratios.get(key)
        {
            return normalize_panel_ratio(*ratio);
        }
        normalize_panel_ratio(self.config.left_panel_ratio)
    }

    pub fn adjust_panel_ratio(&mut self, delta: f64) {
        let next = (self.current_panel_ratio() + delta).clamp(0.20, 0.80);
        if let Some(key) = self.active_tab.service_key() {
            self.config.panel_ratios.insert(key.to_string(), next);
        } else {
            self.config.left_panel_ratio = next;
        }
    }

    pub fn push_log(&mut self, level: &'static str, message: impl Into<String>) {
        if self.logs.len() >= MAX_LOGS {
            self.logs.pop_front();
        }
        self.logs.push_back(LogEntry {
            timestamp: Local::now().format("%H:%M:%S").to_string(),
            level,
            message: message.into(),
        });
    }

    pub fn show_toast(&mut self, kind: ToastKind, message: impl Into<String>) {
        let msg = message.into();
        let level = match kind {
            ToastKind::Error => "ERROR",
            ToastKind::Warning => "WARN",
            ToastKind::Success => "OK",
            ToastKind::Info => "INFO",
        };
        self.push_log(level, msg.clone());
        self.toast = Some(Toast {
            message: msg,
            kind,
            expires_at: Instant::now() + Duration::from_secs(4),
        });
    }

    pub fn clear_expired_toast(&mut self) {
        if let Some(toast) = &self.toast
            && Instant::now() >= toast.expires_at
        {
            self.toast = None;
        }
    }

    pub fn mark_splash_ready(&mut self) {
        self.splash_ready = true;
        self.maybe_hide_splash();
    }

    pub fn maybe_hide_splash(&mut self) {
        if self.show_splash
            && self.splash_ready
            && self.splash_started_at.elapsed() >= SPLASH_MIN_DURATION
        {
            self.show_splash = false;
        }
    }

    pub fn filtered_buckets(&self) -> Vec<&S3Bucket> {
        let mut items: Vec<&S3Bucket> = self
            .buckets
            .iter()
            .filter(|b| matches_filter(&b.name, &self.filter_query))
            .collect();
        apply_sort(&mut items, self.sort_order, |b| b.name.as_str());
        items
    }

    pub fn filtered_objects(&self) -> Vec<&S3Object> {
        let mut items: Vec<&S3Object> = self
            .objects
            .iter()
            .filter(|o| matches_filter(&o.key, &self.filter_query))
            .collect();
        apply_sort(&mut items, self.sort_order, |o| o.key.as_str());
        items
    }

    pub fn filtered_queues(&self) -> Vec<&SqsQueue> {
        let mut items: Vec<&SqsQueue> = self
            .queues
            .iter()
            .filter(|q| matches_filter(&q.name, &self.filter_query))
            .collect();
        apply_sort(&mut items, self.sort_order, |q| q.name.as_str());
        items
    }

    pub fn filtered_topics(&self) -> Vec<&SnsTopic> {
        let mut items: Vec<&SnsTopic> = self
            .topics
            .iter()
            .filter(|t| matches_filter(&t.name, &self.filter_query))
            .collect();
        apply_sort(&mut items, self.sort_order, |t| t.name.as_str());
        items
    }

    pub fn filtered_secrets(&self) -> Vec<&Secret> {
        let mut items: Vec<&Secret> = self
            .secrets
            .iter()
            .filter(|s| matches_filter(&s.name, &self.filter_query))
            .collect();
        apply_sort(&mut items, self.sort_order, |s| s.name.as_str());
        items
    }

    pub fn queue_incoming_routes(&self, queue_arn: &str) -> Vec<&SnsSubscription> {
        self.all_subscriptions
            .iter()
            .filter(|sub| sub.endpoint == queue_arn)
            .collect()
    }

    pub fn selected_arn(&self) -> Option<String> {
        match self.active_tab {
            ActiveTab::S3 => self
                .filtered_buckets()
                .get(self.bucket_idx)
                .map(|b| format!("arn:aws:s3:::{}", b.name)),
            ActiveTab::Sqs => self
                .filtered_queues()
                .get(self.queue_idx)
                .map(|q| q.arn.clone()),
            ActiveTab::Sns => self
                .filtered_topics()
                .get(self.topic_idx)
                .map(|t| t.arn.clone()),
            ActiveTab::Secrets => self
                .filtered_secrets()
                .get(self.secret_idx)
                .map(|s| s.arn.clone()),
            ActiveTab::CloudWatch => self
                .log_groups
                .get(self.log_group_idx)
                .map(|g| g.arn.clone()),
            ActiveTab::EventBridge => self
                .event_buses
                .get(self.event_bus_idx)
                .map(|b| b.arn.clone()),
            ActiveTab::Settings => None,
        }
    }

    pub fn settings_fields(&self) -> Vec<(&'static str, String)> {
        vec![
            ("Quick Preset", self.current_preset_label().to_string()),
            ("Service Name", self.config.service_name.clone()),
            ("Endpoint URL", self.config.endpoint_url.clone()),
            ("Region", self.config.region.clone()),
            ("Access Key ID", self.config.access_key_id.clone()),
            (
                "Secret Key",
                if self.config.secret_access_key.is_empty() {
                    String::new()
                } else {
                    "•".repeat(self.config.secret_access_key.len().min(16))
                },
            ),
            (
                "Mock Mode",
                if self.config.use_mock {
                    "ON".into()
                } else {
                    "OFF".into()
                },
            ),
            ("Enabled Services", self.format_enabled_services()),
            ("Theme", self.theme.label().to_string()),
            (
                "Snapshot Path",
                shorten_home_path(&self.effective_snapshot_path()),
            ),
            ("AWS Profile", self.config.aws_profile.clone()),
        ]
    }

    pub fn current_preset_index(&self) -> Option<usize> {
        CONNECTION_PRESETS.iter().position(|p| {
            self.config
                .service_name
                .eq_ignore_ascii_case(p.service_name)
                && self
                    .config
                    .endpoint_url
                    .eq_ignore_ascii_case(p.endpoint_url)
                && self.config.use_mock == p.use_mock
        })
    }

    pub fn current_preset_label(&self) -> &'static str {
        match self.current_preset_index() {
            Some(i) => CONNECTION_PRESETS[i].service_name,
            None => "Custom",
        }
    }

    pub fn inspect_import_path(path: &str) -> SnapshotFileInfo {
        inspect_snapshot_file(path)
    }

    pub fn prev_preset(&self) -> &'static ConnectionPreset {
        let prev_idx = match self.current_preset_index() {
            Some(0) | None => CONNECTION_PRESETS.len() - 1,
            Some(i) => i - 1,
        };
        &CONNECTION_PRESETS[prev_idx]
    }

    pub fn cycle_region(&mut self, forward: bool) {
        let idx = COMMON_AWS_REGIONS
            .iter()
            .position(|r| r.eq_ignore_ascii_case(self.config.region.trim()));
        let next_idx = match (idx, forward) {
            (Some(i), true) => (i + 1) % COMMON_AWS_REGIONS.len(),
            (Some(0), false) => COMMON_AWS_REGIONS.len() - 1,
            (Some(i), false) => i - 1,
            (None, true) => 0,
            (None, false) => COMMON_AWS_REGIONS.len() - 1,
        };
        self.config.region = COMMON_AWS_REGIONS[next_idx].to_string();
        self.settings_dirty = true;
    }

    pub fn prev_theme(&mut self) {
        let idx = ThemeKind::ALL
            .iter()
            .position(|t| *t == self.theme)
            .unwrap_or(0);
        let prev_idx = if idx == 0 {
            ThemeKind::ALL.len() - 1
        } else {
            idx - 1
        };
        self.theme = ThemeKind::ALL[prev_idx];
        self.config.theme = self.theme.as_str().to_string();
    }

    pub fn format_enabled_services(&self) -> String {
        normalize_enabled_services(&self.config.enabled_services)
            .into_iter()
            .map(|s| match s.as_str() {
                SERVICE_S3 => "S3",
                SERVICE_SQS => "SQS",
                SERVICE_SNS => "SNS",
                SERVICE_SECRETS => "Secrets",
                SERVICE_CLOUDWATCH => "CloudWatch",
                SERVICE_EVENTBRIDGE => "EventBridge",
                _ => "Other",
            })
            .collect::<Vec<_>>()
            .join(", ")
    }

    pub fn build_services_toggle_list(&self) -> Vec<ServiceToggleItem> {
        let enabled = normalize_enabled_services(&self.config.enabled_services);
        let is_on = |k: &str| enabled.iter().any(|e| e == k);
        vec![
            ServiceToggleItem {
                key: SERVICE_S3,
                name: "S3",
                description: "Buckets & Objects Explorer",
                checked: is_on(SERVICE_S3),
            },
            ServiceToggleItem {
                key: SERVICE_SQS,
                name: "SQS",
                description: "Queues, Peek & Redrive",
                checked: is_on(SERVICE_SQS),
            },
            ServiceToggleItem {
                key: SERVICE_SNS,
                name: "SNS",
                description: "Topics & Subscriptions",
                checked: is_on(SERVICE_SNS),
            },
            ServiceToggleItem {
                key: SERVICE_SECRETS,
                name: "Secrets",
                description: "Secrets Manager & Versions",
                checked: is_on(SERVICE_SECRETS),
            },
            ServiceToggleItem {
                key: SERVICE_CLOUDWATCH,
                name: "CloudWatch",
                description: "Log Groups & Streams",
                checked: is_on(SERVICE_CLOUDWATCH),
            },
            ServiceToggleItem {
                key: SERVICE_EVENTBRIDGE,
                name: "EventBridge",
                description: "Event Buses & Rules",
                checked: is_on(SERVICE_EVENTBRIDGE),
            },
        ]
    }

    pub fn active_profile_label(&self) -> &str {
        if self.config.active_profile.trim().is_empty() {
            "default"
        } else {
            &self.config.active_profile
        }
    }

    pub fn effective_snapshot_path(&self) -> String {
        if self.config.snapshot_path.trim().is_empty() {
            crate::usecase::default_snapshot_path()
        } else {
            self.config.snapshot_path.clone()
        }
    }

    pub fn next_preset(&self) -> &'static ConnectionPreset {
        let current_idx = CONNECTION_PRESETS.iter().position(|p| {
            self.config
                .service_name
                .eq_ignore_ascii_case(p.service_name)
                && self
                    .config
                    .endpoint_url
                    .eq_ignore_ascii_case(p.endpoint_url)
                && self.config.use_mock == p.use_mock
        });
        let next_idx = match current_idx {
            Some(i) => (i + 1) % CONNECTION_PRESETS.len(),
            None => 0,
        };
        &CONNECTION_PRESETS[next_idx]
    }

    pub fn settings_quick_actions(&self) -> Vec<SettingsQuickAction> {
        let save_hint = if self.settings_dirty {
            "unsaved changes"
        } else {
            "up to date"
        };
        vec![
            SettingsQuickAction {
                kind: SettingsActionKind::Test,
                key: "t",
                label: "Test connection",
                hint: "probe endpoint".into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Save,
                key: "s",
                label: "Save settings",
                hint: save_hint.into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Preset,
                key: "P",
                label: "Cycle preset",
                hint: self.next_preset().service_name.into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Profiles,
                key: "p",
                label: "Manage profiles",
                hint: self.active_profile_label().into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Theme,
                key: "T",
                label: "Switch theme",
                hint: self.theme.label().into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Export,
                key: "E",
                label: "Export snapshot",
                hint: "YAML / .tar.gz".into(),
            },
            SettingsQuickAction {
                kind: SettingsActionKind::Import,
                key: "L",
                label: "Load snapshot",
                hint: "YAML / .tar.gz".into(),
            },
        ]
    }
}

pub fn shorten_home_path(path: &str) -> String {
    let trimmed = path.trim();
    if trimmed.is_empty() {
        return String::new();
    }
    if let Some(home) = dirs::home_dir() {
        let home_str = home.to_string_lossy();
        if let Some(rest) = trimmed.strip_prefix(home_str.as_ref()) {
            return format!("~{rest}");
        }
    }
    trimmed.to_string()
}

fn matches_filter(text: &str, query: &str) -> bool {
    let q = query.trim();
    if q.is_empty() {
        return true;
    }
    text.to_ascii_lowercase().contains(&q.to_ascii_lowercase())
}

fn apply_sort<T, F>(items: &mut [&T], order: SortOrder, key_fn: F)
where
    F: Fn(&T) -> &str,
{
    match order {
        SortOrder::None => {}
        SortOrder::NameAsc => items.sort_by(|a, b| key_fn(a).cmp(key_fn(b))),
        SortOrder::NameDesc => items.sort_by(|a, b| key_fn(b).cmp(key_fn(a))),
    }
}
