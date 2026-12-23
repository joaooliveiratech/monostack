package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/pkg/config"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

func serviceKeyForPanel(panel activePanel) string {
	switch panel {
	case panelS3:
		return domain.ServiceS3
	case panelSQS:
		return domain.ServiceSQS
	case panelSNS:
		return domain.ServiceSNS
	case panelSecrets:
		return domain.ServiceSecrets
	case panelCloudWatch:
		return domain.ServiceCloudWatch
	case panelEventBridge:
		return domain.ServiceEventBridge
	default:
		return ""
	}
}

func (m Model) panelRatioFor(panel activePanel) float64 {
	if panel == panelConfig {
		return config.DefaultPanelRatio
	}
	if m.config == nil {
		return config.DefaultPanelRatio
	}

	key := serviceKeyForPanel(panel)
	if key == "" {
		return config.DefaultPanelRatio
	}

	if m.config.PanelRatios != nil {
		if value, ok := m.config.PanelRatios[key]; ok {
			return config.NormalizePanelRatio(value)
		}
	}

	return config.DefaultPanelRatio
}

func (m *Model) syncActivePanelRatio() {
	if m.activeTab == panelConfig {
		return
	}
	m.leftPanelRatio = m.panelRatioFor(m.activeTab)
}

func (m *Model) setActivePanelRatio(ratio float64) {
	ratio = config.NormalizePanelRatio(ratio)
	m.leftPanelRatio = ratio
	if m.config == nil {
		return
	}

	key := serviceKeyForPanel(m.activeTab)
	if key == "" {
		return
	}
	if m.config.PanelRatios == nil {
		m.config.PanelRatios = make(map[string]float64)
	}
	m.config.PanelRatios[key] = ratio
	m.config.LeftPanelRatio = ratio
}

const (
	settingsFieldServiceName     = 0
	settingsFieldEndpointURL     = 1
	settingsFieldRegion          = 2
	settingsFieldAccessKeyID     = 3
	settingsFieldSecretAccessKey = 4
	settingsFieldUseMock         = 5
	settingsFieldSnapshotPath    = 6
	settingsFieldEnabledServices = 7
	settingsFieldAWSProfile      = 8
	settingsFieldCount           = 9
)

type connectionPreset struct {
	Name        string
	ServiceName string
	EndpointURL string
	Region      string
	UseMock     bool
}

var connectionPresets = []connectionPreset{
	{Name: "MiniStack (local)", ServiceName: "MiniStack", EndpointURL: "http://localhost:4566", Region: "us-east-1", UseMock: false},
	{Name: "LocalStack (local)", ServiceName: "LocalStack", EndpointURL: "http://localhost:4566", Region: "us-east-1", UseMock: false},
	{Name: "AWS Cloud", ServiceName: "AWS", EndpointURL: "", Region: "us-east-1", UseMock: false},
	{Name: "Mock (offline)", ServiceName: "Mock", EndpointURL: "", Region: "us-east-1", UseMock: true},
}

func (m *Model) cycleConnectionPreset() connectionPreset {
	currentIdx := -1
	if len(m.settingsInputs) >= 6 {
		curName := strings.TrimSpace(m.settingsInputs[settingsFieldServiceName].Value())
		curEndpoint := strings.TrimSpace(m.settingsInputs[settingsFieldEndpointURL].Value())
		curMock := strings.EqualFold(strings.TrimSpace(m.settingsInputs[settingsFieldUseMock].Value()), "true")
		for i, p := range connectionPresets {
			if strings.EqualFold(curName, p.ServiceName) && strings.EqualFold(curEndpoint, p.EndpointURL) && curMock == p.UseMock {
				currentIdx = i
				break
			}
		}
	}
	next := connectionPresets[(currentIdx+1)%len(connectionPresets)]
	if len(m.settingsInputs) >= 6 {
		m.settingsInputs[settingsFieldServiceName].SetValue(next.ServiceName)
		m.settingsInputs[settingsFieldEndpointURL].SetValue(next.EndpointURL)
		if strings.TrimSpace(m.settingsInputs[settingsFieldRegion].Value()) == "" {
			m.settingsInputs[settingsFieldRegion].SetValue(next.Region)
		}
		if next.UseMock {
			m.settingsInputs[settingsFieldUseMock].SetValue("true")
		} else {
			m.settingsInputs[settingsFieldUseMock].SetValue("false")
		}
	}
	return next
}

