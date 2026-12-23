package usecase

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestImportAcceptsLargeSnapshotOver64MiB(t *testing.T) {
	// Verify that snapshots larger than the old 64 MiB limit are streamed and accepted.
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "large-snapshot.yaml")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	headerBytes, err := yaml.Marshal(domain.AppProfile{
		Version: 2,
		Config: &domain.AWSConfig{
			ServiceName: "MiniStack",
			EndpointURL: "http://localhost:4566",
			Region:      "us-east-1",
		},
	})
	if err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if _, err := f.Write(headerBytes); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	// Pad with valid YAML comments so the file exceeds 65 MiB without huge YAML AST overhead.
	commentLine := "# " + strings.Repeat("x", 1020) + "\n"
	for i := 0; i < 66*1024; i++ {
		if _, err := f.WriteString(commentLine); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() <= 64*1024*1024 {
		t.Fatalf("expected test file > 64 MiB, got %d", info.Size())
	}

	cfgStore := &mockConfigStore{
		SaveFunc: func(c *domain.AWSConfig) error { return nil },
	}
	subStore := &mockSubscriptionStore{}
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	awsUC := NewAWSUseCase(&mockS3Manager{}, &mockSQSManager{}, &mockSNSManager{}, &mockSecretsManager{})
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	profile, stats, err := uc.ImportWithProgress(context.Background(), path, nil)
	if err != nil {
		t.Fatalf("expected large snapshot to import without size limit error, got: %v", err)
	}
	if profile == nil || profile.Config == nil || profile.Config.ServiceName != "MiniStack" {
		t.Fatalf("unexpected imported profile: %#v", profile)
	}
	if stats == nil || stats.Bytes != info.Size() {
		t.Fatalf("expected stats.Bytes=%d, got %#v", info.Size(), stats)
	}
}

func TestSnapshotUseCase_ExportAndImportGzipCompressed(t *testing.T) {
	tmpDir := t.TempDir()
	gzPath := filepath.Join(tmpDir, "backup.yaml.gz")

	cfg := &domain.AWSConfig{
		ServiceName: "MiniStack",
		EndpointURL: "http://localhost:4566",
		Region:      "us-east-1",
	}
	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) { return cfg, nil },
		SaveFunc: func(c *domain.AWSConfig) error { return nil },
	}
	subStore := &mockSubscriptionStore{}

	var (
		uploadMu     sync.Mutex
		uploadedKeys []string
	)
	s3 := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return []domain.S3Bucket{{Name: "media"}}, nil
		},
		ListObjectsFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, prefix string) ([]domain.S3Object, error) {
			return []domain.S3Object{
				{Key: "a.txt", Size: 5},
				{Key: "b.txt", Size: 5},
			}, nil
		},
		DownloadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, destPath string) error {
			return os.WriteFile(destPath, []byte("hello"), 0o600)
		},
		UploadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, filePath string) error {
			uploadMu.Lock()
			uploadedKeys = append(uploadedKeys, key)
			uploadMu.Unlock()
			return nil
		},
	}

	awsUC := NewAWSUseCase(s3, &mockSQSManager{}, &mockSNSManager{}, &mockSecretsManager{})
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	opts := DefaultSnapshotExportOptions()
	opts.Compress = true
	var progressEvents atomic.Int64
	stats, err := uc.ExportWithOptions(context.Background(), gzPath, opts, func(p SnapshotProgress) {
		progressEvents.Add(1)
	})
	if err != nil {
		t.Fatalf("compressed export failed: %v", err)
	}
	if !stats.Compressed || stats.Buckets != 1 || stats.Objects != 2 {
		t.Fatalf("unexpected export stats: %#v", stats)
	}
	if progressEvents.Load() == 0 {
		t.Fatal("expected progress callbacks during export")
	}

	fileInfo := InspectSnapshotFile(gzPath)
	if !fileInfo.Exists || !fileInfo.Compressed || fileInfo.Size == 0 {
		t.Fatalf("expected InspectSnapshotFile to detect gzip file, got %#v", fileInfo)
	}

	// Import should auto-detect gzip and restore both objects.
	imported, importStats, err := uc.ImportWithProgress(context.Background(), gzPath, nil)
	if err != nil {
		t.Fatalf("compressed import failed: %v", err)
	}
	if imported == nil || !importStats.Compressed || importStats.Objects != 2 {
		t.Fatalf("unexpected import result: %#v %#v", imported, importStats)
	}
	if len(uploadedKeys) != 2 {
		t.Fatalf("expected 2 uploaded objects, got %d", len(uploadedKeys))
	}
}

