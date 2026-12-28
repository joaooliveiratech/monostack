use ratatui::Frame;
use ratatui::layout::{Alignment, Constraint, Direction, Layout, Margin, Rect};
use ratatui::style::{Color, Modifier, Style};
use ratatui::text::{Line, Span};
use ratatui::widgets::{
    Block, BorderType, Borders, Clear, List, ListItem, ListState, Paragraph, Scrollbar,
    ScrollbarOrientation, ScrollbarState, Wrap,
};
use unicode_width::UnicodeWidthStr;

use crate::adapters::aws::is_local_endpoint;
use crate::adapters::tui::state::{
    ActiveTab, AppState, CONNECTION_PRESETS, ExportMode, FocusPane, ModalState, SettingsActionKind,
    ToastKind, VERSION, palette_commands, shorten_home_path,
};
use crate::adapters::tui::theme::ThemePalette;
use crate::domain::config::{
    SERVICE_CLOUDWATCH, SERVICE_EVENTBRIDGE, SERVICE_S3, SERVICE_SECRETS, SERVICE_SNS, SERVICE_SQS,
    normalize_enabled_services,
};

const SPINNER_FRAMES: [&str; 10] = ["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"];

pub fn render(frame: &mut Frame, state: &AppState) {
    let palette = state.theme.palette();
    let area = frame.area();

    // Paint background
    frame.render_widget(
        Block::default().style(Style::default().bg(palette.bg).fg(palette.fg)),
        area,
    );

    if state.show_splash {
        render_splash(frame, state, &palette, area);
        return;
    }

    let root = Layout::default()
        .direction(Direction::Vertical)
        .constraints([
            Constraint::Length(3), // Header & tabs
            Constraint::Min(6),    // Main content
            Constraint::Length(1), // Contextual footer
        ])
        .split(area);

    render_header(frame, state, &palette, root[0]);
    render_body(frame, state, &palette, root[1]);
    render_footer(frame, state, &palette, root[2]);

    if !matches!(state.modal, ModalState::None) {
        render_modal(frame, state, &palette, area);
    }

    if let Some(toast) = &state.toast {
        render_toast(frame, toast.kind, &toast.message, &palette, area);
    }
}

fn render_splash(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    let frame_ch = SPINNER_FRAMES[state.splash_frame % SPINNER_FRAMES.len()];
    let bar_width = 22usize;
    let filled = (state.splash_frame * 2) % (bar_width + 1);
    let bar = format!("{}{}", "━".repeat(filled), "─".repeat(bar_width - filled));

    let lines = vec![
        Line::from(vec![
            Span::styled(
                "◈ ",
                Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
            ),
            Span::styled(
                "Mono",
                Style::default().fg(p.mono).add_modifier(Modifier::BOLD),
            ),
            Span::styled(
                "Stack",
                Style::default().fg(p.stack).add_modifier(Modifier::BOLD),
            ),
        ]),
        Line::from(Span::styled(
            "terminal aws control deck",
            Style::default().fg(p.subtle),
        )),
        Line::from(""),
        Line::from(Span::styled(
            bar,
            Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
        )),
        Line::from(""),
        Line::from(Span::styled(
            format!("{frame_ch} connecting to services…"),
            Style::default().fg(p.accent),
        )),
        Line::from(""),
        Line::from(Span::styled(
            format!("v{VERSION}"),
            Style::default().fg(p.subtle),
        )),
    ];

    let box_area = centered_rect(46, 12, area);
    let block = Block::default()
        .borders(Borders::ALL)
        .border_type(BorderType::Rounded)
        .border_style(Style::default().fg(p.border))
        .style(Style::default().bg(p.surface).fg(p.fg));
    let inner = block.inner(box_area);
    frame.render_widget(block, box_area);
    frame.render_widget(Paragraph::new(lines).alignment(Alignment::Center), inner);
}

fn tab_icon(tab: ActiveTab) -> &'static str {
    match tab {
        ActiveTab::S3 => "▣",
        ActiveTab::Sqs => "⇄",
        ActiveTab::Sns => "◎",
        ActiveTab::Secrets => "⚿",
        ActiveTab::CloudWatch => "▤",
        ActiveTab::EventBridge => "❖",
        ActiveTab::Settings => "⚙",
    }
}

fn render_header(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    let block = Block::default()
        .borders(Borders::ALL)
        .border_type(BorderType::Rounded)
        .border_style(Style::default().fg(p.border))
        .style(Style::default().bg(p.surface).fg(p.fg));

    let inner = block.inner(area);
    frame.render_widget(block, area);

    // Build right-side context strip first so we know how much space to reserve.
    let endpoint_label = if state.config.use_mock {
        "MOCK".to_string()
    } else if !state.config.endpoint_url.trim().is_empty() {
        state
            .config
            .endpoint_url
            .trim()
            .trim_start_matches("http://")
            .trim_start_matches("https://")
            .to_string()
    } else {
        format!("AWS {}", state.config.region)
    };

    let spinner_span = if state.loading {
        let ch = SPINNER_FRAMES[state.splash_frame % SPINNER_FRAMES.len()];
        Some(Span::styled(
            format!("{ch} "),
            Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
        ))
    } else {
        None
    };

    let profile = state.active_profile_label();
    let theme_label = state.theme.label();

    let mut right_spans: Vec<Span> = Vec::new();
    if let Some(sp) = spinner_span {
        right_spans.push(sp);
    }
    if state.config.use_mock {
        right_spans.push(Span::styled(
            " MOCK ",
            Style::default()
                .bg(p.raised)
                .fg(p.warning)
                .add_modifier(Modifier::BOLD),
        ));
    } else {
        right_spans.push(Span::styled(
            format!(" {profile} "),
            Style::default().bg(p.raised).fg(p.fg),
        ));
        right_spans.push(Span::styled(" · ", Style::default().fg(p.border)));
        right_spans.push(Span::styled(
            endpoint_label.clone(),
            Style::default().fg(p.cyan),
        ));
    }
    if inner.width >= 105 {
        right_spans.push(Span::styled(" · ", Style::default().fg(p.border)));
        right_spans.push(Span::styled(
            format!("{theme_label} "),
            Style::default().fg(p.subtle),
        ));
    } else {
        right_spans.push(Span::raw(" "));
    }

    let right_width: usize = right_spans.iter().map(|s| s.content.width()).sum();
    let right_col_w = (right_width as u16).min(inner.width / 2);

    let cols = Layout::default()
        .direction(Direction::Horizontal)
        .constraints([Constraint::Min(20), Constraint::Length(right_col_w)])
        .split(inner);

    // Left: Brand + Tabs
    let mut left_spans = vec![
        Span::styled(
            " ◈ ",
            Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
        ),
        Span::styled(
            "Mono",
            Style::default().fg(p.mono).add_modifier(Modifier::BOLD),
        ),
        Span::styled(
            "Stack ",
            Style::default().fg(p.stack).add_modifier(Modifier::BOLD),
        ),
        Span::styled("│ ", Style::default().fg(p.border)),
    ];

    for (i, tab) in state.visible_tabs().into_iter().enumerate() {
        let is_active = tab == state.active_tab;
        let dot = if let Some(svc) = tab.service_key() {
            if !state.health_checked {
                Span::styled("○", Style::default().fg(p.subtle))
            } else if state.health.is_up(svc) {
                Span::styled("●", Style::default().fg(p.success))
            } else {
                Span::styled("●", Style::default().fg(p.error))
            }
        } else {
            Span::styled(
                tab_icon(tab),
                Style::default().fg(if is_active { p.cyan } else { p.subtle }),
            )
        };

        if is_active {
            left_spans.push(Span::styled(
                format!(" {} ", i + 1),
                Style::default()
                    .bg(p.selected)
                    .fg(p.accent)
                    .add_modifier(Modifier::BOLD),
            ));
            left_spans.push(Span::styled(
                dot.content.to_string(),
                dot.style.bg(p.selected),
            ));
            left_spans.push(Span::styled(
                format!(" {} ", tab.label()),
                Style::default()
                    .bg(p.selected)
                    .fg(p.cyan)
                    .add_modifier(Modifier::BOLD),
            ));
        } else {
            left_spans.push(Span::styled(
                format!(" {}", i + 1),
                Style::default().fg(p.subtle),
            ));
            left_spans.push(Span::raw(" "));
            left_spans.push(dot);
            left_spans.push(Span::styled(
                format!(" {} ", tab.label()),
                Style::default().fg(p.fg),
            ));
        }
        left_spans.push(Span::raw(" "));
    }

    frame.render_widget(Paragraph::new(Line::from(left_spans)), cols[0]);
    frame.render_widget(
        Paragraph::new(Line::from(right_spans)).alignment(Alignment::Right),
        cols[1],
    );
}