func (m *Model) finishConfigLoad() tea.Cmd {
	if len(m.settingsInputs) < settingsFieldCount {
		m.settingsInputs = make([]textinput.Model, settingsFieldCount)
		for i := range m.settingsInputs {
			m.settingsInputs[i] = textinput.New()
			m.settingsInputs[i].Width = 44
		}
	}
	m.syncSettingsInputsFromConfig()
	m.settingsEditMode = false
	m.ensureActiveTabVisible()
	m.loading = true
	reloadCmd := m.reloadTabCmd()
	if reloadCmd == nil {
		m.loading = false
		m.markSplashReady()
	}
	cmds := []tea.Cmd{reloadCmd, m.refreshServiceHealthCmd()}
	if !m.autoSnapshotChecked && m.snapshotUseCase != nil && m.config != nil {
		m.autoSnapshotChecked = true
		cmds = append(cmds, m.autoRestoreLastSnapshotCmd())
	}
	return tea.Batch(cmds...)
}

func (m Model) panelEnabled(panel activePanel) bool {
	if panel == panelConfig {
		return true
	}
	if m.config == nil {
		return true
	}
	services := domain.NormalizeEnabledServices(m.config.EnabledServices)
	switch panel {
	case panelS3:
		return domain.ServiceEnabled(services, domain.ServiceS3)
	case panelSQS:
		return domain.ServiceEnabled(services, domain.ServiceSQS)
	case panelSNS:
		return domain.ServiceEnabled(services, domain.ServiceSNS)
	case panelSecrets:
		return domain.ServiceEnabled(services, domain.ServiceSecrets)
	case panelCloudWatch:
		return domain.ServiceEnabled(services, domain.ServiceCloudWatch)
	case panelEventBridge:
		return domain.ServiceEnabled(services, domain.ServiceEventBridge)
	default:
		return false
	}
}

func (m Model) visibleServicePanels() []activePanel {
	panels := make([]activePanel, 0, 6)
	if m.panelEnabled(panelS3) {
		panels = append(panels, panelS3)
	}
	if m.panelEnabled(panelSQS) {
		panels = append(panels, panelSQS)
	}
	if m.panelEnabled(panelSNS) {
		panels = append(panels, panelSNS)
	}
	if m.panelEnabled(panelSecrets) {
		panels = append(panels, panelSecrets)
	}
	if m.panelEnabled(panelCloudWatch) {
		panels = append(panels, panelCloudWatch)
	}
	if m.panelEnabled(panelEventBridge) {
		panels = append(panels, panelEventBridge)
	}
	return panels
}

func (m Model) visiblePanels() []activePanel {
	panels := append([]activePanel(nil), m.visibleServicePanels()...)
	panels = append(panels, panelConfig)
	return panels
}

func (m Model) firstVisibleServicePanel() activePanel {
	for _, panel := range []activePanel{panelS3, panelSQS, panelSNS, panelSecrets, panelCloudWatch, panelEventBridge} {
		if m.panelEnabled(panel) {
			return panel
		}
	}
	return panelConfig
}

func (m *Model) ensureActiveTabVisible() {
	if m.activeTab == panelConfig || m.panelEnabled(m.activeTab) {
		m.syncActivePanelRatio()
		return
	}
	m.activeTab = m.firstVisibleServicePanel()
	m.syncActivePanelRatio()
}

