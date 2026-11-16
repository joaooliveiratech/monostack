package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing Monostack..."
	}

	if m.showSplash {
		return m.renderSplash()
	}

	header := m.renderHeader()
	tabBar := m.renderTabBar()
	body := m.renderBody()
	footer := m.renderFooter()

	view := lipgloss.JoinVertical(lipgloss.Left,
		header,
		tabBar,
		body,
		footer,
	)

	if toastView := m.renderToasts(); toastView != "" {
		startRow := lipgloss.Height(header) + lipgloss.Height(tabBar)
		toastWidth := lipgloss.Width(toastView)
		startCol := m.width - toastWidth - 2
		if startCol < 0 {
			startCol = 0
		}
		view = overlayString(view, toastView, startRow, startCol)
	}

	if m.showProgress && m.width > 0 {
		progressView := m.progress.view(m.themeColors())
		view += "\n" + lipgloss.NewStyle().
			Width(m.width).
			Padding(0, 1).
			Render(progressView)
	}

	var modalView string
	switch {
	case m.showS3ConfirmDelete:
		modalView = m.styles.Modal.Render(m.renderS3ConfirmDeleteModal())
	case m.showSqsConfirmDelete:
		modalView = m.styles.Modal.Render(m.renderSqsConfirmDeleteModal())
	case m.showSqsPurgeConfirm:
		modalView = m.styles.Modal.Render(m.renderSqsPurgeConfirmModal())
	case m.showSqsPurgeAllConfirm:
		modalView = m.styles.Modal.Render(m.renderSqsPurgeAllConfirmModal())
	case m.showSqsSubDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderSqsSubDeleteConfirmModal())
	case m.showSqsSendModal:
		modalView = m.styles.Modal.Render(m.renderSqsSendModal())
	case m.showSqsRedriveModal:
		modalView = m.styles.Modal.Render(m.renderSqsRedriveModal())
	case m.showSnsPublishModal:
		modalView = m.styles.Modal.Render(m.renderSnsPublishModal())
	case m.showS3CreateModal:
		modalView = m.styles.Modal.Render(m.renderS3CreateBucketModal())
	case m.showS3CreateFolderModal:
		modalView = m.styles.Modal.Render(m.renderS3CreateFolderModal())
	case m.showS3UploadModal:
		modalView = m.styles.Modal.Render(m.renderS3UploadModal())
	case m.showS3PreviewModal:
		modalView = m.styles.Modal.Render(m.renderS3PreviewModal())
	case m.showS3VersionDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderS3VersionDeleteConfirmModal())
	case m.showVersionsModal:
		modalView = m.styles.Modal.Render(m.renderS3VersionsModal())
	case m.showSqsCreateModal:
		modalView = m.styles.Modal.Render(m.renderSqsCreateQueueModal())
	case m.showSnsCreateTopicModal:
		modalView = m.styles.Modal.Render(m.renderSnsCreateTopicModal())
	case m.showSnsSimpleSubModal:
		modalView = m.styles.Modal.Render(m.renderSnsSimpleSubModal())
	case m.showSnsBatchSubModal:
		modalView = m.styles.Modal.Render(m.renderSnsBatchSubModal())
	case m.showSnsYamlApplyConfirm:
		modalView = m.styles.Modal.Render(m.renderSnsYamlApplyConfirmModal())
	case m.showSnsYamlImportModal:
		modalView = m.styles.Modal.Render(m.renderSnsYamlImportModal())
	case m.showSqsBatchSubModal:
		modalView = m.styles.Modal.Render(m.renderSqsBatchSubModal())
	case m.showSnsSubEditModal:
		modalView = m.styles.Modal.Render(m.renderSnsEditSubModal())
	case m.showSnsConfirmDelete:
		modalView = m.styles.Modal.Render(m.renderSnsConfirmDeleteModal())
	case m.showSecretDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderSecretDeleteConfirmModal())
	case m.showSecretRestoreConfirm:
		modalView = m.styles.Modal.Render(m.renderSecretRestoreConfirmModal())
	case m.showSecretPromoteConfirm:
		modalView = m.styles.Modal.Render(m.renderSecretPromoteConfirmModal())
	case m.showSecretClipboardConfirm:
		modalView = m.styles.Modal.Render(m.renderSecretClipboardConfirmModal())
	case m.showSecretCreateModal:
		modalView = m.styles.Modal.Render(m.renderSecretCreateModal())
	case m.showSecretUpdateModal:
		modalView = m.styles.Modal.Render(m.renderSecretUpdateModal())
	case m.showSecretValueModal:
		modalView = m.styles.Modal.Render(m.renderSecretValueModal())
	case m.showExportModal:
		modalView = m.styles.Modal.Render(m.renderExportProfileModal())
	case m.showImportModal:
		modalView = m.styles.Modal.Render(m.renderImportProfileModal())
	case m.showSingleExportModal:
		modalView = m.styles.Modal.Render(m.renderSingleExportModal())
	case m.showSqsMessagesDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderSqsMessagesDeleteConfirmModal())
	case m.showPeekModal:
		modalView = m.styles.Modal.Render(m.renderPeekModal())
	case m.showHelpModal:
		modalView = m.renderHelpModal()
	case m.showLogsModal:
		modalView = m.styles.Modal.Render(m.renderLogsModal())
	case m.showInspectionModal:
		modalView = m.styles.Modal.Render(m.renderInspectionModal())
	case m.showProfileModal:
		modalView = m.styles.Modal.Render(m.renderProfileModal())
	case m.showProfileDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderProfileDeleteConfirmModal())
	case m.showMultiDeleteConfirm:
		modalView = m.styles.Modal.Render(m.renderMultiDeleteConfirmModal())
	case m.showCommandPalette:
		modalView = m.renderCommandPalette()
	}

	if modalView != "" {
		modalWidth := lipgloss.Width(modalView)
		modalHeight := lipgloss.Height(modalView)
		startRow := (m.height - modalHeight) / 2
		startCol := (m.width - modalWidth) / 2
		if startRow < 0 {
			startRow = 0
		}
		if startCol < 0 {
			startCol = 0
		}
		view = overlayString(view, modalView, startRow, startCol)
	}

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(view)
}

