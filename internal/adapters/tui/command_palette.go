package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type CommandPaletteItem struct {
	Label       string
	Key         string
	Category    string
	description string
}

const (
	cpCategoryNav      = "Navigation"
	cpCategoryGlobal   = "Global"
	cpCategoryS3       = "S3 Explorer"
	cpCategorySQS      = "SQS Queues"
	cpCategorySNS      = "SNS Topics"
	cpCategorySecrets  = "Secrets"
	cpCategorySettings = "Settings"
)

func (m *Model) buildCommandPaletteItems() []CommandPaletteItem {
	items := []CommandPaletteItem{
		{Label: "S3 Explorer", Key: "1", Category: cpCategoryNav},
		{Label: "SQS Queues", Key: "2", Category: cpCategoryNav},
		{Label: "SNS Topics", Key: "3", Category: cpCategoryNav},
		{Label: "Secrets", Key: "4", Category: cpCategoryNav},
		{Label: "Settings", Key: "5", Category: cpCategoryNav},

		{Label: "Quit", Key: "q / ctrl+c", Category: cpCategoryGlobal},
		{Label: "Command Logs", Key: "o", Category: cpCategoryGlobal},
		{Label: "Help", Key: "?", Category: cpCategoryGlobal},
		{Label: "Filter List", Key: "/", Category: cpCategoryGlobal},
		{Label: "Sort", Key: "ctrl+s", Category: cpCategoryGlobal},
		{Label: "Copy ARN", Key: "ctrl+y", Category: cpCategoryGlobal},
		{Label: "Profile Switcher", Key: "p", Category: cpCategoryGlobal},
		{Label: "Next Theme", Key: "T", Category: cpCategoryGlobal},

		{Label: "Export Snapshot (Resource)", Key: "e", Category: cpCategoryGlobal},

		{Label: "Open Bucket / Inspect", Key: "enter", Category: cpCategoryS3},
		{Label: "Navigate Back", Key: "esc / h", Category: cpCategoryS3},
		{Label: "Create Bucket", Key: "c", Category: cpCategoryS3},
		{Label: "Create Folder", Key: "f", Category: cpCategoryS3},
		{Label: "Upload Object", Key: "u", Category: cpCategoryS3},
		{Label: "Delete Object/Bucket", Key: "d", Category: cpCategoryS3},
		{Label: "Download File", Key: "w", Category: cpCategoryS3},
		{Label: "Preview Object", Key: "v", Category: cpCategoryS3},
		{Label: "Object Versions", Key: "V", Category: cpCategoryS3},
		{Label: "Open in Browser", Key: "b", Category: cpCategoryS3},

		{Label: "Inspect Queue", Key: "enter", Category: cpCategorySQS},
		{Label: "View Routes", Key: "l", Category: cpCategorySQS},
		{Label: "Create Queue", Key: "c", Category: cpCategorySQS},
		{Label: "Send Message", Key: "s", Category: cpCategorySQS},
		{Label: "Delete Queue", Key: "d", Category: cpCategorySQS},
		{Label: "Purge Queue", Key: "m", Category: cpCategorySQS},
		{Label: "Purge All", Key: "M", Category: cpCategorySQS},
		{Label: "Subscribe SNS Topics", Key: "b", Category: cpCategorySQS},
		{Label: "Peek Messages", Key: "v", Category: cpCategorySQS},
		{Label: "Redrive DLQ", Key: "r", Category: cpCategorySQS},

		{Label: "Inspect Topic", Key: "enter", Category: cpCategorySNS},
		{Label: "View Routes", Key: "l", Category: cpCategorySNS},
		{Label: "Create Topic", Key: "c", Category: cpCategorySNS},
		{Label: "Publish Message", Key: "s", Category: cpCategorySNS},
		{Label: "Delete Topic/Sub", Key: "d", Category: cpCategorySNS},
		{Label: "Import YAML", Key: "i", Category: cpCategorySNS},
		{Label: "Edit Filter", Key: "e", Category: cpCategorySNS},

		{Label: "Inspect Secret", Key: "enter", Category: cpCategorySecrets},
		{Label: "View Versions", Key: "l", Category: cpCategorySecrets},
		{Label: "Create Secret", Key: "c", Category: cpCategorySecrets},
		{Label: "Update Secret", Key: "u", Category: cpCategorySecrets},
		{Label: "Reveal Value", Key: "v", Category: cpCategorySecrets},
		{Label: "Delete Secret", Key: "d", Category: cpCategorySecrets},
		{Label: "Recover Secret", Key: "R", Category: cpCategorySecrets},
		{Label: "Promote Version", Key: "r", Category: cpCategorySecrets},

		{Label: "Edit Field", Key: "enter", Category: cpCategorySettings},
		{Label: "Save Config", Key: "s", Category: cpCategorySettings},
		{Label: "Export Snapshot", Key: "E", Category: cpCategorySettings},
		{Label: "Load Snapshot", Key: "L", Category: cpCategorySettings},
	}

	return items
}