func (m Model) tabLabel(panel activePanel, index int) string {
	switch panel {
	case panelS3:
		return fmt.Sprintf("[%d] S3 Explorer", index)
	case panelSQS:
		return fmt.Sprintf("[%d] SQS Queues", index)
	case panelSNS:
		return fmt.Sprintf("[%d] SNS Topics", index)
	case panelSecrets:
		return fmt.Sprintf("[%d] Secrets", index)
	case panelCloudWatch:
		return fmt.Sprintf("[%d] CloudWatch", index)
	case panelEventBridge:
		return fmt.Sprintf("[%d] EventBridge", index)
	case panelConfig:
		cfgIdx := max(5, len(m.visibleServicePanels())+1)
		if cfgIdx >= 10 {
			return "[0] Settings"
		}
		return fmt.Sprintf("[%d] Settings", cfgIdx)
	default:
		return ""
	}
}

func (m Model) compactTabLabel(panel activePanel, index int) string {
	switch panel {
	case panelS3:
		return fmt.Sprintf("[%d] S3", index)
	case panelSQS:
		return fmt.Sprintf("[%d] SQS", index)
	case panelSNS:
		return fmt.Sprintf("[%d] SNS", index)
	case panelSecrets:
		return fmt.Sprintf("[%d] Secrets", index)
	case panelCloudWatch:
		return fmt.Sprintf("[%d] CW Logs", index)
	case panelEventBridge:
		return fmt.Sprintf("[%d] Events", index)
	case panelConfig:
		cfgIdx := max(5, len(m.visibleServicePanels())+1)
		if cfgIdx >= 10 {
			return "[0] Settings"
		}
		return fmt.Sprintf("[%d] Settings", cfgIdx)
	default:
		return ""
	}
}

func (m *Model) cycleTab(delta int) tea.Cmd {
	visible := m.visiblePanels()
	if len(visible) == 0 {
		return nil
	}
	cur := 0
	for i, p := range visible {
		if p == m.activeTab {
			cur = i
			break
		}
	}
	next := (cur + delta + len(visible)) % len(visible)
	return m.activatePanel(visible[next])
}

func (m Model) panelForTabIndex(index int) (activePanel, bool) {
	if index == 0 {
		return panelConfig, true
	}
	servicePanels := m.visibleServicePanels()
	settingsIdx := max(5, len(servicePanels)+1)
	if index == settingsIdx {
		return panelConfig, true
	}
	if index < 1 || index > len(servicePanels) {
		return 0, false
	}
	return servicePanels[index-1], true
}

func (m *Model) activatePanel(panel activePanel) tea.Cmd {
	if panel != panelConfig && !m.panelEnabled(panel) {
		return nil
	}
	m.activeTab = panel
	m.syncActivePanelRatio()
	m.errorMsg = ""
	m.statusMsg = ""
	m.clearSelection()
	m.clearMultiSelect()

	switch panel {
	case panelS3:
		m.s3Focus = focusBuckets
		if len(m.buckets) > 0 {
			m.loading = false
			return nil
		}
		m.loading = true
		return m.loadS3BucketsCmd()
	case panelSQS:
		m.sqsFocus = focusQueues
		m.loading = true
		return tea.Batch(m.loadSQSQueuesCmd(), m.loadSNSTopicsCmd())
	case panelSNS:
		m.loading = true
		return m.loadSNSTopicsCmd()
	case panelSecrets:
		m.secretsFocus = focusSecrets
		m.loading = true
		return m.loadSecretsCmd()
	case panelCloudWatch:
		m.cwFocus = focusCWGroups
		m.loading = true
		return m.loadCloudWatchLogGroupsCmd()
	case panelEventBridge:
		m.ebFocus = focusEBBuses
		m.loading = true
		return m.loadEventBridgeBusesCmd()
	case panelConfig:
		m.settingsFocus = focusSettingsFields
		return nil
	default:
		return nil
	}
}

