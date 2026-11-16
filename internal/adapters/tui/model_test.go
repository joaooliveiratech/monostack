package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

func mkModel() Model {
	s3 := &mockS3Manager{}
	sqs := &mockSQSManager{}
	sns := &mockSNSManager{}
	cfg := &mockConfigStore{}

	awsUC := usecase.NewAWSUseCase(s3, sqs, sns, &mockSecretsManager{})
	cfgUC := usecase.NewConfigUseCase(cfg)
	snapshotUC := usecase.NewSnapshotUseCase(awsUC, cfgUC)
	return NewModel(awsUC, cfgUC, snapshotUC)
}

func TestNewModel_InitialState(t *testing.T) {
	m := mkModel()

	if m.activeTab != panelS3 {
		t.Errorf("expected activeTab panelS3, got %v", m.activeTab)
	}
	if m.leftPanelRatio != 0.5 {
		t.Errorf("expected leftPanelRatio 0.5, got %f", m.leftPanelRatio)
	}
	if m.loading != true {
		t.Error("expected loading to be true initially")
	}
	if m.showHelpModal {
		t.Error("expected showHelpModal to be false")
	}
	if m.showPeekModal {
		t.Error("expected showPeekModal to be false")
	}
	if m.showSqsSendModal {
		t.Error("expected showSqsSendModal to be false")
	}
	if m.showSnsPublishModal {
		t.Error("expected showSnsPublishModal to be false")
	}
}

func TestModel_Init(t *testing.T) {
	m := mkModel()
	cmd := m.Init()
	if cmd == nil {
		t.Error("expected Init to return a command")
	}
}

func TestModel_VersionConstant(t *testing.T) {
	if Version == "" {
		t.Error("expected Version to be non-empty")
	}
	if Version != "0.1.6" {
		t.Fatalf("expected Version to be 0.1.6, got %q", Version)
	}
}

func TestModel_StylesNotPanic(t *testing.T) {
	m := mkModel()

	_ = m.styles.Header.Render("test")
	_ = m.styles.Footer.Render("test")
	_ = m.styles.ActiveTab.Render("test")
	_ = m.styles.InactiveTab.Render("test")
	_ = m.styles.BorderPanel.Render("test")
	_ = m.styles.FocusedPanel.Render("test")
	_ = m.styles.Title.Render("test")
	_ = m.styles.Highlight.Render("test")
	_ = m.styles.ListItem.Render("test")
	_ = m.styles.SelectedListItem.Render("test")
	_ = m.styles.InputLabel.Render("test")
	_ = m.styles.InputFocused.Render("test")
	_ = m.styles.InputUnfocused.Render("test")
	_ = m.styles.Modal.Render("test")
	_ = m.styles.SuccessBadge.Render("test")
	_ = m.styles.ErrorBadge.Render("test")
	_ = m.styles.InfoText.Render("test")
}

func TestModel_StylesAddFormatting(t *testing.T) {
	m := mkModel()

	plain := lipgloss.NewStyle().Render("test")
	if m.styles.Header.Render("test") == plain {
		t.Error("expected Header style to add formatting")
	}
	if m.styles.SuccessBadge.Render("test") == plain {
		t.Error("expected SuccessBadge style to add formatting")
	}
	if m.styles.ErrorBadge.Render("test") == plain {
		t.Error("expected ErrorBadge style to add formatting")
	}
	if m.styles.ActiveTab.Render("test") == plain {
		t.Error("expected ActiveTab style to add formatting")
	}
}

func TestRenderFooter_ShowsVersionAndHelpShortcut(t *testing.T) {
	m := mkModel()
	m.width = 120
	m.activeTab = panelS3
	footer := m.renderFooter()
	if !strings.Contains(footer, "MonoStack") {
		t.Fatalf("footer should show version: %q", footer)
	}
	if !strings.Contains(footer, "? help") {
		t.Fatalf("footer should advertise help shortcut: %q", footer)
	}
}

