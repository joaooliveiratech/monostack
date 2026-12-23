package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/usecase"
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
		return t.Format("Jan 02 · 15:04")
	}
	formats := [...]string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, fmtStr := range formats {
		if t, err := time.Parse(fmtStr, dateStr); err == nil {
			return t.Format("Jan 02 · 15:04")
		}
	}
	return dateStr
}

func padLeft(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

func sortColumnLabel(label string, active bool, asc bool) string {
	if !active {
		return label
	}
	if asc {
		return label + " ▲"
	}
	return label + " ▼"
}

func shortenHomePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + p[len(home):]
	}
	return p
}

func isLocalHTTPURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "http://") {
		return false
	}
	rest := strings.TrimPrefix(lower, "http://")
	return strings.HasPrefix(rest, "localhost") ||
		strings.HasPrefix(rest, "127.0.0.1") ||
		strings.HasPrefix(rest, "[::1]")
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
		a, b := objects[i], objects[j]
		if !asc {
			a, b = b, a
		}
		switch field {
		case 1:
			return a.Size < b.Size
		case 2:
			return a.LastModified < b.LastModified
		default:
			return strings.ToLower(a.Key) < strings.ToLower(b.Key)
		}
	})
}

func sortQueues(queues []domain.SQSQueue, field int, asc bool) {
	sort.SliceStable(queues, func(i, j int) bool {
		a, b := queues[i], queues[j]
		if !asc {
			a, b = b, a
		}
		switch field {
		case 1:
			return a.MessagesAvailable < b.MessagesAvailable
		case 2:
			return a.MessagesDelayed < b.MessagesDelayed
		case 3:
			return a.MessagesNotVisible < b.MessagesNotVisible
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	})
}

func sortTopics(topics []domain.SNSTopic, field int, asc bool) {
	sort.SliceStable(topics, func(i, j int) bool {
		a, b := topics[i], topics[j]
		if !asc {
			a, b = b, a
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

func sortSecrets(secrets []domain.Secret, field int, asc bool) {
	sort.SliceStable(secrets, func(i, j int) bool {
		a, b := secrets[i], secrets[j]
		if !asc {
			a, b = b, a
		}
		switch field {
		case 1:
			return a.LastChangedDate < b.LastChangedDate
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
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
	tc := m.themeColors()
	labelPart := fmt.Sprintf("  %-10s ", label+":")
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg))
	if width > 0 {
		maxVal := width - lipgloss.Width(labelPart)
		if maxVal < 4 {
			maxVal = 4
		}
		value = truncateToWidth(value, maxVal)
	}
	return labelStyle.Render(labelPart) + valStyle.Render(value)
}

func (m Model) renderDetailPair(leftLabel, leftValue, rightLabel, rightValue string, width int) string {
	if width < 52 {
		return m.renderDetailLine(leftLabel, leftValue, width) + "\n" + m.renderDetailLine(rightLabel, rightValue, width)
	}

	tc := m.themeColors()
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg))

	contentWidth := width - 2
	leftWidth := (contentWidth - 2) / 2
	rightWidth := contentWidth - 2 - leftWidth

	lLbl := fmt.Sprintf("%-10s ", leftLabel+":")
	lVal := truncateToWidth(leftValue, max(4, leftWidth-lipgloss.Width(lLbl)))
	leftRendered := labelStyle.Render("  "+lLbl) + valStyle.Render(lVal)
	leftPad := max(0, leftWidth+2-lipgloss.Width(leftRendered))

	rLbl := fmt.Sprintf("%-10s ", rightLabel+":")
	rVal := truncateToWidth(rightValue, max(4, rightWidth-lipgloss.Width(rLbl)))
	rightRendered := labelStyle.Render(rLbl) + valStyle.Render(rVal)

	return leftRendered + strings.Repeat(" ", leftPad) + "  " + rightRendered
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

	const prefixWidth = 3
	maxTextWidth := width - prefixWidth - 1
	if maxTextWidth < 0 {
		maxTextWidth = 0
	}
	text = truncateToWidth(text, maxTextWidth)

	if m.multiSelectActive && m.selectionContext == ctx {
		var prefix string
		if multiSelected {
			prefix = m.styles.MultiSelectedMarker.Render(" ✓ ")
		} else {
			prefix = "   "
		}
		if selected && active {
			bg := lipgloss.Color(tc.Selected)
			rowStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Mono)).Bold(true)
			pad := max(0, width-prefixWidth-lipgloss.Width(text))
			return rowStyle.Render(" ▶ "+text+strings.Repeat(" ", pad))
		}
		return prefix + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(text)
	}

	if selected && active {
		bg := lipgloss.Color(tc.Selected)
		prefix := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
		pad := max(0, width-prefixWidth-lipgloss.Width(text))
		body := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Mono)).Bold(true).Render(text + strings.Repeat(" ", pad))
		return prefix + body
	}

	if selected && !active {
		bg := lipgloss.Color(tc.Surface)
		prefix := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle)).Render(" ▶ ")
		pad := max(0, width-prefixWidth-lipgloss.Width(text))
		body := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg)).Bold(true).Render(text + strings.Repeat(" ", pad))
		return prefix + body
	}

	if rangeSelected {
		prefix := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Render(" * ")
		return prefix + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Mono)).Bold(true).Render(text)
	}

	return "   " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(text)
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
		Bold(true).
		Render("▸")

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
			pos += lipgloss.Width(" " + dimStyle.Render("›") + " ")
			m.breadcrumbPositions = append(m.breadcrumbPositions, pos)
			parts = append(parts, dimStyle.Render("›")+" "+accentStyle.Render(seg))
			pos += lipgloss.Width(accentStyle.Render(seg))
		} else {
			pos += lipgloss.Width(" " + dimStyle.Render("›") + " ")
			m.breadcrumbPositions = append(m.breadcrumbPositions, pos)
			parts = append(parts, dimStyle.Render("›")+" "+boldStyle.Render(seg+"/"))
		}
	}

	line := "  " + strings.Join(parts, " ")
	return truncateToWidth(line, maxWidth)
}

func (m Model) renderS3Panel() string {
	return m.renderS3PanelWithHeight(m.mainPanelHeight())
}

