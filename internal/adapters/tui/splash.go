package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) splashProgressStatus() string {
	frames := []string{"⠋ checking services", "⠙ checking services", "⠹ checking services", "⠸ checking services", "⠼ checking services", "⠴ checking services", "⠦ checking services", "⠧ checking services", "⠇ checking services", "⠏ checking services"}
	return frames[m.splashFrame%len(frames)]
}

func (m *Model) renderSplash() string {
	barWidth := 20
	filled := (m.splashFrame * 2) % (barWidth + 1)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	progressStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(m.themeColors().Stack)).Bold(true)
	progressBar := progressStyle.Render(bar)
	status := progressStyle.Render(m.splashProgressStatus() + "…")
	subtitle := m.styles.InfoText.Render("AWS workspace for your terminal")
	version := m.styles.InfoText.Render("v" + Version)

	body := lipgloss.JoinVertical(lipgloss.Center,
		m.renderBrandWordmark(false),
		"",
		subtitle,
		"",
		progressBar,
		"",
		status,
		"",
		version,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, body)
}

func (m *Model) markSplashReady() {
	m.splashReady = true
	m.maybeHideSplash()
}

func (m *Model) maybeHideSplash() {
	if !m.showSplash || !m.splashReady {
		return
	}
	if time.Since(m.splashStartedAt) >= splashMinDuration {
		m.showSplash = false
	}
}

func (m Model) renderBrandWordmark(compact bool) string {
	mono := m.styles.BrandMono
	stack := m.styles.BrandStack
	subtle := m.styles.InfoText

	if compact {
		return lipgloss.JoinHorizontal(lipgloss.Bottom,
			mono.Render("Mono"),
			stack.Render("Stack"),
		)
	}

	return lipgloss.JoinVertical(lipgloss.Center,
		lipgloss.JoinHorizontal(lipgloss.Top,
			mono.Render("Mono"),
			stack.Render("Stack"),
		),
		subtle.Render("terminal aws control deck"),
	)
}
