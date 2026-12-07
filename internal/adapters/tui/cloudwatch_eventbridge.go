package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

type cloudWatchPanelState struct {
	cwLogGroups          []domain.CloudWatchLogGroup
	selectedCWGroupIndex int
	cwLogStreams         []domain.CloudWatchLogStream
	selectedCWStreamIdx  int
	cwLogEvents          []domain.CloudWatchLogEvent
	cwFocus              focusArea
	cwStreamsLoadedFor   string

	showCWCreateGroupModal  bool
	cwCreateGroupInput      textinput.Model
	showCWDeleteGroupConfirm bool
	cwDeleteGroupName       string
	showCWEventsModal       bool
	cwEventsViewport        viewport.Model
	cwEventsTitle           string
}

type eventBridgePanelState struct {
	ebBuses             []domain.EventBridgeBus
	selectedEBBusIndex  int
	ebRules             []domain.EventBridgeRule
	selectedEBRuleIndex int
	ebFocus             focusArea
	ebRulesLoadedFor    string

	showEBCreateBusModal   bool
	ebCreateBusInput       textinput.Model
	showEBDeleteBusConfirm bool
	ebDeleteBusName        string
	showEBPutEventModal    bool
	ebEventSourceInput     textinput.Model
	ebEventDetailTypeInput textinput.Model
	ebEventDetailTextarea  textarea.Model
	ebEventFocusField      int
}

type cwLogGroupsLoadedMsg struct {
	Groups []domain.CloudWatchLogGroup
}

type cwLogStreamsLoadedMsg struct {
	GroupName string
	Streams   []domain.CloudWatchLogStream
}

type cwLogEventsLoadedMsg struct {
	GroupName  string
	StreamName string
	Events     []domain.CloudWatchLogEvent
}

type cwLogGroupCreatedMsg struct {
	Name string
}

type cwLogGroupDeletedMsg struct {
	Name string
}

type ebBusesLoadedMsg struct {
	Buses []domain.EventBridgeBus
}

type ebRulesLoadedMsg struct {
	BusName string
	Rules   []domain.EventBridgeRule
}

type ebEventPublishedMsg struct {
	BusName    string
	DetailType string
}

type ebBusCreatedMsg struct {
	Name string
}

type ebBusDeletedMsg struct {
	Name string
}

func newCloudWatchPanelState() cloudWatchPanelState {
	createIn := textinput.New()
	createIn.Placeholder = "/aws/lambda/my-service"
	createIn.Width = 48
	return cloudWatchPanelState{
		cwFocus:            focusCWGroups,
		cwCreateGroupInput: createIn,
		cwEventsViewport:   viewport.New(60, 18),
	}
}

func newEventBridgePanelState() eventBridgePanelState {
	busIn := textinput.New()
	busIn.Placeholder = "orders-event-bus"
	busIn.Width = 44

	srcIn := textinput.New()
	srcIn.Placeholder = "com.app.orders"
	srcIn.Width = 48

	dtIn := textinput.New()
	dtIn.Placeholder = "OrderCreated"
	dtIn.Width = 48

	detailTA := textarea.New()
	detailTA.Placeholder = `{"orderId": "ord-123", "total": 99.90}`
	detailTA.SetWidth(52)
	detailTA.SetHeight(6)
	detailTA.ShowLineNumbers = false

	return eventBridgePanelState{
		ebFocus:                focusEBBuses,
		ebCreateBusInput:       busIn,
		ebEventSourceInput:     srcIn,
		ebEventDetailTypeInput: dtIn,
		ebEventDetailTextarea:  detailTA,
	}
}