func (m Model) renderS3PanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelS3))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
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
		tc := m.themeColors()
		counterStr := fmt.Sprintf("   %s · %s loaded", pluralize(len(displayBuckets), "bucket", "buckets"), pluralize(selectedObjectCount, "object", "objects"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-2)) + "\n")

		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
		leftBuilder.WriteString(headerStyle.Render(truncateToWidth("   Bucket Name", leftWidth-2)) + "\n")
		leftBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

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
			leftBuilder.WriteString(m.renderLine(selectionS3Buckets, i, m.selectedBucketIndex, bucketName+objectCountLabel, leftWidth-2, m.s3Focus == focusBuckets) + "\n")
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
		sizeColWidth := 9
		dateColWidth := 15
		// 3-char renderLine prefix + 2-char glyph+space + 4-char column gaps + size + date + 4-char border/margin
		nameWidth := rightWidth - sizeColWidth - dateColWidth - 14
		if nameWidth < 12 {
			nameWidth = 12
		}
		sortField := m.s3PanelState.sort.Field()
		sortAsc := m.s3PanelState.sort.Ascending()
		nameHdr := padRight(truncateToWidth(sortColumnLabel("Name", sortField == 0, sortAsc), nameWidth+2), nameWidth+2)
		sizeHdr := padLeft(sortColumnLabel("Size", sortField == 1, sortAsc), sizeColWidth)
		dateHdr := padRight(sortColumnLabel("Modified", sortField == 2, sortAsc), dateColWidth)
		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
		header := "   " + nameHdr + "  " + sizeHdr + "  " + dateHdr
		rightBuilder.WriteString(headerStyle.Render(truncateToWidth(header, rightWidth-2)) + "\n")
		rightBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, rightWidth-7)), rightWidth-2)) + "\n")

		maxVisibleObjs := innerHeight - 2
		if len(displayObjects) > 0 && m.selectedObjectIndex < len(displayObjects) {
			maxVisibleObjs = innerHeight - 9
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

			icon := "▪"
			isFolder := strings.HasSuffix(o.Key, "/")
			if isFolder {
				icon = "▸"
			} else if isLikelyImageKey(o.Key) {
				icon = "◈"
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
			displayName = truncateToWidth(displayName, nameWidth)
			nameCell := padRight(icon+" "+displayName, nameWidth+2)
			sizeCell := padLeft(sizeStr, sizeColWidth)
			dateCell := padRight(truncateToWidth(formatFriendlyDate(o.LastModified), dateColWidth), dateColWidth)

			row := nameCell + "  " + sizeCell + "  " + dateCell
			rightBuilder.WriteString(m.renderLine(selectionS3Objects, i, m.selectedObjectIndex, row, rightWidth-2, m.s3Focus == focusObjects) + "\n")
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
	displayObjects := m.filteredObjects()
	if m.selectedObjectIndex >= len(displayObjects) {
		builder.WriteString(m.styles.InfoText.Render("No object selected."))
		return builder.String()
	}

	obj := displayObjects[m.selectedObjectIndex]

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
	builder.WriteString(m.renderDetailLine("Modified", formatFriendlyDate(obj.LastModified), 60) + "\n")
	builder.WriteString(m.renderDetailLine("Type", fileTypeLabel(obj.Key), 60) + "\n\n")

	builder.WriteString(m.styles.InfoText.Render("[b] Open in browser  │  [w] Download  │  [Esc] Close"))
	return builder.String()
}

func (m Model) renderS3VersionsModal() string {
	tc := m.themeColors()
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render("Object Versions") + "\n\n")

	if len(m.objectVersions) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No versions found for this object.") + "\n\n")
		builder.WriteString(m.styles.InfoText.Render("[V/Esc] Close"))
		return builder.String()
	}

	modalW := min(78, max(44, m.width-10))
	builder.WriteString(m.renderDetailLine("Bucket", m.selectedS3BucketName(), modalW) + "\n")
	builder.WriteString(m.renderDetailLine("Key", m.versionObjectKey, modalW) + "\n\n")

	idW := 18
	statusW := 16
	sizeW := 10
	dateW := max(12, modalW-idW-statusW-sizeW-8)

	headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
	header := "  " + padRight("Version ID", idW) + "  " + padRight("Status", statusW) + "  " + padLeft("Size", sizeW) + "  " + padRight("Modified", dateW)
	builder.WriteString(headerStyle.Render(truncateToWidth(header, modalW)) + "\n")
	builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(strings.Repeat("─", modalW)) + "\n")

	maxVisible := min(12, max(4, m.height-14))
	startV, endV := visibleRange(len(m.objectVersions), m.selectedVersionIndex, maxVisible)
	for i := startV; i < endV; i++ {
		v := m.objectVersions[i]
		status := fmt.Sprintf("v%d", len(m.objectVersions)-i)
		if v.IsLatest {
			status += " [LATEST]"
		}
		id := truncateToWidth(v.VersionID, idW)
		dateStr := truncateToWidth(formatFriendlyDate(v.LastModified), dateW)

		row := padRight(id, idW) + "  " + padRight(status, statusW) + "  " + padLeft(humanBytes(v.Size), sizeW) + "  " + padRight(dateStr, dateW)
		builder.WriteString(m.renderLine(selectionNone, i, m.selectedVersionIndex, row, modalW, true) + "\n")
	}

	builder.WriteString("\n")
	builder.WriteString(m.styles.InfoText.Render("[j/k] Navigate  │  [d] Delete version  │  [V/Esc] Close"))
	return builder.String()
}

func (m Model) renderS3VersionDeleteConfirmModal() string {
	return m.renderConfirmModal(
		"Delete Object Version",
		fmt.Sprintf("Delete version %q permanently?", m.s3VersionDeleteID),
		"This action cannot be undone.",
		true,
	)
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
	return m.renderSQSPanelWithHeight(m.mainPanelHeight())
}

func (m Model) renderSQSPanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSQS))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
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

		tc := m.themeColors()
		var headerLine string
		var showInflightCol bool
		if leftWidth >= 48 {
			showInflightCol = true
		}

		readyW := 7
		inflightW := 8
		nameWidth := leftWidth - readyW - 10
		if showInflightCol {
			nameWidth = leftWidth - readyW - inflightW - 12
		}
		if nameWidth < 10 {
			nameWidth = 10
		}

		sortField := m.sqsPanelState.sort.Field()
		sortAsc := m.sqsPanelState.sort.Ascending()
		qHdr := padRight(truncateToWidth(sortColumnLabel("Queue", sortField == 0, sortAsc), nameWidth), nameWidth)
		rHdr := padLeft(sortColumnLabel("Ready", sortField == 1, sortAsc), readyW)
		if showInflightCol {
			iHdr := padLeft(sortColumnLabel("In-Flt", sortField == 3, sortAsc), inflightW)
			headerLine = "   " + qHdr + "  " + rHdr + "  " + iHdr
		} else {
			headerLine = "   " + qHdr + "  " + rHdr
		}
		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
		leftBuilder.WriteString(headerStyle.Render(truncateToWidth(headerLine, leftWidth-2)) + "\n")
		leftBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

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
			qName := padRight(truncateToWidth(q.Name, nameWidth), nameWidth)
			var rowStr string
			if showInflightCol {
				rowStr = qName + "  " + padLeft(fmtMetric(q.MessagesAvailable), readyW) + "  " + padLeft(fmtMetric(q.MessagesNotVisible), inflightW)
			} else {
				rowStr = qName + "  " + padLeft(fmtMetric(q.MessagesAvailable), readyW)
			}
			leftBuilder.WriteString(m.renderLine(selectionSQSQueues, i, m.selectedQueueIndex, rowStr, leftWidth-2, m.sqsFocus == focusQueues) + "\n")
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
	return m.renderSNSPanelWithHeight(m.mainPanelHeight())
}

func (m Model) renderSNSPanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSNS))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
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
		tc := m.themeColors()
		counterStr := fmt.Sprintf("   %s · %s",
			pluralize(len(displayTopics), "topic", "topics"),
			pluralize(len(m.allSubscriptions), "route", "routes"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-2)) + "\n")

		routesW := 7
		nameWidth := leftWidth - routesW - 8
		if nameWidth < 10 {
			nameWidth = 10
		}

		tHdr := padRight(truncateToWidth(sortColumnLabel("Topics", true, m.snsPanelState.sort.Ascending()), nameWidth), nameWidth)
		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
		headerLine := "   " + tHdr + " " + padLeft("Routes", routesW)
		leftBuilder.WriteString(headerStyle.Render(truncateToWidth(headerLine, leftWidth-2)) + "\n")
		leftBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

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
			tName := padRight(truncateToWidth(topic.Name, nameWidth), nameWidth)
			rowStr := tName + " " + padLeft(fmtMetric(m.routeCountForTopic(topic.ARN)), routesW)
			leftBuilder.WriteString(m.renderLine(selectionSNSTopics, i, m.selectedTopicIndex, rowStr, leftWidth-2, m.snsSubFocus == focusTopics) + "\n")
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
	return m.renderSecretsPanelWithHeight(m.mainPanelHeight())
}

func (m Model) renderSecretsPanelWithHeight(height int) string {
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(panelSecrets))
	if leftWidth < 20 {
		leftWidth = 20
	}
	rightWidth := m.width - 4 - leftWidth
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
		tc := m.themeColors()
		counterStr := fmt.Sprintf("   %s", pluralize(len(displaySecrets), "secret", "secrets"))
		leftBuilder.WriteString(m.styles.InfoText.Render(truncateToWidth(counterStr, leftWidth-2)) + "\n")

		headerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Bold(true)
		hdrText := "   " + sortColumnLabel("Secret Name", m.secretsPanelState.sort.Field() == 0, m.secretsPanelState.sort.Ascending())
		leftBuilder.WriteString(headerStyle.Render(truncateToWidth(hdrText, leftWidth-2)) + "\n")
		leftBuilder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(truncateToWidth("   "+strings.Repeat("─", max(0, leftWidth-7)), leftWidth-2)) + "\n")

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
			leftBuilder.WriteString(m.renderLine(selectionSecrets, i, m.selectedSecretIndex, secret.Name, leftWidth-2, m.secretsFocus == focusSecrets) + "\n")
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
		rightBuilder.WriteString(m.renderDetailLine("Format", secretFormatSummary(m.secretValueCopyText()), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("Changed", formatFriendlyDate(selected.LastChangedDate), rightWidth-4) + "\n")
		rightBuilder.WriteString(m.renderDetailLine("KMS / Rot", fmt.Sprintf("%s · %s", kmsKey, rotStr), rightWidth-4) + "\n")
		if selected.DeletedDate != "" {
			rightBuilder.WriteString("  " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Warning)).Bold(true).Render("⚠ Scheduled deletion ("+formatFriendlyDate(selected.DeletedDate)+") · press [R] to recover") + "\n")
		}
		rightBuilder.WriteString(m.renderDetailLine("Value", "•••••••••••• ([v] inspect · [u] update · [S] snapshot · [x] .env)", rightWidth-4) + "\n\n")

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
	displaySecrets := m.filteredSecrets()
	if len(displaySecrets) > 0 && m.selectedSecretIndex < len(displaySecrets) {
		secretName = displaySecrets[m.selectedSecretIndex].Name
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

func (m Model) renderConfirmModal(title, message, caution string, showAWSWarning bool) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := max(46, min(64, max(lipgloss.Width(message), lipgloss.Width(caution)+2)+4))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	msgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Mono)).Bold(true)
	warnStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Warning))
	blank := m.renderModalLine("", modalW)

	var builder strings.Builder
	builder.WriteString(m.renderModalLine(titleStyle.Render(title), modalW) + "\n")
	builder.WriteString(m.renderModalDivider(modalW) + "\n")
	builder.WriteString(blank + "\n")
	if showAWSWarning {
		builder.WriteString(m.renderRealAWSWarning())
	}
	builder.WriteString(m.renderModalLine(msgStyle.Render(message), modalW) + "\n")
	if strings.TrimSpace(caution) != "" {
		builder.WriteString(m.renderModalLine(warnStyle.Render("⚠ "+caution), modalW) + "\n")
	}
	builder.WriteString(blank + "\n")
	builder.WriteString(m.renderModalDivider(modalW) + "\n")
	builder.WriteString(m.renderModalFooterHints(modalW, "Y", "confirm", "Esc", "cancel"))
	return builder.String()
}