func (m Model) renderBody() string {
	mainPanel := ""
	if m.loading {
		mainPanel = lipgloss.NewStyle().
			Height(m.mainPanelHeight()).
			Width(m.width-2).
			Align(lipgloss.Center, lipgloss.Center).
			Render(m.styles.InfoText.Render("* Fetching data from AWS services..."))
		return mainPanel
	}

	switch m.activeTab {
	case panelS3:
		mainPanel = m.renderS3Panel()
	case panelSQS:
		mainPanel = m.renderSQSPanel()
	case panelSNS:
		mainPanel = m.renderSNSPanel()
	case panelSecrets:
		mainPanel = m.renderSecretsPanel()
	case panelConfig:
		mainPanel = m.renderConfigPanel()
	}

	return mainPanel
}

func isRealAWS(cfg *domain.AWSConfig) bool {
	if cfg == nil {
		return false
	}
	if strings.EqualFold(cfg.ServiceName, "AWS") {
		return true
	}
	endpoint := strings.ToLower(strings.TrimSpace(cfg.EndpointURL))
	if endpoint == "" || strings.Contains(endpoint, "amazonaws.com") {
		return true
	}
	return false
}

func providerName(cfg *domain.AWSConfig) string {
	if cfg == nil {
		return "MiniStack"
	}
	if isRealAWS(cfg) {
		return "AWS"
	}
	if cfg.ServiceName != "" {
		return cfg.ServiceName
	}
	if strings.Contains(strings.ToLower(cfg.EndpointURL), "localstack") {
		return "LocalStack"
	}
	return "MiniStack"
}

func (m Model) currentModeBadge() string {
	tc := m.themeColors()
	badge := func(name string, bg string) string {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(bg)).
			Foreground(lipgloss.Color(tc.Bg)).
			Bold(true).
			Render(" " + name + " ")
	}

	switch {
	case m.showCommandPalette:
		return badge("PALETTE", tc.Accent)
	case m.showInspectionModal:
		return badge("INSPECT", tc.Amber)
	case m.showLogsModal:
		return badge("LOGS", tc.Cyan)
	case m.multiSelectActive:
		return badge("VISUAL", tc.Rose)
	case m.hasActiveFilter():
		return badge("FILTER", tc.Orange)
	case m.isModalOpen():
		return badge("CONFIRM", tc.Warning)
	default:
		return ""
	}
}

