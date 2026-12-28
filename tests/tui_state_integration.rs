use std::sync::Arc;

use crossterm::event::{KeyCode, KeyEvent, KeyModifiers};
use monostack::adapters::aws::{
    ClientCache, CloudWatchAdapter, EventBridgeAdapter, S3Adapter, SecretsAdapter, SnsAdapter,
    SqsAdapter,
};
use monostack::adapters::config::{FileConfigStore, FileSubscriptionStore};
use monostack::adapters::tui::event::AppEvent;
use monostack::adapters::tui::state::{ActiveTab, AppState, ModalState, SortOrder};
use monostack::adapters::tui::theme::ThemeKind;
use monostack::adapters::tui::update::{TuiServices, handle_event};
use monostack::domain::aws::S3Bucket;
use monostack::domain::config::AwsConfig;
use monostack::usecase::{AwsUseCase, ConfigUseCase, SnapshotUseCase};
use tempfile::TempDir;
use tokio::sync::mpsc;

fn key(code: KeyCode) -> AppEvent {
    AppEvent::Key(KeyEvent::new(code, KeyModifiers::NONE))
}

fn ctrl_key(c: char) -> AppEvent {
    AppEvent::Key(KeyEvent::new(KeyCode::Char(c), KeyModifiers::CONTROL))
}

fn build_tui_harness(dir: &TempDir) -> (AppState, TuiServices) {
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
    let (tx, _rx) = mpsc::unbounded_channel();
    let services = TuiServices {
        aws: aws_uc,
        config: cfg_uc,
        snapshot: snap_uc,
        tx,
    };

    let mut state = AppState::new(cfg);
    state.show_splash = false;
    (state, services)
}

#[tokio::test]
async fn tui_mutating_delete_opens_confirmation_modal() {
    let dir = TempDir::new().unwrap();
    let (mut state, services) = build_tui_harness(&dir);
    state.buckets = vec![S3Bucket {
        name: "my-bucket".into(),
    }];

    handle_event(&mut state, key(KeyCode::Char('d')), &services);
    assert!(matches!(state.modal, ModalState::Confirm { .. }));

    // Pressing Esc cancels without deleting
    handle_event(&mut state, key(KeyCode::Esc), &services);
    assert!(matches!(state.modal, ModalState::None));
}

#[tokio::test]
async fn tui_filter_sort_theme_and_palette_work() {
    let dir = TempDir::new().unwrap();
    let (mut state, services) = build_tui_harness(&dir);
    state.buckets = vec![
        S3Bucket {
            name: "zeta".into(),
        },
        S3Bucket {
            name: "alpha".into(),
        },
        S3Bucket {
            name: "beta".into(),
        },
    ];

    // Sort cycles None -> NameAsc -> NameDesc
    handle_event(&mut state, ctrl_key('s'), &services);
    assert_eq!(state.sort_order, SortOrder::NameAsc);
    let sorted: Vec<&str> = state
        .filtered_buckets()
        .iter()
        .map(|b| b.name.as_str())
        .collect();
    assert_eq!(sorted, vec!["alpha", "beta", "zeta"]);

    // Live filter
    handle_event(&mut state, key(KeyCode::Char('/')), &services);
    handle_event(&mut state, key(KeyCode::Char('b')), &services);
    handle_event(&mut state, key(KeyCode::Char('e')), &services);
    handle_event(&mut state, key(KeyCode::Enter), &services);
    let filtered: Vec<&str> = state
        .filtered_buckets()
        .iter()
        .map(|b| b.name.as_str())
        .collect();
    assert_eq!(filtered, vec!["beta"]);

    // Cycle theme
    assert_eq!(state.theme, ThemeKind::Dark);
    handle_event(&mut state, key(KeyCode::Char('T')), &services);
    assert_eq!(state.theme, ThemeKind::Dracula);

    // Command palette opens and navigates to SQS
    handle_event(&mut state, ctrl_key('p'), &services);
    assert!(matches!(state.modal, ModalState::CommandPalette { .. }));
    handle_event(&mut state, key(KeyCode::Esc), &services);
    assert!(matches!(state.modal, ModalState::None));

    // Tab switching
    handle_event(&mut state, key(KeyCode::Char('2')), &services);
    assert_eq!(state.active_tab, ActiveTab::Sqs);
}