func (m Model) renderSecretDeleteConfirmModal() string {
	return m.renderConfirmModal(
		"Confirm Delete Secret",
		fmt.Sprintf("Delete secret %q?", m.secretDeleteName),
		"Deleted secrets enter a 7-day recovery window.",
		true,
	)
}

func (m Model) renderSecretRestoreConfirmModal() string {
	return m.renderConfirmModal(
		"Restore Secret",
		fmt.Sprintf("Restore secret %q from recovery window?", m.secretDeleteName),
		"",
		false,
	)
}

func (m Model) renderSecretPromoteConfirmModal() string {
	label := m.secretPromoteVersionLabel
	if label == "" {
		label = m.secretPromoteVersionID
	}
	msg := fmt.Sprintf("Make version %q current?", label)
	if m.secretPromoteCurrentID != "" {
		current := m.secretPromoteCurrentLabel
		if current == "" {
			current = m.secretPromoteCurrentID
		}
		msg += fmt.Sprintf("\nCurrent version: %s", current)
	}
	return m.renderConfirmModal("Promote Secret Version", msg, "", false)
}

func (m Model) renderSecretClipboardConfirmModal() string {
	return m.renderConfirmModal(
		"Copy Secret to Clipboard",
		"Place this secret value on your system clipboard?",
		"Other applications may be able to read clipboard contents.",
		false,
	)
}

func (m Model) renderSecretValueModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	rawVal := m.secretValueCopyText()
	kvPairs, isJSONObj := parseSecretJSONPairs(rawVal)
	kvActive := isJSONObj && m.secretValueKVMode

	modalW := min(76, max(54, m.width-10))
	if !kvActive && m.secretValueViewport.Width > 0 {
		modalW = max(modalW, m.secretValueViewport.Width+2)
	}

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	fgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	sp := lipgloss.NewStyle().Background(bg).Render(" ")
	blank := m.renderModalLine("", modalW)

	secretName := "Secret Value"
	displaySecrets := m.filteredSecrets()
	if len(displaySecrets) > 0 && m.selectedSecretIndex < len(displaySecrets) {
		secretName = displaySecrets[m.selectedSecretIndex].Name
	}

	var b strings.Builder

	// Header row with segmented mode pills if JSON
	titlePart := titleStyle.Render("Secret — " + truncateToWidth(secretName, modalW-28))
	if isJSONObj {
		activePill := func(lbl string) string {
			return lipgloss.NewStyle().Background(lipgloss.Color(tc.Cyan)).Foreground(lipgloss.Color(tc.Bg)).Bold(true).Padding(0, 1).Render(lbl)
		}
		inactivePill := func(lbl string) string {
			return lipgloss.NewStyle().Background(lipgloss.Color(tc.Surface)).Foreground(lipgloss.Color(tc.Fg)).Padding(0, 1).Render(lbl)
		}
		var tabs string
		if kvActive {
			tabs = activePill("Key-Value") + sp + inactivePill("Raw")
		} else {
			tabs = inactivePill("Key-Value") + sp + activePill("Raw")
		}
		gap := max(1, modalW-lipgloss.Width(titlePart)-lipgloss.Width(tabs))
		b.WriteString(titlePart + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gap)) + tabs + "\n")
	} else {
		b.WriteString(m.renderModalLine(titlePart, modalW) + "\n")
	}
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")

	if kvActive {
		keyColW := min(26, max(14, (modalW-8)/3))
		valColW := max(12, modalW-keyColW-8)
		maskLabel := "masked ([m] reveal)"
		if !m.secretValueMasked {
			maskLabel = "visible ([m] mask)"
		}
		b.WriteString(m.renderModalLine(subStyle.Render(fmt.Sprintf("   %-*s  %s · %s", keyColW, "KEY", "VALUE", maskLabel)), modalW) + "\n")
		b.WriteString(m.renderModalDivider(modalW) + "\n")

		maxRows := min(12, max(4, m.height-16))
		start, end := visibleRange(len(kvPairs), m.secretValueKVCursor, maxRows)
		for i := start; i < end; i++ {
			pair := kvPairs[i]
			valDisp := pair.Value
			if m.secretValueMasked {
				valDisp = strings.Repeat("•", min(14, max(6, len(pair.Value))))
			}
			kText := padRight(truncateToWidth(pair.Key, keyColW), keyColW)
			vText := truncateToWidth(valDisp, valColW)
			if i == m.secretValueKVCursor {
				selBg := lipgloss.Color(tc.Selected)
				prefix := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
				kStyled := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(kText)
				gap := lipgloss.NewStyle().Background(selBg).Render("  ")
				vStyled := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Mono)).Bold(true).Render(vText)
				row := prefix + kStyled + gap + vStyled
				pad := max(0, modalW-lipgloss.Width(row))
				b.WriteString(row + lipgloss.NewStyle().Background(selBg).Render(strings.Repeat(" ", pad)) + "\n")
			} else {
				kStyled := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Accent)).Render(kText)
				vStyled := fgStyle.Render(vText)
				if m.secretValueMasked {
					vStyled = subStyle.Render(vText)
				}
				row := lipgloss.NewStyle().Background(bg).Render("   ") + kStyled + lipgloss.NewStyle().Background(bg).Render("  ") + vStyled
				b.WriteString(m.renderModalLine(row, modalW) + "\n")
			}
		}
		if start > 0 || end < len(kvPairs) {
			b.WriteString(m.renderModalLine(subStyle.Render(fmt.Sprintf("   Showing %d–%d of %d keys", start+1, end, len(kvPairs))), modalW) + "\n")
		}
		b.WriteString(blank + "\n")
		b.WriteString(m.renderModalDivider(modalW) + "\n")
		b.WriteString(m.renderModalFooterHints(modalW, "m", "mask", "c", "copy key", "e", "edit", "x", ".env", "S", "snapshot", "Tab", "raw", "Esc", "close"))
		return b.String()
	}

	if m.secretValueViewport.Width > 0 && m.secretValueViewport.Height > 0 {
		b.WriteString(m.secretValueViewport.View() + "\n")
	} else {
		content := m.secretValue.SecretString
		if strings.TrimSpace(content) == "" {
			content = m.secretValue.SecretBinaryBase64
		}
		b.WriteString(m.renderModalLine(fgStyle.Render(renderSecretValuePreview(content, modalW-2, 16)), modalW) + "\n")
	}
	b.WriteString(blank + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	if isJSONObj {
		b.WriteString(m.renderModalFooterHints(modalW, "e", "edit", "c", "copy", "x", ".env", "S", "snapshot", "Tab", "key-value", "Esc", "close"))
	} else {
		b.WriteString(m.renderModalFooterHints(modalW, "e", "edit", "c", "copy", "x", ".env", "S", "snapshot", "j/k", "scroll", "Esc", "close"))
	}
	return b.String()
}

