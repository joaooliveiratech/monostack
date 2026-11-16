package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func pluralize(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func formatFriendlyDate(dateStr string) string {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" || dateStr == "-" {
		return "-"
	}
	if t, err := time.Parse(time.RFC3339, dateStr); err == nil {
		return t.Format("Aug 02 · 15:04")
	}
	formats := [...]string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, fmtStr := range formats {
		if t, err := time.Parse(fmtStr, dateStr); err == nil {
			return t.Format("Aug 02 · 15:04")
		}
	}
	return dateStr
}

func formatCompactFilterSummary(policy map[string][]string) string {
	if len(policy) == 0 {
		return "all events"
	}
	var parts []string
	keys := make([]string, 0, len(policy))
	for k := range policy {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		vals := policy[k]
		if len(vals) == 0 {
			parts = append(parts, k)
		} else if len(vals) == 1 {
			parts = append(parts, fmt.Sprintf("%s: %s", k, vals[0]))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %d values", k, len(vals)))
		}
	}
	return "filtered · " + strings.Join(parts, ", ")
}

func visibleRange(total, cursor, maxVisible int) (int, int) {
	if maxVisible < 1 {
		maxVisible = 1
	}
	start := 0
	if cursor >= maxVisible {
		start = cursor - maxVisible + 1
	}
	end := start + maxVisible
	if end > total {
		end = total
		start = end - maxVisible
		if start < 0 {
			start = 0
		}
	}
	return start, end
}

func humanBytes(size int64) string {
	switch {
	case size >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", float64(size)/(1024*1024*1024))
	case size >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func shortResourceName(value string) string {
	if idx := strings.LastIndex(value, ":"); idx >= 0 && idx < len(value)-1 {
		return value[idx+1:]
	}
	if idx := strings.LastIndex(value, "/"); idx >= 0 && idx < len(value)-1 {
		return value[idx+1:]
	}
	return value
}

func isLikelyImageKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".tiff"} {
		if strings.HasSuffix(key, ext) {
			return true
		}
	}
	return false
}

func fileTypeLabel(key string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(key)), "."))
	switch ext {
	case "png":
		return "PNG Image"
	case "jpg", "jpeg":
		return "JPEG Image"
	case "gif":
		return "GIF Image"
	case "webp":
		return "WebP Image"
	case "svg":
		return "SVG Image"
	case "bmp":
		return "BMP Image"
	case "tiff":
		return "TIFF Image"
	case "pdf":
		return "PDF Document"
	case "json":
		return "JSON"
	case "xml":
		return "XML"
	case "yaml", "yml":
		return "YAML"
	case "csv":
		return "CSV"
	case "txt":
		return "Plain Text"
	case "html":
		return "HTML"
	case "css":
		return "CSS"
	case "js":
		return "JavaScript"
	case "zip":
		return "ZIP Archive"
	case "gz":
		return "GZIP Archive"
	default:
		if isLikelyImageKey(key) {
			return "Image"
		}
		return "File"
	}
}

func truncateToWidth(text string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(text) <= maxWidth {
		return text
	}

	ellipsis := "…"
	ellipsisWidth := lipgloss.Width(ellipsis)
	if maxWidth <= ellipsisWidth {
		return strings.Repeat(".", maxWidth)
	}

	runes := []rune(text)
	targetLen := maxWidth - ellipsisWidth
	if targetLen < len(runes) {
		runes = runes[:targetLen]
	}

	for len(runes) > 0 {
		candidate := string(runes)
		if lipgloss.Width(candidate)+ellipsisWidth <= maxWidth {
			return candidate + ellipsis
		}
		runes = runes[:len(runes)-1]
	}

	return ellipsis
}

func filterBuckets(buckets []domain.S3Bucket, query string) []domain.S3Bucket {
	if query == "" {
		return buckets
	}
	q := strings.ToLower(query)
	result := make([]domain.S3Bucket, 0, len(buckets))
	for _, b := range buckets {
		if strings.Contains(strings.ToLower(b.Name), q) {
			result = append(result, b)
		}
	}
	return result
}

func filterObjects(objects []domain.S3Object, query string) []domain.S3Object {
	if query == "" {
		return objects
	}
	q := strings.ToLower(query)
	result := make([]domain.S3Object, 0, len(objects))
	for _, o := range objects {
		if strings.Contains(strings.ToLower(o.Key), q) {
			result = append(result, o)
		}
	}
	return result
}

func filterQueues(queues []domain.SQSQueue, query string) []domain.SQSQueue {
	if query == "" {
		return queues
	}
	q := strings.ToLower(query)
	result := make([]domain.SQSQueue, 0, len(queues))
	for _, sq := range queues {
		if strings.Contains(strings.ToLower(sq.Name), q) || strings.Contains(strings.ToLower(sq.URL), q) || strings.Contains(strings.ToLower(sq.ARN), q) {
			result = append(result, sq)
		}
	}
	return result
}

func filterTopics(topics []domain.SNSTopic, query string) []domain.SNSTopic {
	if query == "" {
		return topics
	}
	q := strings.ToLower(query)
	result := make([]domain.SNSTopic, 0, len(topics))
	for _, t := range topics {
		if strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(strings.ToLower(t.ARN), q) {
			result = append(result, t)
		}
	}
	return result
}

func filterSecrets(secrets []domain.Secret, query string) []domain.Secret {
	if query == "" {
		return secrets
	}
	q := strings.ToLower(query)
	result := make([]domain.Secret, 0, len(secrets))
	for _, s := range secrets {
		if strings.Contains(strings.ToLower(s.Name), q) || strings.Contains(strings.ToLower(s.ARN), q) {
			result = append(result, s)
		}
	}
	return result
}

func filterSubscriptions(subs []domain.SNSSubscription, query string) []domain.SNSSubscription {
	if query == "" {
		return subs
	}
	q := strings.ToLower(query)
	result := make([]domain.SNSSubscription, 0, len(subs))
	for _, s := range subs {
		if strings.Contains(strings.ToLower(s.Endpoint), q) || strings.Contains(strings.ToLower(s.TopicARN), q) || strings.Contains(strings.ToLower(s.ARN), q) {
			result = append(result, s)
		}
	}
	return result
}

func filterSecretVersions(versions []domain.SecretVersion, query string) []domain.SecretVersion {
	if query == "" {
		return versions
	}
	q := strings.ToLower(query)
	result := make([]domain.SecretVersion, 0, len(versions))
	for i, v := range versions {
		verLabel := fmt.Sprintf("v%d", i+1)
		matched := strings.Contains(strings.ToLower(verLabel), q) ||
			strings.Contains(strings.ToLower(v.VersionID), q)
		for _, st := range v.Stages {
			if strings.Contains(strings.ToLower(st), q) {
				matched = true
				break
			}
		}
		if matched {
			result = append(result, v)
		}
	}
	return result
}

func sortS3Objects(objects []domain.S3Object, field int, asc bool) {
	sort.SliceStable(objects, func(i, j int) bool {
		var less bool
		switch field {
		case 0:
			less = strings.ToLower(objects[i].Key) < strings.ToLower(objects[j].Key)
		case 1:
			less = objects[i].Size < objects[j].Size
		case 2:
			less = objects[i].LastModified < objects[j].LastModified
		default:
			less = strings.ToLower(objects[i].Key) < strings.ToLower(objects[j].Key)
		}
		if !asc {
			return !less
		}
		return less
	})
}

func sortQueues(queues []domain.SQSQueue, field int, asc bool) {
	sort.SliceStable(queues, func(i, j int) bool {
		var less bool
		switch field {
		case 0:
			less = strings.ToLower(queues[i].Name) < strings.ToLower(queues[j].Name)
		case 1:
			less = queues[i].MessagesAvailable < queues[j].MessagesAvailable
		case 2:
			less = queues[i].MessagesDelayed < queues[j].MessagesDelayed
		case 3:
			less = queues[i].MessagesNotVisible < queues[j].MessagesNotVisible
		default:
			less = strings.ToLower(queues[i].Name) < strings.ToLower(queues[j].Name)
		}
		if !asc {
			return !less
		}
		return less
	})
}

func sortTopics(topics []domain.SNSTopic, field int, asc bool) {
	sort.SliceStable(topics, func(i, j int) bool {
		less := strings.ToLower(topics[i].Name) < strings.ToLower(topics[j].Name)
		if !asc {
			return !less
		}
		return less
	})
}

func sortSecrets(secrets []domain.Secret, field int, asc bool) {
	sort.SliceStable(secrets, func(i, j int) bool {
		var less bool
		switch field {
		case 0:
			less = strings.ToLower(secrets[i].Name) < strings.ToLower(secrets[j].Name)
		case 1:
			less = secrets[i].LastChangedDate < secrets[j].LastChangedDate
		default:
			less = strings.ToLower(secrets[i].Name) < strings.ToLower(secrets[j].Name)
		}
		if !asc {
			return !less
		}
		return less
	})
}

func (m Model) renderMetricPill(label string, value string, accent lipgloss.Color) string {
	tc := m.themeColors()
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Bg)).
		Background(accent).
		Padding(0, 1).
		Bold(true).
		Render(label + " " + value)
}

func (m Model) renderMutedPill(label string) string {
	tc := m.themeColors()
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Fg)).
		Background(lipgloss.Color(tc.Raised)).
		Padding(0, 1).
		Render(label)
}

func (m Model) renderSectionCaption(text string) string {
	tc := m.themeColors()
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Accent)).
		Bold(true).
		Render("  " + text)
}

func (m Model) renderDetailLine(label, value string, width int) string {
	text := fmt.Sprintf("  %-10s %s", label+":", value)
	if width > 0 {
		text = truncateToWidth(text, width)
	}
	return m.styles.InfoText.Render(text)
}

func (m Model) renderDetailPair(leftLabel, leftValue, rightLabel, rightValue string, width int) string {
	if width < 52 {
		return m.renderDetailLine(leftLabel, leftValue, width) + "\n" + m.renderDetailLine(rightLabel, rightValue, width)
	}

	contentWidth := width - 2
	leftWidth := (contentWidth - 2) / 2
	rightWidth := contentWidth - 2 - leftWidth
	left := truncateToWidth(fmt.Sprintf("%-10s %s", leftLabel+":", leftValue), leftWidth)
	right := truncateToWidth(fmt.Sprintf("%-10s %s", rightLabel+":", rightValue), rightWidth)
	text := "  " + left + strings.Repeat(" ", max(0, leftWidth-lipgloss.Width(left))) + "  " + right

	return m.styles.InfoText.Render(text)
}

func (m Model) renderPillRows(maxWidth int, pills ...string) string {
	if maxWidth < 1 {
		maxWidth = 1
	}
	var rows []string
	var current []string
	currentWidth := 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		row := current[0]
		for i := 1; i < len(current); i++ {
			row += " " + current[i]
		}
		rows = append(rows, row)
		current = nil
		currentWidth = 0
	}
	for _, pill := range pills {
		pillWidth := lipgloss.Width(pill)
		if len(current) == 0 {
			current = append(current, pill)
			currentWidth = pillWidth
			continue
		}
		if currentWidth+1+pillWidth <= maxWidth {
			current = append(current, pill)
			currentWidth += 1 + pillWidth
			continue
		}
		flush()
		current = append(current, pill)
		currentWidth = pillWidth
	}
	flush()
	if len(rows) <= 1 {
		return strings.Join(rows, "\n  ")
	}
	return strings.Join(rows, "\n\n  ")
}