func (m *Model) loadCloudWatchLogGroupsCmd() tea.Cmd {
	return func() tea.Msg {
		if m.awsUseCase == nil || m.config == nil {
			return cwLogGroupsLoadedMsg{}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		groups, err := m.awsUseCase.ListCloudWatchLogGroups(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		return cwLogGroupsLoadedMsg{Groups: groups}
	}
}

func (m *Model) loadCloudWatchLogStreamsCmd(groupName string) tea.Cmd {
	return func() tea.Msg {
		if m.awsUseCase == nil || m.config == nil || strings.TrimSpace(groupName) == "" {
			return cwLogStreamsLoadedMsg{GroupName: groupName}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		streams, err := m.awsUseCase.ListCloudWatchLogStreams(ctx, m.config, groupName)
		if err != nil {
			return errMsg{Error: err}
		}
		return cwLogStreamsLoadedMsg{GroupName: groupName, Streams: streams}
	}
}

func (m *Model) loadCloudWatchLogEventsCmd(groupName, streamName string) tea.Cmd {
	return func() tea.Msg {
		if m.awsUseCase == nil || m.config == nil {
			return cwLogEventsLoadedMsg{GroupName: groupName, StreamName: streamName}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		events, err := m.awsUseCase.GetCloudWatchLogEvents(ctx, m.config, groupName, streamName, 100)
		if err != nil {
			return errMsg{Error: err}
		}
		return cwLogEventsLoadedMsg{GroupName: groupName, StreamName: streamName, Events: events}
	}
}

func (m *Model) createCloudWatchLogGroupCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.awsUseCase.CreateCloudWatchLogGroup(ctx, m.config, name); err != nil {
			return errMsg{Error: err}
		}
		return cwLogGroupCreatedMsg{Name: name}
	}
}

func (m *Model) deleteCloudWatchLogGroupCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.awsUseCase.DeleteCloudWatchLogGroup(ctx, m.config, name); err != nil {
			return errMsg{Error: err}
		}
		return cwLogGroupDeletedMsg{Name: name}
	}
}

func (m *Model) loadEventBridgeBusesCmd() tea.Cmd {
	return func() tea.Msg {
		if m.awsUseCase == nil || m.config == nil {
			return ebBusesLoadedMsg{}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		buses, err := m.awsUseCase.ListEventBridgeBuses(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		return ebBusesLoadedMsg{Buses: buses}
	}
}

func (m *Model) loadEventBridgeRulesCmd(busName string) tea.Cmd {
	return func() tea.Msg {
		if m.awsUseCase == nil || m.config == nil || strings.TrimSpace(busName) == "" {
			return ebRulesLoadedMsg{BusName: busName}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rules, err := m.awsUseCase.ListEventBridgeRules(ctx, m.config, busName)
		if err != nil {
			return errMsg{Error: err}
		}
		return ebRulesLoadedMsg{BusName: busName, Rules: rules}
	}
}

func (m *Model) putEventBridgeEventCmd(busName, source, detailType, detailJSON string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.awsUseCase.PutEventBridgeEvent(ctx, m.config, busName, source, detailType, detailJSON); err != nil {
			return errMsg{Error: err}
		}
		return ebEventPublishedMsg{BusName: busName, DetailType: detailType}
	}
}

func (m *Model) createEventBridgeBusCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.awsUseCase.CreateEventBridgeBus(ctx, m.config, name); err != nil {
			return errMsg{Error: err}
		}
		return ebBusCreatedMsg{Name: name}
	}
}

func (m *Model) deleteEventBridgeBusCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.awsUseCase.DeleteEventBridgeBus(ctx, m.config, name); err != nil {
			return errMsg{Error: err}
		}
		return ebBusDeletedMsg{Name: name}
	}
}

func (m *Model) handleCloudWatchModals(msg tea.KeyMsg) (bool, tea.Cmd) {
	if m.showCWEventsModal {
		switch msg.String() {
		case "esc", "q":
			m.showCWEventsModal = false
			return true, nil
		case "up", "k":
			m.cwEventsViewport.LineUp(1)
			return true, nil
		case "down", "j":
			m.cwEventsViewport.LineDown(1)
			return true, nil
		case "pgup", "b":
			m.cwEventsViewport.HalfViewUp()
			return true, nil
		case "pgdown", "f":
			m.cwEventsViewport.HalfViewDown()
			return true, nil
		}
		return true, nil
	}

	if m.showCWCreateGroupModal {
		switch msg.String() {
		case "esc":
			m.showCWCreateGroupModal = false
			m.cwCreateGroupInput.Blur()
			return true, nil
		case "enter":
			name := strings.TrimSpace(m.cwCreateGroupInput.Value())
			if name == "" {
				return true, m.setErrorMessage("Log group name cannot be empty")
			}
			m.showCWCreateGroupModal = false
			m.cwCreateGroupInput.Blur()
			m.loading = true
			return true, m.createCloudWatchLogGroupCmd(name)
		default:
			var cmd tea.Cmd
			m.cwCreateGroupInput, cmd = m.cwCreateGroupInput.Update(msg)
			return true, cmd
		}
	}

	if m.showCWDeleteGroupConfirm {
		switch strings.ToLower(msg.String()) {
		case "y", "enter":
			name := m.cwDeleteGroupName
			m.showCWDeleteGroupConfirm = false
			m.loading = true
			return true, m.deleteCloudWatchLogGroupCmd(name)
		case "n", "esc":
			m.showCWDeleteGroupConfirm = false
			return true, nil
		}
		return true, nil
	}

	return false, nil
}