func (m Model) renderInputModal(title, subtitle, promptLabel, inputView, confirmAction string) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := min(64, max(48, m.width-12))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	fgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	blank := m.renderModalLine("", modalW)

	var b strings.Builder
	b.WriteString(m.renderModalLine(titleStyle.Render(title), modalW) + "\n")
	if subtitle != "" {
		b.WriteString(m.renderModalLine(subStyle.Render(truncateToWidth(subtitle, modalW)), modalW) + "\n")
	}
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")
	if promptLabel != "" {
		b.WriteString(m.renderModalLine(fgStyle.Render(promptLabel), modalW) + "\n")
	}
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(tc.Cyan)).
		Background(lipgloss.Color(tc.Surface)).
		Padding(0, 1).
		Width(modalW - 4).
		Render(inputView)
	for _, line := range strings.Split(inputBox, "\n") {
		b.WriteString(m.renderModalLine(line, modalW) + "\n")
	}
	b.WriteString(blank + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Enter", confirmAction, "Esc", "cancel"))
	return b.String()
}

func (m Model) renderSnsCreateTopicModal() string {
	return m.renderInputModal("Create SNS Topic", "Create a new SNS topic on the active endpoint", "Topic name:", m.snsCreateTopicInput.View(), "create")
}

func (m Model) renderS3CreateBucketModal() string {
	return m.renderInputModal("Create S3 Bucket", "Create a new S3 bucket on the active endpoint", "Bucket name:", m.s3CreateInput.View(), "create")
}

func (m Model) renderS3CreateFolderModal() string {
	return m.renderInputModal("Create S3 Folder", "Create a folder prefix inside the selected bucket", "Folder prefix:", m.s3FolderInput.View(), "create")
}

func (m Model) renderSqsCreateQueueModal() string {
	return m.renderInputModal("Create SQS Queue", "Create a new SQS queue (append .fifo for FIFO)", "Queue name:", m.sqsCreateInput.View(), "create")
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
			maxVisible := min(8, len(m.snsSimpleSubSources))
			startT, endT := visibleRange(len(m.snsSimpleSubSources), m.snsSimpleSubCursor, maxVisible)
			for i := startT; i < endT; i++ {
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
	displayTopics := m.filteredTopics()
	if len(displayTopics) > 0 && m.selectedTopicIndex < len(displayTopics) {
		topicLabel = displayTopics[m.selectedTopicIndex].Name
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
	return m.renderConfirmModal(
		"Confirm Delete",
		fmt.Sprintf("Delete %s?", m.snsDeleteLabel),
		"This action cannot be undone.",
		true,
	)
}

func (m Model) renderS3ConfirmDeleteModal() string {
	if m.s3DeleteIsBucket {
		return m.renderConfirmModal(
			"Confirm Delete S3 Bucket",
			fmt.Sprintf("Delete bucket %q?", m.s3DeleteBucket),
			"This action cannot be undone.",
			true,
		)
	}
	return m.renderConfirmModal(
		"Confirm Delete S3 Object",
		fmt.Sprintf("Delete %s / %s?", m.s3DeleteBucket, m.s3DeleteKey),
		"This action cannot be undone.",
		true,
	)
}

func (m Model) renderSqsConfirmDeleteModal() string {
	return m.renderConfirmModal(
		"Confirm Delete SQS Queue",
		fmt.Sprintf("Delete queue %q?", m.sqsDeleteQueueName),
		"All messages will be lost and this cannot be undone.",
		true,
	)
}

func (m Model) renderSqsPurgeAllConfirmModal() string {
	return m.renderConfirmModal(
		"Confirm Purge All SQS Queues",
		fmt.Sprintf("Purge %d loaded queues?", len(m.queues)),
		"All messages across these queues will be deleted.",
		true,
	)
}

func (m Model) renderSqsPurgeConfirmModal() string {
	return m.renderConfirmModal(
		"Purge SQS Queue",
		fmt.Sprintf("Delete all messages from %q?", m.sqsPurgeQueueName),
		"All messages in this queue will be permanently deleted.",
		true,
	)
}

func (m Model) renderSqsSubDeleteConfirmModal() string {
	return m.renderConfirmModal(
		"Confirm Unsubscribe",
		fmt.Sprintf("Remove subscription %s?", m.sqsDeleteSubLabel),
		"",
		true,
	)
}

func (m *Model) setExportMode(mode int) {
	cur := strings.TrimSpace(m.exportPathInput.Value())
	if mode == 1 {
		m.exportModalFocus = 1
		m.exportOptions = usecase.ArchiveSnapshotExportOptions()
		if cur != "" {
			lower := strings.ToLower(cur)
			switch {
			case strings.HasSuffix(lower, ".yaml.gz"):
				cur = cur[:len(cur)-8] + ".tar.gz"
			case strings.HasSuffix(lower, ".yml.gz"):
				cur = cur[:len(cur)-7] + ".tar.gz"
			case strings.HasSuffix(lower, ".yaml"):
				cur = cur[:len(cur)-5] + ".tar.gz"
			case strings.HasSuffix(lower, ".yml"):
				cur = cur[:len(cur)-4] + ".tar.gz"
			case !strings.HasSuffix(lower, ".tar.gz") && !strings.HasSuffix(lower, ".tgz"):
				cur = cur + ".tar.gz"
			}
			m.exportPathInput.SetValue(cur)
			m.exportPathInput.CursorEnd()
		}
		return
	}

	m.exportModalFocus = 0
	m.exportOptions = usecase.StructureSnapshotExportOptions()
	if cur != "" {
		lower := strings.ToLower(cur)
		switch {
		case strings.HasSuffix(lower, ".tar.gz"):
			cur = cur[:len(cur)-7] + ".yaml"
		case strings.HasSuffix(lower, ".tgz"):
			cur = cur[:len(cur)-4] + ".yaml"
		case strings.HasSuffix(lower, ".yaml.gz"):
			cur = cur[:len(cur)-3]
		case strings.HasSuffix(lower, ".yml.gz"):
			cur = cur[:len(cur)-3]
		}
		m.exportPathInput.SetValue(cur)
		m.exportPathInput.CursorEnd()
	}
}

func formatSnapshotFormatLabel(info usecase.SnapshotFileInfo) string {
	switch info.Format {
	case "tar.gz":
		return "Archive (.tar.gz)"
	case "yaml.gz":
		return "Gzip YAML"
	default:
		return "YAML"
	}
}

func formatSnapshotStatsSummary(prefix, path string, stats *usecase.SnapshotStats) string {
	shortPath := shortenHomePath(path)
	if stats == nil {
		return fmt.Sprintf("%s: %s", prefix, shortPath)
	}
	var parts []string
	if stats.Buckets > 0 || stats.Objects > 0 {
		if stats.Objects > 0 {
			parts = append(parts, fmt.Sprintf("%d S3 (%d obj)", stats.Buckets, stats.Objects))
		} else {
			parts = append(parts, fmt.Sprintf("%d S3", stats.Buckets))
		}
	}
	if stats.Queues > 0 {
		parts = append(parts, fmt.Sprintf("%d SQS", stats.Queues))
	}
	if stats.Topics > 0 {
		parts = append(parts, fmt.Sprintf("%d SNS", stats.Topics))
	}
	if stats.Secrets > 0 {
		parts = append(parts, fmt.Sprintf("%d Secrets", stats.Secrets))
	}

	sizeMeta := humanBytes(stats.Bytes)
	if stats.Compressed {
		sizeMeta += " compressed"
	}
	dur := stats.Duration.Round(10 * time.Millisecond)
	if len(parts) == 0 {
		return fmt.Sprintf("%s (%s, %s) → %s", prefix, sizeMeta, dur, shortPath)
	}
	return fmt.Sprintf("%s (%s, %s) · %s", prefix, sizeMeta, dur, strings.Join(parts, ", "))
}

func (m Model) renderExportProfileModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := min(68, max(52, m.width-10))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	sectionStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	warnStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Warning))
	okStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Success))
	blank := m.renderModalLine("", modalW)

	var b strings.Builder
	b.WriteString(m.renderModalLine(titleStyle.Render("Save Snapshot"), modalW) + "\n")
	b.WriteString(m.renderModalLine(subStyle.Render(truncateToWidth("Save local stack state for quick restore", modalW)), modalW) + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")

	b.WriteString(m.renderModalLine(sectionStyle.Render("Mode"), modalW) + "\n")
	type modeRow struct {
		title string
		desc  string
		on    bool
	}
	modes := []modeRow{
		{title: "Structure only", desc: "buckets, queues, topics & secrets · fast YAML", on: m.exportModalFocus == 0},
		{title: "Full backup", desc: "structure + S3 object files · compact .tar.gz", on: m.exportModalFocus == 1},
	}
	for _, mr := range modes {
		rowBg := bg
		dot := "○ "
		dotColor := lipgloss.Color(tc.Subtle)
		if mr.on {
			rowBg = lipgloss.Color(tc.Selected)
			dot = "● "
			dotColor = lipgloss.Color(tc.Cyan)
		}
		dStyle := lipgloss.NewStyle().Background(rowBg).Foreground(dotColor).Bold(mr.on)
		tStyle := lipgloss.NewStyle().Background(rowBg).Foreground(lipgloss.Color(tc.Fg)).Bold(mr.on)
		hStyle := lipgloss.NewStyle().Background(rowBg).Foreground(lipgloss.Color(tc.Subtle))

		left := lipgloss.NewStyle().Background(rowBg).Render(" ") + dStyle.Render(dot) + tStyle.Render(padRight(mr.title, 16))
		hint := hStyle.Render(truncateToWidth(mr.desc, max(10, modalW-21)))
		line := left + hint
		if mr.on {
			pad := max(0, modalW-lipgloss.Width(line))
			line += lipgloss.NewStyle().Background(rowBg).Render(strings.Repeat(" ", pad))
		}
		b.WriteString(m.renderModalLine(line, modalW) + "\n")
	}

	b.WriteString(blank + "\n")
	b.WriteString(m.renderModalLine(sectionStyle.Render("Destination"), modalW) + "\n")
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(tc.Cyan)).
		Background(lipgloss.Color(tc.Surface)).
		Padding(0, 1).
		Width(modalW - 4).
		Render(m.exportPathInput.View())
	for _, line := range strings.Split(inputBox, "\n") {
		b.WriteString(m.renderModalLine(line, modalW) + "\n")
	}

	rawVal := strings.TrimSpace(m.exportPathInput.Value())
	if rawVal != "" {
		info := usecase.InspectSnapshotFile(expandPath(rawVal))
		if info.Exists && !info.IsDir {
			b.WriteString(m.renderModalLine(warnStyle.Render(fmt.Sprintf("● Overwrites existing %s (%s)", formatSnapshotFormatLabel(info), humanBytes(info.Size))), modalW) + "\n")
		} else {
			b.WriteString(m.renderModalLine(okStyle.Render("● New snapshot file"), modalW) + "\n")
		}
	}

	b.WriteString(blank + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Tab", "switch mode", "Enter", "save", "Esc", "cancel"))
	return b.String()
}