func (m *Model) syncSettingsInputsFromConfig() {
	if len(m.settingsInputs) < 8 || m.config == nil {
		return
	}

	m.settingsInputs[settingsFieldServiceName].Placeholder = "MiniStack, LocalStack, or AWS"
	m.settingsInputs[settingsFieldServiceName].SetValue(m.config.ServiceName)

	m.settingsInputs[settingsFieldEndpointURL].Placeholder = "http://localhost:4566 (empty for AWS Cloud)"
	m.settingsInputs[settingsFieldEndpointURL].SetValue(m.config.EndpointURL)

	m.settingsInputs[settingsFieldRegion].Placeholder = "us-east-1"
	m.settingsInputs[settingsFieldRegion].SetValue(m.config.Region)

	m.settingsInputs[settingsFieldAccessKeyID].Placeholder = "Access Key ID (optional for AWS CLI/IAM)"
	m.settingsInputs[settingsFieldAccessKeyID].SetValue(m.config.AccessKeyID)

	m.settingsInputs[settingsFieldSecretAccessKey].Placeholder = "Secret Access Key (stored AES-256 encrypted)"
	m.settingsInputs[settingsFieldSecretAccessKey].SetValue(m.config.SecretAccessKey)
	m.settingsInputs[settingsFieldSecretAccessKey].EchoMode = textinput.EchoPassword
	m.settingsInputs[settingsFieldSecretAccessKey].EchoCharacter = '•'

	m.settingsInputs[settingsFieldUseMock].Placeholder = "true or false"
	if m.config.UseMock {
		m.settingsInputs[settingsFieldUseMock].SetValue("true")
	} else {
		m.settingsInputs[settingsFieldUseMock].SetValue("false")
	}

	m.settingsInputs[settingsFieldSnapshotPath].Placeholder = "Snapshot directory or file path"
	if m.config.SnapshotPath != "" {
		m.settingsInputs[settingsFieldSnapshotPath].SetValue(m.config.SnapshotPath)
	} else {
		m.settingsInputs[settingsFieldSnapshotPath].SetValue(usecase.DefaultSnapshotPath())
	}

	m.settingsInputs[settingsFieldEnabledServices].Placeholder = "s3,sqs,sns,secrets"
	services := domain.NormalizeEnabledServices(m.config.EnabledServices)
	m.settingsInputs[settingsFieldEnabledServices].SetValue(strings.Join(services, ","))

	if len(m.settingsInputs) > settingsFieldAWSProfile {
		m.settingsInputs[settingsFieldAWSProfile].Placeholder = "~/.aws/config profile name (optional)"
		m.settingsInputs[settingsFieldAWSProfile].SetValue(m.config.AWSProfile)
	}

	for i := range m.settingsInputs {
		m.settingsInputs[i].Blur()
	}
}

func (m Model) configFromSettingsInputs() *domain.AWSConfig {
	mockVal := strings.ToLower(strings.TrimSpace(m.settingsInputs[settingsFieldUseMock].Value()))
	useMock := mockVal == "true" || mockVal == "1" || mockVal == "yes"

	var awsProfile string
	if len(m.settingsInputs) > settingsFieldAWSProfile {
		awsProfile = strings.TrimSpace(m.settingsInputs[settingsFieldAWSProfile].Value())
	}

	cfg := &domain.AWSConfig{
		ServiceName:     strings.TrimSpace(m.settingsInputs[settingsFieldServiceName].Value()),
		EndpointURL:     strings.TrimSpace(m.settingsInputs[settingsFieldEndpointURL].Value()),
		Region:          strings.TrimSpace(m.settingsInputs[settingsFieldRegion].Value()),
		AWSProfile:      awsProfile,
		AccessKeyID:     strings.TrimSpace(m.settingsInputs[settingsFieldAccessKeyID].Value()),
		SecretAccessKey: strings.TrimSpace(m.settingsInputs[settingsFieldSecretAccessKey].Value()),
		UseMock:         useMock,
		LeftPanelRatio:  m.leftPanelRatio,
		SnapshotPath:    strings.TrimSpace(m.settingsInputs[settingsFieldSnapshotPath].Value()),
		EnabledServices: domain.NormalizeEnabledServices(splitCSVList(m.settingsInputs[settingsFieldEnabledServices].Value())),
	}

	if m.config != nil {
		cfg.PanelRatios = config.ClonePanelRatios(m.config.PanelRatios)
		cfg.Theme = m.config.Theme
		cfg.ActiveProfile = m.config.ActiveProfile
		cfg.Profiles = m.config.Profiles
		cfg.SessionToken = m.config.SessionToken
	}

	return cfg
}

