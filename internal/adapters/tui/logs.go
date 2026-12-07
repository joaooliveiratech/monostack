package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) refreshLogViewport() {
	if m.logViewport.Width == 0 || m.logViewport.Height == 0 {
		return
	}
	m.logViewport.SetContent(m.renderCommandLog(m.logViewport.Width))
	if m.commandLogCursor < m.logViewport.YOffset {
		m.logViewport.YOffset = m.commandLogCursor
	} else if m.commandLogCursor >= m.logViewport.YOffset+m.logViewport.Height {
		m.logViewport.YOffset = m.commandLogCursor - m.logViewport.Height + 1
	}
}

func (m Model) renderCommandLog(width int) string {
	if len(m.commandLogs) == 0 {
		return m.styles.InfoText.Render("  No commands executed yet.")
	}

	tc := m.themeColors()
	okIcon := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("✓")
	warnIcon := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render("!")
	errIcon := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render("✕")

	var sb strings.Builder
	for i, entry := range m.commandLogs {
		timeStr := entry.Time.Format("15:04:05")
		icon := okIcon
		if entry.Error != nil {
			icon = errIcon
		} else if strings.Contains(strings.ToLower(entry.Output+entry.Target), "warning") {
			icon = warnIcon
		}

		target := entry.Target
		if target == "" {
			target = entry.Output
		}

		prefix := "  "
		if m.isIndexSelected(selectionCommandLogs, i) || i == m.commandLogCursor {
			prefix = "▶ "
		}
		lineStr := fmt.Sprintf("%s%s  %s  %-18s  %s", prefix, timeStr, icon, entry.Action, target)
		if width > 0 {
			lineStr = truncateToWidth(lineStr, width)
		}
		if m.isIndexSelected(selectionCommandLogs, i) || i == m.commandLogCursor {
			lineStr = m.styles.SelectedListItem.Render(lineStr)
		}
		sb.WriteString(lineStr + "\n")

		if entry.Error != nil {
			errText := "    " + entry.Error.Error()
			if width > 0 {
				errText = truncateToWidth(errText, width)
			}
			if m.isIndexSelected(selectionCommandLogs, i) || i == m.commandLogCursor {
				errText = m.styles.SelectedListItem.Render(errText)
			} else {
				errText = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Render(errText)
			}
			sb.WriteString(errText + "\n")
		}
	}
	return sb.String()
}

func (m Model) renderLogsModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Command Logs") + "\n\n")

	innerWidth := m.width - 12
	if innerWidth < 40 {
		innerWidth = 40
	}
	innerHeight := m.height - 10
	if innerHeight < 6 {
		innerHeight = 6
	}
	vpHeight := innerHeight - 3
	if vpHeight < 3 {
		vpHeight = 3
	}

	vp := m.logViewport
	if vp.Width != innerWidth || vp.Height != vpHeight {
		yOff := vp.YOffset
		vp = viewport.New(innerWidth, vpHeight)
		vp.SetContent(m.renderCommandLog(innerWidth))
		vp.YOffset = yOff
	} else {
		vp.SetContent(m.renderCommandLog(innerWidth))
	}

	if len(m.commandLogs) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No commands executed yet.") + "\n\n")
	} else {
		builder.WriteString(m.renderViewportWithScrollbar(vp, true))
		builder.WriteString("\n\n")
	}

	builder.WriteString(m.styles.InfoText.Render("[j/k] Scroll  │  [y] Copy  │  [Esc] Close"))
	return builder.String()
}