func (m Model) renderImportProfileModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := min(68, max(52, m.width-10))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	sectionStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	okStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Success)).Bold(true)
	warnStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Warning))
	fgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	blank := m.renderModalLine("", modalW)

	var b strings.Builder
	b.WriteString(m.renderModalLine(titleStyle.Render("Load Snapshot"), modalW) + "\n")
	b.WriteString(m.renderModalLine(subStyle.Render(truncateToWidth("Restore from .yaml, .yaml.gz, or .tar.gz archive", modalW)), modalW) + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")

	b.WriteString(m.renderModalLine(sectionStyle.Render("Snapshot File"), modalW) + "\n")
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(tc.Cyan)).
		Background(lipgloss.Color(tc.Surface)).
		Padding(0, 1).
		Width(modalW - 4).
		Render(m.importPathInput.View())
	for _, line := range strings.Split(inputBox, "\n") {
		b.WriteString(m.renderModalLine(line, modalW) + "\n")
	}

	b.WriteString(blank + "\n")
	rawVal := strings.TrimSpace(m.importPathInput.Value())
	info := usecase.InspectSnapshotFile(expandPath(rawVal))
	if rawVal == "" {
		b.WriteString(m.renderModalLine(subStyle.Render("Enter a path to a .yaml, .yaml.gz, or .tar.gz snapshot"), modalW) + "\n")
	} else if !info.Exists {
		b.WriteString(m.renderModalLine(warnStyle.Render("⚠ File not found: "+truncateToWidth(shortenHomePath(info.Path), modalW-20)), modalW) + "\n")
	} else if info.IsDir {
		b.WriteString(m.renderModalLine(warnStyle.Render("⚠ Path is a directory — specify a snapshot file"), modalW) + "\n")
	} else {
		modStr := info.ModTime.Format("2006-01-02 15:04")
		statusLine := okStyle.Render("● Ready") +
			fgStyle.Render(fmt.Sprintf("  %s  ·  %s  ·  %s", humanBytes(info.Size), formatSnapshotFormatLabel(info), modStr))
		b.WriteString(m.renderModalLine(statusLine, modalW) + "\n")
		if info.Format == "yaml" && info.Size > 20*1024*1024 {
			b.WriteString(m.renderModalLine(subStyle.Render("Tip: re-export as Structure-only or .tar.gz to shrink this file"), modalW) + "\n")
		}
	}

	b.WriteString(blank + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Enter", "load", "Esc", "cancel"))
	return b.String()
}

func (m Model) renderSingleExportModal() string {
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
	return m.renderInputModal(
		"Export "+resourceLabel,
		"Export only the "+resourceLabel+" and its dependencies as YAML",
		"Destination folder or file:",
		m.singleExportPathInput.View(),
		"export",
	)
}

func (m Model) renderConfigPanel() string {
	return m.renderConfigPanelWithHeight(m.mainPanelHeight())
}