func (m *Model) openCommandPalette() tea.Cmd {
	m.showCommandPalette = true
	m.commandPaletteItems = m.buildCommandPaletteItems()
	m.commandPaletteFiltered = m.commandPaletteItems
	m.commandPaletteCursor = 0
	m.commandPaletteInput.SetValue("")
	m.commandPaletteInput.Focus()
	return textinput.Blink
}

func (m *Model) closeCommandPalette() {
	m.showCommandPalette = false
	m.commandPaletteInput.Blur()
	m.commandPaletteInput.SetValue("")
}

func (m *Model) filterCommandPalette(query string) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		m.commandPaletteFiltered = m.commandPaletteItems
		m.commandPaletteCursor = 0
		return
	}

	var filtered []CommandPaletteItem
	for _, item := range m.commandPaletteItems {
		if strings.Contains(strings.ToLower(item.Label), query) ||
			strings.Contains(strings.ToLower(item.Category), query) ||
			strings.Contains(strings.ToLower(item.Key), query) {
			filtered = append(filtered, item)
		}
	}
	m.commandPaletteFiltered = filtered
	if m.commandPaletteCursor >= len(m.commandPaletteFiltered) {
		m.commandPaletteCursor = 0
	}
	if len(m.commandPaletteFiltered) > 0 && m.commandPaletteCursor < 0 {
		m.commandPaletteCursor = 0
	}
}

func (m *Model) executeCommandPaletteItem() tea.Cmd {
	if len(m.commandPaletteFiltered) == 0 || m.commandPaletteCursor >= len(m.commandPaletteFiltered) {
		m.closeCommandPalette()
		return nil
	}

	m.closeCommandPalette()
	return m.dispatchCommand(m.commandPaletteFiltered[m.commandPaletteCursor])
}