func (m Model) routeCountForTopic(topicARN string) int {
	if topicARN == "" {
		return 0
	}
	count := 0
	for _, sub := range m.allSubscriptions {
		if sub.TopicARN == topicARN {
			count++
		}
	}
	return count
}

func (m Model) routeCountForQueue(queue domain.SQSQueue) int {
	if len(m.allSubscriptions) == 0 {
		return 0
	}
	count := 0
	for _, sub := range m.allSubscriptions {
		if sub.Endpoint == queue.URL || sub.Endpoint == queue.ARN {
			count++
		}
	}
	return count
}

func (m Model) renderTitledPanel(width, height int, title string, content string, active bool, accent lipgloss.Color) string {
	if width < 12 {
		width = 12
	}
	if height < 5 {
		height = 5
	}

	tc := m.themeColors()
	borderColor := lipgloss.Color(tc.Border)
	if active {
		borderColor = accent
	}

	border := lipgloss.RoundedBorder()

	maxTitleWidth := width - 6
	if maxTitleWidth < 5 {
		maxTitleWidth = 5
	}
	truncatedTitle := truncateToWidth(title, maxTitleWidth)

	borderStyle := lipgloss.NewStyle().Foreground(borderColor)

	var titleStyled string
	if active {
		titleStyled = lipgloss.NewStyle().Foreground(accent).Bold(true).Render(" " + truncatedTitle + " ")
	} else {
		titleStyled = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render(" " + truncatedTitle + " ")
	}

	titleLen := lipgloss.Width(" " + truncatedTitle + " ")
	repeatCount := width - titleLen - 3
	if repeatCount < 0 {
		repeatCount = 0
	}

	topLine := borderStyle.Render(border.TopLeft+"─") +
		titleStyled +
		borderStyle.Render(strings.Repeat(border.Top, repeatCount)+border.TopRight)

	innerWidth := width - 2
	if innerWidth < 0 {
		innerWidth = 0
	}
	innerHeight := height - 2
	if innerHeight < 0 {
		innerHeight = 0
	}

	lines := strings.Split(content, "\n")
	if len(lines) > innerHeight {
		lines = lines[:innerHeight]
	}
	clippedContent := strings.Join(lines, "\n")

	panelStyle := lipgloss.NewStyle().
		Border(border, false, true, true, true).
		BorderForeground(borderColor).
		Width(innerWidth).
		Height(innerHeight)

	panel := panelStyle.Render(clippedContent)

	return lipgloss.JoinVertical(lipgloss.Left, topLine, panel)
}

func (m Model) renderLine(ctx selectionContext, index int, cursor int, text string, width int, active bool) string {
	selected := index == cursor
	rangeSelected := m.isIndexSelected(ctx, index)
	multiSelected := m.multiSelectActive && m.selectionContext == ctx && m.multiSelectFor(ctx) != nil && m.multiSelectFor(ctx).contains(index)

	tc := m.themeColors()

	prefix := "  "
	if m.multiSelectActive && m.selectionContext == ctx {
		if multiSelected {
			prefix = m.styles.MultiSelectedMarker.Render(" ✓ ")
		} else {
			prefix = "   "
		}
	} else if selected && active {
		prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render("▶ ")
	} else if selected && !active {
		prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render("▶ ")
	} else if rangeSelected {
		prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Render("* ")
	}

	prefixLen := lipgloss.Width(prefix)
	maxTextWidth := width - prefixLen
	if maxTextWidth < 0 {
		maxTextWidth = 0
	}
	text = truncateToWidth(text, maxTextWidth)

	var textStyle lipgloss.Style
	if selected && active {
		textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	} else if selected && !active {
		textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Mono)).Bold(true)
	} else if rangeSelected {
		textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Mono)).Bold(true)
	} else {
		textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg))
	}

	return prefix + textStyle.Render(text)
}

func (m *Model) renderS3Breadcrumb(bucket, currentPrefix string, maxWidth int) string {
	tc := m.themeColors()
	accentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Accent)).
		Bold(true)
	boldStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Mono)).
		Bold(true)
	dimStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Subtle))

	bucketIcon := lipgloss.NewStyle().
		Foreground(lipgloss.Color(tc.Stack)).
		Render("📁")

	m.breadcrumbPositions = make([]int, 0, 4)

	if currentPrefix == "" {
		m.breadcrumbPositions = append(m.breadcrumbPositions, 2)
		line := "  " + bucketIcon + " " + boldStyle.Render(bucket+"/")
		return truncateToWidth(line, maxWidth)
	}

	segments := strings.Split(strings.TrimSuffix(currentPrefix, "/"), "/")
	if len(segments) == 1 && segments[0] == "" {
		m.breadcrumbPositions = append(m.breadcrumbPositions, 2)
		line := "  " + bucketIcon + " " + boldStyle.Render(bucket+"/")
		return truncateToWidth(line, maxWidth)
	}

	var parts []string
	pos := 2

	m.breadcrumbPositions = append(m.breadcrumbPositions, pos)
	parts = append(parts, bucketIcon+" "+accentStyle.Render(bucket))
	pos += lipgloss.Width(bucketIcon + " " + accentStyle.Render(bucket))

	for i, seg := range segments {
		if i < len(segments)-1 {
			pos += lipgloss.Width(" " + dimStyle.Render(">") + " ")
			m.breadcrumbPositions = append(m.breadcrumbPositions, pos)
			parts = append(parts, dimStyle.Render(">")+" "+accentStyle.Render(seg))
			pos += lipgloss.Width(accentStyle.Render(seg))
		} else {
			pos += lipgloss.Width(" " + dimStyle.Render(">") + " ")
			m.breadcrumbPositions = append(m.breadcrumbPositions, pos)
			parts = append(parts, dimStyle.Render(">")+" "+boldStyle.Render(seg+"/"))
		}
	}

	line := "  " + strings.Join(parts, " ")
	return truncateToWidth(line, maxWidth)
}

func (m Model) renderS3Panel() string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelS3))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
	height := m.mainPanelHeight()
	innerHeight := height - 2

	displayBuckets := m.filteredBuckets()
	displayObjects := m.filteredObjects()

	var leftBuilder strings.Builder
	if m.s3PanelState.bucketFilter.IsActive() || m.s3PanelState.bucketFilter.HasQuery() {
		leftBuilder.WriteString("  " + m.s3PanelState.bucketFilter.Input().View() + "\n")
		if m.s3PanelState.bucketFilter.Query() != "" {
			leftBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displayBuckets), len(m.buckets))) + "\n")
		}
	}
	if len(displayBuckets) == 0 {
		if len(m.buckets) == 0 {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No buckets found"))
		} else {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No matching buckets"))
		}
	} else {
		selectedObjectCount := 0
		if m.selectedBucketIndex < len(displayBuckets) {
			selectedBucket := displayBuckets[m.selectedBucketIndex].Name
			if m.s3ObjectsLoadedFor == selectedBucket {
				selectedObjectCount = len(m.s3ObjectsCache[s3CacheKey(selectedBucket, m.currentPrefix)])
			}
		}
		counterStr := fmt.Sprintf("  %s · %s loaded", pluralize(len(displayBuckets), "bucket", "buckets"), pluralize(selectedObjectCount, "object", "objects"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-4)) + "\n")

		headerLine := "  Bucket Name"
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(headerLine, leftWidth-4)) + "\n")
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth("  "+strings.Repeat("─", max(0, leftWidth-8)), leftWidth-4)) + "\n")

		maxVisibleBuckets := innerHeight - 3
		if m.s3PanelState.bucketFilter.IsActive() || m.s3PanelState.bucketFilter.HasQuery() {
			maxVisibleBuckets -= 3
		}
		if maxVisibleBuckets < 1 {
			maxVisibleBuckets = 1
		}
		startB, endB := visibleRange(len(displayBuckets), m.selectedBucketIndex, maxVisibleBuckets)

		for i := startB; i < endB; i++ {
			bucketName := displayBuckets[i].Name
			objectCountLabel := ""
			if m.s3ObjectsLoadedFor == bucketName {
				cacheKey := s3CacheKey(bucketName, m.currentPrefix)
				objectCountLabel = fmt.Sprintf(" (%d)", len(m.s3ObjectsCache[cacheKey]))
			}
			leftBuilder.WriteString(m.renderLine(selectionS3Buckets, i, m.selectedBucketIndex, bucketName+objectCountLabel, leftWidth-4, m.s3Focus == focusBuckets) + "\n")
		}
	}
	tc := m.themeColors()
	leftPanel := m.renderTitledPanel(leftWidth, height, "[1] Buckets", leftBuilder.String(), m.s3Focus == focusBuckets, lipgloss.Color(tc.Cyan))

	var rightBuilder strings.Builder
	if m.s3PanelState.objectFilter.IsActive() || m.s3PanelState.objectFilter.HasQuery() {
		rightBuilder.WriteString("  " + m.s3PanelState.objectFilter.Input().View() + "\n")
		if m.s3PanelState.objectFilter.Query() != "" {
			rightBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displayObjects), len(m.objects))) + "\n")
		}
	}
	bucketName := "Select a Bucket"
	if selB := m.selectedS3BucketName(); selB != "" {
		bucketName = selB
	}

	breadcrumb := m.renderS3Breadcrumb(bucketName, m.currentPrefix, rightWidth-4)
	rightBuilder.WriteString(breadcrumb + "\n")

	if len(displayObjects) == 0 {
		if len(m.objects) == 0 {
			rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No objects in this bucket.") + "\n")
			rightBuilder.WriteString(m.styles.InfoText.Render("  Press [u] to upload an object.") + "\n")
		} else {
			rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No matching objects.") + "\n")
		}
	} else {
		sizeColWidth := 8
		dateColWidth := 14
		nameWidth := rightWidth - 35
		if nameWidth < 12 {
			nameWidth = 12
		}
		header := fmt.Sprintf("  %-*s  %*s  %-*s", nameWidth, "Name", sizeColWidth, "Size", dateColWidth, "Modified")
		rightBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(header, rightWidth-4)) + "\n")
		rightBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth("  "+strings.Repeat("─", max(0, rightWidth-8)), rightWidth-4)) + "\n")

		maxVisibleObjs := innerHeight - 2
		if len(displayObjects) > 0 && m.selectedObjectIndex < len(displayObjects) {
			maxVisibleObjs = innerHeight - 8
			if isLikelyImageKey(displayObjects[m.selectedObjectIndex].Key) {
				maxVisibleObjs--
			}
		}
		if m.s3PanelState.objectFilter.IsActive() || m.s3PanelState.objectFilter.HasQuery() {
			maxVisibleObjs -= 3
		}
		if maxVisibleObjs < 1 {
			maxVisibleObjs = 1
		}

		startO, endO := visibleRange(len(displayObjects), m.selectedObjectIndex, maxVisibleObjs)

		for i := startO; i < endO; i++ {
			o := displayObjects[i]
			sizeStr := humanBytes(o.Size)

			icon := "📄"
			isFolder := strings.HasSuffix(o.Key, "/")
			if isFolder {
				icon = "📁"
			} else if isLikelyImageKey(o.Key) {
				icon = "🖼"
			}

			displayName := o.Key
			if m.currentPrefix != "" && strings.HasPrefix(displayName, m.currentPrefix) {
				displayName = displayName[len(m.currentPrefix):]
			}
			if isFolder {
				displayName = strings.TrimSuffix(displayName, "/")
			}
			if !isFolder && strings.Contains(displayName, "/") {
				displayName = filepath.Base(displayName)
			}
			if len([]rune(displayName)) > nameWidth {
				displayName = truncateToWidth(displayName, nameWidth)
			}

			dateStr := formatFriendlyDate(o.LastModified)
			if len([]rune(dateStr)) > dateColWidth {
				dateStr = truncateToWidth(dateStr, dateColWidth)
			}

			row := fmt.Sprintf("%s %-*s  %*s  %-*s", icon, nameWidth, displayName, sizeColWidth, sizeStr, dateColWidth, dateStr)
			rightBuilder.WriteString(m.renderLine(selectionS3Objects, i, m.selectedObjectIndex, row, rightWidth-4, m.s3Focus == focusObjects) + "\n")
		}
	}
	if m.selectedObjectIndex < len(displayObjects) {
		selected := displayObjects[m.selectedObjectIndex]
		fileName := filepath.Base(selected.Key)
		filePath := filepath.Dir(selected.Key)
		if filePath == "." {
			filePath = "/"
		} else if !strings.HasSuffix(filePath, "/") {
			filePath += "/"
		}

		rightBuilder.WriteString("\n" + m.renderSectionCaption("Object Details") + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Name", fileName, rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Path", filePath, rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailPair("Size", humanBytes(selected.Size), "Type", fileTypeLabel(selected.Key), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Modified", formatFriendlyDate(selected.LastModified), rightWidth-4) + "\n")
		if isLikelyImageKey(selected.Key) {
			rightBuilder.WriteString(m.styles.InfoText.Render("  [b] Preview image in browser") + "\n")
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, fmt.Sprintf("[2] Objects: %s", bucketName), rightBuilder.String(), m.s3Focus == focusObjects, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func (m Model) renderS3UploadModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Upload S3 Object") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Upload a local file into the selected bucket.") + "\n\n")

	pathLabel := "Local file path:"
	keyLabel := "Object key:"
	if m.s3UploadFocus == 0 {
		pathLabel = "▶ Local file path:"
	} else {
		keyLabel = "▶ Object key:"
	}

	builder.WriteString(m.styles.InfoText.Render(pathLabel) + "\n")
	builder.WriteString(m.s3UploadPathInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render(keyLabel) + "\n")
	builder.WriteString(m.s3UploadKeyInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Upload  │  [Tab] Switch field  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderS3PreviewModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("S3 Object Preview") + "\n\n")
	if m.selectedObjectIndex >= len(m.objects) {
		builder.WriteString(m.styles.InfoText.Render("No object selected."))
		return builder.String()
	}

	obj := m.objects[m.selectedObjectIndex]

	fileName := filepath.Base(obj.Key)
	filePath := filepath.Dir(obj.Key)
	if filePath == "." {
		filePath = "/"
	} else if !strings.HasSuffix(filePath, "/") {
		filePath += "/"
	}

	builder.WriteString(m.renderDetailLine("Bucket", m.selectedS3BucketName(), 60) + "\n")
	builder.WriteString(m.renderDetailLine("Name", fileName, 60) + "\n")
	builder.WriteString(m.renderDetailLine("Path", filePath, 60) + "\n")
	builder.WriteString(m.renderDetailLine("Size", humanBytes(obj.Size), 60) + "\n")
	builder.WriteString(m.renderDetailLine("Modified", obj.LastModified, 60) + "\n")
	builder.WriteString(m.renderDetailLine("Type", fileTypeLabel(obj.Key), 60) + "\n\n")

	builder.WriteString(m.styles.InfoText.Render("[b] Open in browser  │  [w] Download  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderS3VersionsModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Object Versions") + "\n\n")

	if len(m.objectVersions) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No versions found for this object."))
		return builder.String()
	}

	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Bucket: %s", m.selectedS3BucketName())) + "\n")
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Key:    %s", m.versionObjectKey)) + "\n\n")

	header := fmt.Sprintf("  %-20s %-20s %-12s %-25s", "Version ID", "Status", "Size", "Last Modified")
	builder.WriteString(m.styles.InfoText.Render(header) + "\n")
	builder.WriteString(m.styles.InfoText.Render(strings.Repeat("—", 78)) + "\n")

	for i, v := range m.objectVersions {
		status := "  v" + fmt.Sprintf("%d", len(m.objectVersions)-i)
		latestTag := ""
		if v.IsLatest {
			latestTag = " [LATEST]"
		}

		id := v.VersionID
		if len(id) > 18 {
			id = id[:18]
		}

		row := fmt.Sprintf("%-20s %-20s %-12s %-25s", id, status+latestTag, humanBytes(v.Size), v.LastModified)
		builder.WriteString(m.renderLine(selectionNone, i, m.selectedVersionIndex, row, 78, true) + "\n")
	}

	builder.WriteString("\n")
	builder.WriteString(m.styles.InfoText.Render("[j/k] Navigate  │  [d] Delete version  │  [V/Esc] Close"))
	return builder.String()
}