func (m *Model) handleEventBridgeModals(msg tea.KeyMsg) (bool, tea.Cmd) {
	if m.showEBCreateBusModal {
		switch msg.String() {
		case "esc":
			m.showEBCreateBusModal = false
			m.ebCreateBusInput.Blur()
			return true, nil
		case "enter":
			name := strings.TrimSpace(m.ebCreateBusInput.Value())
			if name == "" {
				return true, m.setErrorMessage("Event bus name cannot be empty")
			}
			m.showEBCreateBusModal = false
			m.ebCreateBusInput.Blur()
			m.loading = true
			return true, m.createEventBridgeBusCmd(name)
		default:
			var cmd tea.Cmd
			m.ebCreateBusInput, cmd = m.ebCreateBusInput.Update(msg)
			return true, cmd
		}
	}

	if m.showEBDeleteBusConfirm {
		switch strings.ToLower(msg.String()) {
		case "y", "enter":
			name := m.ebDeleteBusName
			m.showEBDeleteBusConfirm = false
			m.loading = true
			return true, m.deleteEventBridgeBusCmd(name)
		case "n", "esc":
			m.showEBDeleteBusConfirm = false
			return true, nil
		}
		return true, nil
	}

	if m.showEBPutEventModal {
		switch msg.String() {
		case "esc":
			m.showEBPutEventModal = false
			m.ebEventSourceInput.Blur()
			m.ebEventDetailTypeInput.Blur()
			m.ebEventDetailTextarea.Blur()
			return true, nil
		case "tab":
			m.ebEventFocusField = (m.ebEventFocusField + 1) % 3
			m.syncEBEventFocus()
			return true, nil
		case "shift+tab":
			m.ebEventFocusField = (m.ebEventFocusField + 2) % 3
			m.syncEBEventFocus()
			return true, nil
		case "ctrl+s":
			source := strings.TrimSpace(m.ebEventSourceInput.Value())
			detailType := strings.TrimSpace(m.ebEventDetailTypeInput.Value())
			detail := strings.TrimSpace(m.ebEventDetailTextarea.Value())
			if source == "" || detailType == "" {
				return true, m.setErrorMessage("Source and Detail-Type are required")
			}
			if detail == "" {
				detail = "{}"
			}
			if !json.Valid([]byte(detail)) {
				return true, m.setErrorMessage("Event detail must be valid JSON")
			}
			busName := "default"
			if m.selectedEBBusIndex >= 0 && m.selectedEBBusIndex < len(m.ebBuses) {
				busName = m.ebBuses[m.selectedEBBusIndex].Name
			}
			m.showEBPutEventModal = false
			m.ebEventSourceInput.Blur()
			m.ebEventDetailTypeInput.Blur()
			m.ebEventDetailTextarea.Blur()
			m.loading = true
			return true, m.putEventBridgeEventCmd(busName, source, detailType, detail)
		default:
			var cmd tea.Cmd
			switch m.ebEventFocusField {
			case 0:
				m.ebEventSourceInput, cmd = m.ebEventSourceInput.Update(msg)
			case 1:
				m.ebEventDetailTypeInput, cmd = m.ebEventDetailTypeInput.Update(msg)
			default:
				m.ebEventDetailTextarea, cmd = m.ebEventDetailTextarea.Update(msg)
			}
			return true, cmd
		}
	}

	return false, nil
}

