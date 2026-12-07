package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func leadingWhitespacePrefix(line string) string {
	i := 0
	for i < len(line) {
		switch line[i] {
		case ' ', '\t':
			i++
		default:
			return line[:i]
		}
	}
	return line
}

func wrapSecretLine(line string, width int) []string {
	if width <= 0 {
		return []string{line}
	}
	if line == "" {
		return []string{""}
	}

	indent := leadingWhitespacePrefix(line)
	continuationPrefix := indent + "  "
	remaining := line
	var lines []string
	first := true

	for len(remaining) > 0 {
		prefix := ""
		limit := width
		if !first {
			prefix = continuationPrefix
			limit = width - lipgloss.Width(prefix)
			if limit < 1 {
				limit = 1
			}
		}

		runes := []rune(remaining)
		if lipgloss.Width(remaining) <= limit {
			lines = append(lines, prefix+remaining)
			break
		}

		cut := limit
		if cut > len(runes) {
			cut = len(runes)
		}
		segment := strings.TrimRight(string(runes[:cut]), " ")
		if segment == "" {
			segment = string(runes[:cut])
		}
		lines = append(lines, prefix+segment)
		remaining = strings.TrimLeft(string(runes[cut:]), " ")
		first = false
	}

	return lines
}

func wrapSecretValueDisplay(value string, width int) string {
	display := formatSecretValueDisplay(value)
	if strings.TrimSpace(display) == "" {
		return "(empty)"
	}

	var lines []string
	for _, rawLine := range strings.Split(display, "\n") {
		lines = append(lines, wrapSecretLine(rawLine, width)...)
	}
	return strings.Join(lines, "\n")
}

func orderedSecretVersions(versions []domain.SecretVersion) []domain.SecretVersion {
	if len(versions) == 0 {
		return nil
	}

	ordered := make([]domain.SecretVersion, 0, len(versions))
	for _, version := range versions {
		if containsSecretStage(version.Stages, "AWSCURRENT") {
			ordered = append(ordered, version)
		}
	}
	for _, version := range versions {
		if !containsSecretStage(version.Stages, "AWSCURRENT") {
			ordered = append(ordered, version)
		}
	}
	return ordered
}

func containsSecretStage(stages []string, target string) bool {
	for _, stage := range stages {
		if stage == target {
			return true
		}
	}
	return false
}

func (m Model) currentSecretCurrentVersionIndex() int {
	for i, version := range m.secretVersions {
		if containsSecretStage(version.Stages, "AWSCURRENT") {
			return i
		}
	}
	return -1
}

func (m Model) secretVersionIsCurrent(version domain.SecretVersion) bool {
	return containsSecretStage(version.Stages, "AWSCURRENT")
}

func secretVersionVisualLabel(index int, version domain.SecretVersion) string {
	label := fmt.Sprintf("v%d", index+1)
	if containsSecretStage(version.Stages, "AWSCURRENT") {
		label += " (current)"
	}
	return label
}

func (m Model) secretValueCopyText() string {
	text := strings.TrimSpace(m.secretValueDisplay)
	if text != "" && text != "(empty)" {
		return text
	}
	if value := strings.TrimSpace(m.secretValue.SecretString); value != "" {
		return value
	}
	if value := strings.TrimSpace(m.secretValue.SecretBinaryBase64); value != "" {
		return value
	}
	return ""
}

func (m *Model) refreshSecretValueViewport() {
	if m.secretValueViewport.Width == 0 || m.secretValueViewport.Height == 0 {
		return
	}

	content := m.secretValueDisplay
	if strings.TrimSpace(content) == "" || content == "(empty)" {
		content = m.secretValue.SecretString
		if strings.TrimSpace(content) == "" {
			content = m.secretValue.SecretBinaryBase64
		}
	}

	if strings.TrimSpace(content) == "" {
		content = "(empty)"
	}

	m.secretValueViewport.SetContent(wrapSecretValueDisplay(content, m.secretValueViewport.Width))
	m.secretValueViewport.GotoTop()
}

