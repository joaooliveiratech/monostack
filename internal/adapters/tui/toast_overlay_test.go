package tui

import (
	"strings"
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestOverlayString_Simple(t *testing.T) {
	bg := "Line 1: background text here\nLine 2: background text here"
	fg := "OVERLAY"

	result := overlayString(bg, fg, 0, 8)
	expected := "Line 1: OVERLAYund text here\nLine 2: background text here"
	if result != expected {
		t.Errorf("Expected:\n%q\nGot:\n%q", expected, result)
	}
}

func TestOverlayString_WithANSI(t *testing.T) {
	bg := "\x1b[31mRed background text\x1b[0m\n\x1b[32mGreen background text\x1b[0m"
	fg := "\x1b[34mBlue overlay\x1b[0m"

	result := overlayString(bg, fg, 1, 6)

	if !strings.Contains(result, "Blue overlay") {
		t.Errorf("Expected result to contain overlay, got:\n%q", result)
	}
	if !strings.Contains(result, "\x1b[32m") {
		t.Errorf("Expected result to retain green formatting, got:\n%q", result)
	}
}

func TestOverlayString_OutofBounds(t *testing.T) {
	bg := "Short"
	fg := "Overlay"

	result := overlayString(bg, fg, 0, 10)
	expected := "Short     Overlay"
	if result != expected {
		t.Errorf("Expected:\n%q\nGot:\n%q", expected, result)
	}
}

func TestCopyS3PathCmd(t *testing.T) {
	m := mkModel()
	m.activeTab = panelS3
	m.s3Focus = focusObjects
	m.buckets = []domain.S3Bucket{{Name: "test-bucket"}}
	m.selectedBucketIndex = 0
	m.objects = []domain.S3Object{{Key: "test-folder/test-file.txt"}}
	m.selectedObjectIndex = 0

	cmd := m.copyS3PathCmd()
	if cmd == nil {
		t.Fatal("expected copyS3PathCmd to return a command, got nil")
	}

	msg := cmd()
	status, ok := msg.(statusMsg)
	if !ok {
		t.Fatalf("expected statusMsg, got %T", msg)
	}

	expectedPrefix := "S3 path"
	if !strings.Contains(status.Message, expectedPrefix) {
		t.Errorf("expected status message to contain %q, got %q", expectedPrefix, status.Message)
	}
	if !strings.Contains(status.Message, "s3://test-bucket/test-folder/test-file.txt") {
		t.Errorf("expected status message to contain the S3 path, got %q", status.Message)
	}
}