func TestModel_PanelRatioDefaultsAndOverrides(t *testing.T) {
	m := mkModel()

	if got := m.panelRatioFor(panelSecrets); got != 0.44 {
		t.Fatalf("expected default secrets panel ratio 0.44, got %f", got)
	}

	m.config = &domain.AWSConfig{
		LeftPanelRatio: 0.3,
		PanelRatios: map[string]float64{
			domain.ServiceSecrets: 0.65,
		},
	}
	m.activeTab = panelSecrets
	if got := m.panelRatioFor(panelSecrets); got != 0.65 {
		t.Fatalf("expected secrets panel ratio 0.65, got %f", got)
	}

	m.activeTab = panelSQS
	if got := m.panelRatioFor(panelSQS); got != 0.44 {
		t.Fatalf("expected unset SQS panel ratio to default to 0.44, got %f", got)
	}

	m.activeTab = panelS3
	m.config.PanelRatios = nil
	m.leftPanelRatio = 0.3
	if got := m.panelRatioFor(panelS3); got != 0.44 {
		t.Fatalf("expected unset panel ratio to fall back to 0.44, got %f", got)
	}
}

func TestRenderFooter_DoesNotWrapOnNarrowWidth(t *testing.T) {
	m := mkModel()
	m.width = 44
	m.activeTab = panelSNS
	m.snsSubFocus = focusTopics
	footer := m.renderFooter()
	if strings.Contains(footer, "\n") {
		t.Fatalf("footer wrapped unexpectedly: %q", footer)
	}
	if !strings.Contains(footer, "? help") {
		t.Fatalf("footer should preserve help shortcut in narrow width: %q", footer)
	}
	if !strings.Contains(footer, "MonoStack "+Version) {
		t.Fatalf("footer should preserve version in narrow width: %q", footer)
	}
}

func TestRenderHeaderUsesTextHeader(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.config = nil

	header := m.renderHeader()
	if !strings.Contains(header, "MonoStack") {
		t.Fatalf("header should render the brand title: %q", header)
	}
}

func TestRenderHealthDotsDistinguishesUnknownFromUnavailable(t *testing.T) {
	m := mkModel()
	m.config = &domain.AWSConfig{EnabledServices: []string{domain.ServiceS3, domain.ServiceSNS}}

	if got := m.renderHealthDots(); !strings.Contains(got, "○ S3") || !strings.Contains(got, "○ SNS") {
		t.Fatalf("expected unknown indicators before first health check, got %q", got)
	}

	m.healthChecked = true
	m.serviceHealth = domain.ServiceHealth{S3: true}
	if got := m.renderHealthDots(); !strings.Contains(got, "● S3") || !strings.Contains(got, "● SNS") {
		t.Fatalf("expected service indicators after health check, got %q", got)
	}
}

func TestRefreshServiceHealthUpdatesHeaderState(t *testing.T) {
	m := mkModel()
	m.config = &domain.AWSConfig{EnabledServices: []string{domain.ServiceS3}}

	cmd := m.refreshServiceHealthCmd()
	if cmd == nil || !m.healthCheckInFlight {
		t.Fatal("expected an in-flight health check")
	}

	result, _ := m.Update(cmd())
	updated := result.(Model)
	if !updated.healthChecked || updated.healthCheckInFlight || !updated.serviceHealth.S3 {
		t.Fatalf("expected completed S3 health check, got checked=%t inflight=%t health=%#v", updated.healthChecked, updated.healthCheckInFlight, updated.serviceHealth)
	}
}

func TestMainPanelHeightRespondsToHeaderAndFooter(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 40
	m.statusMsg = "saved"

	height := m.mainPanelHeight()
	if height <= 0 {
		t.Fatalf("expected positive panel height, got %d", height)
	}
	if height >= m.height {
		t.Fatalf("expected panel height to account for header/footer, got %d", height)
	}
}

