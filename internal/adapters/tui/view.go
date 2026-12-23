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
	footer := m.renderFooter()
	bodyHeight := m.height - lipgloss.Height(header) - lipgloss.Height(tabBar) - lipgloss.Height(footer)
	if bodyHeight < 5 {
		bodyHeight = 5
	}
	body := m.renderBodyWithHeight(bodyHeight)

	view := lipgloss.JoinVertical(lipgloss.Left,
		header,
		tabBar,
		body,
		footer,
	)

	if toastView := m.renderToasts(); toastView != "" {
		toastHeight := lipgloss.Height(toastView)
		toastWidth := lipgloss.Width(toastView)
		minRow := lipgloss.Height(header) + lipgloss.Height(tabBar)
		startRow := m.height - lipgloss.Height(footer) - toastHeight - 1
		if startRow < minRow {
			startRow = minRow
		}
		startCol := m.width - toastWidth - 2
		if startCol < 0 {
			startCol = 0
		}
		view = overlayString(view, toastView, startRow, startCol)
	}

	if m.showProgress && m.width > 0 {
		tc := m.themeColors()
		progressView := m.progress.view(tc)
		barBox := lipgloss.NewStyle().
			Background(lipgloss.Color(tc.Raised)).
			Foreground(lipgloss.Color(tc.Fg)).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(tc.Cyan)).
			Padding(0, 1).
			Render(progressView)
		barH := lipgloss.Height(barBox)
		barW := lipgloss.Width(barBox)
		startRow := m.height - lipgloss.Height(footer) - barH - 1
		minRow := lipgloss.Height(header) + lipgloss.Height(tabBar)
		if startRow < minRow {
			startRow = minRow
		}
		startCol := max(0, (m.width-barW)/2)
		view = overlayString(view, barBox, startRow, startCol)
	}

	tc := m.themeColors()
	modalBox := func(content string, border lipgloss.Color) string {
		filled := fillModalBackground(content, tc.Raised)
		return m.styles.Modal.BorderForeground(border).Render(filled)
	}
	infoModal := func(content string) string { return modalBox(content, lipgloss.Color(tc.Cyan)) }
	dangerModal := func(content string) string { return modalBox(content, lipgloss.Color(tc.Error)) }
	warnModal := func(content string) string { return modalBox(content, lipgloss.Color(tc.Warning)) }

	var modalView string
	switch {
	case m.showS3ConfirmDelete:
		modalView = dangerModal(m.renderS3ConfirmDeleteModal())
	case m.showSqsConfirmDelete:
		modalView = dangerModal(m.renderSqsConfirmDeleteModal())
	case m.showSqsPurgeConfirm:
		modalView = dangerModal(m.renderSqsPurgeConfirmModal())
	case m.showSqsPurgeAllConfirm:
		modalView = dangerModal(m.renderSqsPurgeAllConfirmModal())
	case m.showSqsSubDeleteConfirm:
		modalView = dangerModal(m.renderSqsSubDeleteConfirmModal())
	case m.showSqsSendModal:
		modalView = infoModal(m.renderSqsSendModal())
	case m.showSqsRedriveModal:
		modalView = infoModal(m.renderSqsRedriveModal())
	case m.showSnsPublishModal:
		modalView = infoModal(m.renderSnsPublishModal())
	case m.showS3CreateModal:
		modalView = infoModal(m.renderS3CreateBucketModal())
	case m.showS3CreateFolderModal:
		modalView = infoModal(m.renderS3CreateFolderModal())
	case m.showS3UploadModal:
		modalView = infoModal(m.renderS3UploadModal())
	case m.showS3PreviewModal:
		modalView = infoModal(m.renderS3PreviewModal())
	case m.showS3VersionDeleteConfirm:
		modalView = dangerModal(m.renderS3VersionDeleteConfirmModal())
	case m.showVersionsModal:
		modalView = infoModal(m.renderS3VersionsModal())
	case m.showSqsCreateModal:
		modalView = infoModal(m.renderSqsCreateQueueModal())
	case m.showSnsCreateTopicModal:
		modalView = infoModal(m.renderSnsCreateTopicModal())
	case m.showSnsSimpleSubModal:
		modalView = infoModal(m.renderSnsSimpleSubModal())
	case m.showSnsBatchSubModal:
		modalView = infoModal(m.renderSnsBatchSubModal())
	case m.showSnsYamlApplyConfirm:
		modalView = warnModal(m.renderSnsYamlApplyConfirmModal())
	case m.showSnsYamlImportModal:
		modalView = infoModal(m.renderSnsYamlImportModal())
	case m.showSqsBatchSubModal:
		modalView = infoModal(m.renderSqsBatchSubModal())
	case m.showSnsSubEditModal:
		modalView = infoModal(m.renderSnsEditSubModal())
	case m.showSnsConfirmDelete:
		modalView = dangerModal(m.renderSnsConfirmDeleteModal())
	case m.showSecretDeleteConfirm:
		modalView = dangerModal(m.renderSecretDeleteConfirmModal())
	case m.showSecretRestoreConfirm:
		modalView = warnModal(m.renderSecretRestoreConfirmModal())
	case m.showSecretPromoteConfirm:
		modalView = warnModal(m.renderSecretPromoteConfirmModal())
	case m.showSecretClipboardConfirm:
		modalView = warnModal(m.renderSecretClipboardConfirmModal())
	case m.showSecretCreateModal:
		modalView = infoModal(m.renderSecretCreateModal())
	case m.showSecretUpdateModal:
		modalView = infoModal(m.renderSecretUpdateModal())
	case m.showSecretValueModal:
		modalView = infoModal(m.renderSecretValueModal())
	case m.showExportModal:
		modalView = infoModal(m.renderExportProfileModal())
	case m.showImportModal:
		modalView = infoModal(m.renderImportProfileModal())
	case m.showSingleExportModal:
		modalView = infoModal(m.renderSingleExportModal())
	case m.showSqsMessagesDeleteConfirm:
		modalView = dangerModal(m.renderSqsMessagesDeleteConfirmModal())
	case m.showPeekModal:
		modalView = infoModal(m.renderPeekModal())
	case m.showHelpModal:
		modalView = m.renderHelpModal()
	case m.showLogsModal:
		modalView = infoModal(m.renderLogsModal())
	case m.showInspectionModal:
		modalView = infoModal(m.renderInspectionModal())
	case m.showProfileModal:
		modalView = infoModal(m.renderProfileModal())
	case m.showProfileDeleteConfirm:
		modalView = dangerModal(m.renderProfileDeleteConfirmModal())
	case m.showServicesModal:
		modalView = infoModal(m.renderServicesModal())
	case m.showSnapshotPathModal:
		modalView = infoModal(m.renderSnapshotPathModal())
	case m.showCWEventsModal:
		modalView = infoModal(m.renderCWEventsModal())
	case m.showCWCreateGroupModal:
		modalView = infoModal(m.renderCWCreateGroupModal())
	case m.showCWDeleteGroupConfirm:
		modalView = dangerModal(m.renderCWDeleteGroupConfirmModal())
	case m.showEBCreateBusModal:
		modalView = infoModal(m.renderEBCreateBusModal())
	case m.showEBDeleteBusConfirm:
		modalView = dangerModal(m.renderEBDeleteBusConfirmModal())
	case m.showEBPutEventModal:
		modalView = infoModal(m.renderEBPutEventModal())
	case m.showMultiDeleteConfirm:
		modalView = dangerModal(m.renderMultiDeleteConfirmModal())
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

func fillModalBackground(content string, bgHex string) string {
	sample := lipgloss.NewStyle().Background(lipgloss.Color(bgHex)).Render(" ")
	bgPrefix := ""
	if idx := strings.Index(sample, " "); idx > 0 {
		bgPrefix = sample[:idx]
	}
	if bgPrefix == "" {
		return content
	}

	lines := strings.Split(content, "\n")
	maxW := 0
	for _, l := range lines {
		if w := lipgloss.Width(l); w > maxW {
			maxW = w
		}
	}

	for i, l := range lines {
		replaced := strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+bgPrefix)
		replaced = strings.ReplaceAll(replaced, "\x1b[m", "\x1b[m"+bgPrefix)
		pad := maxW - lipgloss.Width(l)
		if pad > 0 {
			replaced += strings.Repeat(" ", pad)
		}
		lines[i] = bgPrefix + replaced + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderBody() string {
	return m.renderBodyWithHeight(m.mainPanelHeight())
}

func (m Model) renderBodyWithHeight(height int) string {
	if m.loading {
		return lipgloss.NewStyle().
			Height(height).
			Width(m.width-2).
			Align(lipgloss.Center, lipgloss.Center).
			Render(m.styles.InfoText.Render(m.spinnerView() + " Fetching data from AWS services..."))
	}

	switch m.activeTab {
	case panelS3:
		return m.renderS3PanelWithHeight(height)
	case panelSQS:
		return m.renderSQSPanelWithHeight(height)
	case panelSNS:
		return m.renderSNSPanelWithHeight(height)
	case panelSecrets:
		return m.renderSecretsPanelWithHeight(height)
	case panelCloudWatch:
		return m.renderCloudWatchPanelWithHeight(height)
	case panelEventBridge:
		return m.renderEventBridgePanelWithHeight(height)
	case panelConfig:
		return m.renderConfigPanelWithHeight(height)
	default:
		return ""
	}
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
	case m.showServicesModal || m.showSnapshotPathModal:
		return badge("SETTINGS", tc.Cyan)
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
	return m.anyModalOpen()
}

func countHealthyEnabledServices(cfg *domain.AWSConfig, health domain.ServiceHealth) (int, int) {
	services := domain.DefaultEnabledServices()
	if cfg != nil && len(cfg.EnabledServices) > 0 {
		services = domain.NormalizeEnabledServices(cfg.EnabledServices)
	}
	up := 0
	for _, svc := range services {
		switch svc {
		case domain.ServiceS3:
			if health.S3 {
				up++
			}
		case domain.ServiceSQS:
			if health.SQS {
				up++
			}
		case domain.ServiceSNS:
			if health.SNS {
				up++
			}
		case domain.ServiceSecrets:
			if health.Secrets {
				up++
			}
		case domain.ServiceCloudWatch:
			if health.CloudWatch {
				up++
			}
		case domain.ServiceEventBridge:
			if health.EventBridge {
				up++
			}
		}
	}
	return up, len(services)
}

func (m Model) renderHeaderStatusBar() string {
	tc := m.themeColors()
	if m.statusMsg == "" {
		if m.errorMsg != "" {
			cleaned, _ := normalizeAlertMessage(m.errorMsg, ToastError)
			return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render("✗ " + cleaned)
		}
		return ""
	}
	cleaned, kind := normalizeAlertMessage(m.statusMsg, ToastInfo)
	switch {
	case kind == ToastSuccess || strings.Contains(strings.ToLower(cleaned), "success"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("✓ " + cleaned)
	case kind == ToastError || strings.Contains(strings.ToLower(cleaned), "error"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render("✗ " + cleaned)
	case kind == ToastWarning || strings.Contains(strings.ToLower(cleaned), "warn"):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render("⚠ " + cleaned)
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Render("ℹ " + cleaned)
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
	profileStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(profile)
	atStyled := m.styles.InfoText.Render("@")
	regionStyled := m.styles.InfoText.Render(" · " + region)
	if isRealAWS(m.config) {
		providerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render(provider)
		styledCtx = profileStyled + atStyled + providerStyled + regionStyled
	} else if m.config.UseMock {
		providerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Accent)).Bold(true).Render("Mock")
		styledCtx = profileStyled + atStyled + providerStyled + regionStyled
	} else {
		providerStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(provider)
		styledCtx = profileStyled + atStyled + providerStyled + regionStyled
	}
	if m.config.UseMock && isRealAWS(m.config) {
		styledCtx += m.styles.InfoText.Render(" (Mock)")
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
	} else if statusBar := m.renderHeaderStatusBar(); statusBar != "" {
		rightHeader = statusBar + " "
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

	dotAndLabel := func(up bool, name string) string {
		if !m.healthChecked {
			return unknownDot + " " + m.styles.InfoText.Render(name)
		}
		if up {
			return okDot + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(name)
		}
		return errDot + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Render(name)
	}

	services := m.config.EnabledServices
	if len(services) == 0 {
		services = domain.DefaultEnabledServices()
	}

	// Compact summary when many services are active on narrower terminals
	if len(services) > 4 && m.width > 0 && m.width < 118 {
		if !m.healthChecked {
			return unknownDot + " " + m.styles.InfoText.Render(fmt.Sprintf("%d svcs", len(services)))
		}
		upCount := 0
		for _, svc := range services {
			switch svc {
			case domain.ServiceS3:
				if m.serviceHealth.S3 {
					upCount++
				}
			case domain.ServiceSQS:
				if m.serviceHealth.SQS {
					upCount++
				}
			case domain.ServiceSNS:
				if m.serviceHealth.SNS {
					upCount++
				}
			case domain.ServiceSecrets:
				if m.serviceHealth.Secrets {
					upCount++
				}
			case domain.ServiceCloudWatch:
				if m.serviceHealth.CloudWatch {
					upCount++
				}
			case domain.ServiceEventBridge:
				if m.serviceHealth.EventBridge {
					upCount++
				}
			}
		}
		label := fmt.Sprintf("%d/%d up", upCount, len(services))
		if upCount == len(services) {
			return okDot + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(label)
		}
		if upCount == 0 {
			return errDot + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Render(label)
		}
		warnDot := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Render("●")
		return warnDot + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Render(label)
	}

	var parts []string
	for _, svc := range services {
		switch svc {
		case domain.ServiceS3:
			parts = append(parts, dotAndLabel(m.serviceHealth.S3, "S3"))
		case domain.ServiceSQS:
			parts = append(parts, dotAndLabel(m.serviceHealth.SQS, "SQS"))
		case domain.ServiceSNS:
			parts = append(parts, dotAndLabel(m.serviceHealth.SNS, "SNS"))
		case domain.ServiceSecrets:
			parts = append(parts, dotAndLabel(m.serviceHealth.Secrets, "Secrets"))
		case domain.ServiceCloudWatch:
			parts = append(parts, dotAndLabel(m.serviceHealth.CloudWatch, "CW"))
		case domain.ServiceEventBridge:
			parts = append(parts, dotAndLabel(m.serviceHealth.EventBridge, "EB"))
		}
	}

	return strings.Join(parts, "  ")
}

type tabBarSlot struct {
	panel    activePanel
	rendered string
	startX   int
	endX     int
}

type tabBarLayout struct {
	slots       []tabBarSlot
	hasLeft     bool
	hasRight    bool
	leftCount   int
	rightCount  int
	leftStartX  int
	leftEndX    int
	rightStartX int
	rightEndX   int
}

func (m Model) renderTabPill(panel activePanel, label string) string {
	if m.activeTab == panel {
		return m.activeTabStyle(panel).Render(label)
	}
	return m.styles.InactiveTab.Render(label)
}

func (m Model) computeTabBarLayout() tabBarLayout {
	visible := m.visiblePanels()
	if len(visible) == 0 {
		return tabBarLayout{}
	}

	avail := m.width - 2
	if avail < 20 {
		avail = 20
	}

	// Step 1: Try full labels on a single line.
	fullPills := make([]string, len(visible))
	fullTotal := 0
	for i, p := range visible {
		fullPills[i] = m.renderTabPill(p, m.tabLabel(p, i+1))
		fullTotal += lipgloss.Width(fullPills[i])
	}
	if fullTotal <= avail {
		pos := 1
		slots := make([]tabBarSlot, len(visible))
		for i, p := range visible {
			w := lipgloss.Width(fullPills[i])
			slots[i] = tabBarSlot{panel: p, rendered: fullPills[i], startX: pos, endX: pos + w}
			pos += w
		}
		return tabBarLayout{slots: slots}
	}

	// Step 2: Try compact labels on a single line.
	compactPills := make([]string, len(visible))
	compactWidths := make([]int, len(visible))
	compactTotal := 0
	for i, p := range visible {
		compactPills[i] = m.renderTabPill(p, m.compactTabLabel(p, i+1))
		w := lipgloss.Width(compactPills[i])
		compactWidths[i] = w
		compactTotal += w
	}
	if compactTotal <= avail {
		pos := 1
		slots := make([]tabBarSlot, len(visible))
		for i, p := range visible {
			w := compactWidths[i]
			slots[i] = tabBarSlot{panel: p, rendered: compactPills[i], startX: pos, endX: pos + w}
			pos += w
		}
		return tabBarLayout{slots: slots}
	}

	// Step 3: Single-line sliding window centered around the active tab with ‹N / N› overflow indicators.
	activeIdx := 0
	for i, p := range visible {
		if p == m.activeTab {
			activeIdx = i
			break
		}
	}

	start, end := activeIdx, activeIdx
	used := compactWidths[activeIdx]

	indicatorWidth := func(count int) int {
		if count <= 0 {
			return 0
		}
		// "‹N " or " N›" -> 2 chars + digits + 1 space
		if count >= 10 {
			return 5
		}
		return 4
	}

	for {
		expanded := false
		if end+1 < len(visible) {
			nextRight := len(visible) - 1 - (end + 1)
			needed := used + compactWidths[end+1] + indicatorWidth(start) + indicatorWidth(nextRight)
			if needed <= avail {
				end++
				used += compactWidths[end]
				expanded = true
			}
		}
		if start-1 >= 0 {
			nextLeft := start - 1
			needed := used + compactWidths[start-1] + indicatorWidth(nextLeft) + indicatorWidth(len(visible)-1-end)
			if needed <= avail {
				start--
				used += compactWidths[start]
				expanded = true
			}
		}
		if !expanded {
			break
		}
	}

	layout := tabBarLayout{
		hasLeft:    start > 0,
		hasRight:   end < len(visible)-1,
		leftCount:  start,
		rightCount: len(visible) - 1 - end,
	}

	pos := 1
	if layout.hasLeft {
		w := indicatorWidth(layout.leftCount)
		layout.leftStartX = pos
		layout.leftEndX = pos + w
		pos += w
	}
	for i := start; i <= end; i++ {
		w := compactWidths[i]
		layout.slots = append(layout.slots, tabBarSlot{
			panel:    visible[i],
			rendered: compactPills[i],
			startX:   pos,
			endX:     pos + w,
		})
		pos += w
	}
	if layout.hasRight {
		w := indicatorWidth(layout.rightCount)
		layout.rightStartX = pos
		layout.rightEndX = pos + w
	}

	return layout
}

func (m Model) renderTabBar() string {
	layout := m.computeTabBarLayout()
	tc := m.themeColors()
	arrowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true)

	var b strings.Builder
	b.WriteString(" ")
	if layout.hasLeft {
		b.WriteString(arrowStyle.Render(fmt.Sprintf("‹%d ", layout.leftCount)))
	}
	for _, slot := range layout.slots {
		b.WriteString(slot.rendered)
	}
	if layout.hasRight {
		b.WriteString(arrowStyle.Render(fmt.Sprintf(" %d›", layout.rightCount)))
	}

	line := b.String()
	if layout.hasLeft || layout.hasRight {
		hint := m.styles.InfoText.Render("[ ] tabs")
		rem := m.width - lipgloss.Width(line) - lipgloss.Width(hint) - 1
		if rem >= 2 {
			line += strings.Repeat(" ", rem) + hint
		}
	}
	return line
}

func (m Model) renderFooter() string {
	var primary []string

	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusBuckets {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "open"),
				m.footerItem("c", "create"),
				m.footerItem("u", "upload"),
				m.footerItem("d", "delete"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "open"),
				m.footerItem("v", "preview"),
				m.footerItem("w", "download"),
				m.footerItem("u", "upload"),
				m.footerItem("d", "delete"),
				m.footerItem("esc", "back"),
			}
		}
	case panelSQS:
		if m.sqsFocus == focusQueues {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "inspect"),
				m.footerItem("v", "peek"),
				m.footerItem("s", "send"),
				m.footerItem("c", "create"),
				m.footerItem("m", "purge"),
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
				m.footerItem("i", "yaml"),
				m.footerItem("l", "routes"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav routes"),
				m.footerItem("c", "link"),
				m.footerItem("e", "filter"),
				m.footerItem("b", "batch"),
				m.footerItem("d", "unlink"),
				m.footerItem("esc", "back"),
			}
		}
	case panelSecrets:
		if m.secretsFocus == focusSecrets {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter/v", "inspect"),
				m.footerItem("u", "update"),
				m.footerItem("c", "create"),
				m.footerItem("S", "snapshot"),
				m.footerItem("x", ".env"),
				m.footerItem("d", "delete"),
				m.footerItem("/", "search"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav versions"),
				m.footerItem("enter/v", "inspect"),
				m.footerItem("r", "make current"),
				m.footerItem("S", "snapshot"),
				m.footerItem("esc", "back"),
			}
		}
	case panelCloudWatch:
		if m.cwFocus == focusCWGroups {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter/l", "streams"),
				m.footerItem("c", "create"),
				m.footerItem("d", "delete"),
				m.footerItem("r", "refresh"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav streams"),
				m.footerItem("enter", "events"),
				m.footerItem("esc/h", "back"),
			}
		}
	case panelEventBridge:
		if m.ebFocus == focusEBBuses {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("s", "put event"),
				m.footerItem("c", "create bus"),
				m.footerItem("d", "delete"),
				m.footerItem("l", "rules"),
				m.footerItem("r", "refresh"),
			}
		} else {
			primary = []string{
				m.footerItem("jk", "nav rules"),
				m.footerItem("s", "put event"),
				m.footerItem("esc/h", "back"),
			}
		}
	case panelConfig:
		if m.settingsEditMode {
			primary = []string{
				m.footerItem("enter", "save"),
				m.footerItem("tab", "next field"),
				m.footerItem("shift+tab", "prev field"),
				m.footerItem("esc", "cancel"),
			}
		} else if m.settingsFocus == focusSettingsActions {
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", "run"),
				m.footerItem("tab/hl", "panel"),
				m.footerItem("t", "test"),
				m.footerItem("s", "save"),
				m.footerItem("P", "preset"),
			}
		} else {
			enterLabel := "edit"
			switch m.focusedInput {
			case settingsFieldUseMock:
				enterLabel = "toggle"
			case settingsFieldSnapshotPath, settingsFieldEnabledServices:
				enterLabel = "select"
			}
			primary = []string{
				m.footerItem("jk", "nav"),
				m.footerItem("enter", enterLabel),
				m.footerItem("tab/hl", "panel"),
				m.footerItem("s", "save"),
				m.footerItem("t", "test"),
				m.footerItem("P", "preset"),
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

	inSettingsEdit := m.activeTab == panelConfig && m.settingsEditMode
	if !inSettingsEdit && !m.multiSelectActive {
		primary = append(primary, m.footerItem("o", "logs"))
		primary = append(primary, m.footerItem("ctrl+p", "commands"))
		if m.activeTab != panelConfig {
			primary = append(primary, m.footerItem("T", "next theme"))
		}
	}
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Surface)
	sep := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Border)).Render(" · ")
	version := lipgloss.NewStyle().
		Background(bg).
		Foreground(lipgloss.Color(tc.Subtle)).
		Render(fmt.Sprintf("MonoStack %s ", Version))

	contentWidth := m.width - 2
	if contentWidth < 10 {
		contentWidth = 10
	}

	help := m.footerItem("?", "help")
	pinned := help
	if m.activeTab == panelConfig && !inSettingsEdit && !m.multiSelectActive {
		snapShortcuts := m.footerItem("E", "save snap") + sep + m.footerItem("L", "load snap")
		if lipgloss.Width(snapShortcuts)+lipgloss.Width(sep)+lipgloss.Width(help) <= contentWidth-lipgloss.Width(version)-1 {
			pinned = snapShortcuts + sep + help
		}
	}
	if inSettingsEdit {
		rendered := strings.Join(primary, sep)
		maxLeftWidth := contentWidth - lipgloss.Width(version) - 1
		for len(primary) > 1 && lipgloss.Width(rendered) > maxLeftWidth {
			primary = primary[:len(primary)-1]
			rendered = strings.Join(primary, sep)
		}
		padSpace := lipgloss.NewStyle().Background(bg).Render(" ")
		spacerLen := m.width - 1 - lipgloss.Width(rendered) - lipgloss.Width(version)
		if spacerLen < 1 {
			spacerLen = 1
		}
		spacer := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", spacerLen))
		return padSpace + rendered + spacer + version
	}

	rendered := strings.Join(primary, sep)
	maxLeftWidth := contentWidth - lipgloss.Width(version) - 1
	if maxLeftWidth < lipgloss.Width(pinned) {
		maxLeftWidth = lipgloss.Width(pinned)
	}
	for len(primary) > 0 && lipgloss.Width(rendered)+lipgloss.Width(sep)+lipgloss.Width(pinned) > maxLeftWidth {
		primary = primary[:len(primary)-1]
		rendered = strings.Join(primary, sep)
	}

	left := pinned
	if rendered != "" {
		left = rendered + sep + pinned
	}

	padSpace := lipgloss.NewStyle().Background(bg).Render(" ")
	spacerLen := m.width - 1 - lipgloss.Width(left) - lipgloss.Width(version)
	if spacerLen < 1 {
		spacerLen = 1
	}
	spacer := lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", spacerLen))

	return padSpace + left + spacer + version
}

func (m Model) footerItem(k, action string) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Surface)
	footerKey := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(k)
	space := lipgloss.NewStyle().Background(bg).Render(" ")
	footerAction := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg)).Render(action)
	return footerKey + space + footerAction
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
		Background(lipgloss.Color(tc.Raised)).
		Foreground(lipgloss.Color(tc.Cyan)).
		Bold(true).
		Padding(0, 1).
		MarginRight(1)
}