func TestSnapshotUseCase_ExportOptionsSelective(t *testing.T) {
	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "structure-only.yaml")

	cfg := &domain.AWSConfig{
		ServiceName: "MiniStack",
		EndpointURL: "http://localhost:4566",
		Region:      "us-east-1",
	}
	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) { return cfg, nil },
	}
	downloadCalled := false
	s3 := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return []domain.S3Bucket{{Name: "bucket-only"}}, nil
		},
		DownloadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, destPath string) error {
			downloadCalled = true
			return nil
		},
	}

	awsUC := NewAWSUseCase(s3, &mockSQSManager{}, &mockSNSManager{}, &mockSecretsManager{})
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, &mockSubscriptionStore{})
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	opts := SnapshotExportOptions{
		IncludeS3:        true,
		IncludeS3Content: false,
		IncludeSQS:       false,
		IncludeSNS:       false,
		IncludeSecrets:   false,
	}
	stats, err := uc.ExportWithOptions(context.Background(), outPath, opts, nil)
	if err != nil {
		t.Fatalf("selective export failed: %v", err)
	}
	if downloadCalled {
		t.Fatal("expected S3 object downloads to be skipped when IncludeS3Content=false")
	}
	if stats.Buckets != 1 || stats.Objects != 0 {
		t.Fatalf("expected 1 bucket and 0 objects, got %#v", stats)
	}
}

func TestSnapshotUseCase_ExportAndImportTarGzArchive(t *testing.T) {
	tmpDir := t.TempDir()
	arcPath := filepath.Join(tmpDir, "backup.tar.gz")

	cfg := &domain.AWSConfig{
		ServiceName: "MiniStack",
		EndpointURL: "http://localhost:4566",
		Region:      "us-east-1",
	}
	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) { return cfg, nil },
		SaveFunc: func(c *domain.AWSConfig) error { return nil },
	}
	subStore := &mockSubscriptionStore{}

	var (
		uploadMu     sync.Mutex
		uploadedData = map[string]string{}
	)
	s3 := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return []domain.S3Bucket{{Name: "media"}}, nil
		},
		ListObjectsFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, prefix string) ([]domain.S3Object, error) {
			return []domain.S3Object{
				{Key: "docs/a.txt", Size: 5},
				{Key: "docs/b.txt", Size: 5},
			}, nil
		},
		DownloadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, destPath string) error {
			return os.WriteFile(destPath, []byte("body:"+key), 0o600)
		},
		UploadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, filePath string) error {
			raw, err := os.ReadFile(filePath)
			if err != nil {
				return err
			}
			uploadMu.Lock()
			uploadedData[bucket+"/"+key] = string(raw)
			uploadMu.Unlock()
			return nil
		},
	}

	awsUC := NewAWSUseCase(s3, &mockSQSManager{}, &mockSNSManager{}, &mockSecretsManager{})
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	stats, err := uc.ExportWithOptions(context.Background(), arcPath, ArchiveSnapshotExportOptions(), nil)
	if err != nil {
		t.Fatalf("tar.gz archive export failed: %v", err)
	}
	if !stats.Compressed || stats.Buckets != 1 || stats.Objects != 2 {
		t.Fatalf("unexpected archive export stats: %#v", stats)
	}

	info := InspectSnapshotFile(arcPath)
	if !info.Exists || !info.Archive || info.Format != "tar.gz" {
		t.Fatalf("expected InspectSnapshotFile to detect tar.gz archive, got %#v", info)
	}

	imported, importStats, err := uc.ImportWithProgress(context.Background(), arcPath, nil)
	if err != nil {
		t.Fatalf("tar.gz archive import failed: %v", err)
	}
	if imported == nil || !importStats.Compressed || importStats.Objects != 2 {
		t.Fatalf("unexpected archive import result: %#v %#v", imported, importStats)
	}
	if uploadedData["media/docs/a.txt"] != "body:docs/a.txt" || uploadedData["media/docs/b.txt"] != "body:docs/b.txt" {
		t.Fatalf("expected raw S3 blobs restored from tar.gz archive, got %#v", uploadedData)
	}
}