func (m Model) hasActiveFilter() bool {
	switch m.activeTab {
	case panelS3:
		return m.s3PanelState.bucketFilter.IsActive() || m.s3PanelState.bucketFilter.HasQuery() ||
			m.s3PanelState.objectFilter.IsActive() || m.s3PanelState.objectFilter.HasQuery()
	case panelSQS:
		return m.sqsPanelState.queueFilter.IsActive() || m.sqsPanelState.queueFilter.HasQuery() ||
			m.sqsPanelState.subFilter.IsActive() || m.sqsPanelState.subFilter.HasQuery()
	case panelSNS:
		return m.snsPanelState.topicFilter.IsActive() || m.snsPanelState.topicFilter.HasQuery() ||
			m.snsPanelState.subFilter.IsActive() || m.snsPanelState.subFilter.HasQuery()
	case panelSecrets:
		return m.secretsPanelState.secretFilter.IsActive() || m.secretsPanelState.secretFilter.HasQuery() ||
			m.secretsPanelState.versionFilter.IsActive() || m.secretsPanelState.versionFilter.HasQuery()
	default:
		return false
	}
}


func (m Model) isModalOpen() bool {
	return m.showS3ConfirmDelete || m.showSqsConfirmDelete || m.showSqsPurgeConfirm ||
		m.showSqsPurgeAllConfirm || m.showSqsSubDeleteConfirm || m.showSqsSendModal ||
		m.showSqsRedriveModal || m.showSnsPublishModal || m.showS3CreateModal ||
		m.showS3CreateFolderModal || m.showS3UploadModal || m.showS3PreviewModal ||
		m.showS3VersionDeleteConfirm || m.showVersionsModal || m.showSqsCreateModal ||
		m.showSnsCreateTopicModal || m.showSnsSimpleSubModal || m.showSnsBatchSubModal ||
		m.showSnsYamlApplyConfirm || m.showSnsYamlImportModal || m.showSqsBatchSubModal ||
		m.showSnsSubEditModal || m.showSnsConfirmDelete || m.showSecretDeleteConfirm ||
		m.showSecretRestoreConfirm || m.showSecretPromoteConfirm || m.showSecretClipboardConfirm ||
		m.showSecretCreateModal || m.showSecretUpdateModal || m.showSecretValueModal ||
		m.showExportModal || m.showImportModal || m.showSingleExportModal ||
		m.showSqsMessagesDeleteConfirm || m.showPeekModal || m.showHelpModal ||
		m.showProfileModal || m.showProfileDeleteConfirm || m.showMultiDeleteConfirm
}