func TestRenderSecretValuePreview_WrapsAndPreservesContent(t *testing.T) {
	value := `{"placeholder":"replace-me","ConnectionStrings__DatabaseConnection":"Host=aurora-postgres-dev.cluster-cjwkqcmaeru1.sa-east-1.rds.amazonaws.com;Port=5432;Database=db_tenants;Username=;Password=;"}`
	preview := renderSecretValuePreview(value, 40, 12)

	if !strings.Contains(preview, "ConnectionStrings__DatabaseConnection") {
		t.Fatalf("expected preview to include the secret content, got %q", preview)
	}
	if !strings.Contains(preview, "\n") {
		t.Fatalf("expected preview to span multiple lines, got %q", preview)
	}
}

func TestRouteCountsUseAllSubscriptions(t *testing.T) {
	m := mkModel()
	m.allSubscriptions = []domain.SNSSubscription{
		{TopicARN: "arn:aws:sns:us-east-1:000000000000:dev-webapi-pix-sns", Endpoint: "arn:aws:sqs:us-east-1:000000000000:dev-webapi-pix-sqs"},
		{TopicARN: "arn:aws:sns:us-east-1:000000000000:dev-webapi-pix-sns", Endpoint: "arn:aws:sqs:us-east-1:000000000000:dev-webapi-pix-sqs"},
		{TopicARN: "arn:aws:sns:us-east-1:000000000000:dev-webapi-notifications-sns", Endpoint: "arn:aws:sqs:us-east-1:000000000000:dev-webapi-notifications-sqs"},
	}

	if got := m.routeCountForTopic("arn:aws:sns:us-east-1:000000000000:dev-webapi-pix-sns"); got != 2 {
		t.Fatalf("expected 2 topic routes, got %d", got)
	}
	if got := m.routeCountForQueue(domain.SQSQueue{URL: "https://sqs.us-east-1.amazonaws.com/000000000000/dev-webapi-pix-sqs", ARN: "arn:aws:sqs:us-east-1:000000000000:dev-webapi-pix-sqs"}); got != 2 {
		t.Fatalf("expected 2 queue routes, got %d", got)
	}
}

func TestRenderHelpModalFitsNarrowWidth(t *testing.T) {
	m := mkModel()
	m.width = 72
	m.height = 32
	m.refreshHelpViewport()

	help := m.renderHelpModal()
	for _, line := range strings.Split(help, "\n") {
		if lipgloss.Width(line) > m.width {
			t.Fatalf("expected help line to fit within width %d, got %d for %q", m.width, lipgloss.Width(line), line)
		}
	}
	if !strings.Contains(help, "MonoStack SHORTCUTS") {
		t.Fatalf("expected help modal to include branded title, got %q", help)
	}
	if !strings.Contains(strings.ToLower(help), "ctrl+p") || !strings.Contains(strings.ToLower(help), "close") {
		t.Fatalf("expected help modal to include close hint, got %q", help)
	}
	topBorderFound := false
	for _, line := range strings.Split(help, "\n") {
		trimmed := strings.TrimSpace(line)
		if (strings.HasPrefix(trimmed, "╔") && strings.HasSuffix(trimmed, "╗")) ||
			(strings.HasPrefix(trimmed, "╭") && strings.HasSuffix(trimmed, "╮")) {
			topBorderFound = true
			break
		}
	}
	if !topBorderFound {
		t.Fatalf("expected help modal top border to be closed, got %q", help)
	}
}

func TestRenderHelpModalFitsVeryNarrowTerminal(t *testing.T) {
	m := mkModel()
	m.width = 36
	m.height = 16
	m.refreshHelpViewport()

	help := m.renderHelpModal()
	for _, line := range strings.Split(help, "\n") {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("help line width %d exceeds terminal width %d: %q", got, m.width, line)
		}
	}
	if got := lipgloss.Height(help); got > m.height {
		t.Fatalf("help height %d exceeds terminal height %d", got, m.height)
	}
}