func TestAutoRestoreIfClean_RestoresOnlyWhenEmptyAndLocal(t *testing.T) {
	tmpDir := t.TempDir()
	snapPath := filepath.Join(tmpDir, "monostack-snapshot.yaml")
	snap := domain.AppProfile{
		Version: 2,
		Config: &domain.AWSConfig{
			ServiceName:  "MiniStack",
			EndpointURL:  "http://localhost:4566",
			Region:       "us-east-1",
			SnapshotPath: snapPath,
		},
		S3: []domain.S3BucketSnapshot{{Name: "restored-bucket"}},
	}
	raw, err := yaml.Marshal(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var createdBuckets []string
	var existingBuckets []domain.S3Bucket
	s3Mock := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return existingBuckets, nil
		},
		CreateBucketFunc: func(ctx context.Context, cfg *domain.AWSConfig, name string) error {
			createdBuckets = append(createdBuckets, name)
			existingBuckets = append(existingBuckets, domain.S3Bucket{Name: name})
			return nil
		},
	}
	sqsMock := &mockSQSManager{}
	snsMock := &mockSNSManager{}
	secMock := &mockSecretsManager{}

	cfg := &domain.AWSConfig{
		ServiceName:  "MiniStack",
		EndpointURL:  "http://localhost:4566",
		Region:       "us-east-1",
		SnapshotPath: snapPath,
	}
	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) { return cfg, nil },
		SaveFunc: func(c *domain.AWSConfig) error { return nil },
	}
	subStore := &mockSubscriptionStore{}
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	awsUC := NewAWSUseCase(s3Mock, sqsMock, snsMock, secMock)
	snapUC := NewSnapshotUseCase(awsUC, cfgUC)

	// 1. Clean local stack -> auto-restores!
	restoredPath, restored, err := snapUC.AutoRestoreIfClean(context.Background(), snapPath)
	if err != nil || !restored || restoredPath != snapPath {
		t.Fatalf("expected clean local stack to auto-restore, got path=%q restored=%v err=%v", restoredPath, restored, err)
	}
	if len(createdBuckets) != 1 || createdBuckets[0] != "restored-bucket" {
		t.Fatalf("expected restored-bucket to be created, got %v", createdBuckets)
	}

	// 2. Non-empty stack -> skips auto-restore!
	_, restored, err = snapUC.AutoRestoreIfClean(context.Background(), snapPath)
	if err != nil || restored {
		t.Fatalf("expected non-empty stack to skip auto-restore, got restored=%v err=%v", restored, err)
	}

	// 3. Real AWS Cloud endpoint -> NEVER auto-restores even if empty!
	existingBuckets = nil
	cfg.ServiceName = "AWS"
	cfg.EndpointURL = ""
	_, restored, err = snapUC.AutoRestoreIfClean(context.Background(), snapPath)
	if err != nil || restored {
		t.Fatalf("expected real AWS endpoint to never auto-restore, got restored=%v err=%v", restored, err)
	}
}

type mockSubscriptionStore struct {
	LoadFunc func() ([]domain.ManagedSubscription, error)
	SaveFunc func([]domain.ManagedSubscription) error
}

