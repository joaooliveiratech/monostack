package tui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type progressBar struct {
	label         string
	percent       float64
	width         int
	indeterminate bool
	tick          int
}

type progressTracker struct {
	mu            sync.Mutex
	operation     string
	total         int64
	current       int64
	done          bool
	result        tea.Msg
	destPath      string
	indeterminate bool
	tick          int
}

func newProgressBar(label string, width int) progressBar {
	if width < 10 {
		width = 10
	}
	return progressBar{label: label, width: width}
}

func (p progressBar) view(tc ThemeColors) string {
	barWidth := p.width - lipgloss.Width(p.label) - 10
	if barWidth < 6 {
		barWidth = 6
	}
	if barWidth > 32 {
		barWidth = 32
	}

	if p.indeterminate {
		seg := max(3, barWidth/4)
		pos := p.tick % (barWidth + seg)
		var bar strings.Builder
		fillStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan))
		emptyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border))
		for i := 0; i < barWidth; i++ {
			if i >= pos-seg && i < pos {
				bar.WriteString(fillStyle.Render("█"))
			} else {
				bar.WriteString(emptyStyle.Render("░"))
			}
		}
		return fmt.Sprintf("%s [%s]  ...", p.label, bar.String())
	}

	filled := int(float64(barWidth) * p.percent / 100.0)
	if filled > barWidth {
		filled = barWidth
	}
	if filled < 0 {
		filled = 0
	}
	empty := barWidth - filled

	filledBar := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Success)).
		Render(strings.Repeat("█", filled))
	emptyBar := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Border)).
		Render(strings.Repeat("░", empty))

	return fmt.Sprintf("%s [%s%s] %3.0f%%", p.label, filledBar, emptyBar, p.percent)
}

func progressFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func (m *Model) progressTickCmd() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(t time.Time) tea.Msg {
		if m.progressTracker == nil {
			return progressMsg{Percent: 100}
		}

		tracker := m.progressTracker
		tracker.mu.Lock()
		defer tracker.mu.Unlock()

		if tracker.done {
			return progressDoneMsg{
				Operation: tracker.operation,
				Result:    tracker.result,
			}
		}

		if tracker.destPath != "" && tracker.total > 0 {
			tracker.current = progressFileSize(tracker.destPath)
		}

		tracker.tick++
		percent := float64(0)
		indeterminate := tracker.indeterminate
		if tracker.total > 0 {
			indeterminate = false
			percent = float64(tracker.current) / float64(tracker.total) * 100
			if percent > 99 {
				percent = 99
			}
		}

		return progressMsg{
			Operation:     tracker.operation,
			Percent:       percent,
			Indeterminate: indeterminate,
			Tick:          tracker.tick,
		}
	})
}