func (m Model) renderS3VersionDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Delete Object Version") + "\n\n")
	builder.WriteString(m.styles.ErrorBadge.Render(fmt.Sprintf("Delete version %q permanently?", m.s3VersionDeleteID)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func fmtMetric(val int) string {
	if val == 0 {
		return "-"
	}
	return fmt.Sprintf("%d", val)
}

func formatSQSSummary(queueCount, routeCount, available, inflight, maxWidth int) string {
	if maxWidth < 1 {
		return ""
	}

	availStr := fmt.Sprintf("%d ready", available)
	inflightStr := ""
	if inflight > 0 {
		inflightStr = fmt.Sprintf(" · %d in-flight", inflight)
	}

	full := fmt.Sprintf("  %s · %s · %s%s",
		pluralize(queueCount, "queue", "queues"),
		pluralize(routeCount, "route", "routes"),
		availStr, inflightStr)
	if lipgloss.Width(full) <= maxWidth {
		return full
	}

	med := fmt.Sprintf("  %s · %s%s",
		pluralize(queueCount, "queue", "queues"),
		availStr, inflightStr)
	if lipgloss.Width(med) <= maxWidth {
		return med
	}

	compact := fmt.Sprintf("  %s · %s",
		pluralize(queueCount, "queue", "queues"),
		availStr)
	if lipgloss.Width(compact) <= maxWidth {
		return compact
	}

	minimal := fmt.Sprintf("  %s", pluralize(queueCount, "queue", "queues"))
	return truncateToWidth(minimal, maxWidth)
}

func (m Model) renderSQSPanel() string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSQS))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
	height := m.mainPanelHeight()
	innerHeight := height - 2

	displayQueues := m.filteredQueues()
	displaySubs := m.filteredQueueSubs()

	var leftBuilder strings.Builder
	if m.sqsPanelState.queueFilter.IsActive() || m.sqsPanelState.queueFilter.HasQuery() {
		leftBuilder.WriteString("  " + m.sqsPanelState.queueFilter.Input().View() + "\n")
		if m.sqsPanelState.queueFilter.Query() != "" {
			leftBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displayQueues), len(m.queues))) + "\n")
		}
	}

	if len(displayQueues) == 0 {
		if len(m.queues) == 0 {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No SQS queues discovered."))
		} else {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No matching queues."))
		}
	} else {
		totalAvailable := 0
		totalInflight := 0
		for _, q := range displayQueues {
			totalAvailable += q.MessagesAvailable
			totalInflight += q.MessagesNotVisible
		}

		counterStr := formatSQSSummary(len(displayQueues), len(m.allSubscriptions), totalAvailable, totalInflight, leftWidth-4)
		if totalAvailable > 0 || totalInflight > 0 {
			leftBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(m.themeColors().Warning)).Render(counterStr) + "\n")
		} else {
			leftBuilder.WriteString(m.styles.InfoText.Render(counterStr) + "\n")
		}

		var headerLine string
		var showInflightCol bool
		if leftWidth >= 48 {
			showInflightCol = true
		}

		nameWidth := leftWidth - 15
		if showInflightCol {
			nameWidth = leftWidth - 23
		}
		if nameWidth < 10 {
			nameWidth = 10
		}

		if showInflightCol {
			headerLine = fmt.Sprintf("  %-*s  %5s  %6s", nameWidth, "Queue", "Ready", "In-Flt")
		} else {
			headerLine = fmt.Sprintf("  %-*s  %5s", nameWidth, "Queue", "Ready")
		}
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(headerLine, leftWidth-4)) + "\n")
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth("  "+strings.Repeat("─", max(0, leftWidth-8)), leftWidth-4)) + "\n")

		maxVisibleQueues := innerHeight - 3
		if m.sqsPanelState.queueFilter.IsActive() || m.sqsPanelState.queueFilter.HasQuery() {
			maxVisibleQueues -= 3
		}
		if maxVisibleQueues < 1 {
			maxVisibleQueues = 1
		}
		startQ, endQ := visibleRange(len(displayQueues), m.selectedQueueIndex, maxVisibleQueues)
		for i := startQ; i < endQ; i++ {
			q := displayQueues[i]
			qName := q.Name
			if len([]rune(qName)) > nameWidth {
				qName = truncateToWidth(qName, nameWidth)
			}
			var rowStr string
			if showInflightCol {
				rowStr = fmt.Sprintf("%-*s  %5s  %6s",
					nameWidth, qName,
					fmtMetric(q.MessagesAvailable),
					fmtMetric(q.MessagesNotVisible))
			} else {
				rowStr = fmt.Sprintf("%-*s  %5s",
					nameWidth, qName,
					fmtMetric(q.MessagesAvailable))
			}
			leftBuilder.WriteString(m.renderLine(selectionSQSQueues, i, m.selectedQueueIndex, rowStr, leftWidth-4, m.sqsFocus == focusQueues) + "\n")
		}
	}
	tc := m.themeColors()
	leftPanel := m.renderTitledPanel(leftWidth, height, "[1] SQS Queues", leftBuilder.String(), m.sqsFocus == focusQueues, lipgloss.Color(tc.Cyan))

	var rightBuilder strings.Builder
	if m.sqsPanelState.subFilter.IsActive() || m.sqsPanelState.subFilter.HasQuery() {
		rightBuilder.WriteString("  " + m.sqsPanelState.subFilter.Input().View() + "\n")
		if m.sqsPanelState.subFilter.Query() != "" {
			rightBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displaySubs), len(m.queueSubscriptions))) + "\n")
		}
	}

	if len(displayQueues) == 0 {
		rightBuilder.WriteString(m.styles.InfoText.Render("  No queue selected"))
	} else if m.selectedQueueIndex >= len(displayQueues) {
		rightBuilder.WriteString(m.styles.InfoText.Render("  Select a queue to view subscriptions"))
	} else {
		queue := displayQueues[m.selectedQueueIndex]
		rightBuilder.WriteString(m.renderSectionCaption("Queue Overview") + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Queue", queue.Name, rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Messages", fmt.Sprintf("%d ready · %d in-flight", queue.MessagesAvailable, queue.MessagesNotVisible), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Routes", fmt.Sprintf("%d incoming SNS route(s)", len(displaySubs)), rightWidth-4) + "\n")

		rightBuilder.WriteString(m.renderSectionCaption(fmt.Sprintf("Incoming SNS Routes (%d)", len(displaySubs))) + "\n")
		if len(displaySubs) == 0 {
			if len(m.queueSubscriptions) == 0 {
				rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No incoming SNS topic routes linked to this queue.") + "\n")
				rightBuilder.WriteString(m.styles.InfoText.Render("  Press [b] to connect one or more SNS topics.") + "\n")
			} else {
				rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No matching incoming routes.") + "\n")
			}
		} else {
			maxVisible := innerHeight - 12
			if m.sqsPanelState.subFilter.IsActive() || m.sqsPanelState.subFilter.HasQuery() {
				maxVisible -= 3
			}
			if maxVisible < 1 {
				maxVisible = 1
			}
			startS, endS := visibleRange(len(displaySubs), m.selectedQueueSubIndex, maxVisible)
			for i := startS; i < endS; i++ {
				sub := displaySubs[i]
				topicName := shortResourceName(sub.TopicARN)
				status := "all events"
				if len(sub.FilterPolicy) > 0 {
					status = "filtered"
				}
				row := fmt.Sprintf("%s  ·  %s", topicName, status)
				rightBuilder.WriteString(m.renderLine(selectionSQSSubs, i, m.selectedQueueSubIndex, row, rightWidth-4, m.sqsFocus == focusQueueSubs) + "\n")
			}

			if m.selectedQueueSubIndex < len(displaySubs) {
				selected := displaySubs[m.selectedQueueSubIndex]
				rightBuilder.WriteString("\n" + m.renderSectionCaption("Selected Route") + "\n")
				rightBuilder.WriteString(m.renderDetailLine("Source", shortResourceName(selected.TopicARN), rightWidth-4) + "\n")
				rightBuilder.WriteString(m.renderDetailLine("Delivery", strings.ToUpper(selected.Protocol)+" → "+shortResourceName(selected.Endpoint), rightWidth-4) + "\n")
				if len(selected.FilterPolicy) > 0 {
					rightBuilder.WriteString(m.renderDetailLine("Filter", formatFilterScope(selected.FilterScope)+" · "+formatCompactFilterSummary(selected.FilterPolicy), rightWidth-4) + "\n")
				}
			}
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, "[2] Routing (SNS→SQS)", rightBuilder.String(), m.sqsFocus == focusQueueSubs, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func (m Model) renderSNSPanel() string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSNS))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
	height := m.mainPanelHeight()
	innerHeight := height - 2

	displayTopics := m.filteredTopics()
	displaySubs := m.filteredSubscriptions()

	var leftBuilder strings.Builder
	if m.snsPanelState.topicFilter.IsActive() || m.snsPanelState.topicFilter.HasQuery() {
		leftBuilder.WriteString("  " + m.snsPanelState.topicFilter.Input().View() + "\n")
		if m.snsPanelState.topicFilter.Query() != "" {
			leftBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displayTopics), len(m.topics))) + "\n")
		}
	}
	if len(displayTopics) == 0 {
		if len(m.topics) == 0 {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No SNS topics found"))
		} else {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No matching topics"))
		}
	} else {
		counterStr := fmt.Sprintf("  %s · %s",
			pluralize(len(displayTopics), "topic", "topics"),
			pluralize(len(m.allSubscriptions), "route", "routes"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-4)) + "\n")

		nameWidth := leftWidth - 14
		if nameWidth < 10 {
			nameWidth = 10
		}

		headerLine := fmt.Sprintf("  %-*s %6s", nameWidth, "Topics", "Routes")
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(headerLine, leftWidth-4)) + "\n")
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth("  "+strings.Repeat("─", max(0, leftWidth-8)), leftWidth-4)) + "\n")

		maxVisibleTopics := innerHeight - 3
		if m.snsPanelState.topicFilter.IsActive() || m.snsPanelState.topicFilter.HasQuery() {
			maxVisibleTopics -= 3
		}
		if maxVisibleTopics < 1 {
			maxVisibleTopics = 1
		}
		startT, endT := visibleRange(len(displayTopics), m.selectedTopicIndex, maxVisibleTopics)
		for i := startT; i < endT; i++ {
			topic := displayTopics[i]
			tName := topic.Name
			if len([]rune(tName)) > nameWidth {
				tName = truncateToWidth(tName, nameWidth)
			}
			rowStr := fmt.Sprintf("%-*s %6s", nameWidth, tName, fmtMetric(m.routeCountForTopic(topic.ARN)))
			leftBuilder.WriteString(m.renderLine(selectionSNSTopics, i, m.selectedTopicIndex, rowStr, leftWidth-4, m.snsSubFocus == focusTopics) + "\n")
		}
	}
	tc := m.themeColors()
	leftPanel := m.renderTitledPanel(leftWidth, height, "[1] SNS Topics", leftBuilder.String(), m.snsSubFocus == focusTopics, lipgloss.Color(tc.Cyan))

	var rightBuilder strings.Builder
	if m.snsPanelState.subFilter.IsActive() || m.snsPanelState.subFilter.HasQuery() {
		rightBuilder.WriteString("  " + m.snsPanelState.subFilter.Input().View() + "\n")
		if m.snsPanelState.subFilter.Query() != "" {
			rightBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displaySubs), len(m.subscriptions))) + "\n")
		}
	}
	if len(displayTopics) == 0 {
		rightBuilder.WriteString(m.styles.InfoText.Render("  No topic selected"))
	} else if m.selectedTopicIndex >= len(displayTopics) {
		rightBuilder.WriteString(m.styles.InfoText.Render("  Select a topic to view subscriptions"))
	} else {
		topic := displayTopics[m.selectedTopicIndex]
		rightBuilder.WriteString(m.renderSectionCaption("Topic Overview") + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Name", topic.Name, rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Routes", fmt.Sprintf("%d outgoing · %d total", m.snsOutgoingCount, len(displaySubs)), rightWidth-4) + "\n")

		rightBuilder.WriteString(m.renderSectionCaption(fmt.Sprintf("Subscriptions (%d)", len(displaySubs))) + "\n")
		if len(displaySubs) == 0 {
			if len(m.subscriptions) == 0 {
				rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No active subscriptions linked to this topic.") + "\n")
				rightBuilder.WriteString(m.styles.InfoText.Render("  Press [c] to create one.") + "\n")
			} else {
				rightBuilder.WriteString("\n" + m.styles.InfoText.Render("  No matching subscriptions.") + "\n")
			}
		} else {
			maxVisible := innerHeight - 9
			if m.snsPanelState.subFilter.IsActive() || m.snsPanelState.subFilter.HasQuery() {
				maxVisible -= 3
			}
			if maxVisible < 1 {
				maxVisible = 1
			}
			startS, endS := visibleRange(len(displaySubs), m.selectedSubIndex, maxVisible)
			for i := startS; i < endS; i++ {
				sub := displaySubs[i]
				endpName := shortResourceName(sub.Endpoint)
				filterState := "all events"
				if len(sub.FilterPolicy) > 0 {
					filterState = "filtered"
				}
				row := fmt.Sprintf("%s  ·  %s  ·  %s", endpName, strings.ToUpper(sub.Protocol), filterState)
				rightBuilder.WriteString(m.renderLine(selectionSNSSubs, i, m.selectedSubIndex, row, rightWidth-4, m.snsSubFocus == focusSubs) + "\n")
			}

			if m.selectedSubIndex < len(displaySubs) {
				sub := displaySubs[m.selectedSubIndex]
				rightBuilder.WriteString("\n" + m.renderSectionCaption("Selected Subscription") + "\n")
				direction := "outgoing"
				if m.selectedSubIndex >= m.snsOutgoingCount {
					direction = "incoming"
				}
				rightBuilder.WriteString(m.renderDetailLine("Target", shortResourceName(sub.Endpoint), rightWidth-4) + "\n")
				rightBuilder.WriteString(m.renderDetailLine("Delivery", direction+" · "+strings.ToUpper(sub.Protocol), rightWidth-4) + "\n")
				if len(sub.FilterPolicy) > 0 {
					rightBuilder.WriteString(m.renderDetailLine("Filter", formatFilterScope(sub.FilterScope)+" · "+formatCompactFilterSummary(sub.FilterPolicy), rightWidth-4) + "\n")
				}
			}
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, "[2] Subscriptions", rightBuilder.String(), m.snsSubFocus == focusSubs, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func formatSecretValueDisplay(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "(empty)"
	}

	normalized := normalizeSecretValueEscapes(trimmed)

	if json.Valid([]byte(normalized)) {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, []byte(normalized), "", "  "); err == nil {
			return pretty.String()
		}
	}

	return value
}