func (m Model) renderConfigPanelWithHeight(height int) string {
	totalWidth := m.width - 4
	innerHeight := height - 2
	tc := m.themeColors()

	leftActive := m.settingsFocus != focusSettingsActions
	rightActive := m.settingsFocus == focusSettingsActions
	dirty := m.isSettingsDirty()

	labels := []string{
		"Service Name",
		"Endpoint URL",
		"Region",
		"Access Key ID",
		"Secret Key",
		"Mock Mode",
		"Snapshot Path",
		"Enabled Services",
		"AWS Profile",
	}

	descriptions := []string{
		"Stack identifier (MiniStack, LocalStack, AWS)",
		"LocalStack/MiniStack URL (empty = real AWS Cloud)",
		"Target AWS region (e.g. us-east-1, sa-east-1)",
		"Static AWS access key (optional for AWS CLI / IAM)",
		"Static AWS secret key (AES-256-GCM encrypted)",
		"Emulate responses locally without a backend (Enter/Space)",
		"Choose directory or custom file path (Enter to open picker)",
		"Enable or disable active service tabs (Enter to select)",
		"Named ~/.aws/config profile for AWS SSO / IAM",
	}

	sectionTitles := map[int]string{
		0: "Connection",
		3: "Credentials",
		5: "Runtime & Storage",
		8: "AWS CLI",
	}

	renderFields := func(panelWidth int, availLines int) string {
		var b strings.Builder
		fieldCount := min(len(m.settingsInputs), len(labels))
		// Full view needs 9 fields + 4 section headers + 3 spacers + 1 hint = 17 lines.
		maxVisibleFields := fieldCount
		if availLines < fieldCount+8 {
			maxVisibleFields = max(3, availLines-8)
		}
		start, end := visibleRange(fieldCount, m.focusedInput, maxVisibleFields)

		labelWidth := min(18, max(15, (panelWidth-4)/3))
		innerW := panelWidth - 2

		if start > 0 {
			b.WriteString("   " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render("▲ more above") + "\n")
		}

		for i := start; i < end; i++ {
			if title, ok := sectionTitles[i]; ok {
				if i > start {
					b.WriteString("\n")
				}
				b.WriteString(m.renderSectionCaption(title) + "\n")
			}

			isFocused := i == m.focusedInput
			labelStr := labels[i]
			descStr := descriptions[i]

			valStr := m.settingsInputs[i].Value()
			isMock := i == settingsFieldUseMock
			mockOn := isMock && m.isSettingsMockEnabled()
			if i == settingsFieldSecretAccessKey && valStr != "" {
				valStr = strings.Repeat("•", min(len(valStr), 16))
			}
			if isFocused && m.settingsEditMode && !isMock {
				valStr = m.settingsInputs[i].View()
			} else if isMock {
				if mockOn {
					valStr = "● ON"
				} else {
					valStr = "○ OFF"
				}
			} else if valStr == "" {
				if i == settingsFieldEndpointURL {
					valStr = "(AWS Cloud default)"
				} else {
					valStr = "(not set)"
				}
			} else if i == settingsFieldSnapshotPath {
				valStr = shortenHomePath(valStr)
			} else if i == settingsFieldEnabledServices {
				valStr = m.formatEnabledServicesDisplay(valStr)
			}

			valueWidth := innerW - labelWidth - 6
			if valueWidth < 10 {
				valueWidth = 10
			}
			valDisplay := valStr
			if !(isFocused && m.settingsEditMode && !isMock) {
				valDisplay = truncateToWidth(valStr, valueWidth)
			}

			if isFocused && leftActive {
				bg := lipgloss.Color(tc.Selected)
				prefix := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
				lbl := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(padRight(labelStr, labelWidth))
				gap := lipgloss.NewStyle().Background(bg).Render(" ")
				valFg := lipgloss.Color(tc.Mono)
				if isMock && mockOn {
					valFg = lipgloss.Color(tc.Warning)
				}
				val := lipgloss.NewStyle().Background(bg).Foreground(valFg).Bold(true).Render(valDisplay)
				row := prefix + lbl + gap + val
				pad := max(0, innerW-lipgloss.Width(row))
				b.WriteString(row + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)) + "\n")

				if m.settingsEditMode {
					b.WriteString("   " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Bold(true).Render(truncateToWidth("✎ Editing — Enter save · Tab next · Esc cancel", innerW-4)) + "\n")
				} else {
					b.WriteString("   " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render(truncateToWidth(descStr, innerW-4)) + "\n")
				}
			} else if isFocused && !leftActive {
				bg := lipgloss.Color(tc.Surface)
				prefix := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle)).Render(" ▶ ")
				lbl := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg)).Bold(true).Render(padRight(labelStr, labelWidth))
				gap := lipgloss.NewStyle().Background(bg).Render(" ")
				val := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle)).Render(valDisplay)
				row := prefix + lbl + gap + val
				pad := max(0, innerW-lipgloss.Width(row))
				b.WriteString(row + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)) + "\n")
			} else {
				lbl := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(padRight(labelStr, labelWidth))
				valColor := lipgloss.Color(tc.Subtle)
				if isMock && mockOn {
					valColor = lipgloss.Color(tc.Warning)
				} else if valStr != "(not set)" && valStr != "(AWS Cloud default)" && !isMock {
					valColor = lipgloss.Color(tc.Fg)
				}
				val := lipgloss.NewStyle().Foreground(valColor).Render(valDisplay)
				b.WriteString("   " + lbl + " " + val + "\n")
			}
		}

		if end < fieldCount {
			b.WriteString("   " + lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render("▼ more below") + "\n")
		}
		return b.String()
	}

	renderInfoSide := func(panelWidth int, availLines int) string {
		var b strings.Builder
		innerW := panelWidth - 2
		usedLines := 0

		provider := providerName(m.config)
		providerAccent := lipgloss.Color(tc.Cyan)
		if m.config != nil && m.config.UseMock {
			provider = "Mock"
			providerAccent = lipgloss.Color(tc.Accent)
		} else if isRealAWS(m.config) {
			provider = "AWS Cloud"
			providerAccent = lipgloss.Color(tc.Warning)
		}

		activeProfile := m.activeProfileLabel()

		// Uniform 10-char label column ("  Services: ") so every value lines up cleanly.
		const kvLabelWidth = 9
		renderAlignedKV := func(lbl, val string, valColor lipgloss.Color) string {
			lblStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
			valStyle := lipgloss.NewStyle().Foreground(valColor)
			prefix := fmt.Sprintf("  %-*s ", kvLabelWidth, lbl+":")
			maxV := max(8, innerW-lipgloss.Width(prefix)-1)
			return lblStyle.Render(prefix) + valStyle.Render(truncateToWidth(val, maxV))
		}
		renderAlignedRaw := func(lbl, styledVal string) string {
			lblStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle))
			prefix := fmt.Sprintf("  %-*s ", kvLabelWidth, lbl+":")
			return lblStyle.Render(prefix) + styledVal
		}

		b.WriteString(m.renderSectionCaption("Connection Status") + "\n")
		usedLines++
		pills := []string{
			m.renderMetricPill("Mode", provider, providerAccent),
			m.renderMutedPill("Profile: " + activeProfile),
		}
		if dirty {
			pills = append(pills, m.renderMetricPill("●", "Unsaved", lipgloss.Color(tc.Warning)))
		}
		pillBlock := "  " + m.renderPillRows(innerW-3, pills...)
		b.WriteString(pillBlock + "\n")
		usedLines += strings.Count(pillBlock, "\n") + 1

		if healthLine := m.renderHealthDots(); healthLine != "" {
			b.WriteString(renderAlignedRaw("Services", healthLine) + "\n")
			usedLines++
		}

		// Combine Theme + Latency on a single aligned row when healthy to keep vertical budget tight.
		themeVal := themeLabel(m.currentTheme())
		if m.lastConnTestErr == "" && m.lastConnTestLatency > 0 {
			latStr := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Success)).Render(fmt.Sprintf("%d ms", m.lastConnTestLatency.Milliseconds()))
			sepDot := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render("  ·  ")
			themeStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(themeVal)
			b.WriteString(renderAlignedRaw("Theme", themeStyled+sepDot+latStr) + "\n")
			usedLines++
		} else {
			b.WriteString(renderAlignedKV("Theme", themeVal, lipgloss.Color(tc.Fg)) + "\n")
			usedLines++
		}

		if m.lastConnTestErr != "" {
			b.WriteString(renderAlignedKV("Last Test", "✗ "+m.lastConnTestErr, lipgloss.Color(tc.Error)) + "\n")
			usedLines++
		}

		if m.config != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.config.EndpointURL)), "http://") {
			if isLocalHTTPURL(m.config.EndpointURL) {
				b.WriteString(renderAlignedKV("Endpoint", "● Local (path-style S3)", lipgloss.Color(tc.Cyan)) + "\n")
			} else {
				b.WriteString(renderAlignedKV("Endpoint", "⚠ Remote HTTP (prefer HTTPS)", lipgloss.Color(tc.Warning)) + "\n")
			}
			usedLines++
		}

		configPath := "~/.config/monostack/config.json"
		subsPath := "~/.config/monostack/subscriptions.json"
		if m.configUseCase != nil {
			if p := shortenHomePath(m.configUseCase.ConfigPath()); p != "" {
				configPath = p
			}
			if p := shortenHomePath(m.configUseCase.SubscriptionsPath()); p != "" {
				subsPath = p
			}
		}
		credStatus := "AWS default chain (~/.aws / env)"
		if m.config != nil {
			if m.config.AccessKeyID != "" || m.config.SecretAccessKey != "" {
				credStatus = "Static keys (AES-256-GCM, 0600)"
			} else if strings.TrimSpace(m.config.AWSProfile) != "" {
				credStatus = fmt.Sprintf("AWS profile %q (~/.aws/config)", m.config.AWSProfile)
			} else if strings.TrimSpace(m.config.EndpointURL) != "" {
				credStatus = "Local default ('test'/'test')"
			}
		}

		b.WriteString("\n" + m.renderSectionCaption("Storage & Security") + "\n")
		b.WriteString(renderAlignedKV("Config", configPath, lipgloss.Color(tc.Fg)) + "\n")
		b.WriteString(renderAlignedKV("Routes", subsPath, lipgloss.Color(tc.Fg)) + "\n")
		b.WriteString(renderAlignedKV("Auth", credStatus, lipgloss.Color(tc.Fg)) + "\n")
		usedLines += 5

		b.WriteString("\n" + m.renderSectionCaption("Quick Actions") + "\n")
		usedLines += 2

		actions := m.settingsQuickActions()
		maxActionRows := len(actions)
		if availLines > 0 {
			remaining := availLines - usedLines
			if remaining < len(actions) {
				maxActionRows = max(2, remaining-1)
			}
		}
		startA, endA := visibleRange(len(actions), m.settingsActionIndex, maxActionRows)

		for i := startA; i < endA; i++ {
			act := actions[i]
			selected := i == m.settingsActionIndex
			keyBadge := "[" + act.Key + "]"
			hintStr := act.Hint

			if selected && rightActive {
				bg := lipgloss.Color(tc.Selected)
				prefix := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
				keyPart := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(keyBadge)
				sp := lipgloss.NewStyle().Background(bg).Render(" ")
				labelPart := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Mono)).Bold(true).Render(act.Label)
				leftPart := prefix + keyPart + sp + labelPart

				hintMax := innerW - lipgloss.Width(leftPart) - 3
				var row string
				if hintMax >= 6 && hintStr != "" {
					hintTrunc := truncateToWidth(hintStr, hintMax)
					hintColor := lipgloss.Color(tc.Fg)
					if act.Kind == settingsActionSave && dirty {
						hintColor = lipgloss.Color(tc.Warning)
					}
					hintPart := lipgloss.NewStyle().Background(bg).Foreground(hintColor).Render(hintTrunc)
					gapW := max(1, innerW-lipgloss.Width(leftPart)-lipgloss.Width(hintPart)-1)
					row = leftPart + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW)) + hintPart + lipgloss.NewStyle().Background(bg).Render(" ")
				} else {
					pad := max(0, innerW-lipgloss.Width(leftPart))
					row = leftPart + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad))
				}
				b.WriteString(row + "\n")
			} else {
				keyPart := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(keyBadge)
				labelPart := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Fg)).Render(act.Label)
				leftPart := "   " + keyPart + " " + labelPart

				hintMax := innerW - lipgloss.Width(leftPart) - 3
				if hintMax >= 6 && hintStr != "" {
					hintTrunc := truncateToWidth(hintStr, hintMax)
					hintColor := lipgloss.Color(tc.Subtle)
					if act.Kind == settingsActionSave && dirty {
						hintColor = lipgloss.Color(tc.Warning)
					}
					hintPart := lipgloss.NewStyle().Foreground(hintColor).Render(hintTrunc)
					gapW := max(1, innerW-lipgloss.Width(leftPart)-lipgloss.Width(hintPart)-1)
					b.WriteString(leftPart + strings.Repeat(" ", gapW) + hintPart + "\n")
				} else {
					b.WriteString(truncateToWidth(leftPart, innerW) + "\n")
				}
			}
		}

		if startA > 0 || endA < len(actions) {
			scrollHint := fmt.Sprintf("   Showing %d–%d of %d actions (j/k)", startA+1, endA, len(actions))
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Subtle)).Render(scrollHint) + "\n")
		}

		return b.String()
	}

	leftTitle := "Connection & Settings"
	if dirty {
		leftTitle = "Connection & Settings · Unsaved"
	}

	if totalWidth >= 92 {
		leftWidth := m.settingsLeftPanelWidth(totalWidth)
		rightWidth := totalWidth - leftWidth

		leftPanel := m.renderTitledPanel(leftWidth, height, leftTitle, renderFields(leftWidth, innerHeight), leftActive, lipgloss.Color(tc.Cyan))
		rightPanel := m.renderTitledPanel(rightWidth, height, "Status, Storage & Actions", renderInfoSide(rightWidth, innerHeight), rightActive, lipgloss.Color(tc.Cyan))
		return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
	}

	// Compact single-column fallback for narrow terminals
	var narrow strings.Builder
	narrow.WriteString(renderFields(totalWidth, innerHeight-8))
	narrow.WriteString("\n" + renderInfoSide(totalWidth, 0))
	return m.renderTitledPanel(totalWidth, height, leftTitle, narrow.String(), true, lipgloss.Color(tc.Cyan))
}