func TestCommandPaletteFitsVeryNarrowTerminal(t *testing.T) {
	m := mkModel()
	m.width = 36
	m.height = 16
	m.commandPaletteItems = m.buildCommandPaletteItems()
	m.commandPaletteFiltered = m.commandPaletteItems

	view := m.renderCommandPalette()
	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("palette line width %d exceeds terminal width %d: %q", got, m.width, line)
		}
	}
	if got := lipgloss.Height(view); got > m.height {
		t.Fatalf("palette height %d exceeds terminal height %d", got, m.height)
	}
}

func TestRenderPanelsDoesNotMutateResourceOrder(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 30
	m.objects = []domain.S3Object{{Key: "z"}, {Key: "a"}}
	m.s3PanelState.sort.field = 0
	m.s3PanelState.sort.ascending = true

	_ = m.renderS3Panel()
	if got := m.objects[0].Key; got != "z" {
		t.Fatalf("render mutated model order: first object = %q", got)
	}
}

func TestRenderTitledPanelActiveDoesNotFillBodyBackground(t *testing.T) {
	m := mkModel()

	panel := m.renderTitledPanel(40, 10, "Title", "body", true, lipgloss.Color("#7aa2f7"))
	if strings.Contains(panel, DarkColors().Surface) || strings.Contains(panel, DarkColors().Selected) {
		t.Fatalf("expected active panel not to use a body background fill, got %q", panel)
	}
}

func TestRenderDetailPairUsesTwoColumnsWhenThereIsRoom(t *testing.T) {
	m := mkModel()

	detail := m.renderDetailPair("Name", "Selfie_encrypted.txt", "Type", "Plain Text", 80)
	if strings.Contains(detail, "\n") {
		t.Fatalf("expected a single detail row in a wide panel, got %q", detail)
	}
	if !strings.Contains(detail, "Name:") || !strings.Contains(detail, "Type:") {
		t.Fatalf("expected both labels in the paired row, got %q", detail)
	}
}

func TestRenderDetailPairFallsBackToRowsWhenNarrow(t *testing.T) {
	m := mkModel()

	detail := m.renderDetailPair("Name", "Selfie_encrypted.txt", "Type", "Plain Text", 40)
	if !strings.Contains(detail, "\n") {
		t.Fatalf("expected separate detail rows in a narrow panel, got %q", detail)
	}
}

func TestVisiblePanelsRespectEnabledServices(t *testing.T) {
	m := mkModel()
	m.config = &domain.AWSConfig{EnabledServices: []string{domain.ServiceSQS, domain.ServiceSecrets}}

	panels := m.visiblePanels()
	if len(panels) != 3 {
		t.Fatalf("expected 3 visible panels, got %v", panels)
	}
	if panels[0] != panelSQS || panels[1] != panelSecrets || panels[2] != panelConfig {
		t.Fatalf("unexpected panel order: %v", panels)
	}
}

func TestPanelForTabIndexUsesVisibleOrder(t *testing.T) {
	m := mkModel()
	m.config = &domain.AWSConfig{EnabledServices: []string{domain.ServiceSNS}}

	panel, ok := m.panelForTabIndex(1)
	if !ok || panel != panelSNS {
		t.Fatalf("expected first visible panel to be SNS, got %v %v", panel, ok)
	}
	if _, ok := m.panelForTabIndex(2); ok {
		t.Fatal("expected second visible panel to be unavailable")
	}
	panel, ok = m.panelForTabIndex(5)
	if !ok || panel != panelConfig {
		t.Fatalf("expected tab 5 to open settings, got %v %v", panel, ok)
	}
}

