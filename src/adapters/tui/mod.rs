pub mod event;
pub mod state;
pub mod theme;
pub mod update;
pub mod view;

use std::io;
use std::time::Duration;

use crossterm::event::{Event, EventStream};
use crossterm::execute;
use crossterm::terminal::{
    EnterAlternateScreen, LeaveAlternateScreen, disable_raw_mode, enable_raw_mode,
};
use futures::StreamExt;
use ratatui::Terminal;
use ratatui::backend::CrosstermBackend;
use tokio::sync::mpsc;

use crate::adapters::tui::event::AppEvent;
use crate::adapters::tui::state::AppState;
use crate::adapters::tui::update::{TuiServices, handle_event};
use crate::usecase::{AwsUseCase, ConfigUseCase, SnapshotUseCase};

/// Runs the interactive Ratatui dashboard until the user quits.
pub async fn run_tui(
    aws: AwsUseCase,
    config: ConfigUseCase,
    snapshot: SnapshotUseCase,
) -> anyhow::Result<()> {
    let cfg = config.get_config()?;
    let mut state = AppState::new(cfg);
    if let Some(p) = config.config_path() {
        state.config_path = crate::adapters::tui::state::shorten_home_path(&p);
    }
    if let Some(p) = config.subscriptions_path() {
        state.subscriptions_path = crate::adapters::tui::state::shorten_home_path(&p);
    }

    enable_raw_mode()?;
    let mut stdout = io::stdout();
    execute!(stdout, EnterAlternateScreen)?;
    let backend = CrosstermBackend::new(stdout);
    let mut terminal = Terminal::new(backend)?;
    terminal.clear()?;

    let (tx, mut rx) = mpsc::unbounded_channel::<AppEvent>();
    let services = TuiServices {
        aws,
        config,
        snapshot,
        tx: tx.clone(),
    };

    // Initial load + health check
    services.spawn_refresh_active(&mut state);
    services.spawn_health_check(&state);

    // Terminal input reader task
    let input_tx = tx.clone();
    tokio::spawn(async move {
        let mut reader = EventStream::new();
        while let Some(Ok(ev)) = reader.next().await {
            match ev {
                Event::Key(k) if input_tx.send(AppEvent::Key(k)).is_err() => break,
                Event::Resize(w, h) if input_tx.send(AppEvent::Resize(w, h)).is_err() => break,
                _ => {}
            }
        }
    });

    // Periodic UI tick (100ms)
    let tick_tx = tx.clone();
    tokio::spawn(async move {
        let mut interval = tokio::time::interval(Duration::from_millis(100));
        loop {
            interval.tick().await;
            if tick_tx.send(AppEvent::Tick).is_err() {
                break;
            }
        }
    });

    // Periodic health check (30s)
    let health_tx = tx;
    tokio::spawn(async move {
        let mut interval = tokio::time::interval(Duration::from_secs(30));
        interval.tick().await;
        loop {
            interval.tick().await;
            if health_tx.send(AppEvent::HealthTick).is_err() {
                break;
            }
        }
    });

    let run_result: anyhow::Result<()> = loop {
        if state.needs_redraw {
            terminal.draw(|f| view::render(f, &state))?;
            state.needs_redraw = false;
        }
        if state.should_quit {
            break Ok(());
        }
        match rx.recv().await {
            Some(event) => handle_event(&mut state, event, &services),
            None => break Ok(()),
        }
    };

    disable_raw_mode()?;
    execute!(terminal.backend_mut(), LeaveAlternateScreen)?;
    terminal.show_cursor()?;

    run_result
}