func (m *Model) syncEBEventFocus() {
	m.ebEventSourceInput.Blur()
	m.ebEventDetailTypeInput.Blur()
	m.ebEventDetailTextarea.Blur()
	switch m.ebEventFocusField {
	case 0:
		m.ebEventSourceInput.Focus()
	case 1:
		m.ebEventDetailTypeInput.Focus()
	default:
		m.ebEventDetailTextarea.Focus()
	}
}

func (m *Model) handleCloudWatchKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.cwFocus == focusCWGroups {
			if m.selectedCWGroupIndex > 0 {
				m.selectedCWGroupIndex--
				return true, m.loadSelectedCWStreamsCmd()
			}
		} else if m.selectedCWStreamIdx > 0 {
			m.selectedCWStreamIdx--
		}
		return true, nil
	case "down", "j":
		if m.cwFocus == focusCWGroups {
			if m.selectedCWGroupIndex < len(m.cwLogGroups)-1 {
				m.selectedCWGroupIndex++
				return true, m.loadSelectedCWStreamsCmd()
			}
		} else if m.selectedCWStreamIdx < len(m.cwLogStreams)-1 {
			m.selectedCWStreamIdx++
		}
		return true, nil
	case "tab":
		if m.cwFocus == focusCWGroups && len(m.cwLogStreams) > 0 {
			m.cwFocus = focusCWStreams
			if m.selectedCWStreamIdx >= len(m.cwLogStreams) {
				m.selectedCWStreamIdx = 0
			}
		} else {
			m.cwFocus = focusCWGroups
		}
		return true, nil
	case "right", "l":
		if m.cwFocus == focusCWGroups && len(m.cwLogStreams) > 0 {
			m.cwFocus = focusCWStreams
			if m.selectedCWStreamIdx >= len(m.cwLogStreams) {
				m.selectedCWStreamIdx = 0
			}
		}
		return true, nil
	case "left", "h", "esc":
		if m.cwFocus == focusCWStreams {
			m.cwFocus = focusCWGroups
			return true, nil
		}
	case "enter", "v":
		if m.cwFocus == focusCWGroups {
			if len(m.cwLogStreams) > 0 {
				m.cwFocus = focusCWStreams
				m.selectedCWStreamIdx = 0
				return true, nil
			}
			return true, m.loadSelectedCWStreamsCmd()
		}
		if m.selectedCWGroupIndex < len(m.cwLogGroups) && m.selectedCWStreamIdx < len(m.cwLogStreams) {
			g := m.cwLogGroups[m.selectedCWGroupIndex].Name
			s := m.cwLogStreams[m.selectedCWStreamIdx].Name
			m.loading = true
			return true, m.loadCloudWatchLogEventsCmd(g, s)
		}
		return true, nil
	case "c":
		m.cwCreateGroupInput.SetValue("")
		m.cwCreateGroupInput.Focus()
		m.showCWCreateGroupModal = true
		return true, nil
	case "d":
		if m.cwFocus == focusCWGroups && len(m.cwLogGroups) > 0 && m.selectedCWGroupIndex < len(m.cwLogGroups) {
			m.cwDeleteGroupName = m.cwLogGroups[m.selectedCWGroupIndex].Name
			m.showCWDeleteGroupConfirm = true
			return true, nil
		}
	case "r":
		m.loading = true
		return true, m.loadCloudWatchLogGroupsCmd()
	}
	return false, nil
}

func (m *Model) loadSelectedCWStreamsCmd() tea.Cmd {
	if len(m.cwLogGroups) == 0 || m.selectedCWGroupIndex >= len(m.cwLogGroups) {
		m.cwLogStreams = nil
		return nil
	}
	group := m.cwLogGroups[m.selectedCWGroupIndex].Name
	m.cwStreamsLoadedFor = group
	return m.loadCloudWatchLogStreamsCmd(group)
}