#[tokio::test]
async fn tui_settings_services_picker_and_export_modal_work() {
    let dir = TempDir::new().unwrap();
    let (mut state, services) = build_tui_harness(&dir);

    // Switch to Settings tab (tab 5 when 4 services are enabled)
    handle_event(&mut state, key(KeyCode::Char('5')), &services);
    assert_eq!(state.active_tab, ActiveTab::Settings);

    // Navigate down to field 7 (Enabled Services) and open picker
    state.settings_idx = 7;
    handle_event(&mut state, key(KeyCode::Enter), &services);
    assert!(matches!(state.modal, ModalState::ServicesPicker { .. }));

    // Toggle CloudWatch (index 4) on and save
    for _ in 0..4 {
        handle_event(&mut state, key(KeyCode::Down), &services);
    }
    handle_event(&mut state, key(KeyCode::Char(' ')), &services);
    handle_event(&mut state, key(KeyCode::Enter), &services);
    assert!(matches!(state.modal, ModalState::None));
    assert!(
        state
            .config
            .enabled_services
            .iter()
            .any(|s| s == "cloudwatch")
    );

    // Open Export Snapshot modal and toggle mode with Tab
    handle_event(&mut state, key(KeyCode::Char('E')), &services);
    assert!(matches!(state.modal, ModalState::ExportSnapshot { .. }));
    handle_event(&mut state, key(KeyCode::Tab), &services);
    if let ModalState::ExportSnapshot { path, .. } = &state.modal {
        assert!(path.ends_with(".tar.gz"));
    } else {
        panic!("expected ExportSnapshot modal");
    }
}

#[tokio::test]
async fn tui_dynamic_settings_inline_edit_and_cycles_work() {
    let dir = TempDir::new().unwrap();
    let (mut state, services) = build_tui_harness(&dir);

    // Switch to Settings tab
    handle_event(&mut state, key(KeyCode::Char('5')), &services);
    assert_eq!(state.active_tab, ActiveTab::Settings);

    // Field 0: Quick Preset cycles with Right arrow
    state.settings_idx = 0;
    handle_event(&mut state, key(KeyCode::Right), &services);
    assert!(state.settings_dirty);

    // Field 3: Region cycles common AWS regions with Right arrow
    state.settings_idx = 3;
    let initial_region = state.config.region.clone();
    handle_event(&mut state, key(KeyCode::Right), &services);
    assert_ne!(state.config.region, initial_region);

    // Field 1: Service Name edits inline with Enter -> type -> Enter
    state.settings_idx = 1;
    handle_event(&mut state, key(KeyCode::Enter), &services);
    assert!(state.settings_editing);
    handle_event(&mut state, ctrl_key('u'), &services);
    for ch in "CustomStack".chars() {
        handle_event(&mut state, key(KeyCode::Char(ch)), &services);
    }
    handle_event(&mut state, key(KeyCode::Enter), &services);
    assert!(!state.settings_editing);
    assert_eq!(state.config.service_name, "CustomStack");

    // Field 8: Theme cycles live with Right arrow
    state.settings_idx = 8;
    assert_eq!(state.theme, ThemeKind::Dark);
    handle_event(&mut state, key(KeyCode::Right), &services);
    assert_eq!(state.theme, ThemeKind::Dracula);
    handle_event(&mut state, key(KeyCode::Left), &services);
    assert_eq!(state.theme, ThemeKind::Dark);
}

#[tokio::test]
async fn tui_s3_right_pane_delete_targets_loaded_bucket() {
    let dir = TempDir::new().unwrap();
    let (mut state, services) = build_tui_harness(&dir);
    state.buckets = vec![
        S3Bucket {
            name: "bucket-a".into(),
        },
        S3Bucket {
            name: "bucket-b".into(),
        },
    ];
    state.bucket_idx = 1; // cursor on bucket-b
    state.s3_loaded_bucket = "bucket-a".into();
    state.objects = vec![monostack::domain::aws::S3Object {
        key: "file.txt".into(),
        size: 42,
        last_modified: String::new(),
        content_type: String::new(),
        metadata: Default::default(),
    }];
    state.focus = monostack::adapters::tui::state::FocusPane::Right;

    handle_event(&mut state, key(KeyCode::Char('d')), &services);
    match &state.modal {
        ModalState::Confirm {
            action: monostack::adapters::tui::state::ConfirmAction::DeleteS3Object { bucket, key },
            ..
        } => {
            assert_eq!(bucket, "bucket-a");
            assert_eq!(key, "file.txt");
        }
        other => panic!("expected DeleteS3Object confirm modal, got {other:?}"),
    }
}