func (m Model) renderHeaderStatusBar() string {
	if m.statusMsg == "" {
		return ""
	}
	tc := m.themeColors()
	switch {
	case strings.HasPrefix(m.statusMsg, "✓") || strings.Contains(strings.ToLower(m.statusMsg), "success"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render(m.statusMsg)
	case strings.HasPrefix(m.statusMsg, "✗") || strings.Contains(strings.ToLower(m.statusMsg), "error"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render(m.statusMsg)
	case strings.HasPrefix(m.statusMsg, "⚠") || strings.Contains(strings.ToLower(m.statusMsg), "warn"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render(m.statusMsg)
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Render(m.statusMsg)
	}
}

func renderHeaderBetween(left, right string, totalWidth int) string {
	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(right)
	if right == "" {
		return left
	}
	spaces := totalWidth - leftW - rightW
	if spaces < 2 {
		maxRightW := totalWidth - leftW - 2
		if maxRightW > 6 {
			right = truncateToWidth(right, maxRightW)
			rightW = lipgloss.Width(right)
			spaces = totalWidth - leftW - rightW
		} else {
			return left
		}
	}
	return left + strings.Repeat(" ", spaces) + right
}

func (m Model) renderHeader() string {
	var brand string
	mode := m.currentModeBadge()
	tc := m.themeColors()

	switch {
	case m.width < 35:
		brand = m.styles.BrandMono.Render("MS")
	case m.width < 70 || mode == "":
		brand = m.renderBrandWordmark(true)
	default:
		brand = mode + " " + m.renderBrandWordmark(true)
	}

	if m.config == nil {
		border := lipgloss.NewStyle().
			Foreground(lipgloss.Color(tc.Border)).
			Render(strings.Repeat("─", m.width))
		if m.height >= 18 {
			return brand + "\n" + border
		}
		return brand
	}

	profile := m.config.ActiveProfile
	if profile == "" {
		profile = "default"
	}
	provider := providerName(m.config)
	region := m.config.Region
	if region == "" {
		region = "us-east-1"
	}

	var styledCtx string
	if isRealAWS(m.config) {
		providerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render(provider)
		styledCtx = fmt.Sprintf("%s@%s · %s", m.styles.InfoText.Render(profile), providerStyled, m.styles.InfoText.Render(region))
		if m.config.UseMock {
			styledCtx += m.styles.InfoText.Render(" (Mock)")
		}
	} else {
		ctxStr := fmt.Sprintf("%s@%s · %s", profile, provider, region)
		if m.config.UseMock {
			ctxStr += " (Mock)"
		}
		styledCtx = m.styles.InfoText.Render(ctxStr)
	}

	healthDots := m.renderHealthDots()
	sep := m.styles.InfoText.Render(" │ ")

	leftSide := " " + brand
	if styledCtx != "" && m.width >= 55 {
		leftSide += sep + styledCtx
	}
	if healthDots != "" && m.width >= 75 {
		leftSide += "  " + healthDots
	}

	rightHeader := ""
	if m.loading {
		rightHeader = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Render(m.spinnerView()+" Loading...") + " "
	} else if m.statusMsg != "" {
		rightHeader = m.renderHeaderStatusBar() + " "
	}

	headerLine := renderHeaderBetween(leftSide, rightHeader, m.width)

	if m.height >= 18 {
		border := lipgloss.NewStyle().
			Foreground(lipgloss.Color(tc.Border)).
			Render(strings.Repeat("─", m.width))
		return headerLine + "\n" + border
	}
	return headerLine
}

func (m Model) renderHealthDots() string {
	if m.config == nil || m.config.UseMock {
		return ""
	}
	tc := m.themeColors()
	okDot := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Render("●")
	errDot := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Render("●")
	unknownDot := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render("○")

	dot := func(up bool) string {
		if !m.healthChecked {
			return unknownDot
		}
		if up {
			return okDot
		}
		return errDot
	}

	services := m.config.EnabledServices
	if len(services) == 0 {
		services = domain.DefaultEnabledServices()
	}

	labelStyle := m.styles.InfoText

	var parts []string
	for _, svc := range services {
		switch svc {
		case domain.ServiceS3:
			parts = append(parts, fmt.Sprintf("%s %s", dot(m.serviceHealth.S3), labelStyle.Render("S3")))
		case domain.ServiceSQS:
			parts = append(parts, fmt.Sprintf("%s %s", dot(m.serviceHealth.SQS), labelStyle.Render("SQS")))
		case domain.ServiceSNS:
			parts = append(parts, fmt.Sprintf("%s %s", dot(m.serviceHealth.SNS), labelStyle.Render("SNS")))
		case domain.ServiceSecrets:
			parts = append(parts, fmt.Sprintf("%s %s", dot(m.serviceHealth.Secrets), labelStyle.Render("Secrets")))
		}
	}

	return strings.Join(parts, "  ")
}

func (m Model) renderTabBar() string {
	visible := m.visiblePanels()
	renderedTabs := make([]string, 0, len(visible))
	for i, panel := range visible {
		tab := m.tabLabel(panel, i+1)
		if m.activeTab == panel {
			renderedTabs = append(renderedTabs, m.activeTabStyle(panel).Render(tab))
		} else {
			renderedTabs = append(renderedTabs, m.styles.InactiveTab.Render(tab))
		}
	}

	return m.renderPillRows(m.width-4, renderedTabs...)
}

func (m Model) renderFooter() string {
	sep := m.styles.InfoText.Render(" • ")
	var primary []string

	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusBuckets {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "open"),
				m.footerItem("u", "upload"),
				m.footerItem("c", "create"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "open"),
				m.footerItem("w", "download"),
				m.footerItem("v", "preview"),
				m.footerItem("u", "upload"),
				m.footerItem("/", "search"),
				m.footerItem("esc", "back"),
			}
		}
	case panelSQS:
		if m.sqsFocus == focusQueues {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "inspect"),
				m.footerItem("s", "send"),
				m.footerItem("c", "create"),
				m.footerItem("l", "routes"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav routes"),
				m.footerItem("b", "add route"),
				m.footerItem("d", "unlink"),
				m.footerItem("esc", "back"),
			}
		}
	case panelSNS:
		if m.snsSubFocus == focusTopics {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "inspect"),
				m.footerItem("s", "publish"),
				m.footerItem("c", "create"),
				m.footerItem("l", "routes"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav routes"),
				m.footerItem("c", "link"),
				m.footerItem("b", "batch"),
				m.footerItem("esc", "back"),
			}
		}
	case panelSecrets:
		if m.secretsFocus == focusSecrets {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "inspect"),
				m.footerItem("v", "reveal"),
				m.footerItem("u", "update"),
				m.footerItem("c", "create"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav versions"),
				m.footerItem("r", "make current"),
				m.footerItem("esc", "back"),
			}
		}
	case panelConfig:
		if m.settingsEditMode {
			primary = []string{
				m.footerItem("tab", "next field"),
				m.footerItem("enter", "done"),
				m.footerItem("esc", "cancel"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "edit"),
				m.footerItem("s", "save"),
				m.footerItem("E", "export"),
				m.footerItem("L", "load"),
				m.footerItem("p", "profiles"),
			}
		}
	}

	if m.multiSelectActive {
		count := m.multiSelectCountForPanel()
		primary = []string{
			m.footerItem("space", "toggle item"),
			m.footerItem("d", fmt.Sprintf("delete %d selected", count)),
			m.footerItem("esc", "clear"),
		}
	}

	primary = append(primary, m.footerItem("o", "logs"))
	primary = append(primary, m.footerItem("ctrl+p", "commands"))
	primary = append(primary, m.footerItem("T", "next theme"))
	tc := m.themeColors()
	version := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Subtle)).
		Render(fmt.Sprintf("MonoStack %s", Version))

	contentWidth := m.width - 2
	if contentWidth < 10 {
		contentWidth = 10
	}

	help := m.footerItem("?", "help")
	rendered := strings.Join(primary, sep)
	maxLeftWidth := contentWidth - lipgloss.Width(version) - 1
	if maxLeftWidth < lipgloss.Width(help) {
		maxLeftWidth = lipgloss.Width(help)
	}
	for len(primary) > 0 && lipgloss.Width(rendered)+lipgloss.Width(sep)+lipgloss.Width(help) > maxLeftWidth {
		primary = primary[:len(primary)-1]
		rendered = strings.Join(primary, sep)
	}

	left := help
	if rendered != "" {
		left = rendered + sep + help
	}

	spacerLen := contentWidth - lipgloss.Width(left) - lipgloss.Width(version)
	if spacerLen < 0 {
		spacerLen = 0
	}
	spacer := strings.Repeat(" ", spacerLen)

	footerText := " " + left + spacer + version
	if footerWidth := lipgloss.Width(footerText); footerWidth < contentWidth+1 {
		footerText += strings.Repeat(" ", contentWidth+1-footerWidth)
	}

	return m.styles.Footer.Padding(0, 0).Render(footerText)
}

func (m Model) footerItem(k, action string) string {
	footerKey := m.styles.FooterKey.Render(k)
	footerAction := m.styles.FooterAction.Render(action)
	return footerKey + " " + footerAction
}

func (m Model) mainPanelHeight() int {
	height := m.height - lipgloss.Height(m.renderHeader()) - lipgloss.Height(m.renderTabBar()) - lipgloss.Height(m.renderFooter())
	if height < 5 {
		height = 5
	}
	return height
}

func (m Model) activeTabStyle(panel activePanel) lipgloss.Style {
	tc := m.themeColors()
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Cyan)).
		Bold(true).
		Underline(true).
		Padding(0, 1).
		MarginRight(2)
}