func TestNarrowWindowRender_NoPanic(t *testing.T) {
	m := mkModel()
	m.buckets = []domain.S3Bucket{{Name: "test-bucket"}}
	m.objects = []domain.S3Object{{Key: "test-file.txt", Size: 1024}}
	m.queues = []domain.SQSQueue{{Name: "test-queue", URL: "https://sqs.us-east-1.amazonaws.com/123/test-queue"}}
	m.topics = []domain.SNSTopic{{Name: "test-topic", ARN: "arn:aws:sns:us-east-1:123:test-topic"}}
	m.secrets = []domain.Secret{{Name: "test-secret", ARN: "arn:aws:secretsmanager:us-east-1:123:secret:test-secret"}}

	// Test extreme small dimensions
	for _, w := range []int{5, 10, 20, 35, 60} {
		for _, h := range []int{5, 10, 15, 24} {
			m.width = w
			m.height = h
			for _, tab := range []activePanel{panelS3, panelSQS, panelSNS, panelSecrets, panelConfig} {
				m.activeTab = tab
				_ = m.View()
			}
		}
	}
}

func TestSelectedText_Secrets(t *testing.T) {
	m := mkModel()
	m.activeTab = panelSecrets
	m.secrets = []domain.Secret{
		{Name: "app/secret-1", ARN: "arn:aws:secretsmanager:us-east-1:123:secret:app/secret-1"},
		{Name: "app/secret-2", ARN: "arn:aws:secretsmanager:us-east-1:123:secret:app/secret-2"},
	}
	m.selectedSecretIndex = 0

	// 1. Single secret selected
	single := m.selectedText()
	if !strings.Contains(single, "app/secret-1") {
		t.Errorf("expected selectedText to contain 'app/secret-1', got %q", single)
	}

	// 2. Multi-line range selection in secrets
	m.selectionActive = true
	m.selectionContext = selectionSecrets
	m.selectionStart = 0
	m.selectionEnd = 1

	rangeText := m.selectedText()
	if !strings.Contains(rangeText, "app/secret-1") || !strings.Contains(rangeText, "app/secret-2") {
		t.Errorf("expected multi-line secrets copy to contain both secrets, got %q", rangeText)
	}
}

func TestTabKey_PanelFocusCycle(t *testing.T) {
	m := mkModel()
	m.activeTab = panelS3
	m.s3Focus = focusBuckets

	// Press Tab in S3
	tabMsg := tea.KeyMsg{Type: tea.KeyTab}
	updated, _ := m.Update(tabMsg)
	m = updated.(Model)
	if m.s3Focus != focusObjects {
		t.Errorf("expected s3Focus to switch to focusObjects, got %v", m.s3Focus)
	}

	// Press Tab again in S3
	updated, _ = m.Update(tabMsg)
	m = updated.(Model)
	if m.s3Focus != focusBuckets {
		t.Errorf("expected s3Focus to switch back to focusBuckets, got %v", m.s3Focus)
	}
}

func TestCommandPalette_ProfileSwitcher(t *testing.T) {
	m := mkModel()
	m.dispatchCommand(CommandPaletteItem{Label: "Profile Switcher", Key: "p"})
	if !m.showProfileModal {
		t.Errorf("expected showProfileModal to be true after dispatching Profile Switcher")
	}
}