func (m *mockSubscriptionStore) LoadAll() ([]domain.ManagedSubscription, error) {
	if m.LoadFunc != nil {
		return m.LoadFunc()
	}
	return nil, nil
}

func (m *mockSubscriptionStore) SaveAll(subs []domain.ManagedSubscription) error {
	if m.SaveFunc != nil {
		return m.SaveFunc(subs)
	}
	return nil
}

func TestSnapshotUseCase_Export(t *testing.T) {
	tempDir := t.TempDir()
	cfg := &domain.AWSConfig{
		ServiceName:    "MiniStack",
		EndpointURL:    "http://localhost:4566",
		Region:         "us-east-1",
		SnapshotPath:   tempDir,
		LeftPanelRatio: 0.3,
	}

	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) {
			return cfg, nil
		},
	}

	subStore := &mockSubscriptionStore{
		LoadFunc: func() ([]domain.ManagedSubscription, error) {
			return []domain.ManagedSubscription{
				{
					Name:            "orders",
					TopicARN:        "arn:aws:sns:us-east-1:123456789012:orders",
					DestinationARN:  "arn:aws:sqs:us-east-1:123456789012:orders-queue",
					DestinationType: "sqs",
				},
			}, nil
		},
	}

	s3 := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return []domain.S3Bucket{{Name: "assets"}}, nil
		},
		ListObjectsFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, prefix string) ([]domain.S3Object, error) {
			return []domain.S3Object{{Key: "images/logo.png", Size: 5, LastModified: "2025-01-01T00:00:00Z"}}, nil
		},
		DownloadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, destPath string) error {
			return os.WriteFile(destPath, []byte("hello"), 0o600)
		},
	}

	sqs := &mockSQSManager{
		ListQueuesFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SQSQueue, error) {
			return []domain.SQSQueue{{Name: "orders-queue", URL: "http://sqs.us-east-1.amazonaws.com/123456789012/orders-queue", ARN: "arn:aws:sqs:us-east-1:123456789012:orders-queue"}}, nil
		},
		GetQueueAttributesFunc: func(ctx context.Context, cfg *domain.AWSConfig, queueURL string, attributeNames []string) (map[string]string, error) {
			return map[string]string{"VisibilityTimeout": "30"}, nil
		},
	}

	sns := &mockSNSManager{
		ListTopicsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SNSTopic, error) {
			return []domain.SNSTopic{{ARN: "arn:aws:sns:us-east-1:123456789012:orders", Name: "orders"}}, nil
		},
		ListSubscriptionsFunc: func(ctx context.Context, cfg *domain.AWSConfig, topicARN string) ([]domain.SNSSubscription, error) {
			return []domain.SNSSubscription{
				{
					ARN:      "arn:aws:sns:us-east-1:123456789012:orders:sub-1",
					TopicARN: topicARN,
					Protocol: "sqs",
					Endpoint: "arn:aws:sqs:us-east-1:123456789012:orders-queue",
				},
			}, nil
		},
	}

	awsUC := NewAWSUseCase(s3, sqs, sns, &mockSecretsManager{})
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	path, err := uc.Export(context.Background(), "")
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	if filepath.Dir(path) != tempDir {
		t.Fatalf("expected snapshot in %s, got %s", tempDir, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}

	var exported domain.AppProfile
	if err := yaml.Unmarshal(data, &exported); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if len(exported.S3) != 1 || len(exported.S3[0].Objects) != 1 {
		t.Fatalf("expected one exported S3 bucket/object, got %#v", exported.S3)
	}
	if exported.S3[0].Objects[0].ContentBase64 == "" {
		t.Fatal("expected object content to be exported")
	}
	if len(exported.SQS) != 1 || len(exported.SNS) != 1 {
		t.Fatalf("expected SQS/SNS data in snapshot, got %#v %#v", exported.SQS, exported.SNS)
	}
}