type settingsActionKind int

const (
	settingsActionTest settingsActionKind = iota
	settingsActionSave
	settingsActionPreset
	settingsActionProfiles
	settingsActionTheme
	settingsActionExport
	settingsActionImport
)

type settingsQuickAction struct {
	Kind  settingsActionKind
	Key   string
	Label string
	Hint  string
}

func (m Model) settingsQuickActions() []settingsQuickAction {
	saveHint := "up to date"
	if m.isSettingsDirty() {
		saveHint = "unsaved changes"
	}
	return []settingsQuickAction{
		{Kind: settingsActionTest, Key: "t", Label: "Test connection", Hint: "probe endpoint"},
		{Kind: settingsActionSave, Key: "s", Label: "Save settings", Hint: saveHint},
		{Kind: settingsActionPreset, Key: "P", Label: "Cycle preset", Hint: m.nextPresetName()},
		{Kind: settingsActionProfiles, Key: "p", Label: "Manage profiles", Hint: m.activeProfileLabel()},
		{Kind: settingsActionTheme, Key: "T", Label: "Switch theme", Hint: themeLabel(m.currentTheme())},
		{Kind: settingsActionExport, Key: "E", Label: "Export snapshot", Hint: "YAML / .tar.gz"},
		{Kind: settingsActionImport, Key: "L", Label: "Load snapshot", Hint: "YAML / .tar.gz"},
	}
}

func (m Model) activeProfileLabel() string {
	if m.config != nil && strings.TrimSpace(m.config.ActiveProfile) != "" {
		return m.config.ActiveProfile
	}
	return "default"
}

func (m Model) nextPresetName() string {
	currentIdx := -1
	if len(m.settingsInputs) >= 6 {
		curName := strings.TrimSpace(m.settingsInputs[settingsFieldServiceName].Value())
		curEndpoint := strings.TrimSpace(m.settingsInputs[settingsFieldEndpointURL].Value())
		curMock := strings.EqualFold(strings.TrimSpace(m.settingsInputs[settingsFieldUseMock].Value()), "true")
		for i, p := range connectionPresets {
			if strings.EqualFold(curName, p.ServiceName) && strings.EqualFold(curEndpoint, p.EndpointURL) && curMock == p.UseMock {
				currentIdx = i
				break
			}
		}
	}
	return connectionPresets[(currentIdx+1)%len(connectionPresets)].ServiceName
}

func (m Model) isSettingsDirty() bool {
	if m.config == nil || len(m.settingsInputs) < 8 {
		return false
	}
	draft := m.configFromSettingsInputs()
	if strings.TrimSpace(draft.ServiceName) != strings.TrimSpace(m.config.ServiceName) ||
		strings.TrimSpace(draft.EndpointURL) != strings.TrimSpace(m.config.EndpointURL) ||
		strings.TrimSpace(draft.Region) != strings.TrimSpace(m.config.Region) ||
		strings.TrimSpace(draft.AccessKeyID) != strings.TrimSpace(m.config.AccessKeyID) ||
		strings.TrimSpace(draft.SecretAccessKey) != strings.TrimSpace(m.config.SecretAccessKey) ||
		draft.UseMock != m.config.UseMock ||
		strings.TrimSpace(draft.AWSProfile) != strings.TrimSpace(m.config.AWSProfile) {
		return true
	}

	curSnap := strings.TrimSpace(m.config.SnapshotPath)
	if curSnap == "" {
		curSnap = usecase.DefaultSnapshotPath()
	}
	if strings.TrimSpace(draft.SnapshotPath) != curSnap {
		return true
	}

	curServices := strings.Join(domain.NormalizeEnabledServices(m.config.EnabledServices), ",")
	draftServices := strings.Join(domain.NormalizeEnabledServices(draft.EnabledServices), ",")
	return curServices != draftServices
}