func TestFormatSQSSummary_ResponsiveWidths(t *testing.T) {
	// Wide: all 4 metrics
	wide := formatSQSSummary(12, 23, 15, 9, 60)
	if strings.Contains(wide, "\n") {
		t.Fatalf("wide summary should not contain newlines: %q", wide)
	}
	if !strings.Contains(wide, "12 queues") || !strings.Contains(wide, "23 routes") || !strings.Contains(wide, "15 ready") || !strings.Contains(wide, "9 in-flight") {
		t.Fatalf("wide summary missing expected metrics: %q", wide)
	}
	if lipgloss.Width(wide) > 60 {
		t.Fatalf("wide summary width %d exceeds 60", lipgloss.Width(wide))
	}

	// Medium: queues, ready, in-flight (omits routes)
	med := formatSQSSummary(12, 23, 15, 9, 38)
	if strings.Contains(med, "\n") {
		t.Fatalf("med summary should not contain newlines: %q", med)
	}
	if !strings.Contains(med, "12 queues") || !strings.Contains(med, "15 ready") || !strings.Contains(med, "9 in-flight") {
		t.Fatalf("med summary missing expected metrics: %q", med)
	}
	if lipgloss.Width(med) > 38 {
		t.Fatalf("med summary width %d exceeds 38", lipgloss.Width(med))
	}

	// Compact: queues, ready
	compact := formatSQSSummary(12, 23, 15, 9, 26)
	if strings.Contains(compact, "\n") {
		t.Fatalf("compact summary should not contain newlines: %q", compact)
	}
	if !strings.Contains(compact, "12 queues") || !strings.Contains(compact, "15 ready") {
		t.Fatalf("compact summary missing expected metrics: %q", compact)
	}
	if lipgloss.Width(compact) > 26 {
		t.Fatalf("compact summary width %d exceeds 26", lipgloss.Width(compact))
	}
}

func TestRenderSQSPanel_NoWrappingInSummary(t *testing.T) {
	m := mkModel()
	m.width = 90
	m.height = 30
	m.queues = []domain.SQSQueue{
		{Name: "holder-test-queue", MessagesAvailable: 6, MessagesNotVisible: 0},
		{Name: "dev-webapi-notifications-sqs", MessagesAvailable: 9, MessagesNotVisible: 9},
	}
	m.allSubscriptions = []domain.SNSSubscription{
		{TopicARN: "arn:aws:sns:us-east-1:0:topic", Endpoint: "arn:aws:sqs:us-east-1:0:queue"},
	}

	panel := m.renderSQSPanel()
	if !strings.Contains(panel, "SQS Queues") {
		t.Fatalf("SQS panel missing title: %q", panel)
	}
	if !strings.Contains(panel, "Queue") || !strings.Contains(panel, "Ready") {
		t.Fatalf("SQS panel missing column headers: %q", panel)
	}
	if !strings.Contains(panel, "holder-test-queue") {
		t.Fatalf("SQS panel missing queue name: %q", panel)
	}
}

func TestRenderHeader_SpacingWithHeight(t *testing.T) {
	m := mkModel()
	m.width = 100

	// Spacious height -> has 1 blank line of breathing room below header
	m.height = 24
	headerSpacious := m.renderHeader()
	if h := lipgloss.Height(headerSpacious); h != 2 {
		t.Fatalf("expected header height 2 for spacious terminal, got %d", h)
	}

	// Compact height -> single line
	m.height = 14
	headerCompact := m.renderHeader()
	if h := lipgloss.Height(headerCompact); h != 1 {
		t.Fatalf("expected header height 1 for compact terminal, got %d", h)
	}
}

func TestHandleMouseClick_DynamicHeaderHeight(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 24 // header height = 2, tab bar at y = 2
	m.activeTab = panelS3

	// Click on tab 2 (SQS Queues) at y = 2
	msg := tea.MouseMsg{
		X:    18,
		Y:    2,
		Type: tea.MouseLeft,
	}
	updated, _ := m.Update(msg)
	m = updated.(Model)
	if m.activeTab != panelSQS {
		t.Fatalf("expected click at y=2 to activate SQS panel, got %v", m.activeTab)
	}
}

func TestRenderS3Panel_StructuredHeader(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 30
	m.buckets = []domain.S3Bucket{{Name: "assets-bucket"}}

	panel := m.renderS3Panel()
	if !strings.Contains(panel, "Bucket Name") {
		t.Fatalf("expected S3 panel to include 'Bucket Name' column header, got %q", panel)
	}
	if !strings.Contains(panel, "assets-bucket") {
		t.Fatalf("expected S3 panel to include bucket item, got %q", panel)
	}
}