func normalizeSecretValueEscapes(value string) string {
	return strings.NewReplacer(`\u0022`, `\"`, `\u0026`, `&`, `\u003c`, `<`, `\u003e`, `>`).Replace(value)
}

func renderSecretValuePreview(value string, width, maxLines int) string {
	formatted := wrapSecretValueDisplay(value, width)
	if width < 1 {
		width = 1
	}
	lines := strings.Split(formatted, "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = append(lines[:maxLines], "…")
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderSecretsPanel() string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSecrets))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
	height := m.mainPanelHeight()
	innerHeight := height - 2

	displaySecrets := m.filteredSecrets()
	displayVersions := m.filteredSecretVersions()

	var leftBuilder strings.Builder
	if m.secretsPanelState.secretFilter.IsActive() || m.secretsPanelState.secretFilter.HasQuery() {
		leftBuilder.WriteString("  " + m.secretsPanelState.secretFilter.Input().View() + "\n")
		if m.secretsPanelState.secretFilter.Query() != "" {
			leftBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displaySecrets), len(m.secrets))) + "\n")
		}
	}
	if len(displaySecrets) == 0 {
		if len(m.secrets) == 0 {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No secrets found"))
		} else {
			leftBuilder.WriteString(m.styles.InfoText.Render("  No matching secrets"))
		}
	} else {
		counterStr := fmt.Sprintf("  %s", pluralize(len(displaySecrets), "secret", "secrets"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-4)) + "\n")

		headerLine := "  Secret Name"
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(headerLine, leftWidth-4)) + "\n")
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth("  "+strings.Repeat("─", max(0, leftWidth-8)), leftWidth-4)) + "\n")

		maxVisible := innerHeight - 3
		if m.secretsPanelState.secretFilter.IsActive() || m.secretsPanelState.secretFilter.HasQuery() {
			maxVisible -= 3
		}
		if maxVisible < 1 {
			maxVisible = 1
		}
		start, end := visibleRange(len(displaySecrets), m.selectedSecretIndex, maxVisible)
		for i := start; i < end; i++ {
			secret := displaySecrets[i]
			leftBuilder.WriteString(m.renderLine(selectionSecrets, i, m.selectedSecretIndex, secret.Name, leftWidth-4, m.secretsFocus == focusSecrets) + "\n")
		}
	}
	tc := m.themeColors()
	leftPanel := m.renderTitledPanel(leftWidth, height, "[1] Secrets Manager", leftBuilder.String(), m.secretsFocus == focusSecrets, lipgloss.Color(tc.Cyan))

	var rightBuilder strings.Builder
	if m.secretsPanelState.versionFilter.IsActive() || m.secretsPanelState.versionFilter.HasQuery() {
		rightBuilder.WriteString("  " + m.secretsPanelState.versionFilter.Input().View() + "\n")
		if m.secretsPanelState.versionFilter.Query() != "" {
			rightBuilder.WriteString("  " + m.styles.InfoText.Render(fmt.Sprintf("[%d] of [%d]", len(displayVersions), len(m.secretVersions))) + "\n")
		}
	}
	if len(displaySecrets) == 0 {
		rightBuilder.WriteString(m.styles.InfoText.Render("  No secret selected"))
	} else if m.selectedSecretIndex >= len(displaySecrets) {
		rightBuilder.WriteString(m.styles.InfoText.Render("  Select a secret to inspect"))
	} else {
		selected := displaySecrets[m.selectedSecretIndex]
		currentVer := "v1"
		if len(m.secretVersions) > 0 {
			currentVer = fmt.Sprintf("v%d", m.currentSecretCurrentVersionIndex()+1)
			if currentVer == "v0" {
				currentVer = "v1"
			}
		}
		kmsKey := selected.KMSKeyID
		if kmsKey == "" {
			kmsKey = "aws/secretsmanager"
		}
		rotStr := "Off"
		if selected.RotationEnabled {
			rotStr = "On"
		}

		rightBuilder.WriteString(m.renderSectionCaption("Secret Details") + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Name", selected.Name, rightWidth-4) + "\n")
		if selected.Description != "" {
			rightBuilder.WriteString(m.renderDetailLine("Description", selected.Description, rightWidth-4) + "\n")
		}
		rightBuilder.WriteString(m.renderDetailLine("Versions", fmt.Sprintf("%d (current: %s)", len(m.secretVersions), currentVer), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Changed", formatFriendlyDate(selected.LastChangedDate), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("KMS / Rot", fmt.Sprintf("%s · %s", kmsKey, rotStr), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Value", "•••••••••••• (press [v] to reveal, [u] to update)", rightWidth-4) + "\n\n")

		if len(displayVersions) == 0 {
			if len(m.secretVersions) == 0 {
				rightBuilder.WriteString(m.styles.InfoText.Render("  No version metadata available") + "\n")
			} else {
				rightBuilder.WriteString(m.styles.InfoText.Render("  No matching versions") + "\n")
			}
		} else {
			rightBuilder.WriteString(m.renderSectionCaption("Versions") + "\n")
			maxVisible := innerHeight - 8
			if m.secretsPanelState.versionFilter.IsActive() || m.secretsPanelState.versionFilter.HasQuery() {
				maxVisible -= 3
			}
			if maxVisible < 1 {
				maxVisible = 1
			}
			start, end := visibleRange(len(displayVersions), m.selectedSecretVersionIndex, maxVisible)
			for i := start; i < end; i++ {
				version := displayVersions[i]
				origIdx := i
				for idx, sv := range m.secretVersions {
					if sv.VersionID == version.VersionID {
						origIdx = idx
						break
					}
				}
				verLabel := fmt.Sprintf("v%d", origIdx+1)
				statusTag := ""
				if containsSecretStage(version.Stages, "AWSCURRENT") {
					statusTag = "[current]"
				}
				line := fmt.Sprintf("%-12s %s", verLabel, statusTag)
				rightBuilder.WriteString(m.renderLine(selectionSecretVersions, i, m.selectedSecretVersionIndex, line, rightWidth-4, m.secretsFocus == focusSecretVersions) + "\n")
			}
		}
	}
	rightPanel := m.renderTitledPanel(rightWidth, height, "[2] Secret Versions", rightBuilder.String(), m.secretsFocus == focusSecretVersions, lipgloss.Color(tc.Cyan))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
}