func (m Model) isSettingsMockEnabled() bool {
	if len(m.settingsInputs) <= settingsFieldUseMock {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(m.settingsInputs[settingsFieldUseMock].Value()))
	return v == "true" || v == "1" || v == "yes"
}

func (m *Model) toggleSettingsMockMode() tea.Cmd {
	if len(m.settingsInputs) <= settingsFieldUseMock {
		return nil
	}
	if m.isSettingsMockEnabled() {
		m.settingsInputs[settingsFieldUseMock].SetValue("false")
		return m.setStatusMessage("Mock Mode set to OFF (press [s] to save)")
	}
	m.settingsInputs[settingsFieldUseMock].SetValue("true")
	return m.setStatusMessage("Mock Mode set to ON (press [s] to save)")
}

func (m *Model) executeSettingsAction(kind settingsActionKind) tea.Cmd {
	switch kind {
	case settingsActionTest:
		testCfg := m.configFromSettingsInputs()
		m.loading = true
		return m.testConnectionCmd(testCfg)
	case settingsActionSave:
		newCfg := m.configFromSettingsInputs()
		m.loading = true
		return m.saveConfigCmd(newCfg)
	case settingsActionPreset:
		preset := m.cycleConnectionPreset()
		return m.setStatusMessage(fmt.Sprintf("Preset applied: %s (press [s] to save or [t] to test)", preset.Name))
	case settingsActionProfiles:
		m.showProfileModal = true
		m.profileCreateInput.SetValue("")
		m.profileCreateInput.Blur()
		return m.listProfilesCmd()
	case settingsActionTheme:
		next := m.cycleTheme()
		return m.pushToastCmd(themeLabel(next)+" theme enabled", ToastInfo)
	case settingsActionExport:
		snapPath := usecase.DefaultSnapshotPath()
		if m.config != nil && strings.TrimSpace(m.config.SnapshotPath) != "" {
			snapPath = m.config.SnapshotPath
		}
		displayPath := shortenHomePath(snapPath)
		lower := strings.ToLower(strings.TrimSpace(displayPath))
		if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
			m.exportOptions = usecase.ArchiveSnapshotExportOptions()
			m.exportModalFocus = 1 // 1 = Full backup (.tar.gz)
		} else {
			m.exportOptions = usecase.StructureSnapshotExportOptions()
			m.exportModalFocus = 0 // 0 = Structure only (.yaml)
		}
		m.exportPathInput.SetValue(displayPath)
		m.exportPathInput.CursorEnd()
		m.showExportModal = true
		m.exportPathInput.Focus()
		return nil
	case settingsActionImport:
		snapPath := usecase.DefaultSnapshotPath()
		if m.config != nil && strings.TrimSpace(m.config.SnapshotPath) != "" {
			snapPath = m.config.SnapshotPath
		}
		m.importPathInput.SetValue(shortenHomePath(snapPath))
		m.importPathInput.CursorEnd()
		m.showImportModal = true
		m.importPathInput.Focus()
		return nil
	default:
		return nil
	}
}

func (m Model) settingsLeftPanelWidth(totalWidth int) int {
	leftWidth := int(float64(totalWidth) * 0.54)
	if leftWidth < 46 {
		leftWidth = 46
	}
	if totalWidth-leftWidth < 42 {
		leftWidth = totalWidth - 42
	}
	return leftWidth
}

func (m *Model) syncSettingsInputWidth() {
	if len(m.settingsInputs) == 0 {
		return
	}
	totalWidth := m.width - 4
	panelWidth := totalWidth
	if totalWidth >= 92 {
		panelWidth = m.settingsLeftPanelWidth(totalWidth)
	}
	labelWidth := min(18, max(15, (panelWidth-4)/3))
	innerW := panelWidth - 2
	valueWidth := innerW - labelWidth - 8
	if valueWidth < 12 {
		valueWidth = 12
	}
	for i := range m.settingsInputs {
		m.settingsInputs[i].Width = valueWidth
	}
}

