package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
	configPkg "github.com/joaooliveiratech/monostack/internal/pkg/config"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

func TestFormatFriendlyDate_UsesActualMonth(t *testing.T) {
	got := formatFriendlyDate("2026-03-15T14:30:00Z")
	want := "Mar 15 · 14:30"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestSortS3Objects_DescendingStrictWeakOrdering(t *testing.T) {
	objects := []domain.S3Object{
		{Key: "a.txt", Size: 100},
		{Key: "b.txt", Size: 100},
		{Key: "c.txt", Size: 200},
		{Key: "d.txt", Size: 50},
	}

	sortS3Objects(objects, 1, false)
	if objects[0].Key != "c.txt" || objects[3].Key != "d.txt" {
		t.Fatalf("unexpected descending order: %+v", objects)
	}
	// Equal-size elements must preserve relative order (SliceStable)
	if objects[1].Key != "a.txt" || objects[2].Key != "b.txt" {
		t.Fatalf("expected stable order for equal sizes, got %+v", objects)
	}
}

func TestSettingsSelectionText_RedactsSecretKey(t *testing.T) {
	m := NewModel(nil, nil, nil)
	m.config = &domain.AWSConfig{
		ServiceName:     "AWS",
		AccessKeyID:     "AKIA123",
		SecretAccessKey: "super-secret-value",
	}
	m.syncSettingsInputsFromConfig()

	got := m.settingsSelectionText(settingsFieldSecretAccessKey, settingsFieldSecretAccessKey)
	if strings.Contains(got, "super-secret-value") {
		t.Fatalf("expected secret key to be redacted on copy, got %q", got)
	}
	if got != "(redacted)" {
		t.Fatalf("expected (redacted), got %q", got)
	}
}

func TestConfigPanel_ShowsStoragePathsAndPresets(t *testing.T) {
	cfgPath := filepath.Join("/tmp", "monostack-test", "custom-config.json")
	subStore := configPkg.NewFileSubscriptionStore("subscriptions.json")
	cfgStore := configPkg.NewFileConfigStoreFromPath(cfgPath)
	cfgUC := usecase.NewConfigUseCaseWithSubscriptions(cfgStore, subStore)

	m := NewModel(nil, cfgUC, nil)
	m.width = 120
	m.height = 40
	m.activeTab = panelConfig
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

	view := m.renderConfigPanel()
	if !strings.Contains(view, "custom-config.json") {
		t.Errorf("expected Settings view to display config file path, got:\n%s", view)
	}
	if !strings.Contains(view, "subscriptions.json") {
		t.Errorf("expected Settings view to display subscriptions file path, got:\n%s", view)
	}

	preset := m.cycleConnectionPreset()
	if preset.ServiceName != "LocalStack" {
		t.Errorf("expected next preset LocalStack, got %q", preset.ServiceName)
	}
	preset = m.cycleConnectionPreset()
	if preset.ServiceName != "AWS" || preset.EndpointURL != "" {
		t.Errorf("expected AWS Cloud preset with empty endpoint, got %+v", preset)
	}
}

func TestClearS3BucketCache_EmptyClearsAll(t *testing.T) {
	m := NewModel(nil, nil, nil)
	m.s3ObjectsCache["b1|"] = []domain.S3Object{{Key: "k1"}}
	m.s3ObjectsCache["b2|prefix/"] = []domain.S3Object{{Key: "k2"}}

	m.clearS3BucketCache("")
	if len(m.s3ObjectsCache) != 0 {
		t.Fatalf("expected all cache entries cleared, got %d", len(m.s3ObjectsCache))
	}
}