func (m Model) renderSecretCreateModal() string {
	tc := m.themeColors()
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Create Secret") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Secret name:") + "\n")
	builder.WriteString(m.secretCreateNameInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Secret value:") + "\n")
	builder.WriteString(m.secretCreateValueInput.View() + "\n\n")

	val := strings.TrimSpace(m.secretCreateValueInput.Value())
	if val != "" {
		if json.Valid([]byte(val)) {
			builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("✓ Valid JSON") + "\n\n")
		} else {
			builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render("✕ Invalid JSON") + "\n\n")
		}
	}

	builder.WriteString(m.styles.InfoText.Render("[Ctrl+S] Save  │  [Tab] Switch field  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSecretUpdateModal() string {
	tc := m.themeColors()
	var builder strings.Builder
	secretName := "Secret"
	if len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
		secretName = m.secrets[m.selectedSecretIndex].Name
	}
	builder.WriteString(m.styles.Title.Render(fmt.Sprintf("Update Secret — %s", secretName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("New value:") + "\n\n")
	builder.WriteString(m.secretUpdateValueInput.View() + "\n\n")

	val := strings.TrimSpace(m.secretUpdateValueInput.Value())
	if val != "" {
		if json.Valid([]byte(val)) {
			builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("✓ Valid JSON") + "\n\n")
		} else {
			builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Error)).Bold(true).Render("✕ Invalid JSON") + "\n\n")
		}
	}

	builder.WriteString(m.styles.InfoText.Render("[Ctrl+S] Save  │  [Ctrl+L] Clear  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSecretDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Delete Secret") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete secret %q?", m.secretDeleteName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSecretRestoreConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Restore Secret") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Restore secret %q from recovery window?", m.secretDeleteName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSecretPromoteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Promote Secret Version") + "\n\n")
	label := m.secretPromoteVersionLabel
	if label == "" {
		label = m.secretPromoteVersionID
	}
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Make version %q current?", label)) + "\n")
	if m.secretPromoteCurrentID != "" {
		current := m.secretPromoteCurrentLabel
		if current == "" {
			current = m.secretPromoteCurrentID
		}
		builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Current version: %s", current)) + "\n\n")
	} else {
		builder.WriteString("\n")
	}
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSecretClipboardConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Copy Secret to Clipboard") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("The secret value will be placed on your system clipboard.") + "\n")
	builder.WriteString(m.styles.InfoText.Render("Other applications may be able to read it from there.") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSecretValueModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Secret Value") + "\n\n")
	if m.secretValueViewport.Width > 0 && m.secretValueViewport.Height > 0 {
		builder.WriteString(m.secretValueViewport.View())
		builder.WriteString("\n\n")
	} else {
		content := m.secretValue.SecretString
		if strings.TrimSpace(content) == "" {
			content = m.secretValue.SecretBinaryBase64
		}
		builder.WriteString(m.styles.InfoText.Render(renderSecretValuePreview(content, 78, 18)) + "\n\n")
	}
	builder.WriteString(m.styles.InfoText.Render("[e] Edit  │  [c] Copy  │  [j/k] Scroll  │  [PgUp/PgDn] Page  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderSnsCreateTopicModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Create SNS Topic") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Topic name:") + "\n")
	builder.WriteString(m.snsCreateTopicInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Create  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderS3CreateBucketModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Create S3 Bucket") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Bucket name:") + "\n")
	builder.WriteString(m.s3CreateInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Create  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderS3CreateFolderModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Create S3 Folder") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Folder prefix:") + "\n")
	builder.WriteString(m.s3FolderInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Create  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSqsCreateQueueModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Create SQS Queue") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Queue name:") + "\n")
	builder.WriteString(m.sqsCreateInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Create  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderProfileModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Profile Switcher") + "\n\n")

	activeName := ""
	if m.config != nil {
		activeName = m.config.ActiveProfile
	}

	if len(m.profileList) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No profiles configured.") + "\n\n")
	} else {
		builder.WriteString(m.styles.InfoText.Render("Active: ") +
			lipgloss.NewStyle().Foreground(lipgloss.Color(m.themeColors().Cyan)).Bold(true).Render(activeName) + "\n\n")

		maxVisible := len(m.profileList)
		if maxVisible > 10 {
			maxVisible = 10
		}
		start := 0
		if m.profileCursor >= maxVisible {
			start = m.profileCursor - maxVisible + 1
		}
		end := start + maxVisible
		if end > len(m.profileList) {
			end = len(m.profileList)
			start = end - maxVisible
			if start < 0 {
				start = 0
			}
		}
		for i := start; i < end; i++ {
			name := m.profileList[i]
			marker := "  "
			if name == activeName {
				marker = "* "
			}

			prov := "MiniStack"
			reg := "us-east-1"
			if m.config != nil && m.config.Profiles != nil {
				if prof, ok := m.config.Profiles[name]; ok && prof != nil {
					prov = providerName(prof)
					if prof.Region != "" {
						reg = prof.Region
					}
				}
			}

			lineStr := fmt.Sprintf("%-16s %-12s %s", marker+name, prov, reg)
			if i == m.profileCursor {
				builder.WriteString(m.styles.SelectedListItem.Render("▶ "+lineStr) + "\n")
			} else {
				builder.WriteString(m.styles.ListItem.Render("  "+lineStr) + "\n")
			}
		}
		builder.WriteString("\n")
		builder.WriteString(m.styles.InfoText.Render("[Enter] Switch  │  [c] Create  │  [d] Delete  │  [Esc] Close") + "\n\n")
	}

	builder.WriteString(m.styles.InfoText.Render("New profile name:") + "\n")
	builder.WriteString(m.profileCreateInput.View())

	return builder.String()
}

func (m Model) renderSnsSimpleSubModal() string {
	var builder strings.Builder

	switch m.snsSimpleSubStep {
	case 0:
		builder.WriteString(m.styles.Title.Render("Subscribe — Select Source Topic") + "\n\n")
		builder.WriteString(m.styles.InfoText.Render("Select source SNS topic to subscribe from:") + "\n")
		if len(m.snsSimpleSubSources) == 0 {
			builder.WriteString(m.styles.InfoText.Render("  No other topics available"))
		} else {
			maxVisible := len(m.snsSimpleSubSources)
			if maxVisible > 8 {
				maxVisible = 8
			}
			for i := 0; i < maxVisible && i < len(m.snsSimpleSubSources); i++ {
				t := m.snsSimpleSubSources[i]
				if i == m.snsSimpleSubCursor {
					builder.WriteString(m.styles.SelectedListItem.Render("▶ "+t.Name) + "\n")
				} else {
					builder.WriteString(m.styles.ListItem.Render("  "+t.Name) + "\n")
				}
			}
		}
		builder.WriteString("\n")
		builder.WriteString(m.styles.InfoText.Render("[Enter] Select  │  [↑/↓] Navigate  │  [Esc] Close"))

	case 1:
		builder.WriteString(m.styles.Title.Render("Subscribe — Event Types (optional)") + "\n\n")
		builder.WriteString(m.styles.InfoText.Render("Filter by event types (comma-separated, or leave empty for all):") + "\n")
		builder.WriteString(m.snsSimpleSubEventInput.View() + "\n\n")
		builder.WriteString(m.styles.InfoText.Render("[Enter] Subscribe  │  [Esc] Back"))
	}

	return builder.String()
}

func (m Model) renderBatchToggleModal(title string, list []toggleOption, cursor int) string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render(title) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Toggle with [Space], confirm with [Enter]:") + "\n")

	if len(list) == 0 {
		builder.WriteString(m.styles.InfoText.Render("  No topics available"))
	} else {
		maxVisible := len(list)
		if maxVisible > 10 {
			maxVisible = 10
		}
		startB, endB := visibleRange(len(list), cursor, maxVisible)
		for i := startB; i < endB; i++ {
			opt := list[i]
			prefix := "[ ]"
			if opt.checked {
				prefix = "[✓]"
			}
			line := prefix + " " + opt.label
			if i == cursor {
				builder.WriteString(m.styles.SelectedListItem.Render("▶ "+line) + "\n")
			} else {
				builder.WriteString(m.styles.ListItem.Render("  "+line) + "\n")
			}
		}
	}

	builder.WriteString("\n")
	builder.WriteString(m.styles.InfoText.Render("[Space] Toggle  │  [Enter] Confirm  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderSnsBatchSubModal() string {
	return m.renderBatchToggleModal("Batch Subscribe — Select Source Topics", m.snsBatchSubList, m.snsBatchSubCursor)
}

func (m Model) renderSnsYamlImportModal() string {
	var builder strings.Builder
	topicLabel := "(no topic selected)"
	if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
		topicLabel = m.topics[m.selectedTopicIndex].Name
	} else if m.snsYamlCurrentTopicARN != "" {
		topicLabel = shortResourceName(m.snsYamlCurrentTopicARN)
	}
	enterHint := m.styles.InfoText.Render("Enter → new line")
	applyHint := m.styles.InfoText.Render("[Ctrl+S] Apply subscriptions")
	escHint := m.styles.InfoText.Render("[Esc] Save & close")

	builder.WriteString(m.styles.Title.Render("Subscription YAML — "+topicLabel) + "\n")
	builder.WriteString(m.styles.InfoText.Render("  • Each topic keeps its own YAML file") + "\n")
	builder.WriteString(m.styles.InfoText.Render("  • `topic` can be omitted here; it defaults to the open topic") + "\n")
	builder.WriteString(m.styles.InfoText.Render("  • `queue` can be omitted; Monostack tries `default_queue` then the sibling `-sqs` queue") + "\n")
	builder.WriteString(m.styles.InfoText.Render("  • `default_filter_scope` defaults to message_body") + "\n")
	builder.WriteString(m.styles.InfoText.Render("  • Fields: version, default_queue?, default_filter_scope?, name, topic?, event_type[], filter_scope?, queue?") + "\n\n")

	builder.WriteString(m.snsYamlImportTextarea.View() + "\n\n")

	builder.WriteString(applyHint + "  │  " + enterHint + "  │  " + escHint + "  │  " + m.styles.InfoText.Render("[Ctrl+K] Discard"))
	return builder.String()
}