fn render_body(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    if state.active_tab == ActiveTab::Settings {
        render_settings(frame, state, p, area);
        return;
    }

    let ratio = state.current_panel_ratio();
    let left_pct = (ratio * 100.0).round().clamp(20.0, 80.0) as u16;
    let panes = Layout::default()
        .direction(Direction::Horizontal)
        .constraints([
            Constraint::Percentage(left_pct),
            Constraint::Percentage(100 - left_pct),
        ])
        .split(area);

    match state.active_tab {
        ActiveTab::S3 => render_s3(frame, state, p, panes[0], panes[1]),
        ActiveTab::Sqs => render_sqs(frame, state, p, panes[0], panes[1]),
        ActiveTab::Sns => render_sns(frame, state, p, panes[0], panes[1]),
        ActiveTab::Secrets => render_secrets(frame, state, p, panes[0], panes[1]),
        ActiveTab::CloudWatch => render_cloudwatch(frame, state, p, panes[0], panes[1]),
        ActiveTab::EventBridge => render_eventbridge(frame, state, p, panes[0], panes[1]),
        ActiveTab::Settings => {}
    }
}

fn panel_block<'a>(title: String, focused: bool, p: &ThemePalette) -> Block<'a> {
    Block::default()
        .title(Span::styled(
            format!(" {title} "),
            Style::default()
                .fg(if focused { p.cyan } else { p.subtle })
                .add_modifier(Modifier::BOLD),
        ))
        .borders(Borders::ALL)
        .border_type(BorderType::Rounded)
        .border_style(Style::default().fg(if focused { p.cyan } else { p.border }))
        .style(Style::default().bg(p.bg).fg(p.fg))
}

fn filter_suffix(state: &AppState) -> String {
    let mut s = String::new();
    if state.filtering {
        s.push_str(&format!(" [/{}█]", state.filter_query));
    } else if !state.filter_query.is_empty() {
        s.push_str(&format!(" [/{}]", state.filter_query));
    }
    s.push_str(state.sort_order.badge());
    s
}

#[allow(clippy::too_many_arguments)]
fn render_rich_list(
    frame: &mut Frame,
    items: Vec<ListItem<'_>>,
    selected: usize,
    title: String,
    focused: bool,
    empty_msg: &str,
    p: &ThemePalette,
    area: Rect,
) {
    let total = items.len();
    let block = panel_block(title, focused, p);
    if total == 0 {
        let empty = Paragraph::new(vec![
            Line::from(""),
            Line::from(Span::styled(empty_msg, Style::default().fg(p.subtle))),
        ])
        .alignment(Alignment::Center)
        .block(block)
        .wrap(Wrap { trim: false });
        frame.render_widget(empty, area);
        return;
    }

    let clamped_sel = selected.min(total - 1);
    let mut list_state = ListState::default().with_selected(Some(clamped_sel));

    let highlight_style = if focused {
        Style::default()
            .bg(p.selected)
            .fg(p.cyan)
            .add_modifier(Modifier::BOLD)
    } else {
        Style::default().bg(p.surface).fg(p.fg)
    };

    let list = List::new(items)
        .block(block)
        .highlight_style(highlight_style)
        .highlight_symbol(if focused { "▸ " } else { "· " });

    frame.render_stateful_widget(list, area, &mut list_state);

    let visible_rows = area.height.saturating_sub(2) as usize;
    if total > visible_rows && visible_rows > 0 {
        let mut sb_state = ScrollbarState::new(total).position(clamped_sel);
        let scrollbar = Scrollbar::new(ScrollbarOrientation::VerticalRight)
            .begin_symbol(None)
            .end_symbol(None)
            .track_symbol(Some("│"))
            .thumb_symbol("┃")
            .track_style(Style::default().fg(p.border))
            .thumb_style(Style::default().fg(if focused { p.cyan } else { p.subtle }));
        frame.render_stateful_widget(
            scrollbar,
            area.inner(Margin {
                vertical: 1,
                horizontal: 0,
            }),
            &mut sb_state,
        );
    }
}

fn s3_object_icon(key: &str, p: &ThemePalette) -> (&'static str, Color) {
    if key.ends_with('/') {
        return ("▸", p.warning);
    }
    let ext = key.rsplit('.').next().unwrap_or("").to_ascii_lowercase();
    match ext.as_str() {
        "json" | "yaml" | "yml" | "toml" | "xml" => ("◈", p.cyan),
        "png" | "jpg" | "jpeg" | "gif" | "svg" | "webp" => ("◫", p.accent),
        "csv" | "tsv" | "parquet" => ("▦", p.success),
        "zip" | "gz" | "tar" | "tgz" => ("▣", p.warning),
        "pdf" | "md" | "txt" | "log" => ("≡", p.fg),
        _ => ("▫", p.subtle),
    }
}

fn render_s3(frame: &mut Frame, state: &AppState, p: &ThemePalette, left: Rect, right: Rect) {
    let buckets = state.filtered_buckets();
    let bucket_items: Vec<ListItem> = buckets
        .iter()
        .map(|b| {
            let is_loaded = b.name == state.s3_loaded_bucket;
            let icon_color = if is_loaded { p.cyan } else { p.accent };
            let mut spans = vec![
                Span::styled("▣ ", Style::default().fg(icon_color)),
                Span::raw(b.name.as_str()),
            ];
            if is_loaded {
                spans.push(Span::styled(" ●", Style::default().fg(p.success)));
            }
            ListItem::new(Line::from(spans))
        })
        .collect();

    render_rich_list(
        frame,
        bucket_items,
        state.bucket_idx,
        format!("▣ S3 Buckets ({}){}", buckets.len(), filter_suffix(state)),
        state.focus == FocusPane::Left,
        "No buckets found.\nPress 'c' to create your first S3 bucket.",
        p,
        left,
    );

    let objects = state.filtered_objects();
    let total_bytes: u64 = objects.iter().map(|o| o.size.max(0) as u64).sum();
    let right_inner_w = right.width.saturating_sub(6) as usize;

    let obj_items: Vec<ListItem> = objects
        .iter()
        .map(|o| {
            let (icon, icon_color) = s3_object_icon(&o.key, p);
            let is_folder = o.key.ends_with('/');
            let size_label = if is_folder {
                "DIR".to_string()
            } else {
                format_human_bytes(o.size.max(0) as u64)
            };
            let max_key_w = right_inner_w.saturating_sub(size_label.len() + 5);
            let display_key = truncate_str(&o.key, max_key_w);
            let pad = right_inner_w.saturating_sub(display_key.width() + size_label.len() + 3);

            ListItem::new(Line::from(vec![
                Span::styled(format!("{icon} "), Style::default().fg(icon_color)),
                Span::styled(
                    display_key,
                    Style::default().fg(if is_folder { p.warning } else { p.fg }),
                ),
                Span::raw(" ".repeat(pad.max(1))),
                Span::styled(
                    size_label,
                    Style::default().fg(if is_folder { p.warning } else { p.subtle }),
                ),
            ]))
        })
        .collect();

    let right_title = if state.s3_loaded_bucket.is_empty() {
        "Objects".into()
    } else if objects.is_empty() {
        format!("s3://{} (empty)", state.s3_loaded_bucket)
    } else {
        format!(
            "s3://{} · {} items · {}",
            state.s3_loaded_bucket,
            objects.len(),
            format_human_bytes(total_bytes)
        )
    };
    let empty_obj_msg = if state.s3_loaded_bucket.is_empty() {
        "Select a bucket and press Enter to browse objects."
    } else {
        "Bucket is empty.\nPress 'u' to upload a file or 'f' to create a folder."
    };

    render_rich_list(
        frame,
        obj_items,
        state.object_idx,
        right_title,
        state.focus == FocusPane::Right,
        empty_obj_msg,
        p,
        right,
    );
}