func (m *Model) openServicesModal() {
	raw := ""
	if len(m.settingsInputs) > settingsFieldEnabledServices {
		raw = m.settingsInputs[settingsFieldEnabledServices].Value()
	}
	enabled := domain.NormalizeEnabledServices(splitCSVList(raw))

	m.servicesModalList = []toggleOption{
		{label: "S3 Explorer — Buckets & Objects", arn: domain.ServiceS3, checked: domain.ServiceEnabled(enabled, domain.ServiceS3)},
		{label: "SQS Queues — Queues, Peek & DLQ Redrive", arn: domain.ServiceSQS, checked: domain.ServiceEnabled(enabled, domain.ServiceSQS)},
		{label: "SNS Topics — Topics & Subscriptions", arn: domain.ServiceSNS, checked: domain.ServiceEnabled(enabled, domain.ServiceSNS)},
		{label: "Secrets Manager — Secrets & Versions", arn: domain.ServiceSecrets, checked: domain.ServiceEnabled(enabled, domain.ServiceSecrets)},
		{label: "CloudWatch Logs — Log Groups & Streams", arn: domain.ServiceCloudWatch, checked: domain.ServiceEnabled(enabled, domain.ServiceCloudWatch)},
		{label: "EventBridge — Buses, Rules & PutEvents", arn: domain.ServiceEventBridge, checked: domain.ServiceEnabled(enabled, domain.ServiceEventBridge)},
	}
	m.servicesModalCursor = 0
	m.servicesModalErr = ""
	m.showServicesModal = true
}

func (m Model) formatEnabledServicesDisplay(raw string) string {
	services := domain.NormalizeEnabledServices(splitCSVList(raw))
	labels := make([]string, 0, len(services))
	for _, svc := range services {
		switch svc {
		case domain.ServiceS3:
			labels = append(labels, "S3")
		case domain.ServiceSQS:
			labels = append(labels, "SQS")
		case domain.ServiceSNS:
			labels = append(labels, "SNS")
		case domain.ServiceSecrets:
			labels = append(labels, "Secrets")
		case domain.ServiceCloudWatch:
			labels = append(labels, "CloudWatch")
		case domain.ServiceEventBridge:
			labels = append(labels, "EventBridge")
		}
	}
	if len(labels) == 0 {
		return "(none)"
	}
	return strings.Join(labels, " · ")
}

func (m *Model) openSnapshotPathModal() tea.Cmd {
	current := ""
	if len(m.settingsInputs) > settingsFieldSnapshotPath {
		current = strings.TrimSpace(m.settingsInputs[settingsFieldSnapshotPath].Value())
	}
	if current == "" {
		current = usecase.DefaultSnapshotPath()
	}

	expanded := expandPath(current)
	fileName := "monostack-snapshot.yaml"
	startDir := expanded
	lower := strings.ToLower(expanded)
	if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
		fileName = filepath.Base(expanded)
		startDir = filepath.Dir(expanded)
	}

	m.snapshotPickerMode = 0
	m.snapshotPickerDir = startDir
	m.snapshotPickerFile = fileName
	m.snapshotPickerCursor = 0
	m.snapshotPickerErr = ""
	m.snapshotPickerLoading = true
	m.snapshotPickerEntries = nil
	m.snapshotPickerInput.SetValue(current)
	m.snapshotPickerInput.Blur()
	m.showSnapshotPathModal = true

	return m.loadSnapshotDirCmd(startDir)
}

func (m Model) snapshotTargetPathForDir(dir string) string {
	fileName := strings.TrimSpace(m.snapshotPickerFile)
	if fileName == "" {
		fileName = "monostack-snapshot.yaml"
	}
	return filepath.Join(dir, fileName)
}