func (m *Model) handleEventBridgeKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.ebFocus == focusEBBuses {
			if m.selectedEBBusIndex > 0 {
				m.selectedEBBusIndex--
				return true, m.loadSelectedEBRulesCmd()
			}
		} else if m.selectedEBRuleIndex > 0 {
			m.selectedEBRuleIndex--
		}
		return true, nil
	case "down", "j":
		if m.ebFocus == focusEBBuses {
			if m.selectedEBBusIndex < len(m.ebBuses)-1 {
				m.selectedEBBusIndex++
				return true, m.loadSelectedEBRulesCmd()
			}
		} else if m.selectedEBRuleIndex < len(m.ebRules)-1 {
			m.selectedEBRuleIndex++
		}
		return true, nil
	case "tab":
		if m.ebFocus == focusEBBuses && len(m.ebRules) > 0 {
			m.ebFocus = focusEBRules
			if m.selectedEBRuleIndex >= len(m.ebRules) {
				m.selectedEBRuleIndex = 0
			}
		} else {
			m.ebFocus = focusEBBuses
		}
		return true, nil
	case "right", "l":
		if m.ebFocus == focusEBBuses && len(m.ebRules) > 0 {
			m.ebFocus = focusEBRules
			if m.selectedEBRuleIndex >= len(m.ebRules) {
				m.selectedEBRuleIndex = 0
			}
		}
		return true, nil
	case "left", "h", "esc":
		if m.ebFocus == focusEBRules {
			m.ebFocus = focusEBBuses
			return true, nil
		}
	case "s":
		m.ebEventSourceInput.SetValue("com.monostack.app")
		m.ebEventDetailTypeInput.SetValue("TestEvent")
		m.ebEventDetailTextarea.SetValue(`{"status": "ok"}`)
		m.ebEventFocusField = 0
		m.syncEBEventFocus()
		m.showEBPutEventModal = true
		return true, nil
	case "c":
		m.ebCreateBusInput.SetValue("")
		m.ebCreateBusInput.Focus()
		m.showEBCreateBusModal = true
		return true, nil
	case "d":
		if m.ebFocus == focusEBBuses && len(m.ebBuses) > 0 && m.selectedEBBusIndex < len(m.ebBuses) {
			name := m.ebBuses[m.selectedEBBusIndex].Name
			if name == "default" {
				return true, m.setErrorMessage("Cannot delete the default EventBridge bus")
			}
			m.ebDeleteBusName = name
			m.showEBDeleteBusConfirm = true
			return true, nil
		}
	case "r":
		m.loading = true
		return true, m.loadEventBridgeBusesCmd()
	}
	return false, nil
}

func (m *Model) loadSelectedEBRulesCmd() tea.Cmd {
	if len(m.ebBuses) == 0 || m.selectedEBBusIndex >= len(m.ebBuses) {
		m.ebRules = nil
		return nil
	}
	bus := m.ebBuses[m.selectedEBBusIndex].Name
	m.ebRulesLoadedFor = bus
	return m.loadEventBridgeRulesCmd(bus)
}