func (m Model) renderModalLine(content string, width int) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	pad := max(0, width-lipgloss.Width(content))
	if pad == 0 {
		return content
	}
	return content + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad))
}

func (m Model) renderModalDivider(width int) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(lipgloss.Color(tc.Border)).
		Render(strings.Repeat("─", max(1, width)))
}

func (m Model) renderModalFooterHints(width int, pairs ...string) string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	keyStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	actStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	sepStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	sp := lipgloss.NewStyle().Background(bg).Render(" ")
	sep := sepStyle.Render("  ·  ")

	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyStyle.Render(pairs[i])+sp+actStyle.Render(pairs[i+1]))
	}
	return m.renderModalLine(strings.Join(parts, sep), width)
}

func (m Model) renderServicesModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := min(62, max(44, m.width-12))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	fgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	boldFgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Mono)).Bold(true)
	okStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Success)).Bold(true)
	errStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Error)).Bold(true)
	sp := lipgloss.NewStyle().Background(bg).Render(" ")
	blank := m.renderModalLine("", modalW)

	checkedCount := 0
	for _, item := range m.servicesModalList {
		if item.checked {
			checkedCount++
		}
	}

	var b strings.Builder

	// Header row: title on left, counter badge on right
	titlePart := titleStyle.Render("Enabled Services")
	countText := fmt.Sprintf("%d/%d active", checkedCount, len(m.servicesModalList))
	countColor := lipgloss.Color(tc.Success)
	if checkedCount == 0 {
		countColor = lipgloss.Color(tc.Error)
	}
	countPart := lipgloss.NewStyle().
		Background(lipgloss.Color(tc.Surface)).
		Foreground(countColor).
		Bold(true).
		Padding(0, 1).
		Render(countText)
	headerGap := max(1, modalW-lipgloss.Width(titlePart)-lipgloss.Width(countPart))
	b.WriteString(titlePart + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", headerGap)) + countPart + "\n")
	b.WriteString(m.renderModalLine(subStyle.Render("Choose which AWS service tabs and health checks stay active"), modalW) + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")

	for i, item := range m.servicesModalList {
		parts := strings.SplitN(item.label, " — ", 2)
		svcName := parts[0]
		svcDesc := ""
		if len(parts) == 2 {
			svcDesc = parts[1]
		}

		if i == m.servicesModalCursor {
			selBg := lipgloss.Color(tc.Selected)
			selSp := lipgloss.NewStyle().Background(selBg).Render(" ")
			prefix := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
			boxStyled := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Subtle)).Render("[ ]")
			if item.checked {
				boxStyled = lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Success)).Bold(true).Render("[✓]")
			}
			nameStyled := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Mono)).Bold(true).Render(svcName)
			row := prefix + boxStyled + selSp + nameStyled
			if svcDesc != "" {
				rem := modalW - lipgloss.Width(row) - 4
				if rem >= 6 {
					descStyled := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Fg)).Render(" · " + truncateToWidth(svcDesc, rem))
					row += descStyled
				}
			}
			pad := max(0, modalW-lipgloss.Width(row))
			b.WriteString(row + lipgloss.NewStyle().Background(selBg).Render(strings.Repeat(" ", pad)) + "\n")
		} else {
			box := subStyle.Render("[ ]")
			nameStyled := fgStyle.Render(svcName)
			if item.checked {
				box = okStyle.Render("[✓]")
				nameStyled = boldFgStyle.Render(svcName)
			}
			row := lipgloss.NewStyle().Background(bg).Render("   ") + box + sp + nameStyled
			if svcDesc != "" {
				rem := modalW - lipgloss.Width(row) - 4
				if rem >= 6 {
					row += subStyle.Render(" · " + truncateToWidth(svcDesc, rem))
				}
			}
			b.WriteString(m.renderModalLine(row, modalW) + "\n")
		}
	}

	b.WriteString(blank + "\n")
	if m.servicesModalErr != "" {
		b.WriteString(m.renderModalLine(errStyle.Render("⚠ "+m.servicesModalErr), modalW) + "\n")
	}
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Space", "toggle", "a", "all", "Enter", "save", "Esc", "cancel"))
	return b.String()
}