func (m Model) renderSnsYamlApplyConfirmModal() string {
	var builder strings.Builder
	topicLabel := shortResourceName(m.snsYamlCurrentTopicARN)
	if topicLabel == "" {
		topicLabel = "selected topic"
	}
	builder.WriteString(m.styles.Title.Render("Apply YAML Subscriptions?") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("This will save the YAML for "+topicLabel+" and create/update SNS -> SQS routes.") + "\n")
	builder.WriteString(m.styles.InfoText.Render("Subscriptions with stale filter scope will be repaired automatically.") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Apply  │  [N] Cancel  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSnsEditSubModal() string {
	tc := m.themeColors()
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Edit Subscription Filter Policy") + "\n\n")

	builder.WriteString(m.styles.InfoText.Render("Filter Policy (JSON, key=val|key2=val2, or comma list):") + "\n")
	builder.WriteString(m.snsSubEditInput.View() + "\n\n")

	attrPill := m.renderMutedPill("MessageAttributes")
	bodyPill := m.renderMutedPill("MessageBody")
	if m.snsSubEditScope == domain.SubscriptionFilterScopeMessageBody {
		bodyPill = m.renderMetricPill("Scope", "MessageBody", lipgloss.Color(tc.Stack))
	} else {
		attrPill = m.renderMetricPill("Scope", "MessageAttributes", lipgloss.Color(tc.Stack))
	}

	builder.WriteString(m.renderPillRows(54, attrPill, bodyPill) + " " + m.styles.InfoText.Render("(Press [Tab] or [s] to toggle scope)") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Save  │  [Tab/s] Toggle Scope  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSqsRedriveModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Redrive SQS Messages") + "\n\n")

	sourceBadge := m.renderMetricPill("Source DLQ", m.sqsRedriveSourceName, lipgloss.Color(m.themeColors().Warning))
	builder.WriteString(sourceBadge + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Select Destination Queue:") + "\n")

	if len(m.sqsRedriveTargetList) == 0 {
		builder.WriteString(m.styles.InfoText.Render("  No target queues available") + "\n")
	} else {
		maxVisible := len(m.sqsRedriveTargetList)
		if maxVisible > 8 {
			maxVisible = 8
		}
		startT, endT := visibleRange(len(m.sqsRedriveTargetList), m.sqsRedriveTargetIndex, maxVisible)

		for i := startT; i < endT; i++ {
			q := m.sqsRedriveTargetList[i]
			label := fmt.Sprintf("%-35s (%d msgs)", q.Name, q.MessagesAvailable)
			if i == m.sqsRedriveTargetIndex {
				builder.WriteString(m.styles.SelectedListItem.Render("▶ "+label) + "\n")
			} else {
				builder.WriteString(m.styles.ListItem.Render("  "+label) + "\n")
			}
		}
	}

	builder.WriteString("\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Redrive Messages  │  [↑/↓/Tab] Change Target  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSqsBatchSubModal() string {
	return m.renderBatchToggleModal("Subscribe SNS Topics → This Queue", m.sqsBatchSubList, m.sqsBatchSubCursor)
}

func (m Model) renderRealAWSWarning() string {
	if !isRealAWS(m.config) {
		return ""
	}
	profile := "default"
	if m.config != nil && m.config.ActiveProfile != "" {
		profile = m.config.ActiveProfile
	}
	awsTag := fmt.Sprintf("⚠ AWS · %s · %s", profile, m.config.Region)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(m.themeColors().Warning)).Bold(true).Render(awsTag) + "\n\n"
}

func (m Model) renderSnsConfirmDeleteModal() string {
	var builder strings.Builder
	label := m.snsDeleteLabel
	builder.WriteString(m.styles.Title.Render("Confirm Delete") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete %s?", label)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderS3ConfirmDeleteModal() string {
	var builder strings.Builder
	if m.s3DeleteIsBucket {
		builder.WriteString(m.styles.Title.Render("Confirm Delete S3 Bucket") + "\n\n")
	} else {
		builder.WriteString(m.styles.Title.Render("Confirm Delete S3 Object") + "\n\n")
	}
	builder.WriteString(m.renderRealAWSWarning())
	if m.s3DeleteIsBucket {
		builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete bucket \"%s\"?", m.s3DeleteBucket)) + "\n\n")
	} else {
		builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete %s / %s?", m.s3DeleteBucket, m.s3DeleteKey)) + "\n\n")
	}
	builder.WriteString(m.styles.InfoText.Render("⚠  This cannot be undone.") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSqsConfirmDeleteModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Delete SQS Queue") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete queue  \"%s\"?", m.sqsDeleteQueueName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("⚠  All messages will be lost and this cannot be undone.") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSqsPurgeAllConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Purge All SQS Queues") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Purge %d loaded queues?", len(m.queues))) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSqsPurgeConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Purge SQS Queue") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.ErrorBadge.Render(fmt.Sprintf("Delete all messages from %q?", m.sqsPurgeQueueName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderSqsSubDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Unsubscribe") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Remove subscription %s?", m.sqsDeleteSubLabel)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderExportProfileModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Export Snapshot") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Save config, S3, SQS, SNS and Secrets state to a snapshot file.") + "\n")
	builder.WriteString(m.styles.InfoText.Render("Enter destination folder or file:") + "\n")
	builder.WriteString(m.exportPathInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Export  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderImportProfileModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Load Snapshot") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Restore and apply a previously exported snapshot.") + "\n")
	builder.WriteString(m.styles.InfoText.Render("Enter snapshot path:") + "\n")
	builder.WriteString(m.importPathInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Load  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderSingleExportModal() string {
	var builder strings.Builder
	resourceLabel := "resource"
	switch m.activeTab {
	case panelS3:
		resourceLabel = "selected bucket"
	case panelSQS:
		resourceLabel = "selected queue"
	case panelSNS:
		resourceLabel = "selected topic"
	case panelSecrets:
		resourceLabel = "selected secret"
	}
	builder.WriteString(m.styles.Title.Render("Export "+resourceLabel) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Export only the "+resourceLabel+" and its dependencies as YAML.") + "\n")
	builder.WriteString(m.styles.InfoText.Render("Enter destination folder or file:") + "\n")
	builder.WriteString(m.singleExportPathInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Enter] Export  │  [Esc] Cancel"))
	return builder.String()
}

func (m Model) renderConfigPanel() string {
	var builder strings.Builder
	width := m.width - 4
	height := m.mainPanelHeight()
	innerHeight := height - 2

	labels := []string{
		"Service Name",
		"Endpoint URL",
		"Region",
		"Access Key ID",
		"Secret Key",
		"Mock Mode",
		"Snapshot Path",
		"Enabled Services",
	}

	descriptions := []string{
		"Stack identifier",
		"AWS / LocalStack service URL",
		"Target AWS region",
		"AWS access key credential",
		"AWS secret access key",
		"Emulate responses without backend",
		"Path for snapshot export/import",
		"Active services (s3, sqs, sns, secrets)",
	}

	tc := m.themeColors()

	maxVisibleFields := innerHeight - 6
	if maxVisibleFields < 1 {
		maxVisibleFields = 1
	}
	if maxVisibleFields > len(m.settingsInputs) {
		maxVisibleFields = len(m.settingsInputs)
	}

	start := 0
	if m.focusedInput >= maxVisibleFields {
		start = m.focusedInput - maxVisibleFields + 1
	}
	end := start + maxVisibleFields
	if end > len(m.settingsInputs) {
		end = len(m.settingsInputs)
		start = end - maxVisibleFields
		if start < 0 {
			start = 0
		}
	}

	labelWidth := min(20, max(16, (width-4)/5))
	sectionTitles := map[int]string{
		0: "Connection",
		3: "Credentials",
		5: "Runtime & Storage",
	}
	builder.WriteString("  " + m.styles.InfoText.Render("Theme:") + " " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Accent)).Bold(true).Render(themeLabel(m.currentTheme())) + m.styles.InfoText.Render("  ·  Press [T] to change") + "\n")

	for i := start; i < end; i++ {
		if title, ok := sectionTitles[i]; ok {
			if i != start || start == 0 {
				builder.WriteString("\n")
			}
			builder.WriteString(m.renderSectionCaption(title) + "\n")
		}

		isFocused := i == m.focusedInput
		labelStr := labels[i]
		descStr := descriptions[i]

		var prefix string
		var labelStyle lipgloss.Style
		var valStyle lipgloss.Style

		if isFocused {
			prefix = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render("▶ ")
			labelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
			valStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Mono)).Bold(true)
		} else {
			prefix = "  "
			labelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg))
			valStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
		}

		valStr := m.settingsInputs[i].Value()
		if i == 4 && valStr != "" {
			valStr = strings.Repeat("•", min(len(valStr), 16))
		}
		if isFocused && m.settingsEditMode {
			valStr = m.settingsInputs[i].View()
		} else if valStr == "" {
			valStr = "(not set)"
		}

		valueWidth := width - labelWidth - 10
		if valueWidth < 12 {
			valueWidth = 12
		}
		valDisplay := truncateToWidth(valStr, valueWidth)
		line := fmt.Sprintf("%s%-*s %s", prefix, labelWidth, labelStyle.Render(labelStr), valStyle.Render(valDisplay))
		builder.WriteString(truncateToWidth(line, width-4) + "\n")

		if isFocused {
			if m.settingsEditMode {
				builder.WriteString("    " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("Editing — press Enter to save or Esc to cancel") + "\n")
			} else {
				builder.WriteString(m.renderDetailLine("About", descStr+" · Press Enter to edit", width-4) + "\n")
			}
		}
	}

	if m.config != nil && strings.HasPrefix(strings.ToLower(m.config.EndpointURL), "http://") {
		warnHeaderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true)
		warnTextStyle := m.styles.InfoText
		builder.WriteString("\n  " + warnHeaderStyle.Render("Warning: ") + warnTextStyle.Render("Endpoint uses HTTP; credentials are sent unencrypted.") + "\n")
	}

	return m.renderTitledPanel(width, height, "[1] Configuration & Connection", builder.String(), true, lipgloss.Color(tc.Cyan))
}