func (m Model) renderCloudWatchPanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelCloudWatch))
	if leftWidth < 24 {
		leftWidth = 24
	}
	rightWidth := m.width - 4 - leftWidth
	innerHeight := height - 2
	tc := m.themeColors()

	var leftB strings.Builder
	if len(m.cwLogGroups) == 0 {
		leftB.WriteString(m.styles.InfoText.Render("  No log groups found (press [c] to create)"))
	} else {
		leftB.WriteString(m.styles.InfoText.Render(fmt.Sprintf("   %s", pluralize(len(m.cwLogGroups), "log group", "log groups"))) + "\n")
		hdr := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true).Render("   Log Group")
		leftB.WriteString(truncateToWidth(hdr, leftWidth-2) + "\n")
		leftB.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

		maxVis := max(1, innerHeight-3)
		start, end := visibleRange(len(m.cwLogGroups), m.selectedCWGroupIndex, maxVis)
		for i := start; i < end; i++ {
			g := m.cwLogGroups[i]
			label := g.Name
			if g.RetentionDays > 0 {
				label = fmt.Sprintf("%s (%dd)", g.Name, g.RetentionDays)
			}
			leftB.WriteString(m.renderLine(selectionNone, i, m.selectedCWGroupIndex, label, leftWidth-2, m.cwFocus == focusCWGroups) + "\n")
		}
	}
	leftPanel := m.renderTitledPanel(leftWidth, height, "Log Groups", leftB.String(), m.cwFocus == focusCWGroups, lipgloss.Color(tc.Cyan))

	var rightB strings.Builder
	if len(m.cwLogGroups) == 0 || m.selectedCWGroupIndex >= len(m.cwLogGroups) {
		rightB.WriteString(m.styles.InfoText.Render("  Select a log group to view streams"))
	} else {
		g := m.cwLogGroups[m.selectedCWGroupIndex]
		rightB.WriteString(m.renderSectionCaption("Group Details") + "\n")
		rightB.WriteString(m.renderDetailLine("Name", g.Name, rightWidth-4) + "\n")
		retStr := "Never expire"
		if g.RetentionDays > 0 {
			retStr = fmt.Sprintf("%d days", g.RetentionDays)
		}
		rightB.WriteString(m.renderDetailLine("Retention", retStr+" · "+humanBytes(g.StoredBytes), rightWidth-4) + "\n\n")

		rightB.WriteString(m.renderSectionCaption("Log Streams") + "\n")
		if len(m.cwLogStreams) == 0 {
			rightB.WriteString(m.styles.InfoText.Render("  No log streams in this group") + "\n")
		} else {
			maxVis := max(1, innerHeight-6)
			start, end := visibleRange(len(m.cwLogStreams), m.selectedCWStreamIdx, maxVis)
			for i := start; i < end; i++ {
				s := m.cwLogStreams[i]
				line := s.Name
				if s.LastEventTime != "" {
					line = fmt.Sprintf("%s · %s", s.Name, formatFriendlyDate(s.LastEventTime))
				}
				rightB.WriteString(m.renderLine(selectionNone, i, m.selectedCWStreamIdx, line, rightWidth-4, m.cwFocus == focusCWStreams) + "\n")
			}
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, "Log Streams & Events", rightB.String(), m.cwFocus == focusCWStreams, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func (m Model) renderEventBridgePanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelEventBridge))
	if leftWidth < 24 {
		leftWidth = 24
	}
	rightWidth := m.width - 4 - leftWidth
	innerHeight := height - 2
	tc := m.themeColors()

	var leftB strings.Builder
	if len(m.ebBuses) == 0 {
		leftB.WriteString(m.styles.InfoText.Render("  No event buses found (press [c] to create)"))
	} else {
		leftB.WriteString(m.styles.InfoText.Render(fmt.Sprintf("   %s", pluralize(len(m.ebBuses), "event bus", "event buses"))) + "\n")
		hdr := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true).Render("   Event Bus")
		leftB.WriteString(truncateToWidth(hdr, leftWidth-2) + "\n")
		leftB.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

		maxVis := max(1, innerHeight-3)
		start, end := visibleRange(len(m.ebBuses), m.selectedEBBusIndex, maxVis)
		for i := start; i < end; i++ {
			b := m.ebBuses[i]
			leftB.WriteString(m.renderLine(selectionNone, i, m.selectedEBBusIndex, b.Name, leftWidth-2, m.ebFocus == focusEBBuses) + "\n")
		}
	}
	leftPanel := m.renderTitledPanel(leftWidth, height, "Event Buses", leftB.String(), m.ebFocus == focusEBBuses, lipgloss.Color(tc.Cyan))

	var rightB strings.Builder
	if len(m.ebBuses) == 0 || m.selectedEBBusIndex >= len(m.ebBuses) {
		rightB.WriteString(m.styles.InfoText.Render("  Select an event bus to view rules"))
	} else {
		bus := m.ebBuses[m.selectedEBBusIndex]
		rightB.WriteString(m.renderSectionCaption("Bus Details") + "\n")
		rightB.WriteString(m.renderDetailLine("Bus", bus.Name, rightWidth-4) + "\n")
		if bus.ARN != "" {
			rightB.WriteString(m.renderDetailLine("ARN", bus.ARN, rightWidth-4) + "\n")
		}
		rightB.WriteString("\n" + m.renderSectionCaption(fmt.Sprintf("Rules (%d)", len(m.ebRules))) + "\n")
		if len(m.ebRules) == 0 {
			rightB.WriteString(m.styles.InfoText.Render("  No rules configured on this bus") + "\n")
		} else {
			maxVis := max(1, innerHeight-8)
			start, end := visibleRange(len(m.ebRules), m.selectedEBRuleIndex, maxVis)
			for i := start; i < end; i++ {
				r := m.ebRules[i]
				stateTag := r.State
				if stateTag == "" {
					stateTag = "ENABLED"
				}
				trigger := r.ScheduleExpression
				if trigger == "" && r.EventPattern != "" {
					trigger = "pattern"
				}
				line := fmt.Sprintf("%s [%s]", r.Name, stateTag)
				if trigger != "" {
					line += " · " + trigger
				}
				rightB.WriteString(m.renderLine(selectionNone, i, m.selectedEBRuleIndex, line, rightWidth-4, m.ebFocus == focusEBRules) + "\n")
			}

			if m.selectedEBRuleIndex >= 0 && m.selectedEBRuleIndex < len(m.ebRules) {
				sel := m.ebRules[m.selectedEBRuleIndex]
				rightB.WriteString("\n" + m.renderSectionCaption("Selected Rule") + "\n")
				if sel.Description != "" {
					rightB.WriteString(m.renderDetailLine("Desc", sel.Description, rightWidth-4) + "\n")
				}
				if sel.EventPattern != "" {
					rightB.WriteString(m.renderDetailLine("Pattern", sel.EventPattern, rightWidth-4) + "\n")
				}
				if len(sel.Targets) > 0 {
					rightB.WriteString(m.renderDetailLine("Targets", strings.Join(sel.Targets, ", "), rightWidth-4) + "\n")
				}
			}
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, "Rules & Targets", rightB.String(), m.ebFocus == focusEBRules, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func (m Model) renderCWEventsModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := max(52, m.cwEventsViewport.Width+2)
	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	var b strings.Builder
	b.WriteString(m.renderModalLine(titleStyle.Render("Log Events — "+truncateToWidth(m.cwEventsTitle, modalW-14)), modalW) + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.cwEventsViewport.View() + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "j/k", "scroll", "f/b", "page", "Esc", "close"))
	return b.String()
}

