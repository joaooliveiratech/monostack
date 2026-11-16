package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestS3IndependentPanelFiltering(t *testing.T) {
	m := mkModel()
	m.buckets = []domain.S3Bucket{
		{Name: "dev-webapi-holders-1"},
		{Name: "dev-webapi-transactions"},
		{Name: "prod-assets"},
		{Name: "staging-holder"},
	}
	m.objects = []domain.S3Object{
		{Key: "file1.json", Size: 100},
		{Key: "holder-avatar.png", Size: 200},
		{Key: "readme.md", Size: 300},
	}

	// Initially, both subpanels return all items
	if got := len(m.filteredBuckets()); got != 4 {
		t.Fatalf("expected 4 unfiltered buckets, got %d", got)
	}
	if got := len(m.filteredObjects()); got != 3 {
		t.Fatalf("expected 3 unfiltered objects, got %d", got)
	}

	// Filter panel 1 (Buckets) with "holder"
	m.s3PanelState.bucketFilter.active = true
	m.s3PanelState.bucketFilter.input.SetValue("holder")
	m.s3PanelState.bucketFilter.Commit()

	filteredB := m.filteredBuckets()
	if len(filteredB) != 2 {
		t.Fatalf("expected 2 buckets matching 'holder', got %d", len(filteredB))
	}
	if filteredB[0].Name != "dev-webapi-holders-1" || filteredB[1].Name != "staging-holder" {
		t.Fatalf("unexpected buckets: %v", filteredB)
	}

	// Crucial check: objects on panel 2 must NOT be filtered by bucket query
	if got := len(m.filteredObjects()); got != 3 {
		t.Fatalf("panel 2 objects must be untouched by bucket filter; expected 3, got %d", got)
	}

	// Now filter panel 2 (Objects) with ".json"
	m.s3PanelState.objectFilter.active = true
	m.s3PanelState.objectFilter.input.SetValue(".json")
	m.s3PanelState.objectFilter.Commit()

	filteredO := m.filteredObjects()
	if len(filteredO) != 1 || filteredO[0].Key != "file1.json" {
		t.Fatalf("expected only file1.json matching '.json', got %v", filteredO)
	}
	// Bucket filter remains active and unaffected
	if got := len(m.filteredBuckets()); got != 2 {
		t.Fatalf("panel 1 buckets must remain filtered; expected 2, got %d", got)
	}

	// Clear bucket filter
	m.s3PanelState.bucketFilter.Clear()
	if got := len(m.filteredBuckets()); got != 4 {
		t.Fatalf("expected all 4 buckets after clear, got %d", got)
	}
	// Object filter remains active
	if got := len(m.filteredObjects()); got != 1 {
		t.Fatalf("expected object filter to still apply; expected 1, got %d", got)
	}
}

func TestSQSIndependentPanelFiltering(t *testing.T) {
	m := mkModel()
	m.queues = []domain.SQSQueue{
		{Name: "orders-queue", URL: "http://sqs/orders"},
		{Name: "holder-events", URL: "http://sqs/holder-events"},
		{Name: "notifications", URL: "http://sqs/notifications"},
	}
	m.queueSubscriptions = []domain.SNSSubscription{
		{TopicARN: "arn:aws:sns:orders", Endpoint: "http://sqs/orders"},
		{TopicARN: "arn:aws:sns:holder", Endpoint: "http://sqs/holder-events"},
	}

	// Filter queues with "holder"
	m.sqsPanelState.queueFilter.input.SetValue("holder")
	m.sqsPanelState.queueFilter.Commit()

	if got := len(m.filteredQueues()); got != 1 || m.filteredQueues()[0].Name != "holder-events" {
		t.Fatalf("expected 1 queue 'holder-events', got %v", m.filteredQueues())
	}
	// Panel 2 subscriptions remain untouched
	if got := len(m.filteredQueueSubs()); got != 2 {
		t.Fatalf("panel 2 subscriptions must be untouched; expected 2, got %d", got)
	}

	// Filter subscriptions with "orders"
	m.sqsPanelState.subFilter.input.SetValue("orders")
	m.sqsPanelState.subFilter.Commit()

	if got := len(m.filteredQueueSubs()); got != 1 {
		t.Fatalf("expected 1 sub matching 'orders', got %d", got)
	}
	if got := len(m.filteredQueues()); got != 1 {
		t.Fatalf("expected queues to remain filtered to 1, got %d", got)
	}
}

func TestSNSIndependentPanelFiltering(t *testing.T) {
	m := mkModel()
	m.topics = []domain.SNSTopic{
		{Name: "user-events", ARN: "arn:aws:sns:user-events"},
		{Name: "holder-created", ARN: "arn:aws:sns:holder-created"},
		{Name: "billing", ARN: "arn:aws:sns:billing"},
	}
	m.subscriptions = []domain.SNSSubscription{
		{TopicARN: "arn:aws:sns:user-events", Endpoint: "arn:aws:sqs:queue-1"},
		{TopicARN: "arn:aws:sns:holder-created", Endpoint: "arn:aws:sqs:queue-holder"},
	}

	m.snsPanelState.topicFilter.input.SetValue("holder")
	m.snsPanelState.topicFilter.Commit()

	if got := len(m.filteredTopics()); got != 1 || m.filteredTopics()[0].Name != "holder-created" {
		t.Fatalf("expected 1 topic 'holder-created', got %v", m.filteredTopics())
	}
	if got := len(m.filteredSubscriptions()); got != 2 {
		t.Fatalf("panel 2 subscriptions must be untouched; expected 2, got %d", got)
	}

	m.snsPanelState.subFilter.input.SetValue("queue-1")
	m.snsPanelState.subFilter.Commit()

	if got := len(m.filteredSubscriptions()); got != 1 {
		t.Fatalf("expected 1 subscription matching 'queue-1', got %d", got)
	}
}