func (m *Model) configureSecretsLayout() {
	editorWidth := int(float64(m.width) * 0.75)
	if editorWidth < 42 {
		editorWidth = 42
	}
	if editorWidth > m.width-8 && m.width > 12 {
		editorWidth = m.width - 8
	}

	editorHeight := m.height / 4
	if editorHeight < 8 {
		editorHeight = 8
	}
	if editorHeight > m.height/2 && m.height > 16 {
		editorHeight = m.height / 2
	}

	m.secretCreateNameInput.Width = editorWidth
	m.secretCreateValueInput.SetWidth(editorWidth)
	m.secretCreateValueInput.SetHeight(editorHeight)

	m.secretUpdateValueInput.SetWidth(editorWidth)
	m.secretUpdateValueInput.SetHeight(editorHeight)

	modalWidth := int(float64(m.width) * 0.85)
	if modalWidth < 60 {
		modalWidth = 60
	}
	if modalWidth > m.width-6 && m.width > 10 {
		modalWidth = m.width - 6
	}

	modalHeight := int(float64(m.height) * 0.80)
	if modalHeight < 12 {
		modalHeight = 12
	}
	if modalHeight > m.height-6 && m.height > 10 {
		modalHeight = m.height - 6
	}

	m.secretValueViewport = viewport.New(modalWidth-4, modalHeight-6)
	m.refreshSecretValueViewport()
}

type secretKVPair struct {
	Key   string
	Value string
}

type secretsSnapshotSyncedMsg struct {
	Path  string
	Count int
}

type secretEnvExportedMsg struct {
	Path string
}

func parseSecretJSONPairs(raw string) ([]secretKVPair, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "{") {
		return nil, false
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || len(obj) == 0 {
		return nil, false
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]secretKVPair, 0, len(keys))
	for _, k := range keys {
		var val string
		switch v := obj[k].(type) {
		case string:
			val = v
		case nil:
			val = "null"
		default:
			b, err := json.Marshal(v)
			if err != nil {
				val = fmt.Sprint(v)
			} else {
				val = string(b)
			}
		}
		pairs = append(pairs, secretKVPair{Key: k, Value: val})
	}
	return pairs, true
}

func secretFormatSummary(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "Empty"
	}
	if pairs, ok := parseSecretJSONPairs(trimmed); ok {
		return fmt.Sprintf("JSON (%d %s)", len(pairs), func() string {
			if len(pairs) == 1 {
				return "key"
			}
			return "keys"
		}())
	}
	if json.Valid([]byte(trimmed)) {
		return "JSON"
	}
	return "Plain text"
}

func formatSecretAsEnv(raw string) string {
	if pairs, ok := parseSecretJSONPairs(raw); ok {
		var lines []string
		for _, p := range pairs {
			k := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_", "/", "_", " ", "_").Replace(p.Key))
			v := p.Value
			if strings.ContainsAny(v, " \t\n\"'") {
				v = fmt.Sprintf("%q", v)
			}
			lines = append(lines, fmt.Sprintf("%s=%s", k, v))
		}
		return strings.Join(lines, "\n") + "\n"
	}
	return fmt.Sprintf("SECRET_VALUE=%q\n", strings.TrimSpace(raw))
}

func (m *Model) syncSecretsToSnapshotCmd() tea.Cmd {
	return func() tea.Msg {
		if m.snapshotUseCase == nil {
			return errMsg{Error: fmt.Errorf("snapshot usecase is not configured")}
		}
		rawPath := ""
		if m.config != nil {
			rawPath = m.config.SnapshotPath
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		writtenPath, count, err := m.snapshotUseCase.SyncSecretsToSnapshot(ctx, expandPath(rawPath))
		if err != nil {
			return errMsg{Error: err}
		}
		return secretsSnapshotSyncedMsg{Path: writtenPath, Count: count}
	}
}

func (m *Model) exportSecretToEnvCmd(secretName, rawValue string) tea.Cmd {
	return func() tea.Msg {
		if strings.TrimSpace(rawValue) == "" {
			return errMsg{Error: fmt.Errorf("secret value is empty; reveal or load it first")}
		}
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		outDir := filepath.Join(home, "Downloads", "monostack")
		if err := os.MkdirAll(outDir, 0o750); err != nil {
			return errMsg{Error: fmt.Errorf("cannot create export directory: %w", err)}
		}
		safeName := strings.NewReplacer("/", "_", "\\", "_", " ", "_", ":", "_").Replace(strings.TrimSpace(secretName))
		if safeName == "" {
			safeName = "secret"
		}
		outPath := filepath.Join(outDir, safeName+".env")
		content := formatSecretAsEnv(rawValue)
		if err := os.WriteFile(outPath, []byte(content), 0o600); err != nil {
			return errMsg{Error: fmt.Errorf("failed to write .env file: %w", err)}
		}
		return secretEnvExportedMsg{Path: outPath}
	}
}
