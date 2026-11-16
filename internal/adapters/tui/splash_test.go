package tui

import (
	"strings"
	"testing"
	"time"
)

func TestSplashStaysVisibleUntilReady(t *testing.T) {
	m := mkModel()
	m.showSplash = true
	m.splashStartedAt = time.Now().Add(-splashMinDuration)

	result, cmd := m.Update(splashTickMsg{})
	updated, ok := result.(Model)
	if !ok {
		t.Fatalf("expected Model, got %T", result)
	}
	m = updated

	if !m.showSplash {
		t.Fatal("expected splash to remain visible until startup work is ready")
	}
	if cmd == nil {
		t.Fatal("expected a follow-up splash tick while waiting for readiness")
	}
}

func TestSplashStaysVisibleForMinimumDuration(t *testing.T) {
	m := mkModel()
	m.showSplash = true
	m.splashReady = true
	m.splashStartedAt = time.Now()

	result, cmd := m.Update(splashTickMsg{})
	updated := result.(Model)
	if !updated.showSplash {
		t.Fatal("expected splash to remain visible for the minimum duration")
	}
	if cmd == nil {
		t.Fatal("expected a follow-up splash tick before minimum duration")
	}
}

func TestSplashHidesWhenReadyAfterMinimumDuration(t *testing.T) {
	m := mkModel()
	m.showSplash = true
	m.splashReady = true
	m.splashStartedAt = time.Now().Add(-splashMinDuration)

	result, cmd := m.Update(splashTickMsg{})
	updated, ok := result.(Model)
	if !ok {
		t.Fatalf("expected Model, got %T", result)
	}
	m = updated
	if cmd != nil {
		t.Fatal("expected no follow-up splash tick when startup is ready")
	}
	if m.showSplash {
		t.Fatal("expected splash to be hidden after startup is ready")
	}
}

func TestRenderSplashContainsUnicodeWordmark(t *testing.T) {
	m := mkModel()
	m.width = 100
	m.height = 40

	splash := m.renderSplash()
	if !strings.Contains(splash, "MonoStack") {
		t.Fatalf("expected unicode splash wordmark, got %q", splash)
	}
	if !strings.Contains(splash, "checking services") {
		t.Fatalf("expected service-checking status, got %q", splash)
	}
	if !strings.Contains(splash, "v"+Version) {
		t.Fatalf("expected version, got %q", splash)
	}
}