func TestSnapshotUseCase_Import(t *testing.T) {
	tempDir := t.TempDir()
	snapshotPath := filepath.Join(tempDir, "snapshot.yaml")

	profile := domain.AppProfile{
		Version: 2,
		Config: &domain.AWSConfig{
			ServiceName:    "MiniStack",
			EndpointURL:    "http://localhost:4566",
			Region:         "us-east-1",
			SnapshotPath:   tempDir,
			LeftPanelRatio: 0.4,
		},
		Subscriptions: []domain.ManagedSubscription{
			{
				Name:            "orders",
				TopicARN:        "arn:aws:sns:us-east-1:123456789012:orders",
				DestinationARN:  "arn:aws:sqs:us-east-1:123456789012:orders-queue",
				DestinationType: "sqs",
			},
		},
		S3: []domain.S3BucketSnapshot{
			{
				Name: "assets",
				Objects: []domain.S3ObjectSnapshot{
					{Key: "images/logo.png", ContentBase64: "aGVsbG8="},
				},
			},
		},
		SQS: []domain.SQSQueueSnapshot{
			{
				Name:       "orders-queue",
				URL:        "http://sqs.us-east-1.amazonaws.com/123456789012/orders-queue",
				ARN:        "arn:aws:sqs:us-east-1:123456789012:orders-queue",
				Attributes: map[string]string{"VisibilityTimeout": "45"},
			},
		},
		SNS: []domain.SNSTopicSnapshot{
			{
				Name: "orders",
				ARN:  "arn:aws:sns:us-east-1:123456789012:orders",
				Subscriptions: []domain.SNSSubscription{
					{
						TopicARN:    "arn:aws:sns:us-east-1:123456789012:orders",
						Protocol:    "sqs",
						Endpoint:    "arn:aws:sqs:us-east-1:123456789012:orders-queue",
						FilterScope: domain.SubscriptionFilterScopeMessageAttributes,
					},
				},
			},
		},
	}

	data, err := yaml.Marshal(profile)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	if err := os.WriteFile(snapshotPath, data, 0o600); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}

	var savedCfg *domain.AWSConfig
	var savedSubs []domain.ManagedSubscription
	var queuePolicy string
	createBucketCalled := false
	createQueueCalled := false
	createTopicCalled := false
	createSubscriptionCalled := false

	cfgStore := &mockConfigStore{
		LoadFunc: func() (*domain.AWSConfig, error) {
			return profile.Config, nil
		},
		SaveFunc: func(cfg *domain.AWSConfig) error {
			savedCfg = cfg
			return nil
		},
	}

	subStore := &mockSubscriptionStore{
		SaveFunc: func(subs []domain.ManagedSubscription) error {
			savedSubs = append([]domain.ManagedSubscription(nil), subs...)
			return nil
		},
	}

	s3 := &mockS3Manager{
		ListBucketsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.S3Bucket, error) {
			return nil, nil
		},
		CreateBucketFunc: func(ctx context.Context, cfg *domain.AWSConfig, name string) error {
			createBucketCalled = true
			if name != "assets" {
				t.Fatalf("unexpected bucket %q", name)
			}
			return nil
		},
		UploadObjectFunc: func(ctx context.Context, cfg *domain.AWSConfig, bucket, key, filePath string) error {
			if bucket != "assets" || key != "images/logo.png" {
				t.Fatalf("unexpected upload target %s/%s", bucket, key)
			}
			content, readErr := os.ReadFile(filePath)
			if readErr != nil {
				return readErr
			}
			if string(content) != "hello" {
				t.Fatalf("unexpected upload content %q", string(content))
			}
			return nil
		},
	}

	sqs := &mockSQSManager{
		ListQueuesFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SQSQueue, error) {
			return nil, nil
		},
		CreateQueueFunc: func(ctx context.Context, cfg *domain.AWSConfig, name string) (string, error) {
			createQueueCalled = true
			if name != "orders-queue" {
				t.Fatalf("unexpected queue %q", name)
			}
			return "http://sqs.us-east-1.amazonaws.com/123456789012/orders-queue", nil
		},
		ResolveQueueURLFunc: func(ctx context.Context, cfg *domain.AWSConfig, queueRef string) (string, error) {
			if queueRef != "arn:aws:sqs:us-east-1:123456789012:orders-queue" {
				t.Fatalf("unexpected queue ref for url resolution %q", queueRef)
			}
			return "http://sqs.us-east-1.amazonaws.com/123456789012/orders-queue", nil
		},
		SetQueueAttributesFunc: func(ctx context.Context, cfg *domain.AWSConfig, queueURL string, attributes map[string]string) error {
			if queueURL != "http://sqs.us-east-1.amazonaws.com/123456789012/orders-queue" {
				t.Fatalf("unexpected queue URL %q", queueURL)
			}
			if policy, ok := attributes["Policy"]; ok {
				queuePolicy = policy
			}
			return nil
		},
		GetQueueAttributesFunc: func(ctx context.Context, cfg *domain.AWSConfig, queueURL string, attributeNames []string) (map[string]string, error) {
			return map[string]string{}, nil
		},
	}

	sns := &mockSNSManager{
		ListTopicsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SNSTopic, error) {
			return nil, nil
		},
		CreateTopicFunc: func(ctx context.Context, cfg *domain.AWSConfig, name string) (domain.SNSTopic, error) {
			createTopicCalled = true
			if name != "orders" {
				t.Fatalf("unexpected topic %q", name)
			}
			return domain.SNSTopic{
				ARN:  "arn:aws:sns:us-east-1:123456789012:orders",
				Name: name,
			}, nil
		},
		ListAllSubscriptionsFunc: func(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SNSSubscription, error) {
			return nil, nil
		},
		CreateSubscriptionFunc: func(ctx context.Context, cfg *domain.AWSConfig, topicARN, protocol, endpoint string, filterPolicy map[string][]string, filterScope string) (domain.SNSSubscription, error) {
			createSubscriptionCalled = true
			if topicARN != "arn:aws:sns:us-east-1:123456789012:orders" {
				t.Fatalf("unexpected topicARN %q", topicARN)
			}
			if protocol != "sqs" || endpoint != "arn:aws:sqs:us-east-1:123456789012:orders-queue" {
				t.Fatalf("unexpected subscription endpoint %s %s", protocol, endpoint)
			}
			return domain.SNSSubscription{
				ARN:      "arn:aws:sns:us-east-1:123456789012:orders:sub-1",
				TopicARN: topicARN,
				Protocol: protocol,
				Endpoint: endpoint,
			}, nil
		},
	}

	awsUC := NewAWSUseCase(s3, sqs, sns, &mockSecretsManager{})
	cfgUC := NewConfigUseCaseWithSubscriptions(cfgStore, subStore)
	uc := NewSnapshotUseCase(awsUC, cfgUC)

	imported, err := uc.Import(context.Background(), snapshotPath)
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if imported.Config == nil || imported.Config.ServiceName != "MiniStack" {
		t.Fatalf("unexpected imported config %#v", imported.Config)
	}
	if !createBucketCalled || !createQueueCalled || !createTopicCalled || !createSubscriptionCalled {
		t.Fatal("expected all provisioning calls to be made")
	}
	if savedCfg == nil || savedCfg.EndpointURL != profile.Config.EndpointURL {
		t.Fatalf("expected config to be saved, got %#v", savedCfg)
	}
	if len(savedSubs) != 1 || savedSubs[0].SubscriptionARN == "" {
		t.Fatalf("expected managed subscriptions to be saved with ARNs, got %#v", savedSubs)
	}
	if !strings.Contains(queuePolicy, "sns.amazonaws.com") {
		t.Fatalf("expected queue policy to allow SNS publish, got %s", queuePolicy)
	}
}