func (m Model) renderSnapshotPathModal() string {
	tc := m.themeColors()
	bg := lipgloss.Color(tc.Raised)
	modalW := min(68, max(50, m.width-10))

	titleStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true)
	subStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Subtle))
	fgStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Fg))
	accentStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Accent)).Bold(true)
	okStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Success)).Bold(true)
	errStyle := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(tc.Error)).Bold(true)
	sp := lipgloss.NewStyle().Background(bg).Render(" ")
	blank := m.renderModalLine("", modalW)

	var b strings.Builder

	// Header row: title + segmented mode tabs on the right
	titlePart := titleStyle.Render("Snapshot Path")
	activeTabPill := func(label string) string {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(tc.Cyan)).
			Foreground(lipgloss.Color(tc.Bg)).
			Bold(true).
			Padding(0, 1).
			Render(label)
	}
	inactiveTabPill := func(label string) string {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(tc.Surface)).
			Foreground(lipgloss.Color(tc.Fg)).
			Padding(0, 1).
			Render(label)
	}
	var modeTabs string
	if m.snapshotPickerMode == 0 {
		modeTabs = activeTabPill("Browse") + sp + inactiveTabPill("Type Path")
	} else {
		modeTabs = inactiveTabPill("Browse") + sp + activeTabPill("Type Path")
	}
	headerGap := max(1, modalW-lipgloss.Width(titlePart)-lipgloss.Width(modeTabs))
	b.WriteString(titlePart + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", headerGap)) + modeTabs + "\n")
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(blank + "\n")

	if m.snapshotPickerMode == 1 {
		b.WriteString(m.renderModalLine(fgStyle.Render("Custom directory or .yaml file path:"), modalW) + "\n")
		b.WriteString(blank + "\n")

		inputBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(tc.Cyan)).
			Background(lipgloss.Color(tc.Surface)).
			Padding(0, 1).
			Width(modalW - 4).
			Render(m.snapshotPickerInput.View())
		for _, line := range strings.Split(inputBox, "\n") {
			b.WriteString(m.renderModalLine(line, modalW) + "\n")
		}

		b.WriteString(blank + "\n")
		if m.snapshotPickerErr != "" {
			b.WriteString(m.renderModalLine(errStyle.Render("⚠ "+m.snapshotPickerErr), modalW) + "\n")
		} else {
			b.WriteString(m.renderModalLine(subStyle.Render("Press Tab to switch back to the interactive folder browser."), modalW) + "\n")
		}
		b.WriteString(m.renderModalDivider(modalW) + "\n")
		b.WriteString(m.renderModalFooterHints(modalW, "Enter", "apply", "Tab", "browse", "Esc", "cancel"))
		return b.String()
	}

	// Browse Folders mode
	dirDisplay := shortenHomePath(m.snapshotPickerDir)
	if dirDisplay == "" {
		dirDisplay = "~"
	}
	targetPreview := shortenHomePath(m.snapshotTargetPathForDir(m.snapshotPickerDir))
	b.WriteString(m.renderModalLine(subStyle.Render("Folder  ")+accentStyle.Render(truncateToWidth(dirDisplay, modalW-10)), modalW) + "\n")
	b.WriteString(m.renderModalLine(subStyle.Render("Output  ")+fgStyle.Render(truncateToWidth(targetPreview, modalW-10)), modalW) + "\n")
	b.WriteString(blank + "\n")

	if m.snapshotPickerLoading {
		b.WriteString(m.renderModalLine(subStyle.Render("  Loading directories..."), modalW) + "\n")
	} else if len(m.snapshotPickerEntries) == 0 {
		b.WriteString(m.renderModalLine(subStyle.Render("  No subdirectories found."), modalW) + "\n")
	} else {
		maxRows := min(9, max(4, m.height-16))
		start, end := visibleRange(len(m.snapshotPickerEntries), m.snapshotPickerCursor, maxRows)
		for i := start; i < end; i++ {
			entry := m.snapshotPickerEntries[i]
			icon := "▸ "
			if entry.IsUse {
				icon = "✓ "
			} else if entry.IsUp {
				icon = "↩ "
			}
			text := truncateToWidth(icon+entry.Name, modalW-6)
			if i == m.snapshotPickerCursor {
				selBg := lipgloss.Color(tc.Selected)
				fg := lipgloss.Color(tc.Mono)
				if entry.IsUse {
					fg = lipgloss.Color(tc.Success)
				}
				prefix := lipgloss.NewStyle().Background(selBg).Foreground(lipgloss.Color(tc.Cyan)).Bold(true).Render(" ▶ ")
				body := lipgloss.NewStyle().Background(selBg).Foreground(fg).Bold(true).Render(text)
				row := prefix + body
				pad := max(0, modalW-lipgloss.Width(row))
				b.WriteString(row + lipgloss.NewStyle().Background(selBg).Render(strings.Repeat(" ", pad)) + "\n")
			} else {
				var styledText string
				if entry.IsUse {
					styledText = okStyle.Render(text)
				} else if entry.IsUp {
					styledText = subStyle.Render(text)
				} else {
					styledText = fgStyle.Render(text)
				}
				row := lipgloss.NewStyle().Background(bg).Render("   ") + styledText
				b.WriteString(m.renderModalLine(row, modalW) + "\n")
			}
		}
		if start > 0 || end < len(m.snapshotPickerEntries) {
			scrollLine := fmt.Sprintf("   Showing %d–%d of %d", start+1, end, len(m.snapshotPickerEntries))
			b.WriteString(m.renderModalLine(subStyle.Render(scrollLine), modalW) + "\n")
		}
	}

	b.WriteString(blank + "\n")
	if m.snapshotPickerErr != "" {
		b.WriteString(m.renderModalLine(errStyle.Render("⚠ "+m.snapshotPickerErr), modalW) + "\n")
	}
	b.WriteString(m.renderModalDivider(modalW) + "\n")
	b.WriteString(m.renderModalFooterHints(modalW, "Enter", "open/select", "←", "up", "~", "home", "Tab", "type path", "Esc", "cancel"))
	return b.String()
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
	tc := m.themeColors()
	modalW := min(78, max(40, m.width-10))
	var builder strings.Builder
	builder.WriteString(m.styles.Title.Render(fmt.Sprintf("Peek Queue Messages (%d)", len(m.peekMessages))) + "\n\n")

	if len(m.peekMessages) == 0 {
		builder.WriteString(m.styles.InfoText.Render("No messages visible in the queue.") + "\n")
	} else {
		maxVisible := min(5, max(2, (m.height-12)/4))
		startM, endM := visibleRange(len(m.peekMessages), m.selectedPeekIndex, maxVisible)
		for i := startM; i < endM; i++ {
			msg := m.peekMessages[i]
			idLine := truncateToWidth(fmt.Sprintf("[%d] ID: %s", i+1, msg.ID), modalW-4)
			bodyLines := wrapLines(msg.Body, modalW-4)
			if len(bodyLines) > 3 {
				bodyLines = append(bodyLines[:3], "…")
			}
			bodyText := strings.Join(bodyLines, "\n  ")
			if i == m.selectedPeekIndex {
				builder.WriteString(m.styles.SelectedListItem.Render("▶ "+idLine) + "\n")
				builder.WriteString("  " + m.styles.SelectedListItem.Render(bodyText) + "\n\n")
			} else {
				builder.WriteString(m.styles.Highlight.Render("  "+idLine) + "\n")
				builder.WriteString("  " + m.styles.ListItem.Render(bodyText) + "\n\n")
			}
		}
	}

	builder.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tc.Border)).Render(strings.Repeat("─", modalW)) + "\n")
	builder.WriteString(m.styles.InfoText.Render("[j/k] Navigate  │  [x] Delete selected  │  [X] Delete all  │  [Esc/Enter] Close"))
	return builder.String()
}

func (m Model) renderSqsMessagesDeleteConfirmModal() string {
	return m.renderConfirmModal(
		"Delete SQS Messages",
		fmt.Sprintf("Delete %d selected message(s)?", len(m.sqsMessagesDeleteHandles)),
		"This action cannot be undone.",
		true,
	)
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
				{key: "tab | h l", action: "Switch settings / actions panel"},
				{key: "enter", action: "Edit field, toggle mock, or run action"},
				{key: "esc", action: "Back to fields / cancel edit"},
				{key: "s", action: "Save settings"},
				{key: "t", action: "Test connection"},
				{key: "P", action: "Cycle provider preset"},
				{key: "p", action: "Manage profiles"},
				{key: "T", action: "Switch theme"},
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
	return m.renderConfirmModal(
		"Confirm Delete Profile",
		fmt.Sprintf("Delete profile %q?", m.profileDeleteName),
		"",
		false,
	)
}

func (m Model) renderMultiDeleteConfirmModal() string {
	detail := m.multiDeleteLabel
	caution := "This action cannot be undone."
	switch m.multiDeleteKind {
	case multiDelS3Buckets:
		detail = fmt.Sprintf("Delete %d S3 bucket(s) and all their contents?", m.s3MultiSelected.count())
	case multiDelS3Objects:
		detail = fmt.Sprintf("Delete %d S3 object(s)?", m.s3ObjectsMultiSelected.count())
	case multiDelSQSQueues:
		detail = fmt.Sprintf("Delete %d SQS queue(s)?", m.sqsMultiSelected.count())
	case multiDelSNSTopics:
		detail = fmt.Sprintf("Delete %d SNS topic(s) and their subscriptions?", m.snsMultiSelected.count())
	case multiDelSecrets:
		detail = fmt.Sprintf("Delete %d secret(s)?", m.secretsMultiSelected.count())
		caution = "Deleted secrets enter a recovery window."
	}

	return m.renderConfirmModal("Confirm Batch Delete", detail, caution, true)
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
