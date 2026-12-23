package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func newTestSettingsModel() Model {
	m := NewModel(nil, nil, nil)
	m.width = 120
	m.height = 36
	m.activeTab = panelConfig
	m.settingsFocus = focusSettingsFields
	m.loading = false
	m.showSplash = false
	m.config = &domain.AWSConfig{
		ServiceName:     "MiniStack",
		EndpointURL:     "http://localhost:4566",
		Region:          "us-east-1",
		ActiveProfile:   "default",
		EnabledServices: domain.DefaultEnabledServices(),
	}
	m.syncSettingsInputsFromConfig()
	return m
}

func TestSettings_SwitchBetweenPanelsWithTabAndHL(t *testing.T) {
	m := newTestSettingsModel()

	if m.settingsFocus != focusSettingsFields {
		t.Fatalf("expected initial focus on fields, got %v", m.settingsFocus)
	}

	// Tab switches to right actions panel
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = res.(Model)
	if m.settingsFocus != focusSettingsActions {
		t.Fatalf("expected Tab to focus actions panel, got %v", m.settingsFocus)
	}

	// Tab again switches back to left fields panel
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = res.(Model)
	if m.settingsFocus != focusSettingsFields {
		t.Fatalf("expected second Tab to return to fields panel, got %v", m.settingsFocus)
	}

	// 'l' moves to right panel
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	m = res.(Model)
	if m.settingsFocus != focusSettingsActions {
		t.Fatalf("expected 'l' to focus actions panel, got %v", m.settingsFocus)
	}

	// 'esc' returns to left panel
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = res.(Model)
	if m.settingsFocus != focusSettingsFields {
		t.Fatalf("expected Esc to return to fields panel, got %v", m.settingsFocus)
	}

	// 'right' moves to right panel, 'h' returns to left panel
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = res.(Model)
	if m.settingsFocus != focusSettingsActions {
		t.Fatalf("expected Right to focus actions panel, got %v", m.settingsFocus)
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	m = res.(Model)
	if m.settingsFocus != focusSettingsFields {
		t.Fatalf("expected 'h' to return to fields panel, got %v", m.settingsFocus)
	}
}

func TestSettings_RightPanelNavigateAndRunAction(t *testing.T) {
	m := newTestSettingsModel()
	m.settingsFocus = focusSettingsActions
	m.settingsActionIndex = 0

	// Move down twice: Test (0) -> Save (1) -> Cycle preset (2)
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = res.(Model)
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = res.(Model)
	if m.settingsActionIndex != 2 {
		t.Fatalf("expected action index 2, got %d", m.settingsActionIndex)
	}

	// Press Enter on Cycle preset
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if m.settingsInputs[settingsFieldServiceName].Value() != "LocalStack" {
		t.Fatalf("expected Cycle preset to switch Service Name to LocalStack, got %q", m.settingsInputs[settingsFieldServiceName].Value())
	}
	if !m.isSettingsDirty() {
		t.Fatalf("expected settings to be marked dirty after preset change")
	}
}

func TestSettings_ToggleMockModeDirectly(t *testing.T) {
	m := newTestSettingsModel()
	m.focusedInput = settingsFieldUseMock

	if m.isSettingsMockEnabled() {
		t.Fatalf("expected Mock Mode initially false")
	}

	// Enter toggles Mock Mode without entering text edit mode
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if m.settingsEditMode {
		t.Fatalf("expected Mock Mode toggle not to enter edit mode")
	}
	if !m.isSettingsMockEnabled() {
		t.Fatalf("expected Mock Mode to be toggled ON")
	}

	// Space toggles it back OFF without activating multi-select
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = res.(Model)
	if m.isSettingsMockEnabled() {
		t.Fatalf("expected Mock Mode to be toggled OFF")
	}
	if m.multiSelectActive {
		t.Fatalf("expected multi-select not to activate in Settings")
	}
}

func TestSettings_PanelTitlesHaveNoConflictingNumbers(t *testing.T) {
	m := newTestSettingsModel()
	view := m.renderConfigPanel()

	if strings.Contains(view, "[1] Connection") || strings.Contains(view, "[2] Status") {
		t.Errorf("expected Settings panels not to use [1]/[2] prefixes that conflict with top tabs, got:\n%s", view)
	}
	if !strings.Contains(view, "Connection & Settings") {
		t.Errorf("expected left panel title 'Connection & Settings'")
	}
	if !strings.Contains(view, "Status, Storage & Actions") {
		t.Errorf("expected right panel title 'Status, Storage & Actions'")
	}
}

func TestSettings_DisplaysLastConnTestErrorAndLatency(t *testing.T) {
	m := newTestSettingsModel()
	m.lastConnTestErr = "connection refused"
	view := m.renderConfigPanel()
	if !strings.Contains(view, "connection refused") {
		t.Errorf("expected last connection error to be rendered in Settings status panel")
	}

	m.lastConnTestErr = ""
	m.lastConnTestLatency = 42 * time.Millisecond
	view = m.renderConfigPanel()
	if !strings.Contains(view, "42 ms") {
		t.Errorf("expected latency to be rendered in Settings status panel")
	}
}

func TestSettings_ContextualFooterPriorities(t *testing.T) {
	m := newTestSettingsModel()
	m.width = 110

	// Left panel normal mode
	leftFooter := m.renderFooter()
	for _, want := range []string{"jk", "enter", "edit", "tab/hl", "save", "test", "save snap", "load snap"} {
		if !strings.Contains(leftFooter, want) {
			t.Errorf("expected left Settings footer to include %q, got %q", want, leftFooter)
		}
	}

	// Left panel on Mock Mode shows "toggle"
	m.focusedInput = settingsFieldUseMock
	mockFooter := m.renderFooter()
	if !strings.Contains(mockFooter, "toggle") {
		t.Errorf("expected footer to show 'toggle' when Mock Mode is focused, got %q", mockFooter)
	}

	// Right panel shows "run"
	m.settingsFocus = focusSettingsActions
	rightFooter := m.renderFooter()
	if !strings.Contains(rightFooter, "run") {
		t.Errorf("expected right Settings footer to include 'run', got %q", rightFooter)
	}

	// Edit mode hides non-working global shortcuts like logs/commands/help
	m.settingsFocus = focusSettingsFields
	m.focusedInput = settingsFieldServiceName
	m.settingsEditMode = true
	editFooter := m.renderFooter()
	if !strings.Contains(editFooter, "save") || !strings.Contains(editFooter, "cancel") {
		t.Errorf("expected edit footer to show save/cancel, got %q", editFooter)
	}
	if strings.Contains(editFooter, "logs") || strings.Contains(editFooter, "commands") {
		t.Errorf("expected edit footer to omit global shortcuts that do not work while typing, got %q", editFooter)
	}
}

func TestSettings_MouseClickSwitchesPanelFocus(t *testing.T) {
	m := newTestSettingsModel()
	m.settingsFocus = focusSettingsFields

	// Click on right panel area
	res, _ := m.handleListClick(90, 5)
	m = res.(Model)
	if m.settingsFocus != focusSettingsActions {
		t.Fatalf("expected mouse click on right side to focus actions panel, got %v", m.settingsFocus)
	}

	// Click on left panel area
	res, _ = m.handleListClick(20, 5)
	m = res.(Model)
	if m.settingsFocus != focusSettingsFields {
		t.Fatalf("expected mouse click on left side to focus fields panel, got %v", m.settingsFocus)
	}
}

func TestSettings_EnabledServicesChecklistModal(t *testing.T) {
	m := newTestSettingsModel()
	m.focusedInput = settingsFieldEnabledServices

	// Enter opens the services checklist modal
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if !m.showServicesModal {
		t.Fatalf("expected Enter on Enabled Services to open services modal")
	}
	if len(m.servicesModalList) != 6 {
		t.Fatalf("expected 6 services in modal (s3, sqs, sns, secrets, cloudwatch, eventbridge), got %d", len(m.servicesModalList))
	}

	// Uncheck S3 (index 0) with Space
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = res.(Model)
	if m.servicesModalList[0].checked {
		t.Fatalf("expected S3 to be unchecked after Space")
	}

	// Apply with Enter
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if m.showServicesModal {
		t.Fatalf("expected modal to close after applying")
	}
	got := m.settingsInputs[settingsFieldEnabledServices].Value()
	if got != "sqs,sns,secrets" {
		t.Fatalf("expected enabled services 'sqs,sns,secrets', got %q", got)
	}

	// Verify validation blocks confirming with zero services selected
	m.openServicesModal()
	for i := range m.servicesModalList {
		m.servicesModalList[i].checked = false
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if !m.showServicesModal || m.servicesModalErr == "" {
		t.Fatalf("expected modal to stay open with error when 0 services are checked")
	}
}

func TestSettings_SnapshotPathPickerModal_BothModes(t *testing.T) {
	m := newTestSettingsModel()
	m.focusedInput = settingsFieldSnapshotPath

	// Enter opens snapshot path picker modal in Browse mode
	res, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if !m.showSnapshotPathModal {
		t.Fatalf("expected Enter on Snapshot Path to open snapshot picker modal")
	}
	if m.snapshotPickerMode != 0 {
		t.Fatalf("expected initial mode 0 (Browse), got %d", m.snapshotPickerMode)
	}
	if cmd == nil {
		t.Fatalf("expected async directory load command")
	}

	// Simulate directory loaded message
	tmpDir := t.TempDir()
	res, _ = m.Update(snapshotDirLoadedMsg{
		Dir: tmpDir,
		Entries: []snapshotDirEntry{
			{Name: "Use this directory", Path: tmpDir, IsUse: true},
		},
	})
	m = res.(Model)

	// Press Enter on "Use this directory" applies path and closes modal
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if m.showSnapshotPathModal {
		t.Fatalf("expected modal to close after selecting directory")
	}
	if !strings.HasPrefix(m.settingsInputs[settingsFieldSnapshotPath].Value(), tmpDir) {
		t.Fatalf("expected snapshot path inside %q, got %q", tmpDir, m.settingsInputs[settingsFieldSnapshotPath].Value())
	}

	// Re-open, switch to Type Path mode with Tab, type custom path, and confirm
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = res.(Model)
	if m.snapshotPickerMode != 1 {
		t.Fatalf("expected Tab to switch to Type Path mode (1), got %d", m.snapshotPickerMode)
	}
	m.snapshotPickerInput.SetValue("/tmp/custom-stack.yaml")
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if m.showSnapshotPathModal {
		t.Fatalf("expected modal to close after confirming typed path")
	}
	if m.settingsInputs[settingsFieldSnapshotPath].Value() != "/tmp/custom-stack.yaml" {
		t.Fatalf("expected typed snapshot path '/tmp/custom-stack.yaml', got %q", m.settingsInputs[settingsFieldSnapshotPath].Value())
	}
}

func TestToast_NormalizeAndDeduplicate(t *testing.T) {
	cleaned, kind := normalizeAlertMessage("✓ Saved successfully", ToastSuccess)
	if cleaned != "Saved successfully" || kind != ToastSuccess {
		t.Fatalf("unexpected normalize result: %q, %v", cleaned, kind)
	}

	cleaned, kind = normalizeAlertMessage("⚠ Partial service outage", ToastSuccess)
	if cleaned != "Partial service outage" || kind != ToastWarning {
		t.Fatalf("expected warning detection, got %q, %v", cleaned, kind)
	}

	m := newTestSettingsModel()
	m.pushToast("✓ Configuration saved", ToastSuccess)
	m.pushToast("Configuration saved", ToastSuccess)
	if len(m.toasts) != 1 {
		t.Fatalf("expected identical toasts to deduplicate, got %d", len(m.toasts))
	}
}

func TestSecrets_JSONKeyValueAndEnvFormatting(t *testing.T) {
	raw := `{"db_host":"localhost","api-key":"secret 123"}`
	pairs, ok := parseSecretJSONPairs(raw)
	if !ok || len(pairs) != 2 {
		t.Fatalf("expected 2 parsed JSON pairs, got ok=%v len=%d", ok, len(pairs))
	}
	if pairs[0].Key != "api-key" || pairs[1].Key != "db_host" {
		t.Fatalf("expected sorted keys, got %+v", pairs)
	}

	env := formatSecretAsEnv(raw)
	if !strings.Contains(env, `API_KEY="secret 123"`) || !strings.Contains(env, "DB_HOST=localhost") {
		t.Fatalf("unexpected .env output:\n%s", env)
	}

	if got := secretFormatSummary(raw); got != "JSON (2 keys)" {
		t.Fatalf("expected 'JSON (2 keys)', got %q", got)
	}
}

func TestCloudWatchAndEventBridge_EnabledServicesAndTabs(t *testing.T) {
	m := newTestSettingsModel()
	m.config.EnabledServices = domain.AllServices()

	visible := m.visiblePanels()
	if len(visible) != 7 {
		t.Fatalf("expected 7 visible panels when all 6 services enabled + Settings, got %d", len(visible))
	}
	if p, ok := m.panelForTabIndex(5); !ok || p != panelCloudWatch {
		t.Fatalf("expected tab 5 to be CloudWatch, got %v %v", p, ok)
	}
	if p, ok := m.panelForTabIndex(6); !ok || p != panelEventBridge {
		t.Fatalf("expected tab 6 to be EventBridge, got %v %v", p, ok)
	}
	if p, ok := m.panelForTabIndex(7); !ok || p != panelConfig {
		t.Fatalf("expected tab 7 to be Settings, got %v %v", p, ok)
	}

	m.activeTab = panelCloudWatch
	m.cwLogGroups = []domain.CloudWatchLogGroup{{Name: "/aws/lambda/demo", RetentionDays: 7}}
	if view := m.renderCloudWatchPanelWithHeight(24); !strings.Contains(view, "/aws/lambda/demo") {
		t.Errorf("expected CloudWatch panel to render log group")
	}

	m.activeTab = panelEventBridge
	m.ebBuses = []domain.EventBridgeBus{{Name: "default"}}
	m.ebRules = []domain.EventBridgeRule{{Name: "orders-rule", State: "ENABLED"}}
	if view := m.renderEventBridgePanelWithHeight(24); !strings.Contains(view, "orders-rule") {
		t.Errorf("expected EventBridge panel to render rule")
	}
}

func TestFooter_DynamicPerTabAndSnapshotOnlyOnSettings(t *testing.T) {
	m := newTestSettingsModel()
	m.width = 120

	// Settings tab MUST include save snap and load snap
	m.activeTab = panelConfig
	cfgFooter := m.renderFooter()
	if !strings.Contains(cfgFooter, "save snap") || !strings.Contains(cfgFooter, "load snap") {
		t.Errorf("expected Settings footer to include save snap and load snap, got %q", cfgFooter)
	}

	// Service tabs must show their own contextual actions and NOT Settings E/L snapshot shortcuts
	cases := []struct {
		tab  activePanel
		want string
	}{
		{panelS3, "upload"},
		{panelSQS, "peek"},
		{panelSNS, "publish"},
		{panelSecrets, "inspect"},
		{panelCloudWatch, "streams"},
		{panelEventBridge, "put event"},
	}
	for _, tc := range cases {
		m.activeTab = tc.tab
		footer := m.renderFooter()
		if !strings.Contains(footer, tc.want) {
			t.Errorf("expected tab %v footer to contain %q, got %q", tc.tab, tc.want, footer)
		}
		if strings.Contains(footer, "save snap") || strings.Contains(footer, "load snap") {
			t.Errorf("expected tab %v footer not to show Settings E/L snapshot shortcuts, got %q", tc.tab, footer)
		}
	}
}

func TestSettings_ServicesModalAppliesImmediately(t *testing.T) {
	m := newTestSettingsModel()
	m.focusedInput = settingsFieldEnabledServices

	// Open Enabled Services modal
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)
	if !m.showServicesModal {
		t.Fatalf("expected services modal to open")
	}

	// Enable all 6 services via 'a' if not all checked, then Enter
	for i := range m.servicesModalList {
		m.servicesModalList[i].checked = true
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(Model)

	if m.showServicesModal {
		t.Fatalf("expected services modal to close after Enter")
	}
	if len(m.config.EnabledServices) != 6 {
		t.Fatalf("expected m.config.EnabledServices to update immediately to 6 services, got %v", m.config.EnabledServices)
	}
	if got := len(m.visiblePanels()); got != 7 {
		t.Fatalf("expected 7 visible panels immediately after enabling all services, got %d", got)
	}
}

func TestTabBar_ScalableSingleLineAndSlidingWindow(t *testing.T) {
	m := newTestSettingsModel()
	m.config.EnabledServices = domain.AllServices()

	// Medium width (105 cols): all 7 tabs fit on a single line using compact labels
	m.width = 105
	m.activeTab = panelCloudWatch
	bar := m.renderTabBar()
	if strings.Contains(bar, "\n") {
		t.Fatalf("expected tab bar to stay single-line at width 105, got:\n%s", bar)
	}
	if !strings.Contains(bar, "CW Logs") || !strings.Contains(bar, "Events") {
		t.Fatalf("expected compact CloudWatch & EventBridge labels in tab bar, got: %q", bar)
	}

	// Narrow width (58 cols): sliding window stays single-line, shows active tab and overflow arrows
	m.width = 58
	m.activeTab = panelCloudWatch
	layout := m.computeTabBarLayout()
	narrowBar := m.renderTabBar()
	if strings.Contains(narrowBar, "\n") {
		t.Fatalf("expected narrow tab bar to stay single-line, got:\n%s", narrowBar)
	}
	if !layout.hasLeft && !layout.hasRight {
		t.Fatalf("expected overflow indicators at width 58 with 7 tabs")
	}
	foundActive := false
	for _, slot := range layout.slots {
		if slot.panel == panelCloudWatch {
			foundActive = true
			break
		}
	}
	if !foundActive {
		t.Fatalf("expected active tab (CloudWatch) to always be visible in sliding window")
	}

	// Cycling with ']' and '[' navigates across all 7 tabs smoothly
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	m = res.(Model)
	if m.activeTab != panelEventBridge {
		t.Fatalf("expected ']' from CloudWatch to move to EventBridge, got %v", m.activeTab)
	}
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	m = res.(Model)
	if m.activeTab != panelCloudWatch {
		t.Fatalf("expected '[' from EventBridge to move back to CloudWatch, got %v", m.activeTab)
	}
}

func TestSnapshotModals_ExportOptionsAndImportPreview(t *testing.T) {
	m := newTestSettingsModel()
	m.width = 120
	m.height = 40

	// Open Export modal via settingsActionExport -> defaults to Structure only (.yaml)
	m.executeSettingsAction(settingsActionExport)
	if !m.showExportModal {
		t.Fatalf("expected Save Snapshot modal to open")
	}
	if m.exportModalFocus != 0 || m.exportOptions.IncludeS3Content {
		t.Fatalf("expected default export mode to be Structure only, got focus=%d opts=%+v", m.exportModalFocus, m.exportOptions)
	}
	m.exportPathInput.SetValue("/tmp/my-stack.yaml")

	// Tab switches to Full backup (.tar.gz) and updates extension automatically
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = res.(Model)
	if m.exportModalFocus != 1 || !m.exportOptions.Archive || !m.exportOptions.IncludeS3Content {
		t.Fatalf("expected Tab to switch to Full backup (.tar.gz), got focus=%d opts=%+v", m.exportModalFocus, m.exportOptions)
	}
	if !strings.HasSuffix(m.exportPathInput.Value(), ".tar.gz") {
		t.Fatalf("expected path to auto-switch to .tar.gz, got %q", m.exportPathInput.Value())
	}

	view := m.renderExportProfileModal()
	if !strings.Contains(view, "Structure only") || !strings.Contains(view, "Full backup") {
		t.Fatalf("expected simplified Save Snapshot modes to render")
	}

	// Tab again switches back to Structure only (.yaml)
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = res.(Model)
	if m.exportModalFocus != 0 || !strings.HasSuffix(m.exportPathInput.Value(), ".yaml") {
		t.Fatalf("expected second Tab to switch back to .yaml, got focus=%d path=%q", m.exportModalFocus, m.exportPathInput.Value())
	}

	// Esc closes Export modal
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = res.(Model)
	if m.showExportModal {
		t.Fatalf("expected Esc to close Save Snapshot modal")
	}

	// Open Import modal and verify preview renders cleanly
	m.executeSettingsAction(settingsActionImport)
	if !m.showImportModal {
		t.Fatalf("expected Load Snapshot modal to open")
	}
	importView := m.renderImportProfileModal()
	if !strings.Contains(importView, ".tar.gz") {
		t.Fatalf("expected simplified Load Snapshot modal subtitle")
	}
}