func TestSecretsIndependentPanelFiltering(t *testing.T) {
	m := mkModel()
	m.secrets = []domain.Secret{
		{Name: "dev/api/key"},
		{Name: "holder-service/token"},
		{Name: "db/password"},
	}
	m.secretVersions = []domain.SecretVersion{
		{VersionID: "v1-uuid", Stages: []string{"AWSCURRENT"}},
		{VersionID: "v2-uuid", Stages: []string{"AWSPREVIOUS"}},
	}

	m.secretsPanelState.secretFilter.input.SetValue("holder")
	m.secretsPanelState.secretFilter.Commit()

	if got := len(m.filteredSecrets()); got != 1 || m.filteredSecrets()[0].Name != "holder-service/token" {
		t.Fatalf("expected 1 secret 'holder-service/token', got %v", m.filteredSecrets())
	}
	if got := len(m.filteredSecretVersions()); got != 2 {
		t.Fatalf("panel 2 versions must be untouched; expected 2, got %d", got)
	}

	m.secretsPanelState.versionFilter.input.SetValue("AWSCURRENT")
	m.secretsPanelState.versionFilter.Commit()

	if got := len(m.filteredSecretVersions()); got != 1 || m.filteredSecretVersions()[0].VersionID != "v1-uuid" {
		t.Fatalf("expected 1 version 'v1-uuid', got %v", m.filteredSecretVersions())
	}
}

func TestShortcutsHelpSearchAndMatchCounts(t *testing.T) {
	m := mkModel()

	matched, total := m.helpShortcutCounts("")
	if total < 40 {
		t.Fatalf("expected at least 40 shortcuts, got %d", total)
	}
	if matched != total {
		t.Fatalf("empty search must match total; matched=%d, total=%d", matched, total)
	}

	// Search key
	matchedKey, _ := m.helpShortcutCounts("ctrl+p")
	if matchedKey == 0 {
		t.Fatal("expected 'ctrl+p' to match at least one shortcut")
	}

	// Search action
	matchedAct, _ := m.helpShortcutCounts("inspect")
	if matchedAct == 0 {
		t.Fatal("expected 'inspect' action to match")
	}

	// Search heading
	matchedHead, _ := m.helpShortcutCounts("AWS S3")
	if matchedHead == 0 {
		t.Fatal("expected 'AWS S3' heading to match")
	}

	// Search non-existent query
	matchedNone, _ := m.helpShortcutCounts("xyznonexistentterm")
	if matchedNone != 0 {
		t.Fatalf("expected 0 matches for non-existent query, got %d", matchedNone)
	}

	// Verify empty state display
	m.helpSearchInput.SetValue("xyznonexistentterm")
	menuOutput := m.renderHelpMenu(100, 30)
	if !strings.Contains(menuOutput, "No shortcuts matching \"xyznonexistentterm\"") {
		t.Fatalf("expected empty state message in menu output, got:\n%s", menuOutput)
	}
	if !strings.Contains(menuOutput, "Press esc to clear search") {
		t.Fatalf("expected 'Press esc to clear search' in menu output, got:\n%s", menuOutput)
	}
}

func TestShortcutsHelpKeyHandling(t *testing.T) {
	m := mkModel()

	// Open help with '?'
	newM, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = newM.(Model)
	if !m.showHelpModal {
		t.Fatal("expected showHelpModal to be true after '?'")
	}
	if !m.helpSearchInput.Focused() {
		t.Fatal("expected helpSearchInput to be focused after opening help")
	}

	// Type 's' then '3'
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = newM.(Model)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = newM.(Model)

	if m.helpSearchInput.Value() != "s3" {
		t.Fatalf("expected helpSearchInput value 's3', got %q", m.helpSearchInput.Value())
	}

	// Press ctrl+u to clear input
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m = newM.(Model)
	if m.helpSearchInput.Value() != "" {
		t.Fatalf("expected cleared search after ctrl+u, got %q", m.helpSearchInput.Value())
	}
	if !m.showHelpModal {
		t.Fatal("expected help modal to stay open after ctrl+u")
	}

	// Type again, then esc should clear search without closing modal
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = newM.(Model)
	if m.helpSearchInput.Value() != "q" {
		t.Fatalf("expected value 'q', got %q", m.helpSearchInput.Value())
	}

	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newM.(Model)
	if m.helpSearchInput.Value() != "" {
		t.Fatalf("expected esc to clear search first, got %q", m.helpSearchInput.Value())
	}
	if !m.showHelpModal {
		t.Fatal("expected help modal to remain open on first esc (which clears search)")
	}

	// Second esc closes modal
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newM.(Model)
	if m.showHelpModal {
		t.Fatal("expected second esc to close help modal")
	}
}
