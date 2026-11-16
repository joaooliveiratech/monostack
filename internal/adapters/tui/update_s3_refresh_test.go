package tui

import (
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestUpdate_S3AutoRefresh_PreservesSelectionKey(t *testing.T) {
	m := mkModel()
	m.activeTab = panelS3
	m.buckets = []domain.S3Bucket{{Name: "test-bucket"}}
	m.selectedBucketIndex = 0
	m.objects = []domain.S3Object{
		{Key: "a.jpg", Size: 100, LastModified: "2026-08-06T12:00:00Z"},
		{Key: "b.jpg", Size: 200, LastModified: "2026-08-06T12:00:00Z"},
		{Key: "c.jpg", Size: 300, LastModified: "2026-08-06T12:00:00Z"},
	}
	m.selectedObjectIndex = 1

	newObjects := []domain.S3Object{
		{Key: "0_new.jpg", Size: 50, LastModified: "2026-08-06T12:00:00Z"},
		{Key: "a.jpg", Size: 100, LastModified: "2026-08-06T12:00:00Z"},
		{Key: "b.jpg", Size: 200, LastModified: "2026-08-06T12:00:00Z"},
		{Key: "c.jpg", Size: 300, LastModified: "2026-08-06T12:00:00Z"},
	}

	msg := s3ObjectsLoadedMsg{
		Bucket:       "test-bucket",
		Objects:      newObjects,
		IsBackground: true,
	}

	res, _ := m.Update(msg)
	model := res.(Model)

	if len(model.objects) != 4 {
		t.Fatalf("expected 4 objects, got %d", len(model.objects))
	}
	if model.objects[model.selectedObjectIndex].Key != "b.jpg" {
		t.Fatalf("expected key b.jpg at cursor, got index %d key %s", model.selectedObjectIndex, model.objects[model.selectedObjectIndex].Key)
	}
}

func TestUpdate_S3AutoRefresh_BackgroundDoesNotAppendLog(t *testing.T) {
	m := mkModel()
	m.activeTab = panelS3
	initialLogCount := len(m.commandLogs)

	msg := s3ObjectsLoadedMsg{
		Bucket:       "test-bucket",
		Objects:      []domain.S3Object{{Key: "img1.png"}},
		IsBackground: true,
	}

	res, _ := m.Update(msg)
	model := res.(Model)

	if len(model.commandLogs) != initialLogCount {
		t.Fatalf("expected log count to stay %d, got %d", initialLogCount, len(model.commandLogs))
	}
}