fn render_sqs(frame: &mut Frame, state: &AppState, p: &ThemePalette, left: Rect, right: Rect) {
    let queues = state.filtered_queues();
    let left_inner_w = left.width.saturating_sub(6) as usize;

    let q_items: Vec<ListItem> = queues
        .iter()
        .map(|q| {
            let ready_color = if q.messages_available > 0 {
                p.success
            } else {
                p.subtle
            };
            let inflight_color = if q.messages_not_visible > 0 {
                p.warning
            } else {
                p.subtle
            };
            let badge_txt = format!(" {} / {} ", q.messages_available, q.messages_not_visible);
            let max_name_w = left_inner_w.saturating_sub(badge_txt.len() + 4);
            let name = truncate_str(&q.name, max_name_w);
            let pad = left_inner_w.saturating_sub(name.width() + badge_txt.len() + 3);

            ListItem::new(Line::from(vec![
                Span::styled("⇄ ", Style::default().fg(p.cyan)),
                Span::raw(name),
                Span::raw(" ".repeat(pad.max(1))),
                Span::styled(
                    format!("{} ", q.messages_available),
                    Style::default().fg(ready_color),
                ),
                Span::styled("· ", Style::default().fg(p.border)),
                Span::styled(
                    format!("{}", q.messages_not_visible),
                    Style::default().fg(inflight_color),
                ),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        q_items,
        state.queue_idx,
        format!("⇄ SQS Queues ({}){}", queues.len(), filter_suffix(state)),
        state.focus == FocusPane::Left,
        "No SQS queues found.\nPress 'c' to create a queue.",
        p,
        left,
    );

    let block = panel_block(
        "◈ Queue Details & SNS Routes".into(),
        state.focus == FocusPane::Right,
        p,
    );
    if let Some(q) = queues.get(state.queue_idx) {
        let is_fifo = q.name.ends_with(".fifo");
        let queue_type = if is_fifo { "FIFO" } else { "Standard" };

        let mut lines = vec![
            Line::from(""),
            Line::from(vec![
                Span::raw("  "),
                Span::styled(
                    "⇄ ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    &q.name,
                    Style::default().fg(p.mono).add_modifier(Modifier::BOLD),
                ),
                Span::raw("  "),
                Span::styled(
                    format!(" {queue_type} "),
                    Style::default()
                        .bg(p.raised)
                        .fg(if is_fifo { p.accent } else { p.subtle })
                        .add_modifier(Modifier::BOLD),
                ),
            ]),
            Line::from(""),
            // Metric pills
            Line::from(vec![
                Span::raw("  "),
                Span::styled(
                    format!(" Available: {} ", q.messages_available),
                    Style::default()
                        .bg(p.raised)
                        .fg(if q.messages_available > 0 {
                            p.success
                        } else {
                            p.fg
                        })
                        .add_modifier(Modifier::BOLD),
                ),
                Span::raw("  "),
                Span::styled(
                    format!(" In-Flight: {} ", q.messages_not_visible),
                    Style::default()
                        .bg(p.raised)
                        .fg(if q.messages_not_visible > 0 {
                            p.warning
                        } else {
                            p.subtle
                        }),
                ),
                Span::raw("  "),
                Span::styled(
                    format!(" Delayed: {} ", q.messages_delayed),
                    Style::default().bg(p.raised).fg(if q.messages_delayed > 0 {
                        p.accent
                    } else {
                        p.subtle
                    }),
                ),
            ]),
            Line::from(""),
            section_caption("Endpoints", p),
            Line::from(vec![
                Span::styled("  URL   ", Style::default().fg(p.subtle)),
                Span::styled(&q.url, Style::default().fg(p.fg)),
            ]),
            Line::from(vec![
                Span::styled("  ARN   ", Style::default().fg(p.subtle)),
                Span::styled(&q.arn, Style::default().fg(p.subtle)),
            ]),
            Line::from(""),
            section_caption("Incoming SNS Routes", p),
        ];

        let routes = state.queue_incoming_routes(&q.arn);
        if routes.is_empty() {
            lines.push(Line::from(Span::styled(
                "  No SNS topics subscribed to this queue.",
                Style::default().fg(p.subtle),
            )));
        } else {
            for sub in routes {
                let topic = sub.topic_arn.rsplit(':').next().unwrap_or(&sub.topic_arn);
                lines.push(Line::from(vec![
                    Span::raw("  "),
                    Span::styled("◎ ", Style::default().fg(p.accent)),
                    Span::styled(
                        topic,
                        Style::default().fg(p.fg).add_modifier(Modifier::BOLD),
                    ),
                    Span::styled("  ──▶  ", Style::default().fg(p.border)),
                    Span::styled(
                        format!(" {} ", sub.protocol.to_ascii_uppercase()),
                        Style::default()
                            .bg(p.raised)
                            .fg(p.cyan)
                            .add_modifier(Modifier::BOLD),
                    ),
                ]));
            }
        }

        frame.render_widget(
            Paragraph::new(lines)
                .block(block)
                .wrap(Wrap { trim: false }),
            right,
        );
    } else {
        frame.render_widget(
            Paragraph::new(vec![
                Line::from(""),
                Line::from(Span::styled(
                    "Select a queue to inspect details and SNS routes.",
                    Style::default().fg(p.subtle),
                )),
            ])
            .alignment(Alignment::Center)
            .block(block),
            right,
        );
    }
}

fn render_sns(frame: &mut Frame, state: &AppState, p: &ThemePalette, left: Rect, right: Rect) {
    let topics = state.filtered_topics();
    let t_items: Vec<ListItem> = topics
        .iter()
        .map(|t| {
            ListItem::new(Line::from(vec![
                Span::styled("◎ ", Style::default().fg(p.accent)),
                Span::raw(t.name.as_str()),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        t_items,
        state.topic_idx,
        format!("◎ SNS Topics ({}){}", topics.len(), filter_suffix(state)),
        state.focus == FocusPane::Left,
        "No SNS topics found.\nPress 'c' to create a topic.",
        p,
        left,
    );

    let sub_items: Vec<ListItem> = state
        .subscriptions
        .iter()
        .map(|s| {
            let proto = s.protocol.to_ascii_uppercase();
            let proto_color = match s.protocol.to_ascii_lowercase().as_str() {
                "sqs" => p.cyan,
                "http" | "https" => p.success,
                "lambda" => p.warning,
                "email" | "email-json" => p.accent,
                _ => p.fg,
            };
            let short_target = s
                .endpoint
                .rsplit(':')
                .next()
                .filter(|seg| !seg.is_empty() && s.endpoint.starts_with("arn:"))
                .unwrap_or(&s.endpoint);

            let mut spans = vec![
                Span::styled(
                    format!(" {proto} "),
                    Style::default()
                        .bg(p.raised)
                        .fg(proto_color)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::raw(" "),
                Span::styled(short_target, Style::default().fg(p.fg)),
            ];
            if short_target != s.endpoint {
                spans.push(Span::styled(
                    format!("  ({})", s.endpoint),
                    Style::default().fg(p.subtle),
                ));
            }
            ListItem::new(Line::from(spans))
        })
        .collect();

    render_rich_list(
        frame,
        sub_items,
        state.sub_idx,
        format!("↳ Subscriptions ({})", state.subscriptions.len()),
        state.focus == FocusPane::Right,
        "No subscriptions on this topic.\nPress Enter on a topic to load its subscriptions.",
        p,
        right,
    );
}

fn render_secrets(frame: &mut Frame, state: &AppState, p: &ThemePalette, left: Rect, right: Rect) {
    let secrets = state.filtered_secrets();
    let s_items: Vec<ListItem> = secrets
        .iter()
        .map(|s| {
            ListItem::new(Line::from(vec![
                Span::styled("⚿ ", Style::default().fg(p.warning)),
                Span::raw(s.name.as_str()),
                Span::styled(
                    format!("  v{}", s.version_count),
                    Style::default().fg(p.subtle),
                ),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        s_items,
        state.secret_idx,
        format!(
            "⚿ Secrets Manager ({}){}",
            secrets.len(),
            filter_suffix(state)
        ),
        state.focus == FocusPane::Left,
        "No secrets found.\nPress 'c' to create a secret.",
        p,
        left,
    );

    let v_items: Vec<ListItem> = state
        .secret_versions
        .iter()
        .map(|v| {
            let is_current = v.stages.iter().any(|st| st == "AWSCURRENT");
            let stages = v.stages.join(", ");
            ListItem::new(Line::from(vec![
                Span::styled(
                    if is_current { "● " } else { "○ " },
                    Style::default().fg(if is_current { p.success } else { p.subtle }),
                ),
                Span::raw(v.version_id.as_str()),
                Span::raw("  "),
                Span::styled(
                    format!(" {stages} "),
                    Style::default()
                        .bg(p.raised)
                        .fg(if is_current { p.success } else { p.subtle }),
                ),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        v_items,
        state.secret_version_idx,
        format!("Versions ({})", state.secret_versions.len()),
        state.focus == FocusPane::Right,
        "Select a secret and press 'v' to reveal its value or Enter to inspect versions.",
        p,
        right,
    );
}

fn render_cloudwatch(
    frame: &mut Frame,
    state: &AppState,
    p: &ThemePalette,
    left: Rect,
    right: Rect,
) {
    let g_items: Vec<ListItem> = state
        .log_groups
        .iter()
        .map(|g| {
            ListItem::new(Line::from(vec![
                Span::styled("▤ ", Style::default().fg(p.cyan)),
                Span::raw(g.name.as_str()),
                Span::styled(
                    format!("  {}", format_human_bytes(g.stored_bytes.max(0) as u64)),
                    Style::default().fg(p.subtle),
                ),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        g_items,
        state.log_group_idx,
        format!("▤ CloudWatch Log Groups ({})", state.log_groups.len()),
        state.focus == FocusPane::Left,
        "No log groups found.\nPress 'c' to create one.",
        p,
        left,
    );

    let s_items: Vec<ListItem> = state
        .log_streams
        .iter()
        .map(|s| {
            ListItem::new(Line::from(vec![
                Span::styled("↳ ", Style::default().fg(p.accent)),
                Span::raw(s.name.as_str()),
                Span::styled(
                    format!("  {}", s.last_event_time),
                    Style::default().fg(p.subtle),
                ),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        s_items,
        state.log_stream_idx,
        format!("Log Streams ({})", state.log_streams.len()),
        state.focus == FocusPane::Right,
        "Select a log group and press Enter to list streams.",
        p,
        right,
    );
}

fn render_eventbridge(
    frame: &mut Frame,
    state: &AppState,
    p: &ThemePalette,
    left: Rect,
    right: Rect,
) {
    let b_items: Vec<ListItem> = state
        .event_buses
        .iter()
        .map(|b| {
            ListItem::new(Line::from(vec![
                Span::styled("❖ ", Style::default().fg(p.accent)),
                Span::raw(b.name.as_str()),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        b_items,
        state.event_bus_idx,
        format!("❖ EventBridge Buses ({})", state.event_buses.len()),
        state.focus == FocusPane::Left,
        "No event buses found.\nPress 'c' to create one.",
        p,
        left,
    );

    let r_items: Vec<ListItem> = state
        .event_rules
        .iter()
        .map(|r| {
            let enabled = r.state.eq_ignore_ascii_case("ENABLED");
            ListItem::new(Line::from(vec![
                Span::styled(
                    format!(" {} ", r.state),
                    Style::default()
                        .bg(p.raised)
                        .fg(if enabled { p.success } else { p.error })
                        .add_modifier(Modifier::BOLD),
                ),
                Span::raw(" "),
                Span::raw(r.name.as_str()),
            ]))
        })
        .collect();

    render_rich_list(
        frame,
        r_items,
        state.event_rule_idx,
        format!("Rules ({})", state.event_rules.len()),
        state.focus == FocusPane::Right,
        "Select an event bus and press Enter to list rules.",
        p,
        right,
    );
}

// ---------------------------------------------------------------------------
// Dynamic Settings Screen
// ---------------------------------------------------------------------------

fn render_settings(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    let left_active = state.focus == FocusPane::Left;
    let right_active = state.focus == FocusPane::Right;

    let left_title = if state.settings_editing {
        "⚙ Configuration · Editing"
    } else if state.settings_dirty {
        "⚙ Configuration · ● Unsaved"
    } else {
        "⚙ Configuration"
    };

    if area.width >= 96 {
        let panes = Layout::default()
            .direction(Direction::Horizontal)
            .constraints([Constraint::Percentage(54), Constraint::Percentage(46)])
            .split(area);
        render_settings_left(frame, state, p, left_title, left_active, panes[0]);
        render_settings_right(frame, state, p, right_active, panes[1]);
    } else {
        let panes = Layout::default()
            .direction(Direction::Vertical)
            .constraints([Constraint::Percentage(56), Constraint::Percentage(44)])
            .split(area);
        render_settings_left(frame, state, p, left_title, left_active, panes[0]);
        render_settings_right(frame, state, p, right_active, panes[1]);
    }
}

fn section_caption<'a>(title: &'a str, p: &ThemePalette) -> Line<'a> {
    Line::from(vec![
        Span::styled("  ▸ ", Style::default().fg(p.border)),
        Span::styled(
            title,
            Style::default().fg(p.accent).add_modifier(Modifier::BOLD),
        ),
    ])
}

fn render_settings_left(
    frame: &mut Frame,
    state: &AppState,
    p: &ThemePalette,
    title: &str,
    active: bool,
    area: Rect,
) {
    let block = panel_block(title.to_string(), active, p);
    let inner = block.inner(area);
    frame.render_widget(block, area);

    let sections = Layout::default()
        .direction(Direction::Vertical)
        .constraints([Constraint::Min(6), Constraint::Length(3)])
        .split(inner);

    let fields = state.settings_fields();
    let descriptions: [(&str, &str); 11] = [
        (
            "Switch target environment instantly",
            "←/→ or Space cycle presets · s save",
        ),
        (
            "Stack label shown in header and status",
            "Enter edit inline",
        ),
        (
            "Custom LocalStack/MiniStack URL (empty = real AWS)",
            "Enter edit inline · Ctrl+U clear",
        ),
        (
            "Target AWS region (e.g. us-east-1, sa-east-1)",
            "←/→ cycle common regions · Enter custom",
        ),
        (
            "Static AWS access key (optional for local/IAM)",
            "Enter edit inline",
        ),
        (
            "Static AWS secret key (AES-256-GCM encrypted on disk)",
            "Enter edit inline",
        ),
        (
            "Run completely offline with simulated AWS resources",
            "Space / Enter / ←/→ toggle · s save",
        ),
        (
            "Choose which AWS service tabs and health checks stay active",
            "Enter / Space open Services Picker",
        ),
        (
            "Live terminal color palette (auto-saved immediately)",
            "←/→ or Space preview themes live",
        ),
        (
            "Default file path for YAML / .tar.gz snapshots",
            "Enter edit inline",
        ),
        (
            "Named ~/.aws/config profile for AWS SSO / IAM",
            "Enter edit inline",
        ),
    ];

    let mut lines: Vec<Line> = Vec::new();
    let mut focused_line_idx = 0usize;

    for (i, (label, raw_val)) in fields.iter().enumerate() {
        let caption = match i {
            0 => Some("Connection"),
            4 => Some("Credentials"),
            6 => Some("Runtime & Services"),
            8 => Some("Appearance & Storage"),
            _ => None,
        };
        if let Some(cap) = caption {
            if !lines.is_empty() {
                lines.push(Line::from(""));
            }
            lines.push(section_caption(cap, p));
        }

        let is_focused = i == state.settings_idx;
        if is_focused {
            focused_line_idx = lines.len();
        }
        let row_bg = if is_focused && active {
            p.selected
        } else if is_focused {
            p.surface
        } else {
            p.bg
        };

        let prefix = if is_focused {
            Span::styled(
                if active { " ▶ " } else { " · " },
                Style::default()
                    .bg(row_bg)
                    .fg(if active { p.cyan } else { p.subtle })
                    .add_modifier(Modifier::BOLD),
            )
        } else {
            Span::styled("   ", Style::default().bg(row_bg))
        };

        let label_span = Span::styled(
            format!("{label:<17} "),
            Style::default()
                .bg(row_bg)
                .fg(if is_focused && active { p.cyan } else { p.fg })
                .add_modifier(if is_focused {
                    Modifier::BOLD
                } else {
                    Modifier::empty()
                }),
        );

        // Inline editing mode for the focused text field
        if is_focused && active && state.settings_editing {
            let shown_buf = if i == 5 {
                "•".repeat(state.settings_edit_buf.len())
            } else {
                state.settings_edit_buf.clone()
            };
            lines.push(Line::from(vec![
                Span::styled(
                    " ✎ ",
                    Style::default()
                        .bg(p.raised)
                        .fg(p.warning)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    format!("{label:<17} "),
                    Style::default()
                        .bg(p.raised)
                        .fg(p.warning)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    format!(" {shown_buf}█ "),
                    Style::default()
                        .bg(p.selected)
                        .fg(p.mono)
                        .add_modifier(Modifier::BOLD),
                ),
            ]));
            continue;
        }

        // Dynamic interactive rendering per field type
        match i {
            // 0: Quick Preset selector pills
            0 => {
                let mut row = vec![prefix, label_span];
                let current_preset = state.current_preset_index();
                for (pi, preset) in CONNECTION_PRESETS.iter().enumerate() {
                    let is_cur = current_preset == Some(pi);
                    let pill_style = if is_cur {
                        Style::default()
                            .bg(if is_focused && active {
                                p.cyan
                            } else {
                                p.raised
                            })
                            .fg(if is_focused && active { p.bg } else { p.cyan })
                            .add_modifier(Modifier::BOLD)
                    } else {
                        Style::default().bg(row_bg).fg(p.subtle)
                    };
                    row.push(Span::styled(
                        format!(" {} ", preset.service_name),
                        pill_style,
                    ));
                    row.push(Span::styled(" ", Style::default().bg(row_bg)));
                }
                lines.push(Line::from(row));
            }
            // 3: Region (cyclable + custom)
            3 => {
                let val = if raw_val.is_empty() {
                    "us-east-1"
                } else {
                    raw_val.as_str()
                };
                let mut row = vec![prefix, label_span];
                if is_focused && active {
                    row.push(Span::styled("◀ ", Style::default().bg(row_bg).fg(p.accent)));
                    row.push(Span::styled(
                        val.to_string(),
                        Style::default()
                            .bg(row_bg)
                            .fg(p.mono)
                            .add_modifier(Modifier::BOLD),
                    ));
                    row.push(Span::styled(" ▶", Style::default().bg(row_bg).fg(p.accent)));
                } else {
                    row.push(Span::styled(
                        val.to_string(),
                        Style::default().bg(row_bg).fg(p.fg),
                    ));
                }
                lines.push(Line::from(row));
            }
            // 6: Mock Mode toggle switch
            6 => {
                let (badge, color) = if state.config.use_mock {
                    (" ● ON  ", p.warning)
                } else {
                    (" ○ OFF ", p.subtle)
                };
                lines.push(Line::from(vec![
                    prefix,
                    label_span,
                    Span::styled(
                        badge,
                        Style::default()
                            .bg(p.raised)
                            .fg(color)
                            .add_modifier(Modifier::BOLD),
                    ),
                ]));
            }
            // 7: Enabled Services colored pills
            7 => {
                let mut row = vec![prefix, label_span];
                for svc in normalize_enabled_services(&state.config.enabled_services) {
                    let short = match svc.as_str() {
                        SERVICE_S3 => "S3",
                        SERVICE_SQS => "SQS",
                        SERVICE_SNS => "SNS",
                        SERVICE_SECRETS => "Secrets",
                        SERVICE_CLOUDWATCH => "CW",
                        SERVICE_EVENTBRIDGE => "EB",
                        _ => &svc,
                    };
                    row.push(Span::styled(
                        format!(" {short} "),
                        Style::default()
                            .bg(p.raised)
                            .fg(p.cyan)
                            .add_modifier(Modifier::BOLD),
                    ));
                    row.push(Span::styled(" ", Style::default().bg(row_bg)));
                }
                lines.push(Line::from(row));
            }
            // 8: Theme live preview + palette swatches
            8 => {
                let mut row = vec![prefix, label_span];
                if is_focused && active {
                    row.push(Span::styled("◀ ", Style::default().bg(row_bg).fg(p.accent)));
                }
                row.push(Span::styled(
                    state.theme.label(),
                    Style::default()
                        .bg(row_bg)
                        .fg(if is_focused && active { p.mono } else { p.fg })
                        .add_modifier(Modifier::BOLD),
                ));
                if is_focused && active {
                    row.push(Span::styled(" ▶", Style::default().bg(row_bg).fg(p.accent)));
                }
                row.push(Span::styled("  ", Style::default().bg(row_bg)));
                for swatch in [p.cyan, p.accent, p.success, p.warning, p.error] {
                    row.push(Span::styled("●", Style::default().bg(row_bg).fg(swatch)));
                }
                lines.push(Line::from(row));
            }
            // Standard text fields
            _ => {
                let display_val = if raw_val.is_empty() {
                    if i == 2 {
                        "(AWS Cloud default)".to_string()
                    } else {
                        "(not set)".to_string()
                    }
                } else {
                    raw_val.clone()
                };
                let val_color = if is_focused && active {
                    p.mono
                } else if raw_val.is_empty() {
                    p.subtle
                } else {
                    p.fg
                };
                lines.push(Line::from(vec![
                    prefix,
                    label_span,
                    Span::styled(
                        display_val,
                        Style::default().bg(row_bg).fg(val_color).add_modifier(
                            if is_focused && active {
                                Modifier::BOLD
                            } else {
                                Modifier::empty()
                            },
                        ),
                    ),
                ]));
            }
        }
    }

    // Auto-scroll left settings pane if terminal height is compact
    let visible_h = sections[0].height as usize;
    let scroll_y = if focused_line_idx >= visible_h && visible_h > 0 {
        (focused_line_idx + 2).saturating_sub(visible_h) as u16
    } else {
        0
    };

    frame.render_widget(
        Paragraph::new(lines)
            .scroll((scroll_y, 0))
            .wrap(Wrap { trim: false }),
        sections[0],
    );

    // Bottom contextual help card for the active field
    let (desc, hint) = if state.settings_editing {
        (
            "Editing value inline — changes save immediately on Enter",
            "Enter save · Esc cancel · Ctrl+U clear · Ctrl+W del word",
        )
    } else {
        descriptions
            .get(state.settings_idx)
            .copied()
            .unwrap_or(("", ""))
    };
    let help_lines = vec![
        Line::from(Span::styled(format!("  {desc}"), Style::default().fg(p.fg))),
        Line::from(Span::styled(
            format!("  {hint}"),
            Style::default().fg(p.cyan),
        )),
    ];
    let help_block = Block::default()
        .borders(Borders::TOP)
        .border_style(Style::default().fg(p.border))
        .style(Style::default().bg(p.surface));
    frame.render_widget(Paragraph::new(help_lines).block(help_block), sections[1]);
}

fn render_settings_right(
    frame: &mut Frame,
    state: &AppState,
    p: &ThemePalette,
    active: bool,
    area: Rect,
) {
    let block = panel_block("◈ Live Status & Quick Actions".into(), active, p);
    let mut lines: Vec<Line> = Vec::new();

    // 1. Live Connection Banner
    lines.push(section_caption("Connection Status", p));

    let enabled = normalize_enabled_services(&state.config.enabled_services);
    let any_up = enabled.iter().any(|svc| state.health.is_up(svc));

    let (status_badge, status_color) = if state.config.use_mock {
        (" ● MOCK MODE ", p.accent)
    } else if state.loading {
        let ch = SPINNER_FRAMES[state.splash_frame % SPINNER_FRAMES.len()];
        let _ = ch;
        (" ◌ PROBING… ", p.cyan)
    } else if state.last_conn_error.is_some() || (state.health_checked && !any_up) {
        (" ✗ UNREACHABLE ", p.error)
    } else if state.health_checked && any_up {
        (" ● CONNECTED ", p.success)
    } else {
        (" ○ CHECKING ", p.subtle)
    };

    let (provider, provider_color) = if state.config.use_mock {
        ("Mock", p.accent)
    } else if state.config.endpoint_url.trim().is_empty() {
        ("AWS Cloud", p.warning)
    } else if !state.config.service_name.trim().is_empty() {
        (state.config.service_name.as_str(), p.cyan)
    } else {
        ("LocalStack", p.cyan)
    };

    let mut banner = vec![
        Span::raw("  "),
        Span::styled(
            status_badge,
            Style::default()
                .bg(p.raised)
                .fg(status_color)
                .add_modifier(Modifier::BOLD),
        ),
        Span::raw(" "),
        Span::styled(
            format!(" {provider} "),
            Style::default()
                .bg(p.surface)
                .fg(provider_color)
                .add_modifier(Modifier::BOLD),
        ),
        Span::raw(" "),
        Span::styled(
            format!(" {} ", state.active_profile_label()),
            Style::default().bg(p.surface).fg(p.fg),
        ),
    ];
    if state.last_conn_error.is_none()
        && let Some(ms) = state.last_conn_latency_ms
    {
        banner.push(Span::styled(
            format!("  {ms}ms"),
            Style::default().fg(p.success).add_modifier(Modifier::BOLD),
        ));
    }
    lines.push(Line::from(banner));

    if let Some(err) = &state.last_conn_error {
        lines.push(Line::from(Span::styled(
            format!("  ⚠ {err}"),
            Style::default().fg(p.error),
        )));
    }

    // 2. Per-Service Health Grid (2 columns)
    lines.push(Line::from(""));
    lines.push(section_caption("Service Health", p));
    for pair in enabled.chunks(2) {
        let mut row = vec![Span::raw("  ")];
        for svc in pair {
            let (dot, state_txt, color) = if !state.health_checked {
                ("○", "WAIT", p.subtle)
            } else if state.health.is_up(svc) {
                ("●", "UP  ", p.success)
            } else {
                ("●", "DOWN", p.error)
            };
            let label = match svc.as_str() {
                SERVICE_S3 => "S3",
                SERVICE_SQS => "SQS",
                SERVICE_SNS => "SNS",
                SERVICE_SECRETS => "Secrets",
                SERVICE_CLOUDWATCH => "CloudWatch",
                SERVICE_EVENTBRIDGE => "EventBridge",
                _ => svc.as_str(),
            };
            row.push(Span::styled(format!("{dot} "), Style::default().fg(color)));
            row.push(Span::styled(
                format!("{label:<12}"),
                Style::default().fg(p.fg),
            ));
            row.push(Span::styled(
                format!("{state_txt}   "),
                Style::default().fg(color).add_modifier(Modifier::BOLD),
            ));
        }
        lines.push(Line::from(row));
    }

    // Endpoint transport indicator
    if state
        .config
        .endpoint_url
        .trim()
        .to_ascii_lowercase()
        .starts_with("http://")
    {
        let (ep_text, ep_color) = if is_local_endpoint(&state.config.endpoint_url) {
            ("● Local endpoint (path-style S3)", p.cyan)
        } else {
            ("⚠ Remote HTTP (prefer HTTPS)", p.warning)
        };
        lines.push(Line::from(vec![
            Span::styled("  Net:  ", Style::default().fg(p.subtle)),
            Span::styled(ep_text, Style::default().fg(ep_color)),
        ]));
    }

    // 3. Storage, Auth & Layout
    lines.push(Line::from(""));
    lines.push(section_caption("Storage & Security", p));
    let auth_status =
        if !state.config.access_key_id.is_empty() || !state.config.secret_access_key.is_empty() {
            "⚿ Static keys (AES-256-GCM · 0600)".to_string()
        } else if !state.config.aws_profile.trim().is_empty() {
            format!("⚿ AWS profile {:?}", state.config.aws_profile)
        } else if !state.config.endpoint_url.trim().is_empty() {
            "○ Local default ('test'/'test')".to_string()
        } else {
            "⚿ AWS default chain (~/.aws / env)".to_string()
        };

    let ratio = state.current_panel_ratio();
    let left_pct = (ratio * 100.0).round() as usize;
    let bar_filled = (left_pct / 10).clamp(1, 9);
    let ratio_bar = format!("{}{}", "━".repeat(bar_filled), "─".repeat(10 - bar_filled));

    lines.push(Line::from(vec![
        Span::styled("  Config  ", Style::default().fg(p.subtle)),
        Span::styled(&state.config_path, Style::default().fg(p.fg)),
    ]));
    lines.push(Line::from(vec![
        Span::styled("  Auth    ", Style::default().fg(p.subtle)),
        Span::styled(auth_status, Style::default().fg(p.fg)),
    ]));
    lines.push(Line::from(vec![
        Span::styled("  Split   ", Style::default().fg(p.subtle)),
        Span::styled(ratio_bar, Style::default().fg(p.cyan)),
        Span::styled(
            format!("  {left_pct}% / {}%  (</>)", 100 - left_pct),
            Style::default().fg(p.subtle),
        ),
    ]));

    // 4. Interactive Quick Actions
    lines.push(Line::from(""));
    lines.push(section_caption("Quick Actions", p));
    for (i, act) in state.settings_quick_actions().into_iter().enumerate() {
        let selected = i == state.settings_action_idx;
        let key_badge = format!(" {} ", act.key);
        let hint_color = if act.kind == SettingsActionKind::Save && state.settings_dirty {
            p.warning
        } else if selected && active {
            p.fg
        } else {
            p.subtle
        };

        if selected && active {
            lines.push(Line::from(vec![
                Span::styled(
                    " ▶ ",
                    Style::default()
                        .bg(p.selected)
                        .fg(p.cyan)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    key_badge,
                    Style::default()
                        .bg(p.cyan)
                        .fg(p.bg)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    format!(" {:<18}", act.label),
                    Style::default()
                        .bg(p.selected)
                        .fg(p.mono)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    format!(" {} ", act.hint),
                    Style::default().bg(p.selected).fg(hint_color),
                ),
            ]));
        } else {
            lines.push(Line::from(vec![
                Span::raw("   "),
                Span::styled(
                    key_badge,
                    Style::default()
                        .bg(p.raised)
                        .fg(p.cyan)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(format!(" {:<18}", act.label), Style::default().fg(p.fg)),
                Span::styled(format!(" {}", act.hint), Style::default().fg(hint_color)),
            ]));
        }
    }

    frame.render_widget(
        Paragraph::new(lines)
            .block(block)
            .wrap(Wrap { trim: false }),
        area,
    );
}

// ---------------------------------------------------------------------------
// Contextual Footer (width-aware, pane-aware)
// ---------------------------------------------------------------------------

fn render_footer(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    let shortcuts: &[(&str, &str)] = if state.filtering {
        &[("Enter", "apply"), ("Esc", "clear filter")]
    } else if state.active_tab == ActiveTab::Settings && state.settings_editing {
        &[
            ("Enter", "save"),
            ("Esc", "cancel"),
            ("ctrl+u", "clear"),
            ("ctrl+w", "del word"),
        ]
    } else {
        match (state.active_tab, state.focus) {
            (ActiveTab::S3, FocusPane::Left) => &[
                ("Enter", "open"),
                ("c", "bucket"),
                ("d", "delete"),
                ("/", "filter"),
                ("r", "refresh"),
                ("ctrl+p", "palette"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::S3, FocusPane::Right) => &[
                ("u", "upload"),
                ("w", "download"),
                ("f", "folder"),
                ("b", "presign"),
                ("V", "versions"),
                ("d", "delete"),
                ("Esc", "buckets"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::Sqs, _) => &[
                ("v", "peek"),
                ("s", "send"),
                ("m", "purge"),
                ("M", "purge all"),
                ("c", "create"),
                ("d", "delete"),
                ("ctrl+p", "palette"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::Sns, FocusPane::Left) => &[
                ("Enter", "subs"),
                ("s", "publish"),
                ("c", "topic"),
                ("d", "delete"),
                ("ctrl+p", "palette"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::Sns, FocusPane::Right) => &[
                ("d", "unsubscribe"),
                ("Esc", "topics"),
                ("r", "refresh"),
                ("ctrl+p", "palette"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::Secrets, _) => &[
                ("v", "reveal"),
                ("c", "create"),
                ("u", "update"),
                ("R", "restore"),
                ("d", "delete"),
                ("ctrl+p", "palette"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::CloudWatch, _) => &[
                ("Enter", "open"),
                ("c", "group"),
                ("d", "delete"),
                ("r", "refresh"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::EventBridge, _) => &[
                ("Enter", "rules"),
                ("c", "bus"),
                ("d", "delete"),
                ("r", "refresh"),
                ("?", "help"),
                ("q", "quit"),
            ],
            (ActiveTab::Settings, _) => &[
                ("←/→", "cycle"),
                ("Enter", "edit/run"),
                ("Tab", "pane"),
                ("t", "test"),
                ("s", "save"),
                ("P", "preset"),
                ("T", "theme"),
                ("p", "profiles"),
                ("E", "export"),
                ("L", "load"),
                ("q", "quit"),
            ],
        }
    };

    let max_w = area.width as usize;
    let mut used = 1usize;
    let mut spans = vec![Span::raw(" ")];

    for (k, label) in shortcuts {
        let item_w = k.len() + label.len() + 5;
        if used + item_w > max_w {
            break;
        }
        spans.push(Span::styled(
            format!(" {k} "),
            Style::default()
                .bg(p.raised)
                .fg(p.cyan)
                .add_modifier(Modifier::BOLD),
        ));
        spans.push(Span::styled(
            format!(" {label}  "),
            Style::default().fg(p.fg),
        ));
        used += item_w;
    }

    let footer = Paragraph::new(Line::from(spans)).style(Style::default().bg(p.surface));
    frame.render_widget(footer, area);
}

// ---------------------------------------------------------------------------
// Modernized Modals
// ---------------------------------------------------------------------------

fn render_modal(frame: &mut Frame, state: &AppState, p: &ThemePalette, area: Rect) {
    match &state.modal {
        ModalState::Confirm { title, body, .. } => {
            let rect = centered_rect(60, 10, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    format!(" ⚠ {title} "),
                    Style::default().fg(p.error).add_modifier(Modifier::BOLD),
                ))
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.error))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let mut text = vec![Line::from("")];
            for line in body.lines() {
                text.push(Line::from(Span::styled(line, Style::default().fg(p.mono))));
            }
            text.push(Line::from(""));
            text.push(Line::from(vec![
                Span::styled(
                    " y / Enter ",
                    Style::default()
                        .bg(p.error)
                        .fg(p.bg)
                        .add_modifier(Modifier::BOLD),
                ),
                Span::styled(" Confirm    ", Style::default().fg(p.error)),
                Span::styled(" n / Esc ", Style::default().bg(p.surface).fg(p.fg)),
                Span::styled(" Cancel", Style::default().fg(p.subtle)),
            ]));

            frame.render_widget(
                Paragraph::new(text)
                    .alignment(Alignment::Center)
                    .block(block)
                    .wrap(Wrap { trim: false }),
                rect,
            );
        }
        ModalState::Input {
            title,
            prompt,
            value,
            ..
        } => {
            let rect = centered_rect(66, 9, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    format!(" ✎ {title} "),
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));
            let text = vec![
                Line::from(Span::styled(
                    format!(" {prompt}"),
                    Style::default().fg(p.subtle),
                )),
                Line::from(""),
                Line::from(vec![
                    Span::raw(" "),
                    Span::styled(
                        format!(" ▸ {value}█ "),
                        Style::default()
                            .bg(p.surface)
                            .fg(p.cyan)
                            .add_modifier(Modifier::BOLD),
                    ),
                ]),
                Line::from(""),
                Line::from(Span::styled(
                    " Enter submit · Ctrl+U clear · Esc cancel",
                    Style::default().fg(p.subtle),
                )),
            ];
            frame.render_widget(Paragraph::new(text).block(block), rect);
        }
        ModalState::ServicesPicker {
            items,
            cursor,
            error,
        } => {
            let checked_count = items.iter().filter(|i| i.checked).count();
            let rect = centered_rect(64, 16, area);
            frame.render_widget(Clear, rect);
            let title = format!(
                " ◈ Enabled Services ({checked_count}/{} active) ",
                items.len()
            );
            let block = Block::default()
                .title(Span::styled(
                    title,
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let mut lines = vec![
                Line::from(Span::styled(
                    " Choose which AWS service tabs and health checks stay active",
                    Style::default().fg(p.subtle),
                )),
                Line::from(""),
            ];

            for (i, item) in items.iter().enumerate() {
                let box_str = if item.checked { "[✓]" } else { "[ ]" };
                let box_color = if item.checked { p.success } else { p.subtle };
                if i == *cursor {
                    lines.push(Line::from(vec![
                        Span::styled(
                            " ▶ ",
                            Style::default()
                                .bg(p.selected)
                                .fg(p.cyan)
                                .add_modifier(Modifier::BOLD),
                        ),
                        Span::styled(
                            format!("{box_str} "),
                            Style::default()
                                .bg(p.selected)
                                .fg(box_color)
                                .add_modifier(Modifier::BOLD),
                        ),
                        Span::styled(
                            item.name,
                            Style::default()
                                .bg(p.selected)
                                .fg(p.mono)
                                .add_modifier(Modifier::BOLD),
                        ),
                        Span::styled(
                            format!(" · {} ", item.description),
                            Style::default().bg(p.selected).fg(p.fg),
                        ),
                    ]));
                } else {
                    lines.push(Line::from(vec![
                        Span::raw("   "),
                        Span::styled(format!("{box_str} "), Style::default().fg(box_color)),
                        Span::styled(
                            item.name,
                            Style::default().fg(if item.checked { p.mono } else { p.fg }),
                        ),
                        Span::styled(
                            format!(" · {}", item.description),
                            Style::default().fg(p.subtle),
                        ),
                    ]));
                }
            }

            lines.push(Line::from(""));
            if let Some(err) = error {
                lines.push(Line::from(Span::styled(
                    format!(" ⚠ {err}"),
                    Style::default().fg(p.error).add_modifier(Modifier::BOLD),
                )));
            }
            lines.push(Line::from(Span::styled(
                " Space toggle · a toggle all · Enter save · Esc cancel",
                Style::default().fg(p.subtle),
            )));
            frame.render_widget(Paragraph::new(lines).block(block), rect);
        }
        ModalState::ExportSnapshot { path, mode } => {
            let rect = centered_rect(70, 12, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    " ⇪ Export Snapshot ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let yaml_on = *mode == ExportMode::StructureYaml;
            let tar_on = *mode == ExportMode::FullArchive;

            let lines = vec![
                Line::from(Span::styled(
                    " Mode (press Tab to switch):",
                    Style::default().fg(p.subtle),
                )),
                Line::from(vec![
                    Span::raw("  "),
                    Span::styled(
                        " ● Structure YAML (.yaml) ",
                        Style::default()
                            .bg(if yaml_on { p.selected } else { p.raised })
                            .fg(if yaml_on { p.cyan } else { p.subtle })
                            .add_modifier(if yaml_on {
                                Modifier::BOLD
                            } else {
                                Modifier::empty()
                            }),
                    ),
                    Span::raw("  "),
                    Span::styled(
                        " ● Full Archive (.tar.gz + S3) ",
                        Style::default()
                            .bg(if tar_on { p.selected } else { p.raised })
                            .fg(if tar_on { p.cyan } else { p.subtle })
                            .add_modifier(if tar_on {
                                Modifier::BOLD
                            } else {
                                Modifier::empty()
                            }),
                    ),
                ]),
                Line::from(""),
                Line::from(Span::styled(
                    " Destination path:",
                    Style::default().fg(p.subtle),
                )),
                Line::from(Span::styled(
                    format!(" ▸ {path}█"),
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                )),
                Line::from(""),
                Line::from(Span::styled(
                    " Tab switch mode · Ctrl+U clear · Enter export · Esc cancel",
                    Style::default().fg(p.subtle),
                )),
            ];
            frame.render_widget(Paragraph::new(lines).block(block), rect);
        }
        ModalState::ImportSnapshot { path, info } => {
            let rect = centered_rect(72, 12, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    " ⇩ Load Snapshot ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let status_line = if path.trim().is_empty() {
                Line::from(Span::styled(
                    " Enter a path to a .yaml, .yaml.gz, or .tar.gz snapshot",
                    Style::default().fg(p.subtle),
                ))
            } else if !info.exists {
                Line::from(Span::styled(
                    format!(" ⚠ File not found: {}", shorten_home_path(&info.path)),
                    Style::default().fg(p.warning),
                ))
            } else if info.is_dir {
                Line::from(Span::styled(
                    " ⚠ Path is a directory — specify a snapshot file",
                    Style::default().fg(p.warning),
                ))
            } else {
                let size_str = format_human_bytes(info.size);
                let fmt_str = info.format.to_ascii_uppercase();
                Line::from(vec![
                    Span::styled(
                        " ● Ready",
                        Style::default().fg(p.success).add_modifier(Modifier::BOLD),
                    ),
                    Span::styled(
                        format!("  {size_str}  ·  {fmt_str}"),
                        Style::default().fg(p.fg),
                    ),
                ])
            };

            let lines = vec![
                Line::from(Span::styled(
                    " Restore from .yaml, .yaml.gz, or .tar.gz archive",
                    Style::default().fg(p.subtle),
                )),
                Line::from(""),
                Line::from(Span::styled(
                    " Snapshot File:",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                )),
                Line::from(Span::styled(
                    format!(" ▸ {path}█"),
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                )),
                Line::from(""),
                status_line,
                Line::from(""),
                Line::from(Span::styled(
                    " Enter load · Ctrl+U clear · Esc cancel",
                    Style::default().fg(p.subtle),
                )),
            ];
            frame.render_widget(Paragraph::new(lines).block(block), rect);
        }
        ModalState::Detail {
            title,
            lines,
            scroll,
            ..
        } => {
            let rect = centered_rect(82, 24, area);
            frame.render_widget(Clear, rect);
            let pos = if lines.is_empty() {
                String::new()
            } else {
                format!(" [{}/{}]", (*scroll + 1).min(lines.len()), lines.len())
            };
            let block = Block::default()
                .title(Span::styled(
                    format!(" ◈ {title}{pos} "),
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .title_bottom(
                    Line::from(" j/k scroll · Esc close ")
                        .alignment(Alignment::Right)
                        .style(Style::default().fg(p.subtle)),
                )
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let visible: Vec<Line> = lines
                .iter()
                .skip(*scroll)
                .map(|l| style_detail_line(l, p))
                .collect();
            frame.render_widget(
                Paragraph::new(visible)
                    .block(block)
                    .wrap(Wrap { trim: false }),
                rect,
            );
        }
        ModalState::CommandPalette { query, selected } => {
            let rect = centered_rect(68, 20, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    " ⌘ Command Palette ",
                    Style::default().fg(p.accent).add_modifier(Modifier::BOLD),
                ))
                .title_bottom(
                    Line::from(" Enter run · Esc close ")
                        .alignment(Alignment::Right)
                        .style(Style::default().fg(p.subtle)),
                )
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.accent))
                .style(Style::default().bg(p.raised).fg(p.fg));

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

            let mut items = vec![ListItem::new(Line::from(vec![
                Span::styled(
                    " ▸ ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ),
                Span::styled(
                    format!("{query}█"),
                    Style::default().fg(p.mono).add_modifier(Modifier::BOLD),
                ),
            ]))];

            for (i, c) in cmds.iter().enumerate() {
                let is_sel = i == *selected;
                let bg = if is_sel { p.selected } else { p.raised };
                items.push(ListItem::new(Line::from(vec![
                    Span::styled(
                        if is_sel { " ▶ " } else { "   " },
                        Style::default().bg(bg).fg(p.cyan),
                    ),
                    Span::styled(
                        format!("{:<11} ", c.category),
                        Style::default().bg(bg).fg(p.accent),
                    ),
                    Span::styled(
                        format!("{:<32} ", c.label),
                        Style::default()
                            .bg(bg)
                            .fg(if is_sel { p.mono } else { p.fg })
                            .add_modifier(if is_sel {
                                Modifier::BOLD
                            } else {
                                Modifier::empty()
                            }),
                    ),
                    Span::styled(
                        format!(" {} ", c.shortcut),
                        Style::default().bg(p.surface).fg(p.cyan),
                    ),
                ])));
            }
            frame.render_widget(List::new(items).block(block), rect);
        }
        ModalState::ProfileSwitcher { profiles, selected } => {
            let rect = centered_rect(52, 14, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    " ◈ Switch AWS Profile ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .title_bottom(
                    Line::from(" Enter switch · Esc close ")
                        .alignment(Alignment::Right)
                        .style(Style::default().fg(p.subtle)),
                )
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let items: Vec<ListItem> = profiles
                .iter()
                .enumerate()
                .map(|(i, name)| {
                    let active = *name == state.config.active_profile;
                    let is_sel = i == *selected;
                    let bg = if is_sel { p.selected } else { p.raised };
                    ListItem::new(Line::from(vec![
                        Span::styled(
                            if is_sel { " ▶ " } else { "   " },
                            Style::default().bg(bg).fg(p.cyan),
                        ),
                        Span::styled(
                            if active { "● " } else { "○ " },
                            Style::default()
                                .bg(bg)
                                .fg(if active { p.success } else { p.subtle }),
                        ),
                        Span::styled(
                            name.as_str(),
                            Style::default()
                                .bg(bg)
                                .fg(if is_sel { p.mono } else { p.fg })
                                .add_modifier(if is_sel || active {
                                    Modifier::BOLD
                                } else {
                                    Modifier::empty()
                                }),
                        ),
                    ]))
                })
                .collect();
            frame.render_widget(List::new(items).block(block), rect);
        }
        ModalState::Help => {
            let rect = centered_rect(76, 22, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    " ? Keyboard Shortcuts ",
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .title_bottom(
                    Line::from(" Esc / ? to close ")
                        .alignment(Alignment::Right)
                        .style(Style::default().fg(p.subtle)),
                )
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let row = |section: &'static str, keys: &'static str| -> Line<'static> {
                Line::from(vec![
                    Span::styled(
                        format!("  {section:<10} "),
                        Style::default().fg(p.accent).add_modifier(Modifier::BOLD),
                    ),
                    Span::styled(keys, Style::default().fg(p.fg)),
                ])
            };

            let lines = vec![
                Line::from(""),
                row(
                    "Global",
                    "1-7 tabs │ j/k move │ Tab pane │ </> resize │ / filter │ ctrl+s sort",
                ),
                row(
                    "Tools",
                    "ctrl+p palette │ p profiles │ T theme │ ctrl+y ARN │ o logs │ E/L snap",
                ),
                Line::from(""),
                row(
                    "S3",
                    "Enter open │ c bucket │ f folder │ u upload │ w download │ b presign │ V vers │ d del",
                ),
                row(
                    "SQS",
                    "v peek │ s send │ m purge │ M purge all │ c create │ d delete",
                ),
                row("SNS", "Enter subs │ s publish │ c topic │ d delete"),
                row(
                    "Secrets",
                    "v reveal/mask │ c create │ u update │ R restore │ d delete",
                ),
                row(
                    "CW / EB",
                    "Enter drill-down │ c create │ d delete │ r refresh",
                ),
                Line::from(""),
                row(
                    "Settings",
                    "←/→ cycle preset/region/theme │ Enter inline edit │ Space toggle │ t test │ s save",
                ),
            ];
            frame.render_widget(
                Paragraph::new(lines)
                    .block(block)
                    .wrap(Wrap { trim: false }),
                rect,
            );
        }
        ModalState::Logs { scroll } => {
            let rect = centered_rect(82, 22, area);
            frame.render_widget(Clear, rect);
            let block = Block::default()
                .title(Span::styled(
                    format!(" ☰ Command Logs ({}) ", state.logs.len()),
                    Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
                ))
                .title_bottom(
                    Line::from(" j/k scroll · Esc/o close ")
                        .alignment(Alignment::Right)
                        .style(Style::default().fg(p.subtle)),
                )
                .borders(Borders::ALL)
                .border_type(BorderType::Rounded)
                .border_style(Style::default().fg(p.cyan))
                .style(Style::default().bg(p.raised).fg(p.fg));

            let lines: Vec<Line> = state
                .logs
                .iter()
                .rev()
                .skip(*scroll)
                .map(|l| {
                    let level_color = match l.level {
                        "ERROR" => p.error,
                        "WARN" => p.warning,
                        "OK" => p.success,
                        "CMD" => p.cyan,
                        _ => p.accent,
                    };
                    Line::from(vec![
                        Span::styled(
                            format!(" [{}] ", l.timestamp),
                            Style::default().fg(p.subtle),
                        ),
                        Span::styled(
                            format!("{:<5} ", l.level),
                            Style::default()
                                .fg(level_color)
                                .add_modifier(Modifier::BOLD),
                        ),
                        Span::styled(
                            l.message.as_str(),
                            Style::default().fg(if l.level == "ERROR" { p.error } else { p.fg }),
                        ),
                    ])
                })
                .collect();
            frame.render_widget(
                Paragraph::new(lines)
                    .block(block)
                    .wrap(Wrap { trim: false }),
                rect,
            );
        }
        ModalState::None => {}
    }
}

fn style_detail_line<'a>(line: &'a str, p: &ThemePalette) -> Line<'a> {
    let trimmed = line.trim_start();
    if trimmed.starts_with("── ") {
        return Line::from(Span::styled(
            line,
            Style::default().fg(p.cyan).add_modifier(Modifier::BOLD),
        ));
    }
    if trimmed.starts_with('"')
        && let Some((k, rest)) = line.split_once(':')
    {
        return Line::from(vec![
            Span::styled(k, Style::default().fg(p.accent)),
            Span::styled(":", Style::default().fg(p.subtle)),
            Span::styled(rest, Style::default().fg(p.fg)),
        ]);
    }
    Line::from(Span::styled(line, Style::default().fg(p.fg)))
}

fn render_toast(frame: &mut Frame, kind: ToastKind, msg: &str, p: &ThemePalette, area: Rect) {
    let (icon, color) = match kind {
        ToastKind::Success => ("✓", p.success),
        ToastKind::Warning => ("⚠", p.warning),
        ToastKind::Error => ("✗", p.error),
        ToastKind::Info => ("◈", p.cyan),
    };
    let width = (msg.width() as u16 + 8)
        .min(area.width.saturating_sub(4))
        .max(24);
    let rect = Rect {
        x: area.width.saturating_sub(width + 2),
        y: 3,
        width,
        height: 3,
    };
    frame.render_widget(Clear, rect);
    let block = Block::default()
        .borders(Borders::ALL)
        .border_type(BorderType::Rounded)
        .border_style(Style::default().fg(color))
        .style(Style::default().bg(p.raised).fg(color));
    frame.render_widget(
        Paragraph::new(Line::from(vec![
            Span::styled(
                format!(" {icon} "),
                Style::default().fg(color).add_modifier(Modifier::BOLD),
            ),
            Span::styled(msg, Style::default().fg(p.mono)),
        ]))
        .block(block),
        rect,
    );
}

fn truncate_str(s: &str, max_width: usize) -> String {
    if max_width == 0 {
        return String::new();
    }
    if s.width() <= max_width {
        return s.to_string();
    }
    let mut out = String::new();
    let mut w = 0usize;
    for ch in s.chars() {
        let cw = unicode_width::UnicodeWidthChar::width(ch).unwrap_or(1);
        if w + cw + 1 > max_width {
            out.push('…');
            break;
        }
        out.push(ch);
        w += cw;
    }
    out
}

fn format_human_bytes(bytes: u64) -> String {
    const KB: f64 = 1024.0;
    const MB: f64 = KB * 1024.0;
    const GB: f64 = MB * 1024.0;
    let b = bytes as f64;
    if b >= GB {
        format!("{:.1} GB", b / GB)
    } else if b >= MB {
        format!("{:.1} MB", b / MB)
    } else if b >= KB {
        format!("{:.1} KB", b / KB)
    } else {
        format!("{bytes} B")
    }
}

fn centered_rect(width: u16, height: u16, area: Rect) -> Rect {
    let w = width.min(area.width.saturating_sub(2));
    let h = height.min(area.height.saturating_sub(2));
    let x = area.x + (area.width.saturating_sub(w)) / 2;
    let y = area.y + (area.height.saturating_sub(h)) / 2;
    Rect::new(x, y, w, h)
}