func (m Model) renderCWCreateGroupModal() string {
	return m.renderInputModal("Create CloudWatch Log Group", "Create a new log group on the active endpoint", "Log group name:", m.cwCreateGroupInput.View(), "create")
}

func (m Model) renderCWDeleteGroupConfirmModal() string {
	return m.renderConfirmModal(
		"Delete Log Group?",
		fmt.Sprintf("Permanently delete CloudWatch log group %q and all its streams?", m.cwDeleteGroupName),
		"This action cannot be undone.",
		isRealAWS(m.config),
	)
}

func (m Model) renderEBCreateBusModal() string {
	return m.renderInputModal("Create EventBridge Bus", "Create a custom EventBridge bus", "Bus name:", m.ebCreateBusInput.View(), "create")
}

func (m Model) renderEBDeleteBusConfirmModal() string {
	return m.renderConfirmModal(
		"Delete Event Bus?",
		fmt.Sprintf("Delete EventBridge bus %q?", m.ebDeleteBusName),
		"Rules attached to this bus will stop receiving events.",
		isRealAWS(m.config),
	)
}

func (m Model) renderEBPutEventModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := 60
	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	activeLbl := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)

	busName := "default"
	if m.selectedEBBusIndex >= 0 && m.selectedEBBusIndex < len(m.ebBuses) {
		busName = m.ebBuses[m.selectedEBBusIndex].Name
	}

	lbl := func(idx int, text string) string {
		if m.ebEventFocusField == idx {
			return activeLbl.Render("▶ " + text)
		}
		return subStyle.Render("  " + text)
	}

	var b strings.Builder
	b.WriteString(m.renderModalLine(titleStyle.Render("Put EventBridge Event — "+busName), modalW) + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalLine(lbl(0, "Source:"), modalW) + "\n")
	b.WriteString(m.renderModalLine(m.ebEventSourceInput.View(), modalW) + "\n")
	b.WriteString(m.renderModalLine(lbl(1, "Detail-Type:"), modalW) + "\n")
	b.WriteString(m.renderModalLine(m.ebEventDetailTypeInput.View(), modalW) + "\n")
	b.WriteString(m.renderModalLine(lbl(2, "Detail (JSON):"), modalW) + "\n")
	b.WriteString(m.ebEventDetailTextarea.View() + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Ctrl+S", "send", "Tab", "next field", "Esc", "cancel"))
	return b.String()
}