func (m Model) renderSqsSendModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Publish SQS Message Payload") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("Type message body payload:") + "\n")
	builder.WriteString(m.sqsSendMessageInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Ctrl+S] Send  │  [Esc] Close"))

	return builder.String()
}

func (m Model) renderSnsPublishModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Publish SNS Event Message") + "\n\n")

	bodyLabel := "Body:"
	attrsLabel := "Attrs:"
	if m.snsPublishInput.Focused() {
		bodyLabel = "▶ Body (press enter for newline):"
	} else {
		attrsLabel = "▶ Attrs:"
	}
	if m.snsPublishAttrsInput.Focused() {
		attrsLabel += " (press enter to publish)"
	}

	builder.WriteString(m.styles.InfoText.Render(bodyLabel) + "\n")
	builder.WriteString(m.snsPublishInput.View() + "\n\n")
	builder.WriteString(m.styles.InfoText.Render(attrsLabel) + "\n")
	builder.WriteString(m.snsPublishAttrsInput.View() + "\n\n")

	builder.WriteString(m.styles.InfoText.Render("[Ctrl+S] Publish  │  [Tab] Switch field  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderPeekModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Peek Queue Messages (max 5)") + "\n\n")

	if len(m.peekMessages) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No messages visible in the queue.") + "\n")
	} else {
		for i, msg := range m.peekMessages {
			idLine := fmt.Sprintf("[%d] ID: %s", i+1, msg.ID)
			if i == m.selectedPeekIndex {
				builder.WriteString(m.styles.SelectedListItem.Render("▶ "+idLine) + "\n")
				builder.WriteString(m.styles.SelectedListItem.Render(msg.Body) + "\n\n")
			} else {
				builder.WriteString(m.styles.Highlight.Render("  "+idLine) + "\n")
				builder.WriteString(m.styles.ListItem.Render(msg.Body) + "\n\n")
			}
		}
	}

	builder.WriteString(m.styles.InfoText.Render("[j/k] Navigate  │  [x] Delete selected  │  [X] Delete all  │  [Esc/Enter] Close"))
	return builder.String()
}

func (m Model) renderSqsMessagesDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Delete SQS Messages") + "\n\n")
	builder.WriteString(m.styles.ErrorBadge.Render(fmt.Sprintf("Delete %d selected message(s)?", len(m.sqsMessagesDeleteHandles))) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderHelpModal() string {
	return m.renderHelpOverlay()
}

func (m Model) renderHelpOverlay() string {
	tc := m.themeColors()
	modalOuterWidth := m.width - 4
	if modalOuterWidth > 140 {
		modalOuterWidth = 140
	}
	if modalOuterWidth < 36 {
		modalOuterWidth = 36
	}
	if modalOuterWidth > m.width {
		modalOuterWidth = m.width
	}

	innerWidth := modalOuterWidth - 6
	if innerWidth < 24 {
		innerWidth = 24
	}

	padV := 1
	padH := 2
	if m.height < 20 {
		padV = 0
	}
	if m.width < 40 {
		padH = 1
	}

	title := m.helpModalTitle(modalOuterWidth, m.height)
	titleBar := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(title)

	// Search bar with match count (Monogit pattern)
	q := strings.TrimSpace(m.helpSearchInput.Value())
	matchedCount, totalCount := m.helpShortcutCounts(q)
	var countStr string
	if q == "" {
		countStr = fmt.Sprintf("%d shortcuts", totalCount)
	} else {
		countStr = fmt.Sprintf("%d/%d matches", matchedCount, totalCount)
	}
	countBadge := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render(countStr)

	m.helpSearchInput.Width = 26

	var searchBarRendered string
	if m.height < 20 {
		inputBoxStyle := lipgloss.NewStyle().
			Background(lipgloss.Color(tc.Raised)).
			Padding(0, 1)
		var searchRow string
		if innerWidth < 42 {
			searchRow = inputBoxStyle.Render(m.helpSearchInput.View())
		} else {
			searchRow = lipgloss.JoinHorizontal(lipgloss.Center,
				inputBoxStyle.Render(m.helpSearchInput.View()),
				"  ",
				countBadge,
			)
		}
		searchBarRendered = lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(searchRow)
	} else {
		inputBoxStyle := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(tc.Cyan)).
			Padding(0, 1)
		var searchRow string
		if innerWidth < 42 {
			searchRow = inputBoxStyle.Render(m.helpSearchInput.View())
		} else {
			searchRow = lipgloss.JoinHorizontal(lipgloss.Center,
				inputBoxStyle.Render(m.helpSearchInput.View()),
				"  ",
				countBadge,
			)
		}
		searchBarRendered = lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(searchRow)
	}

	footerText := "esc close / clear  •  ↑/↓ scroll  •  type to filter  •  ctrl+u clear"
	if innerWidth < 68 {
		footerText = "esc close / clear  •  ↑/↓ scroll  •  type to filter"
	}
	if innerWidth < 45 {
		footerText = "esc close  •  type to filter"
	}
	if innerWidth < 30 {
		footerText = "esc close"
	}
	footerHint := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(
		lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render(footerText),
	)

	searchBarHeight := lipgloss.Height(searchBarRendered)
	titleHeight := lipgloss.Height(titleBar)
	footerHeight := lipgloss.Height(footerHint)
	nonVpLines := titleHeight + searchBarHeight + footerHeight + 3 + 2*padV + 2
	maxViewportHeight := m.height - nonVpLines
	if maxViewportHeight < 2 {
		maxViewportHeight = 2
	}
	vpWidth := innerWidth - 2
	if vpWidth < 18 {
		vpWidth = 18
	}

	vp := m.helpViewport
	if vp.Width != vpWidth || vp.Height != maxViewportHeight || len(vp.View()) == 0 {
		body := m.renderHelpMenu(vpWidth, maxViewportHeight)
		contentHeight := lipgloss.Height(body)
		vpHeight := maxViewportHeight
		if contentHeight < vpHeight {
			vpHeight = contentHeight
			if vpHeight < 2 {
				vpHeight = 2
			}
		}
		vp.Width = vpWidth
		vp.Height = vpHeight
		vp.SetContent(body)
	}

	var helpBody string
	if vp.TotalLineCount() <= vp.Height {
		helpBody = vp.View()
	} else {
		helpBody = m.renderViewportWithScrollbar(vp, true)
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		titleBar,
		"",
		searchBarRendered,
		"",
		helpBody,
		"",
		footerHint,
	)

	panelStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(tc.Cyan)).
		Padding(padV, padH)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, panelStyle.Render(content))
}

func (m Model) helpModalTitle(panelWidth, panelHeight int) string {
	if panelWidth < 54 || panelHeight < 24 {
		return m.styles.Title.Render("MonoStack SHORTCUTS")
	}
	return lipgloss.JoinHorizontal(lipgloss.Bottom,
		m.renderBrandWordmark(true),
		" ",
		m.styles.BrandStack.Render("SHORTCUTS"),
	)
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func (m *Model) refreshHelpViewport() {
	modalOuterWidth := m.width - 4
	if modalOuterWidth > 140 {
		modalOuterWidth = 140
	}
	if modalOuterWidth < 36 {
		modalOuterWidth = 36
	}
	if modalOuterWidth > m.width {
		modalOuterWidth = m.width
	}

	innerWidth := modalOuterWidth - 6
	if innerWidth < 24 {
		innerWidth = 24
	}

	padV := 1
	if m.height < 20 {
		padV = 0
	}
	searchBarHeight := 3
	if m.height < 20 {
		searchBarHeight = 1
	}
	titleHeight := 1
	footerHeight := 1
	nonVpLines := titleHeight + searchBarHeight + footerHeight + 3 + 2*padV + 2
	maxViewportHeight := m.height - nonVpLines
	if maxViewportHeight < 2 {
		maxViewportHeight = 2
	}
	vpHeight := maxViewportHeight
	vpWidth := innerWidth - 2
	if vpWidth < 18 {
		vpWidth = 18
	}

	if m.helpViewport.Width != vpWidth || m.helpViewport.Height != vpHeight {
		m.helpViewport = viewport.New(vpWidth, vpHeight)
	} else {
		m.helpViewport.Width = vpWidth
		m.helpViewport.Height = vpHeight
	}

	body := m.renderHelpMenu(vpWidth, vpHeight)
	contentHeight := lipgloss.Height(body)
	if contentHeight < vpHeight {
		vpHeight = contentHeight
		if vpHeight < 2 {
			vpHeight = 2
		}
		m.helpViewport.Height = vpHeight
	}
	m.helpViewport.SetContent(body)
}

type helpEntry struct {
	key    string
	action string
}

type helpSection struct {
	heading string
	entries []helpEntry
}

func allHelpSections() []helpSection {
	return []helpSection{
		{
			heading: "NAVIGATION & PANELS",
			entries: []helpEntry{
				{key: "jk | ↑↓", action: "Move selection"},
				{key: "hl | ←→", action: "Switch panels"},
				{key: "1 | ... | 5", action: "Jump to tab 1-5"},
				{key: "tab", action: "Cycle focus"},
				{key: "< | >", action: "Resize left panel"},
			},
		},
		{
			heading: "SYSTEM & GENERAL",
			entries: []helpEntry{
				{key: "?", action: "Toggle shortcuts help"},
				{key: "ctrl+p", action: "Command palette"},
				{key: "p", action: "Profile switcher"},
				{key: "/", action: "Filter list"},
				{key: "ctrl+s", action: "Cycle sorting"},
				{key: "o", action: "Command logs"},
				{key: "v | space", action: "Visual select"},
				{key: "y", action: "Copy selected text"},
				{key: "ctrl+y", action: "Copy resource ARN"},
				{key: "T", action: "Toggle theme"},
				{key: "esc", action: "Back or cancel modal"},
				{key: "q | ctrl+c", action: "Quit MonoStack"},
			},
		},
		{
			heading: "AWS S3 EXPLORER",
			entries: []helpEntry{
				{key: "enter | →", action: "Inspect / open bucket"},
				{key: "esc | ←", action: "Back to buckets"},
				{key: "c", action: "Create bucket"},
				{key: "f", action: "Create folder"},
				{key: "u", action: "Upload object"},
				{key: "v", action: "Preview object"},
				{key: "w", action: "Download object"},
				{key: "y", action: "Copy S3 URI"},
				{key: "b", action: "Open in browser"},
				{key: "V", action: "Object versions"},
				{key: "d", action: "Delete object"},
			},
		},
		{
			heading: "AWS SQS QUEUES",
			entries: []helpEntry{
				{key: "enter", action: "Inspect queue"},
				{key: "l | →", action: "Open routes / DLQ"},
				{key: "esc | ←", action: "Back to queues"},
				{key: "v", action: "Peek messages"},
				{key: "s", action: "Send message"},
				{key: "r", action: "Redrive DLQ"},
				{key: "m | M", action: "Purge queue / all"},
				{key: "b", action: "Subscribe topics"},
				{key: "c", action: "Create queue"},
				{key: "d", action: "Delete queue"},
				{key: "d/x", action: "Unsubscribe route"},
			},
		},
		{
			heading: "AWS SNS TOPICS",
			entries: []helpEntry{
				{key: "enter", action: "Inspect topic"},
				{key: "l | →", action: "View subscriptions"},
				{key: "esc | ←", action: "Back to topics"},
				{key: "c", action: "Create topic"},
				{key: "b", action: "Batch subscribe"},
				{key: "i", action: "Import YAML routes"},
				{key: "e", action: "Edit filter policy"},
				{key: "s", action: "Publish message"},
				{key: "d", action: "Delete topic"},
			},
		},
		{
			heading: "SECRETS MANAGER",
			entries: []helpEntry{
				{key: "enter", action: "Inspect secret"},
				{key: "l | h", action: "Switch list / versions"},
				{key: "esc | ←", action: "Back to secrets"},
				{key: "v", action: "Reveal / hide secret"},
				{key: "c", action: "Create secret"},
				{key: "u", action: "Update secret value"},
				{key: "r", action: "Promote version"},
				{key: "R", action: "Recover deleted"},
				{key: "d", action: "Delete secret"},
			},
		},
		{
			heading: "SETTINGS & BACKUP",
			entries: []helpEntry{
				{key: "enter", action: "Edit selected field"},
				{key: "tab | s-tab", action: "Cycle inputs"},
				{key: "esc", action: "Stop editing"},
				{key: "s", action: "Save settings"},
				{key: "E", action: "Export snapshot"},
				{key: "L", action: "Load snapshot"},
			},
		},
	}
}

func (m Model) helpShortcutCounts(q string) (matched, total int) {
	sections := allHelpSections()
	qLower := strings.ToLower(q)
	for _, sec := range sections {
		secMatch := strings.Contains(strings.ToLower(sec.heading), qLower)
		for _, e := range sec.entries {
			total++
			if q == "" || secMatch || strings.Contains(strings.ToLower(e.key), qLower) || strings.Contains(strings.ToLower(e.action), qLower) {
				matched++
			}
		}
	}
	return matched, total
}

func helpColumnWidths(sec helpSection, cWidth int) (keyColW, actColW int) {
	maxKey := 0
	for _, e := range sec.entries {
		if w := lipgloss.Width(e.key); w > maxKey {
			maxKey = w
		}
	}
	if maxKey < 6 {
		maxKey = 6
	}
	if maxKey > 14 {
		maxKey = 14
	}
	if maxKey > cWidth-6 && cWidth > 6 {
		maxKey = cWidth - 6
	}

	actColW = cWidth - maxKey - 2
	if actColW < 1 {
		actColW = 1
	}
	return maxKey, actColW
}

func helpSectionHeight(sec helpSection, cWidth int) int {
	_, actColW := helpColumnWidths(sec, cWidth)

	lines := 1 // heading
	for _, e := range sec.entries {
		if lipgloss.Width(e.action) <= actColW {
			lines++
			continue
		}
		lines += len(wrapPlainText(e.action, actColW))
	}
	return lines
}

func (m Model) renderHelpSectionsColumn(sections []helpSection, cWidth int) []string {
	tc := m.themeColors()
	var lines []string
	headStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	divStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border))
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Mono)).Bold(true)
	actStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg))

	for secIdx, sec := range sections {
		if secIdx > 0 {
			lines = append(lines, strings.Repeat(" ", cWidth))
		}

		headStr := sec.heading
		if lipgloss.Width(headStr) > cWidth {
			headStr = truncateToWidth(headStr, cWidth)
		}
		renderedHead := headStyle.Render(headStr)
		headW := lipgloss.Width(renderedHead)
		divW := cWidth - headW - 1
		var titleLine string
		if divW > 1 {
			titleLine = renderedHead + " " + divStyle.Render(strings.Repeat("─", divW))
		} else {
			titleLine = padRight(renderedHead, cWidth)
		}
		lines = append(lines, titleLine)

		keyColW, actColW := helpColumnWidths(sec, cWidth)

		for _, e := range sec.entries {
			kPadded := padRight(truncateToWidth(e.key, keyColW), keyColW)
			if lipgloss.Width(e.action) <= actColW {
				actPadded := padRight(e.action, actColW)
				row := keyStyle.Render(kPadded) + "  " + actStyle.Render(actPadded)
				lines = append(lines, padRight(row, cWidth))
			} else {
				wrapped := wrapPlainText(e.action, actColW)
				for wIdx, wText := range wrapped {
					actPadded := padRight(wText, actColW)
					var row string
					if wIdx == 0 {
						row = keyStyle.Render(kPadded) + "  " + actStyle.Render(actPadded)
					} else {
						row = strings.Repeat(" ", keyColW) + "  " + actStyle.Render(actPadded)
					}
					lines = append(lines, padRight(row, cWidth))
				}
			}
		}
	}
	return lines
}