func (m *Model) dispatchCommand(item CommandPaletteItem) tea.Cmd {
	switch item.Label {
	case "S3 Explorer":
		return m.activatePanel(panelS3)
	case "SQS Queues":
		return m.activatePanel(panelSQS)
	case "SNS Topics":
		return m.activatePanel(panelSNS)
	case "Secrets":
		return m.activatePanel(panelSecrets)
	case "Settings":
		return m.activatePanel(panelConfig)
	case "Quit":
		return tea.Quit
	case "Command Logs":
		m.showLogsModal = true
		m.refreshLogViewport()
		return nil
	case "Help":
		if m.showHelpModal {
			m.showHelpModal = false
			m.helpSearchInput.Blur()
		} else {
			m.showHelpModal = true
			m.helpSearchInput.Reset()
			m.refreshHelpViewport()
			m.helpViewport.GotoTop()
			return m.helpSearchInput.Focus()
		}
		return nil
	case "Profile Switcher":
		m.showProfileModal = true
		m.profileCreateInput.SetValue("")
		m.profileCreateInput.Blur()
		return m.listProfilesCmd()
	case "Next Theme":
		next := m.cycleTheme()
		m.pushInfoToast(themeLabel(next) + " theme enabled")
		return nil
	case "Filter List":
		return commandPaletteKeyCmd("/")
	case "Sort":
		return commandPaletteKeyCmd("ctrl+s")
	case "Copy ARN":
		return commandPaletteKeyCmd("ctrl+y")
	case "Export Snapshot (Resource)":
		return commandPaletteKeyCmd("e")
	case "Open Bucket / Inspect":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("enter")
	case "Inspect Queue":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("enter")
	case "Inspect Topic":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		return commandPaletteKeyCmd("enter")
	case "Inspect Secret":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("enter")
	case "Edit Field":
		if m.activeTab != panelConfig {
			_ = m.activatePanel(panelConfig)
		}
		return commandPaletteKeyCmd("enter")
	case "Navigate Back":
		return commandPaletteKeyCmd("esc")
	case "View Routes":
		return commandPaletteKeyCmd("l")
	case "View Versions":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("l")
	case "Create Bucket":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		m.s3Focus = focusBuckets
		return commandPaletteKeyCmd("c")
	case "Create Folder":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		m.s3Focus = focusObjects
		return commandPaletteKeyCmd("f")
	case "Upload Object":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("u")
	case "Delete Object/Bucket":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("d")
	case "Download File":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("w")
	case "Preview Object":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("v")
	case "Object Versions":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("V")
	case "Open in Browser":
		if m.activeTab != panelS3 {
			_ = m.activatePanel(panelS3)
		}
		return commandPaletteKeyCmd("b")
	case "Create Queue":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("c")
	case "Send Message":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("s")
	case "Delete Queue":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("d")
	case "Purge Queue":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("m")
	case "Purge All":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("M")
	case "Subscribe SNS Topics":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("b")
	case "Peek Messages":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("v")
	case "Redrive DLQ":
		if m.activeTab != panelSQS {
			_ = m.activatePanel(panelSQS)
		}
		return commandPaletteKeyCmd("r")
	case "Create Topic":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		m.snsSubFocus = focusTopics
		return commandPaletteKeyCmd("c")
	case "Publish Message":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		return commandPaletteKeyCmd("s")
	case "Delete Topic/Sub":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		return commandPaletteKeyCmd("d")
	case "Import YAML":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		m.snsSubFocus = focusSubs
		return commandPaletteKeyCmd("i")
	case "Edit Filter":
		if m.activeTab != panelSNS {
			_ = m.activatePanel(panelSNS)
		}
		m.snsSubFocus = focusSubs
		return commandPaletteKeyCmd("e")
	case "Create Secret":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("c")
	case "Update Secret":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("u")
	case "Reveal Value":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("v")
	case "Delete Secret":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("d")
	case "Recover Secret":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("R")
	case "Promote Version":
		if m.activeTab != panelSecrets {
			_ = m.activatePanel(panelSecrets)
		}
		return commandPaletteKeyCmd("r")
	case "Save Config":
		if m.activeTab != panelConfig {
			_ = m.activatePanel(panelConfig)
		}
		return commandPaletteKeyCmd("s")
	case "Export Snapshot":
		if m.activeTab != panelConfig {
			_ = m.activatePanel(panelConfig)
		}
		return commandPaletteKeyCmd("E")
	case "Load Snapshot":
		if m.activeTab != panelConfig {
			_ = m.activatePanel(panelConfig)
		}
		return commandPaletteKeyCmd("L")
	default:
		return nil
	}
}

func commandPaletteKeyCmd(key string) tea.Cmd {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+y":
		msg = tea.KeyMsg{Type: tea.KeyCtrlY}
	}
	return func() tea.Msg { return msg }
}

func (m *Model) renderCommandPalette() string {
	categories := make(map[string][]CommandPaletteItem)
	var catOrder []string

	for _, item := range m.commandPaletteFiltered {
		if _, exists := categories[item.Category]; !exists {
			catOrder = append(catOrder, item.Category)
		}
		categories[item.Category] = append(categories[item.Category], item)
	}

	var lines []string
	globalIndex := 0

	for _, cat := range catOrder {
		lines = append(lines, m.styles.CPCategory.Render(" "+cat))
		for _, item := range categories[cat] {
			prefix := "  "
			if globalIndex == m.commandPaletteCursor {
				prefix = m.styles.Cursor.Render("▶ ")
			}
			keyStr := m.styles.CPKey.Render(item.Key)
			label := item.Label

			if globalIndex == m.commandPaletteCursor {
				lines = append(lines, m.styles.CPSelected.Render(prefix+label)+"  "+keyStr)
			} else {
				lines = append(lines, m.styles.CPItem.Render(prefix+label)+"  "+m.styles.InfoText.Render(keyStr))
			}
			globalIndex++
		}
	}

	listContent := lipgloss.JoinVertical(lipgloss.Left, lines...)
	if listContent == "" {
		listContent = m.styles.InfoText.Render("  No matching commands")
	}

	input := m.commandPaletteInput.View()

	modalContent := lipgloss.JoinVertical(lipgloss.Left,
		input,
		"",
		listContent,
	)

	maxW := m.width - 2
	if maxW < 12 {
		maxW = 12
	}
	maxH := m.height - 2
	if maxH < 6 {
		maxH = 6
	}

	return m.styles.Modal.
		Width(maxW).
		MaxHeight(maxH).
		Render(modalContent)
}