func (m Model) renderHelpMenu(width, height int) string {
	tc := m.themeColors()
	allSections := allHelpSections()

	q := strings.TrimSpace(strings.ToLower(m.helpSearchInput.Value()))
	var filtered []helpSection
	for _, sec := range allSections {
		secMatch := strings.Contains(strings.ToLower(sec.heading), q)
		var entries []helpEntry
		for _, e := range sec.entries {
			if q == "" || secMatch || strings.Contains(strings.ToLower(e.key), q) || strings.Contains(strings.ToLower(e.action), q) {
				entries = append(entries, e)
			}
		}
		if len(entries) > 0 {
			filtered = append(filtered, helpSection{
				heading: sec.heading,
				entries: entries,
			})
		}
	}

	if len(filtered) == 0 {
		emptyMsg := fmt.Sprintf("No shortcuts matching %q\n\nPress esc to clear search", m.helpSearchInput.Value())
		return lipgloss.NewStyle().
			Width(width).
			Align(lipgloss.Center).
			Foreground(lipgloss.Color(tc.Subtle)).
			Render("\n\n" + emptyMsg)
	}

	numCols := 1
	if width >= 105 {
		numCols = 3
	} else if width >= 65 {
		numCols = 2
	}

	if numCols == 1 {
		colLines := m.renderHelpSectionsColumn(filtered, width)
		return strings.Join(colLines, "\n")
	}

	sepStr := " │ "
	sepWidth := 3
	totalSepWidth := (numCols - 1) * sepWidth
	availableWidth := width - totalSepWidth
	if availableWidth < numCols {
		availableWidth = numCols
	}
	baseWidth := availableWidth / numCols
	remainder := availableWidth % numCols

	colWidths := make([]int, numCols)
	for i := 0; i < numCols; i++ {
		colWidths[i] = baseWidth
		if i == numCols-1 {
			colWidths[i] += remainder
		}
	}

	divStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border))
	sep := divStyle.Render(sepStr)

	colSections := make([][]helpSection, numCols)
	colHeights := make([]int, numCols)

	for _, sec := range filtered {
		minCol := 0
		minH := colHeights[0]
		for c := 1; c < numCols; c++ {
			if colHeights[c] < minH {
				minH = colHeights[c]
				minCol = c
			}
		}
		colSections[minCol] = append(colSections[minCol], sec)
		// +1 for the blank line separating sections.
		colHeights[minCol] += helpSectionHeight(sec, colWidths[minCol]) + 1
	}

	renderedCols := make([][]string, numCols)
	maxLines := 0
	for c := 0; c < numCols; c++ {
		renderedCols[c] = m.renderHelpSectionsColumn(colSections[c], colWidths[c])
		if len(renderedCols[c]) > maxLines {
			maxLines = len(renderedCols[c])
		}
	}

	for c := 0; c < numCols; c++ {
		for len(renderedCols[c]) < maxLines {
			renderedCols[c] = append(renderedCols[c], strings.Repeat(" ", colWidths[c]))
		}
	}

	finalLines := make([]string, maxLines)
	for i := 0; i < maxLines; i++ {
		rowParts := make([]string, numCols)
		for c := 0; c < numCols; c++ {
			rowParts[c] = renderedCols[c][i]
		}
		finalLines[i] = strings.Join(rowParts, sep)
	}

	return strings.Join(finalLines, "\n")
}

func (m Model) renderProfileDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Delete Profile") + "\n\n")
	builder.WriteString(m.styles.InfoText.Render(fmt.Sprintf("Delete profile %q?", m.profileDeleteName)) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func (m Model) renderMultiDeleteConfirmModal() string {
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Confirm Batch Delete") + "\n\n")
	builder.WriteString(m.renderRealAWSWarning())

	detail := m.multiDeleteLabel
	switch m.multiDeleteKind {
	case multiDelS3Buckets:
		detail = fmt.Sprintf("Delete %d S3 bucket(s) and all their contents?\nThis action cannot be undone.", m.s3MultiSelected.count())
	case multiDelS3Objects:
		detail = fmt.Sprintf("Delete %d S3 object(s)?\nThis action cannot be undone.", m.s3ObjectsMultiSelected.count())
	case multiDelSQSQueues:
		detail = fmt.Sprintf("Delete %d SQS queue(s)?\nThis action cannot be undone.", m.sqsMultiSelected.count())
	case multiDelSNSTopics:
		detail = fmt.Sprintf("Delete %d SNS topic(s) and their subscriptions?\nThis action cannot be undone.", m.snsMultiSelected.count())
	case multiDelSecrets:
		detail = fmt.Sprintf("Delete %d secret(s)?\nDeleted secrets enter a recovery window.", m.secretsMultiSelected.count())
	}

	builder.WriteString(m.styles.InfoText.Render(detail) + "\n\n")
	builder.WriteString(m.styles.InfoText.Render("[Y] Confirm  │  [Any other key] Cancel"))
	return builder.String()
}

func wrapPlainText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	if text == "" {
		return []string{""}
	}

	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}

		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		current := words[0]
		for _, word := range words[1:] {
			candidate := current + " " + word
			if lipgloss.Width(candidate) <= width {
				current = candidate
				continue
			}

			lines = append(lines, current)
			if lipgloss.Width(word) <= width {
				current = word
				continue
			}

			runes := []rune(word)
			for len(runes) > width {
				lines = append(lines, string(runes[:width]))
				runes = runes[width:]
			}
			current = string(runes)
		}
		lines = append(lines, current)
	}
	return lines
}

func (m Model) renderViewportWithScrollbar(vp viewport.Model, active bool) string {
	view := vp.View()
	totalLines := vp.TotalLineCount()
	visibleLines := vp.Height
	yOffset := vp.YOffset

	if visibleLines <= 0 || totalLines <= visibleLines {
		return view
	}

	lines := strings.Split(view, "\n")
	maxWidth := vp.Width
	for _, line := range lines {
		if w := lipgloss.Width(line); w > maxWidth {
			maxWidth = w
		}
	}

	thumbHeight := visibleLines * visibleLines / totalLines
	if thumbHeight < 1 {
		thumbHeight = 1
	}
	if thumbHeight > visibleLines {
		thumbHeight = visibleLines
	}

	scrollableRange := totalLines - visibleLines
	thumbRange := visibleLines - thumbHeight

	thumbStart := 0
	if scrollableRange > 0 {
		thumbStart = yOffset * thumbRange / scrollableRange
		if thumbStart < 0 {
			thumbStart = 0
		}
		if thumbStart+thumbHeight > visibleLines {
			thumbStart = visibleLines - thumbHeight
		}
	}

	tc := m.themeColors()
	activeThumbStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	inactiveThumbStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
	trackStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border))

	outLines := make([]string, visibleLines)
	for i := 0; i < visibleLines; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		w := lipgloss.Width(line)
		if w < maxWidth {
			line += strings.Repeat(" ", maxWidth-w)
		}

		var glyph string
		if i >= thumbStart && i < thumbStart+thumbHeight {
			if active {
				glyph = activeThumbStyle.Render("┃")
			} else {
				glyph = inactiveThumbStyle.Render("┃")
			}
		} else {
			glyph = trackStyle.Render("│")
		}

		outLines[i] = line + " " + glyph
	}

	return strings.Join(outLines, "\n")
}
