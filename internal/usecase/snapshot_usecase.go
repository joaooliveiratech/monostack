package usecase

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

const (
	snapshotFileName     = "monostack-snapshot.yaml"
	snapshotArchiveName  = "monostack-snapshot.tar.gz"
	snapshotManifestName = "manifest.yaml"
	snapshotConcurrency  = 8
	snapshotIOBufSize    = 256 * 1024
)

// SnapshotExportOptions controls which resources and format are used when exporting a snapshot.
type SnapshotExportOptions struct {
	IncludeS3        bool
	IncludeS3Content bool
	IncludeSQS       bool
	IncludeSNS       bool
	IncludeSecrets   bool
	Compress         bool
	Archive          bool // Write a streaming .tar.gz archive (manifest.yaml + raw binary S3 objects, zero base64 bloat)
}

// DefaultSnapshotExportOptions returns the full snapshot export configuration.
func DefaultSnapshotExportOptions() SnapshotExportOptions {
	return SnapshotExportOptions{
		IncludeS3:        true,
		IncludeS3Content: true,
		IncludeSQS:       true,
		IncludeSNS:       true,
		IncludeSecrets:   true,
		Compress:         false,
		Archive:          false,
	}
}

// StructureSnapshotExportOptions returns a fast, lightweight snapshot configuration (no S3 file blobs).
func StructureSnapshotExportOptions() SnapshotExportOptions {
	return SnapshotExportOptions{
		IncludeS3:        true,
		IncludeS3Content: false,
		IncludeSQS:       true,
		IncludeSNS:       true,
		IncludeSecrets:   true,
		Compress:         false,
		Archive:          false,
	}
}

// ArchiveSnapshotExportOptions returns a full backup configuration stored as a streaming .tar.gz archive.
func ArchiveSnapshotExportOptions() SnapshotExportOptions {
	return SnapshotExportOptions{
		IncludeS3:        true,
		IncludeS3Content: true,
		IncludeSQS:       true,
		IncludeSNS:       true,
		IncludeSecrets:   true,
		Compress:         true,
		Archive:          true,
	}
}

// SnapshotProgress reports incremental progress during export or import operations.
type SnapshotProgress struct {
	Stage     string
	Detail    string
	Completed int
	Total     int
}

// SnapshotProgressFunc receives progress updates during snapshot operations.
type SnapshotProgressFunc func(SnapshotProgress)

// SnapshotStats summarizes a completed snapshot export or import operation.
type SnapshotStats struct {
	Path          string
	Bytes         int64
	Compressed    bool
	Buckets       int
	Objects       int
	Queues        int
	Topics        int
	Subscriptions int
	Secrets       int
	Duration      time.Duration
}

// SnapshotFileInfo describes a snapshot file on disk without parsing its contents.
type SnapshotFileInfo struct {
	Path       string
	Exists     bool
	Size       int64
	ModTime    time.Time
	Compressed bool
	Archive    bool
	Format     string // "tar.gz", "yaml.gz", or "yaml"
	IsDir      bool
}

// InspectSnapshotFile inspects a snapshot path on disk (existence, size, mtime, format).
func InspectSnapshotFile(rawPath string) SnapshotFileInfo {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return SnapshotFileInfo{}
	}
	target := normalizeSnapshotPath(trimmed)
	info := SnapshotFileInfo{Path: target, Format: "yaml"}

	st, err := os.Stat(target)
	if err != nil {
		return info
	}
	info.Exists = true
	info.Size = st.Size()
	info.ModTime = st.ModTime()
	info.IsDir = st.IsDir()
	if st.IsDir() {
		return info
	}

	// #nosec G304 -- inspecting a user-selected snapshot path is intended.
	if f, openErr := os.Open(target); openErr == nil {
		defer f.Close()
		var magic [2]byte
		if n, _ := f.Read(magic[:]); n == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
			info.Compressed = true
			info.Format = "yaml.gz"
			if _, seekErr := f.Seek(0, io.SeekStart); seekErr == nil {
				if gz, gzErr := gzip.NewReader(f); gzErr == nil {
					var hdr [512]byte
					if hn, _ := io.ReadFull(gz, hdr[:]); hn >= 263 && isTarHeader(hdr[:]) {
						info.Archive = true
						info.Format = "tar.gz"
					}
					_ = gz.Close()
				}
			}
		}
	}
	return info
}

func isTarHeader(hdr []byte) bool {
	if len(hdr) < 263 {
		return false
	}
	return string(hdr[257:262]) == "ustar"
}

func isTarGzPath(path string) bool {
	lower := strings.ToLower(strings.TrimSpace(path))
	return strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
}

type SnapshotUseCase struct {
	aws    *AWSUseCase
	config *ConfigUseCase
}

func NewSnapshotUseCase(aws *AWSUseCase, config *ConfigUseCase) *SnapshotUseCase {
	return &SnapshotUseCase{aws: aws, config: config}
}

func (uc *SnapshotUseCase) Export(ctx context.Context, rawPath string) (string, error) {
	stats, err := uc.ExportWithOptions(ctx, rawPath, DefaultSnapshotExportOptions(), nil)
	if err != nil {
		return "", err
	}
	return stats.Path, nil
}

func (uc *SnapshotUseCase) ExportWithOptions(ctx context.Context, rawPath string, opts SnapshotExportOptions, progress SnapshotProgressFunc) (*SnapshotStats, error) {
	start := time.Now()
	cfg, err := uc.config.GetConfig()
	if err != nil {
		return nil, err
	}

	targetPath, err := resolveSnapshotTarget(rawPath, cfg)
	if err != nil {
		return nil, err
	}

	if opts.Archive || isTarGzPath(targetPath) {
		return uc.exportTarGzArchive(ctx, targetPath, cfg, opts, progress, start)
	}

	snapshot, err := uc.collectSnapshot(ctx, cfg, opts, progress)
	if err != nil {
		return nil, err
	}

	reportProgress(progress, SnapshotProgress{Stage: "Writing snapshot", Detail: "encoding"})

	writtenPath, writtenBytes, compressed, err := uc.writeSnapshot(ctx, targetPath, cfg, snapshot, opts.Compress)
	if err != nil {
		return nil, err
	}

	stats := buildSnapshotStats(writtenPath, writtenBytes, compressed, snapshot, time.Since(start))
	reportProgress(progress, SnapshotProgress{Stage: "Done", Detail: filepath.Base(writtenPath), Completed: 1, Total: 1})
	return stats, nil
}

func (uc *SnapshotUseCase) ExportS3Bucket(ctx context.Context, cfg *domain.AWSConfig, bucketName string) (*domain.AppProfile, error) {
	snapshot := &domain.AppProfile{
		Version: 2,
		Config:  redactedConfig(cfg),
	}

	subs, _ := uc.config.LoadSubscriptions()
	snapshot.Subscriptions = subs

	objects, err := uc.aws.ListS3Objects(ctx, cfg, bucketName, "")
	if err != nil {
		return nil, err
	}

	bucketSnapshot, err := uc.collectS3BucketObjects(ctx, cfg, bucketName, objects, nil, nil, 0)
	if err != nil {
		return nil, err
	}
	snapshot.S3 = append(snapshot.S3, bucketSnapshot)
	return snapshot, nil
}

func (uc *SnapshotUseCase) ExportSQSQueue(ctx context.Context, cfg *domain.AWSConfig, queueName string) (*domain.AppProfile, error) {
	snapshot := &domain.AppProfile{
		Version: 2,
		Config:  redactedConfig(cfg),
	}

	subs, _ := uc.config.LoadSubscriptions()
	snapshot.Subscriptions = subs

	queues, err := uc.aws.ListSQSQueues(ctx, cfg)
	if err != nil {
		return nil, err
	}

	for _, queue := range queues {
		if queue.Name != queueName {
			continue
		}
		attrs, err := uc.aws.GetSQSQueueAttributes(ctx, cfg, queue.URL, []string{"All"})
		if err != nil {
			attrs = map[string]string{}
		}
		snapshot.SQS = append(snapshot.SQS, domain.SQSQueueSnapshot{
			Name:       queue.Name,
			URL:        queue.URL,
			ARN:        queue.ARN,
			Attributes: attrs,
		})
		break
	}

	if len(snapshot.SQS) == 0 {
		return nil, fmt.Errorf("queue %q not found", queueName)
	}

	return snapshot, nil
}

func (uc *SnapshotUseCase) ExportSNSTopic(ctx context.Context, cfg *domain.AWSConfig, topicARN string) (*domain.AppProfile, error) {
	snapshot := &domain.AppProfile{
		Version: 2,
		Config:  redactedConfig(cfg),
	}

	subs, _ := uc.config.LoadSubscriptions()
	snapshot.Subscriptions = subs

	topics, err := uc.aws.ListSNSTopics(ctx, cfg)
	if err != nil {
		return nil, err
	}

	for _, topic := range topics {
		if topic.ARN != topicARN {
			continue
		}
		topicSubs, err := uc.aws.ListSNSSubscriptions(ctx, cfg, topic.ARN)
		if err != nil {
			topicSubs = nil
		}
		snapshot.SNS = append(snapshot.SNS, domain.SNSTopicSnapshot{
			Name:          topic.Name,
			ARN:           topic.ARN,
			Subscriptions: topicSubs,
		})
		break
	}

	if len(snapshot.SNS) == 0 {
		return nil, fmt.Errorf("topic %q not found", topicARN)
	}

	return snapshot, nil
}

func (uc *SnapshotUseCase) ExportSecret(ctx context.Context, cfg *domain.AWSConfig, secretID string) (*domain.AppProfile, error) {
	snapshot := &domain.AppProfile{
		Version: 2,
		Config:  redactedConfig(cfg),
	}

	subs, _ := uc.config.LoadSubscriptions()
	snapshot.Subscriptions = subs

	secrets, err := uc.aws.ListSecrets(ctx, cfg)
	if err != nil {
		return nil, err
	}

	for _, secret := range secrets {
		if secret.ARN != secretID && secret.Name != secretID {
			continue
		}
		secretSnapshot := domain.SecretSnapshot{
			Name:        secret.Name,
			Description: secret.Description,
			KMSKeyID:    secret.KMSKeyID,
		}
		val, valErr := uc.aws.GetSecretValue(ctx, cfg, secret.ARN, "", "")
		if valErr == nil {
			secretSnapshot.SecretString = val.SecretString
			secretSnapshot.SecretBinaryB64 = val.SecretBinaryBase64
		}
		snapshot.Secrets = append(snapshot.Secrets, secretSnapshot)
		break
	}

	if len(snapshot.Secrets) == 0 {
		return nil, fmt.Errorf("secret %q not found", secretID)
	}

	return snapshot, nil
}

func (uc *SnapshotUseCase) ExportSingleResourceToPath(ctx context.Context, rawPath string, cfg *domain.AWSConfig, snapshot *domain.AppProfile) (string, error) {
	path, _, _, err := uc.writeSnapshot(ctx, rawPath, cfg, snapshot, false)
	return path, err
}

// SyncSecretsToSnapshot updates (or creates) the snapshot file at rawPath (or the configured
// SnapshotPath) with the current Secrets Manager state while preserving existing S3/SQS/SNS data.
func (uc *SnapshotUseCase) SyncSecretsToSnapshot(ctx context.Context, rawPath string) (string, int, error) {
	cfg, err := uc.config.GetConfig()
	if err != nil {
		return "", 0, err
	}

	targetPath, err := resolveSnapshotTarget(rawPath, cfg)
	if err != nil {
		return "", 0, err
	}

	var snapshot *domain.AppProfile
	var wasCompressed bool
	if parsed, compressed, _, readErr := decodeSnapshotFile(targetPath); readErr == nil && parsed != nil {
		snapshot = parsed
		wasCompressed = compressed
	}

	if snapshot == nil {
		snapshot = &domain.AppProfile{
			Version: 2,
			Config:  redactedConfig(cfg),
		}
		if subs, subErr := uc.config.LoadSubscriptions(); subErr == nil {
			snapshot.Subscriptions = subs
		}
	} else {
		if snapshot.Version == 0 {
			snapshot.Version = 2
		}
		if snapshot.Config == nil {
			snapshot.Config = redactedConfig(cfg)
		}
	}

	secrets, err := uc.collectSecretsSnapshot(ctx, cfg)
	if err != nil {
		return "", 0, err
	}
	snapshot.Secrets = secrets

	writtenPath, _, _, err := uc.writeSnapshot(ctx, targetPath, cfg, snapshot, wasCompressed)
	if err != nil {
		return "", 0, err
	}
	return writtenPath, len(snapshot.Secrets), nil
}

// AutoRestoreIfClean checks if the local stack has zero resources across core services
// (S3, SQS, SNS, Secrets) and, if a snapshot file exists at rawPath (or the configured
// SnapshotPath), automatically restores it. Real AWS Cloud endpoints are never auto-restored.
func (uc *SnapshotUseCase) AutoRestoreIfClean(ctx context.Context, rawPath string) (string, bool, error) {
	if uc == nil || uc.config == nil || uc.aws == nil {
		return "", false, nil
	}
	cfg, err := uc.config.GetConfig()
	if err != nil || cfg == nil {
		return "", false, nil
	}

	// Safety guard: never auto-restore onto real AWS Cloud.
	if !cfg.UseMock {
		endpoint := strings.ToLower(strings.TrimSpace(cfg.EndpointURL))
		if endpoint == "" || strings.Contains(endpoint, "amazonaws.com") || strings.EqualFold(strings.TrimSpace(cfg.ServiceName), "AWS") {
			return "", false, nil
		}
	}

	targetPath, err := resolveSnapshotTarget(rawPath, cfg)
	if err != nil || strings.TrimSpace(targetPath) == "" {
		return "", false, nil
	}
	info, statErr := os.Stat(targetPath)
	if statErr != nil || info.IsDir() || info.Size() == 0 {
		return "", false, nil
	}

	// Check whether the environment is clean in parallel across core services.
	var (
		hasResources atomic.Bool
		wg           sync.WaitGroup
	)
	checkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	markDirty := func() {
		hasResources.Store(true)
		cancel()
	}

	checks := []func(){
		func() {
			buckets, err := uc.aws.ListS3Buckets(checkCtx, cfg)
			if err != nil || len(buckets) > 0 {
				markDirty()
			}
		},
		func() {
			queues, err := uc.aws.ListSQSQueues(checkCtx, cfg)
			if err != nil || len(queues) > 0 {
				markDirty()
			}
		},
		func() {
			topics, err := uc.aws.ListSNSTopics(checkCtx, cfg)
			if err != nil || len(topics) > 0 {
				markDirty()
			}
		},
		func() {
			secrets, err := uc.aws.ListSecrets(checkCtx, cfg)
			if err != nil || len(secrets) > 0 {
				markDirty()
			}
		},
	}

	wg.Add(len(checks))
	for _, fn := range checks {
		fn := fn
		go func() {
			defer wg.Done()
			fn()
		}()
	}
	wg.Wait()

	if hasResources.Load() {
		return "", false, nil
	}

	if _, err := uc.Import(ctx, targetPath); err != nil {
		return "", false, err
	}
	return targetPath, true, nil
}

func (uc *SnapshotUseCase) writeSnapshot(ctx context.Context, rawPath string, cfg *domain.AWSConfig, snapshot *domain.AppProfile, compress bool) (string, int64, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, false, err
	}

	targetPath, err := resolveSnapshotTarget(rawPath, cfg)
	if err != nil {
		return "", 0, false, err
	}

	useGzip := compress || strings.HasSuffix(strings.ToLower(targetPath), ".gz")

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", 0, false, fmt.Errorf("cannot create snapshot folder: %w", err)
	}

	// Write atomically to a temporary file in the same directory, then rename into place.
	tmpFile, err := os.CreateTemp(dir, ".monostack-snapshot-*.tmp")
	if err != nil {
		return "", 0, false, fmt.Errorf("failed to create temporary snapshot: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return "", 0, false, fmt.Errorf("failed to secure temporary snapshot: %w", err)
	}

	bw := bufio.NewWriterSize(tmpFile, snapshotIOBufSize)
	var out io.Writer = bw
	var gzWriter *gzip.Writer
	if useGzip {
		gzWriter, err = gzip.NewWriterLevel(bw, gzip.BestSpeed)
		if err != nil {
			_ = tmpFile.Close()
			return "", 0, false, fmt.Errorf("failed to initialize gzip compressor: %w", err)
		}
		out = gzWriter
	}

	enc := yaml.NewEncoder(out)
	enc.SetIndent(2)
	if err := enc.Encode(snapshot); err != nil {
		_ = enc.Close()
		if gzWriter != nil {
			_ = gzWriter.Close()
		}
		_ = tmpFile.Close()
		return "", 0, false, fmt.Errorf("failed to marshal snapshot: %w", err)
	}
	if err := enc.Close(); err != nil {
		if gzWriter != nil {
			_ = gzWriter.Close()
		}
		_ = tmpFile.Close()
		return "", 0, false, fmt.Errorf("failed to finalize snapshot encoding: %w", err)
	}
	if gzWriter != nil {
		if err := gzWriter.Close(); err != nil {
			_ = tmpFile.Close()
			return "", 0, false, fmt.Errorf("failed to finalize gzip stream: %w", err)
		}
	}
	if err := bw.Flush(); err != nil {
		_ = tmpFile.Close()
		return "", 0, false, fmt.Errorf("failed to flush snapshot: %w", err)
	}

	info, statErr := tmpFile.Stat()
	var writtenBytes int64
	if statErr == nil {
		writtenBytes = info.Size()
	}

	if err := tmpFile.Close(); err != nil {
		return "", 0, false, fmt.Errorf("failed to close snapshot file: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return "", 0, false, fmt.Errorf("failed to write snapshot: %w", err)
	}
	cleanupTmp = false

	return targetPath, writtenBytes, useGzip, nil
}

func (uc *SnapshotUseCase) Import(ctx context.Context, rawPath string) (*domain.AppProfile, error) {
	profile, _, err := uc.ImportWithProgress(ctx, rawPath, nil)
	return profile, err
}

func (uc *SnapshotUseCase) ImportWithProgress(ctx context.Context, rawPath string, progress SnapshotProgressFunc) (*domain.AppProfile, *SnapshotStats, error) {
	start := time.Now()
	targetPath, err := resolveSnapshotPathForRead(rawPath)
	if err != nil {
		return nil, nil, err
	}

	fileInfo := InspectSnapshotFile(targetPath)
	if fileInfo.Archive {
		return uc.importTarGzArchive(ctx, targetPath, fileInfo.Size, progress, start)
	}

	reportProgress(progress, SnapshotProgress{Stage: "Reading snapshot", Detail: filepath.Base(targetPath)})

	snapshot, compressed, fileBytes, err := decodeSnapshotFile(targetPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read snapshot: %w", err)
	}

	cfg := snapshot.Config
	if cfg == nil {
		cfg, err = uc.config.GetConfig()
		if err != nil {
			return nil, nil, err
		}
	}

	if snapshot.Version == 0 {
		snapshot.Version = 2
	}

	if err := uc.applySnapshot(ctx, cfg, snapshot, progress); err != nil {
		return nil, nil, err
	}

	if err := uc.config.SaveConfig(cfg); err != nil {
		return nil, nil, err
	}

	snapshot.Config = cfg
	stats := buildSnapshotStats(targetPath, fileBytes, compressed, snapshot, time.Since(start))
	reportProgress(progress, SnapshotProgress{Stage: "Done", Detail: filepath.Base(targetPath), Completed: 1, Total: 1})
	return snapshot, stats, nil
}

// exportTarGzArchive streams a snapshot into a compressed tar.gz archive:
// manifest.yaml (lightweight metadata, no base64) + s3/<bucket>/<key> raw binary blobs.
func (uc *SnapshotUseCase) exportTarGzArchive(
	ctx context.Context,
	targetPath string,
	cfg *domain.AWSConfig,
	opts SnapshotExportOptions,
	progress SnapshotProgressFunc,
	start time.Time,
) (*SnapshotStats, error) {
	// Collect structure & metadata (no S3 object bodies in YAML!).
	metaOpts := opts
	metaOpts.IncludeS3Content = false
	snapshot, err := uc.collectSnapshot(ctx, cfg, metaOpts, progress)
	if err != nil {
		return nil, err
	}
	snapshot.Version = 3

	type s3ExportItem struct {
		bucket string
		object domain.S3Object
		bIdx   int
		oIdx   int
	}
	var items []s3ExportItem
	if opts.IncludeS3 && opts.IncludeS3Content && len(snapshot.S3) > 0 {
		reportProgress(progress, SnapshotProgress{Stage: "Scanning S3", Detail: fmt.Sprintf("%d buckets", len(snapshot.S3))})
		bucketObjs := make([][]domain.S3Object, len(snapshot.S3))
		if err := runWorkerPool(ctx, len(snapshot.S3), snapshotConcurrency, func(ctx context.Context, i int) error {
			objs, listErr := uc.aws.ListS3Objects(ctx, cfg, snapshot.S3[i].Name, "")
			if listErr != nil {
				return listErr
			}
			bucketObjs[i] = objs
			return nil
		}); err != nil {
			return nil, err
		}

		for bi, objs := range bucketObjs {
			snapshot.S3[bi].Objects = make([]domain.S3ObjectSnapshot, len(objs))
			for oi, obj := range objs {
				snapshot.S3[bi].Objects[oi] = domain.S3ObjectSnapshot{
					Key:          obj.Key,
					Size:         obj.Size,
					LastModified: obj.LastModified,
				}
				items = append(items, s3ExportItem{bucket: snapshot.S3[bi].Name, object: obj, bIdx: bi, oIdx: oi})
			}
		}

		// Populate object ContentType + Metadata concurrently before writing manifest.yaml.
		if len(items) > 0 {
			_ = runWorkerPool(ctx, len(items), snapshotConcurrency, func(ctx context.Context, i int) error {
				it := items[i]
				ct, md, headErr := uc.aws.HeadS3Object(ctx, cfg, it.bucket, it.object.Key)
				if headErr == nil {
					snapshot.S3[it.bIdx].Objects[it.oIdx].ContentType = ct
					snapshot.S3[it.bIdx].Objects[it.oIdx].Metadata = md
				}
				return nil
			})
		}
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("cannot create snapshot folder: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, ".monostack-archive-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("failed to create temporary archive: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to secure temporary archive: %w", err)
	}

	bw := bufio.NewWriterSize(tmpFile, snapshotIOBufSize)
	gz, err := gzip.NewWriterLevel(bw, gzip.BestSpeed)
	if err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to initialize gzip writer: %w", err)
	}
	tw := tar.NewWriter(gz)

	// Entry 1: lightweight manifest.yaml
	var manifestBuf bytes.Buffer
	enc := yaml.NewEncoder(&manifestBuf)
	enc.SetIndent(2)
	if err := enc.Encode(snapshot); err != nil {
		_ = enc.Close()
		_ = tw.Close()
		_ = gz.Close()
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to encode archive manifest: %w", err)
	}
	_ = enc.Close()

	manifestBytes := manifestBuf.Bytes()
	if err := tw.WriteHeader(&tar.Header{
		Name:    snapshotManifestName,
		Mode:    0o600,
		Size:    int64(len(manifestBytes)),
		ModTime: time.Now(),
	}); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to write manifest header: %w", err)
	}
	if _, err := tw.Write(manifestBytes); err != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to write manifest body: %w", err)
	}

	// Entries 2..N: download S3 objects concurrently and stream raw bytes into the tar archive.
	if len(items) > 0 {
		var (
			tarMu     sync.Mutex
			completed atomic.Int64
		)
		err := runWorkerPool(ctx, len(items), snapshotConcurrency, func(ctx context.Context, i int) error {
			it := items[i]
			objTmp, err := os.CreateTemp("", "monostack-s3-arc-*")
			if err != nil {
				return err
			}
			objPath := objTmp.Name()
			_ = objTmp.Close()
			defer os.Remove(objPath)

			if err := uc.aws.DownloadS3Object(ctx, cfg, it.bucket, it.object.Key, objPath); err != nil {
				return fmt.Errorf("bucket %s object %s: %w", it.bucket, it.object.Key, err)
			}

			// #nosec G304 -- objPath is created by os.CreateTemp above.
			f, err := os.Open(objPath)
			if err != nil {
				return err
			}
			defer f.Close()

			st, err := f.Stat()
			if err != nil {
				return err
			}

			tarName := "s3/" + it.bucket + "/" + strings.TrimPrefix(it.object.Key, "/")
			tarMu.Lock()
			hdrErr := tw.WriteHeader(&tar.Header{
				Name:    tarName,
				Mode:    0o600,
				Size:    st.Size(),
				ModTime: time.Now(),
			})
			var copyErr error
			if hdrErr == nil {
				_, copyErr = io.Copy(tw, f)
			}
			tarMu.Unlock()

			if hdrErr != nil {
				return fmt.Errorf("failed to write archive header for %s: %w", tarName, hdrErr)
			}
			if copyErr != nil {
				return fmt.Errorf("failed to write archive body for %s: %w", tarName, copyErr)
			}

			done := int(completed.Add(1))
			reportProgress(progress, SnapshotProgress{
				Stage:     "Archiving S3",
				Detail:    fmt.Sprintf("%d/%d objects", done, len(items)),
				Completed: done,
				Total:     len(items),
			})
			return nil
		})
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = tmpFile.Close()
			return nil, err
		}
	}

	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to finalize tar archive: %w", err)
	}
	if err := gz.Close(); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to finalize gzip archive: %w", err)
	}
	if err := bw.Flush(); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to flush archive: %w", err)
	}

	var writtenBytes int64
	if st, statErr := tmpFile.Stat(); statErr == nil {
		writtenBytes = st.Size()
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("failed to close archive: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return nil, fmt.Errorf("failed to save archive: %w", err)
	}
	cleanupTmp = false

	stats := buildSnapshotStats(targetPath, writtenBytes, true, snapshot, time.Since(start))
	reportProgress(progress, SnapshotProgress{Stage: "Done", Detail: filepath.Base(targetPath), Completed: 1, Total: 1})
	return stats, nil
}

// importTarGzArchive restores a streaming .tar.gz snapshot archive without loading blobs into RAM.
func (uc *SnapshotUseCase) importTarGzArchive(
	ctx context.Context,
	targetPath string,
	fileBytes int64,
	progress SnapshotProgressFunc,
	start time.Time,
) (*domain.AppProfile, *SnapshotStats, error) {
	reportProgress(progress, SnapshotProgress{Stage: "Opening archive", Detail: filepath.Base(targetPath)})

	// #nosec G304 -- importing an explicit user-selected snapshot path is intended.
	f, err := os.Open(targetPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read snapshot: %w", err)
	}
	defer f.Close()

	br := bufio.NewReaderSize(f, snapshotIOBufSize)
	gz, err := gzip.NewReader(br)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decompress snapshot archive: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)

	// Read manifest.yaml first.
	var snapshot domain.AppProfile
	manifestFound := false
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nil, nil, fmt.Errorf("failed to read archive entry: %w", nextErr)
		}
		if hdr.Name == snapshotManifestName {
			if decErr := yaml.NewDecoder(tr).Decode(&snapshot); decErr != nil && !errors.Is(decErr, io.EOF) {
				return nil, nil, fmt.Errorf("failed to parse archive manifest: %w", decErr)
			}
			manifestFound = true
			break
		}
	}
	if !manifestFound {
		return nil, nil, fmt.Errorf("invalid snapshot archive: missing %s", snapshotManifestName)
	}

	cfg := snapshot.Config
	if cfg == nil {
		cfg, err = uc.config.GetConfig()
		if err != nil {
			return nil, nil, err
		}
	}
	if snapshot.Version == 0 {
		snapshot.Version = 3
	}

	// Build metadata lookup for S3 objects from manifest.
	metaIndex := make(map[string]map[string]string)
	totalObjects := 0
	for _, b := range snapshot.S3 {
		for _, o := range b.Objects {
			totalObjects++
			if len(o.Metadata) > 0 {
				metaIndex[b.Name+"/"+strings.TrimPrefix(o.Key, "/")] = o.Metadata
			}
		}
	}

	// Ensure S3 buckets exist before streaming object uploads.
	if len(snapshot.S3) > 0 {
		existingBuckets, listErr := uc.aws.ListS3Buckets(ctx, cfg)
		if listErr != nil {
			return nil, nil, listErr
		}
		existing := make(map[string]struct{}, len(existingBuckets))
		for _, b := range existingBuckets {
			existing[b.Name] = struct{}{}
		}
		for _, b := range snapshot.S3 {
			if _, ok := existing[b.Name]; !ok {
				if createErr := uc.aws.CreateS3Bucket(ctx, cfg, b.Name); createErr != nil {
					return nil, nil, createErr
				}
				existing[b.Name] = struct{}{}
			}
		}
	}

	// Restore SQS, SNS, and Secrets concurrently while streaming S3 objects from the tar archive.
	applyCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		nonS3Err error
		nonS3Wg  sync.WaitGroup
	)
	nonS3Snap := snapshot
	nonS3Snap.S3 = nil
	nonS3Wg.Add(1)
	go func() {
		defer nonS3Wg.Done()
		if err := uc.applySnapshot(applyCtx, cfg, &nonS3Snap, nil); err != nil {
			nonS3Err = err
			cancel()
		}
	}()

	// Stream s3/<bucket>/<key> entries with bounded concurrent uploads.
	sem := make(chan struct{}, snapshotConcurrency)
	var (
		uploadWg  sync.WaitGroup
		errMu     sync.Mutex
		uploadErr error
		uploaded  atomic.Int64
	)
	recordUploadErr := func(e error) {
		if e == nil {
			return
		}
		errMu.Lock()
		if uploadErr == nil {
			uploadErr = e
			cancel()
		}
		errMu.Unlock()
	}

	for {
		if applyCtx.Err() != nil {
			break
		}
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			recordUploadErr(fmt.Errorf("failed to read archive entry: %w", nextErr))
			break
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasPrefix(hdr.Name, "s3/") {
			continue
		}
		rest := strings.TrimPrefix(hdr.Name, "s3/")
		slash := strings.IndexByte(rest, '/')
		if slash <= 0 || slash >= len(rest)-1 {
			continue
		}
		bucket := rest[:slash]
		key := rest[slash+1:]

		tmpFile, tmpErr := os.CreateTemp("", "monostack-s3-imp-*")
		if tmpErr != nil {
			recordUploadErr(tmpErr)
			break
		}
		tmpPath := tmpFile.Name()
		if _, copyErr := io.Copy(tmpFile, tr); copyErr != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			recordUploadErr(fmt.Errorf("failed to extract %s/%s: %w", bucket, key, copyErr))
			break
		}
		if closeErr := tmpFile.Close(); closeErr != nil {
			_ = os.Remove(tmpPath)
			recordUploadErr(closeErr)
			break
		}

		sem <- struct{}{}
		uploadWg.Add(1)
		metadata := metaIndex[bucket+"/"+key]
		go func(b, k, p string, md map[string]string) {
			defer uploadWg.Done()
			defer func() { <-sem }()
			defer os.Remove(p)

			var upErr error
			if len(md) > 0 {
				upErr = uc.aws.UploadS3ObjectWithMetadata(applyCtx, cfg, b, k, p, md)
			} else {
				upErr = uc.aws.UploadS3Object(applyCtx, cfg, b, k, p)
			}
			if upErr != nil {
				recordUploadErr(upErr)
				return
			}
			done := int(uploaded.Add(1))
			if totalObjects > 0 {
				reportProgress(progress, SnapshotProgress{
					Stage:     "Restoring S3",
					Detail:    fmt.Sprintf("%d/%d objects", done, totalObjects),
					Completed: done,
					Total:     totalObjects,
				})
			}
		}(bucket, key, tmpPath, metadata)
	}

	uploadWg.Wait()
	nonS3Wg.Wait()

	if uploadErr != nil {
		return nil, nil, uploadErr
	}
	if nonS3Err != nil {
		return nil, nil, nonS3Err
	}

	if err := uc.config.SaveConfig(cfg); err != nil {
		return nil, nil, err
	}

	snapshot.Config = cfg
	stats := buildSnapshotStats(targetPath, fileBytes, true, &snapshot, time.Since(start))
	reportProgress(progress, SnapshotProgress{Stage: "Done", Detail: filepath.Base(targetPath), Completed: 1, Total: 1})
	return &snapshot, stats, nil
}

// decodeSnapshotFile streams a YAML or gzip-compressed YAML snapshot directly from disk
// without imposing an artificial file size cap.
func decodeSnapshotFile(targetPath string) (*domain.AppProfile, bool, int64, error) {
	// #nosec G304 -- importing an explicit user-selected snapshot path is intended.
	file, err := os.Open(targetPath)
	if err != nil {
		return nil, false, 0, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, false, 0, fmt.Errorf("failed to inspect snapshot: %w", err)
	}
	if info.IsDir() {
		return nil, false, 0, fmt.Errorf("snapshot path is a directory: %s", targetPath)
	}

	br := bufio.NewReaderSize(file, snapshotIOBufSize)
	var reader io.Reader = br
	compressed := false

	if magic, peekErr := br.Peek(2); peekErr == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		gzReader, gzErr := gzip.NewReader(br)
		if gzErr != nil {
			return nil, false, info.Size(), fmt.Errorf("failed to decompress snapshot: %w", gzErr)
		}
		defer gzReader.Close()
		reader = gzReader
		compressed = true
	}

	var snapshot domain.AppProfile
	dec := yaml.NewDecoder(reader)
	if err := dec.Decode(&snapshot); err != nil && !errors.Is(err, io.EOF) {
		return nil, compressed, info.Size(), fmt.Errorf("failed to parse snapshot: %w", err)
	}

	return &snapshot, compressed, info.Size(), nil
}

func redactedConfig(cfg *domain.AWSConfig) *domain.AWSConfig {
	if cfg == nil {
		return nil
	}
	cloned := *cfg
	cloned.AccessKeyID = ""
	cloned.SecretAccessKey = ""
	cloned.SessionToken = ""
	cloned.AccessKeyIDEnc = ""
	cloned.SecretAccessKeyEnc = ""
	cloned.SessionTokenEnc = ""
	cloned.PanelRatios = nil
	cloned.SnapshotPath = ""
	cloned.Profiles = nil
	return &cloned
}

func (uc *SnapshotUseCase) collectSnapshot(ctx context.Context, cfg *domain.AWSConfig, opts SnapshotExportOptions, progress SnapshotProgressFunc) (*domain.AppProfile, error) {
	snapshot := &domain.AppProfile{
		Version: 2,
		Config:  redactedConfig(cfg),
	}

	if opts.IncludeSNS {
		subs, err := uc.config.LoadSubscriptions()
		if err != nil {
			return nil, err
		}
		snapshot.Subscriptions = subs
	}

	reportProgress(progress, SnapshotProgress{Stage: "Collecting resources", Detail: "scanning services"})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
			cancel()
		}
		errMu.Unlock()
	}

	if opts.IncludeS3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s3Snaps, err := uc.collectS3Snapshot(ctx, cfg, opts.IncludeS3Content, progress)
			if err != nil {
				recordErr(err)
				return
			}
			snapshot.S3 = s3Snaps
		}()
	}

	if opts.IncludeSQS {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sqsSnaps, err := uc.collectSQSSnapshot(ctx, cfg)
			if err != nil {
				recordErr(err)
				return
			}
			snapshot.SQS = sqsSnaps
		}()
	}

	if opts.IncludeSNS {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snsSnaps, err := uc.collectSNSSnapshot(ctx, cfg)
			if err != nil {
				recordErr(err)
				return
			}
			snapshot.SNS = snsSnaps
		}()
	}

	if opts.IncludeSecrets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			secretSnaps, err := uc.collectSecretsSnapshot(ctx, cfg)
			if err != nil {
				recordErr(err)
				return
			}
			snapshot.Secrets = secretSnaps
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	return snapshot, nil
}

func (uc *SnapshotUseCase) collectS3Snapshot(ctx context.Context, cfg *domain.AWSConfig, includeContent bool, progress SnapshotProgressFunc) ([]domain.S3BucketSnapshot, error) {
	buckets, err := uc.aws.ListS3Buckets(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if len(buckets) == 0 {
		return nil, nil
	}

	if !includeContent {
		result := make([]domain.S3BucketSnapshot, len(buckets))
		for i, bucket := range buckets {
			result[i] = domain.S3BucketSnapshot{Name: bucket.Name}
		}
		return result, nil
	}

	// List all objects per bucket concurrently to know total object count for progress reporting.
	bucketObjects := make([][]domain.S3Object, len(buckets))
	if err := runWorkerPool(ctx, len(buckets), snapshotConcurrency, func(ctx context.Context, i int) error {
		objs, listErr := uc.aws.ListS3Objects(ctx, cfg, buckets[i].Name, "")
		if listErr != nil {
			return listErr
		}
		bucketObjects[i] = objs
		return nil
	}); err != nil {
		return nil, err
	}

	totalObjects := 0
	for _, objs := range bucketObjects {
		totalObjects += len(objs)
	}

	var completed atomic.Int64
	result := make([]domain.S3BucketSnapshot, len(buckets))
	for i, bucket := range buckets {
		bucketSnap, err := uc.collectS3BucketObjects(ctx, cfg, bucket.Name, bucketObjects[i], progress, &completed, totalObjects)
		if err != nil {
			return nil, err
		}
		result[i] = bucketSnap
	}

	return result, nil
}

func (uc *SnapshotUseCase) collectS3BucketObjects(
	ctx context.Context,
	cfg *domain.AWSConfig,
	bucketName string,
	objects []domain.S3Object,
	progress SnapshotProgressFunc,
	completed *atomic.Int64,
	totalObjects int,
) (domain.S3BucketSnapshot, error) {
	bucketSnapshot := domain.S3BucketSnapshot{
		Name:    bucketName,
		Objects: make([]domain.S3ObjectSnapshot, len(objects)),
	}
	if len(objects) == 0 {
		return bucketSnapshot, nil
	}

	err := runWorkerPool(ctx, len(objects), snapshotConcurrency, func(ctx context.Context, idx int) error {
		object := objects[idx]
		content, err := uc.downloadS3ObjectBytes(ctx, cfg, bucketName, object.Key)
		if err != nil {
			return fmt.Errorf("bucket %s object %s: %w", bucketName, object.Key, err)
		}

		contentType, metadata, _ := uc.aws.HeadS3Object(ctx, cfg, bucketName, object.Key)

		bucketSnapshot.Objects[idx] = domain.S3ObjectSnapshot{
			Key:           object.Key,
			Size:          object.Size,
			LastModified:  object.LastModified,
			ContentBase64: base64.StdEncoding.EncodeToString(content),
			ContentType:   contentType,
			Metadata:      metadata,
		}

		if completed != nil && totalObjects > 0 {
			done := int(completed.Add(1))
			reportProgress(progress, SnapshotProgress{
				Stage:     "Exporting S3",
				Detail:    fmt.Sprintf("%d/%d objects", done, totalObjects),
				Completed: done,
				Total:     totalObjects,
			})
		}
		return nil
	})
	if err != nil {
		return domain.S3BucketSnapshot{}, err
	}
	return bucketSnapshot, nil
}

func (uc *SnapshotUseCase) collectSQSSnapshot(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SQSQueueSnapshot, error) {
	queues, err := uc.aws.ListSQSQueues(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if len(queues) == 0 {
		return nil, nil
	}

	result := make([]domain.SQSQueueSnapshot, len(queues))
	err = runWorkerPool(ctx, len(queues), snapshotConcurrency, func(ctx context.Context, i int) error {
		queue := queues[i]
		attrs, attrErr := uc.aws.GetSQSQueueAttributes(ctx, cfg, queue.URL, []string{"All"})
		if attrErr != nil {
			attrs = map[string]string{}
		}
		result[i] = domain.SQSQueueSnapshot{
			Name:       queue.Name,
			URL:        queue.URL,
			ARN:        queue.ARN,
			Attributes: attrs,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (uc *SnapshotUseCase) collectSNSSnapshot(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SNSTopicSnapshot, error) {
	topics, err := uc.aws.ListSNSTopics(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if len(topics) == 0 {
		return nil, nil
	}

	result := make([]domain.SNSTopicSnapshot, len(topics))
	err = runWorkerPool(ctx, len(topics), snapshotConcurrency, func(ctx context.Context, i int) error {
		topic := topics[i]
		subs, subErr := uc.aws.ListSNSSubscriptions(ctx, cfg, topic.ARN)
		if subErr != nil {
			return subErr
		}
		result[i] = domain.SNSTopicSnapshot{
			Name:          topic.Name,
			ARN:           topic.ARN,
			Subscriptions: subs,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (uc *SnapshotUseCase) collectSecretsSnapshot(ctx context.Context, cfg *domain.AWSConfig) ([]domain.SecretSnapshot, error) {
	secrets, err := uc.aws.ListSecrets(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if len(secrets) == 0 {
		return nil, nil
	}

	result := make([]domain.SecretSnapshot, len(secrets))
	err = runWorkerPool(ctx, len(secrets), snapshotConcurrency, func(ctx context.Context, i int) error {
		secret := secrets[i]
		secretSnapshot := domain.SecretSnapshot{
			Name:        secret.Name,
			Description: secret.Description,
			KMSKeyID:    secret.KMSKeyID,
		}

		val, valErr := uc.aws.GetSecretValue(ctx, cfg, secret.ARN, "", "")
		if valErr == nil {
			secretSnapshot.SecretString = val.SecretString
			secretSnapshot.SecretBinaryB64 = val.SecretBinaryBase64
		}

		result[i] = secretSnapshot
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (uc *SnapshotUseCase) applySnapshot(ctx context.Context, cfg *domain.AWSConfig, snapshot *domain.AppProfile, progress SnapshotProgressFunc) error {
	totalOps := countSnapshotApplyOps(snapshot)
	var completedOps atomic.Int64

	bumpProgress := func(stage string) {
		if totalOps <= 0 {
			return
		}
		done := int(completedOps.Add(1))
		if done > totalOps {
			done = totalOps
		}
		reportProgress(progress, SnapshotProgress{
			Stage:     stage,
			Detail:    fmt.Sprintf("%d/%d items", done, totalOps),
			Completed: done,
			Total:     totalOps,
		})
	}

	applyCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
		queueMap map[string]domain.SQSQueueSnapshot
		topicMap map[string]string
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
			cancel()
		}
		errMu.Unlock()
	}

	// Phase 1: S3, SQS, SNS topics, and Secrets can be restored concurrently.
	wg.Add(4)
	go func() {
		defer wg.Done()
		if err := uc.applyS3Snapshot(applyCtx, cfg, snapshot.S3, func() { bumpProgress("Restoring S3") }); err != nil {
			recordErr(err)
		}
	}()
	go func() {
		defer wg.Done()
		qm, err := uc.applySQSSnapshot(applyCtx, cfg, snapshot.SQS, func() { bumpProgress("Restoring SQS") })
		if err != nil {
			recordErr(err)
			return
		}
		queueMap = qm
	}()
	go func() {
		defer wg.Done()
		tm, err := uc.applySNSTopics(applyCtx, cfg, snapshot.SNS, func() { bumpProgress("Restoring SNS") })
		if err != nil {
			recordErr(err)
			return
		}
		topicMap = tm
	}()
	go func() {
		defer wg.Done()
		if err := uc.applySecretsSnapshot(applyCtx, cfg, snapshot.Secrets, func() { bumpProgress("Restoring Secrets") }); err != nil {
			recordErr(err)
		}
	}()
	wg.Wait()

	if firstErr != nil {
		return firstErr
	}

	// Phase 2: SNS subscriptions depend on both SQS queues and SNS topics existing.
	existingSubs, _ := uc.aws.ListAllSNSSubscriptions(ctx, cfg)
	existingIndex := make(map[string]domain.SNSSubscription, len(existingSubs))
	for _, sub := range existingSubs {
		existingIndex[snsSubscriptionKey(sub.TopicARN, sub.Protocol, normalizeSubscriptionEndpoint(sub.Protocol, sub.Endpoint, queueMap))] = sub
	}

	createdIndex := make(map[string]string)
	for _, topicSnapshot := range snapshot.SNS {
		snapshotTopicARN := topicSnapshot.ARN
		sourceARN := topicMap[snapshotTopicARN]
		if sourceARN == "" {
			sourceARN = snapshotTopicARN
		}
		for _, sub := range topicSnapshot.Subscriptions {
			destEndpoint := normalizeSubscriptionEndpoint(sub.Protocol, sub.Endpoint, queueMap)
			actualKey := snsSubscriptionKey(sourceARN, sub.Protocol, destEndpoint)
			snapshotKey := snsSubscriptionKey(snapshotTopicARN, sub.Protocol, destEndpoint)
			if existing, ok := existingIndex[actualKey]; ok && existing.ARN != "" {
				createdIndex[snapshotKey] = existing.ARN
				bumpProgress("Restoring SNS routes")
				continue
			}

			created, err := uc.aws.CreateSNSSubscription(ctx, cfg, sourceARN, sub.Protocol, destEndpoint, sub.FilterPolicy, domain.NormalizeFilterScope(sub.FilterScope))
			if err != nil {
				return fmt.Errorf("failed to recreate subscription for %s: %w", sourceARN, err)
			}
			createdIndex[snapshotKey] = created.ARN
			bumpProgress("Restoring SNS routes")
		}
	}

	importedSubs := append([]domain.ManagedSubscription(nil), snapshot.Subscriptions...)
	for i := range importedSubs {
		normalizedDestination := normalizeManagedDestinationARN(importedSubs[i].DestinationARN, queueMap)
		key := managedSubscriptionKey(importedSubs[i].TopicARN, normalizedDestination, importedSubs[i].DestinationType, queueMap)
		if arn := createdIndex[key]; arn != "" {
			importedSubs[i].SubscriptionARN = arn
			continue
		}
		if existing, ok := existingIndex[snsSubscriptionKey(importedSubs[i].TopicARN, destinationTypeToProtocol(importedSubs[i].DestinationType), normalizeSubscriptionEndpoint(destinationTypeToProtocol(importedSubs[i].DestinationType), normalizedDestination, queueMap))]; ok {
			importedSubs[i].SubscriptionARN = existing.ARN
		}
	}

	if err := uc.config.SaveSubscriptions(importedSubs); err != nil {
		return err
	}

	return nil
}

func (uc *SnapshotUseCase) applyS3Snapshot(ctx context.Context, cfg *domain.AWSConfig, buckets []domain.S3BucketSnapshot, onItem func()) error {
	if len(buckets) == 0 {
		return nil
	}

	existingBuckets, err := uc.aws.ListS3Buckets(ctx, cfg)
	if err != nil {
		return err
	}
	existing := make(map[string]struct{}, len(existingBuckets))
	for _, bucket := range existingBuckets {
		existing[bucket.Name] = struct{}{}
	}

	// Ensure all buckets exist before uploading objects concurrently.
	for _, bucket := range buckets {
		if _, ok := existing[bucket.Name]; !ok {
			if err := uc.aws.CreateS3Bucket(ctx, cfg, bucket.Name); err != nil {
				return err
			}
			existing[bucket.Name] = struct{}{}
		}
		if onItem != nil {
			onItem()
		}
	}

	type uploadTask struct {
		bucket string
		object domain.S3ObjectSnapshot
	}
	var tasks []uploadTask
	for _, bucket := range buckets {
		for _, object := range bucket.Objects {
			tasks = append(tasks, uploadTask{bucket: bucket.Name, object: object})
		}
	}
	if len(tasks) == 0 {
		return nil
	}

	return runWorkerPool(ctx, len(tasks), snapshotConcurrency, func(ctx context.Context, i int) error {
		task := tasks[i]
		content, err := base64.StdEncoding.DecodeString(task.object.ContentBase64)
		if err != nil {
			return fmt.Errorf("bucket %s object %s: invalid base64: %w", task.bucket, task.object.Key, err)
		}

		tmpFile, err := os.CreateTemp("", "monostack-s3-*")
		if err != nil {
			return err
		}
		tmpPath := tmpFile.Name()
		defer os.Remove(tmpPath)

		if _, err := tmpFile.Write(content); err != nil {
			_ = tmpFile.Close()
			return err
		}
		if err := tmpFile.Close(); err != nil {
			return fmt.Errorf("failed to close temporary S3 object: %w", err)
		}

		if len(task.object.Metadata) > 0 {
			err = uc.aws.UploadS3ObjectWithMetadata(ctx, cfg, task.bucket, task.object.Key, tmpPath, task.object.Metadata)
		} else {
			err = uc.aws.UploadS3Object(ctx, cfg, task.bucket, task.object.Key, tmpPath)
		}
		if err != nil {
			return err
		}
		if onItem != nil {
			onItem()
		}
		return nil
	})
}

func (uc *SnapshotUseCase) applySecretsSnapshot(ctx context.Context, cfg *domain.AWSConfig, secrets []domain.SecretSnapshot, onItem func()) error {
	if len(secrets) == 0 {
		return nil
	}

	existingSecrets, err := uc.aws.ListSecrets(ctx, cfg)
	if err != nil {
		return err
	}

	existingByName := make(map[string]domain.Secret, len(existingSecrets))
	for _, s := range existingSecrets {
		existingByName[s.Name] = s
	}

	return runWorkerPool(ctx, len(secrets), snapshotConcurrency, func(ctx context.Context, i int) error {
		s := secrets[i]
		secretValue := s.SecretString
		if secretValue == "" && s.SecretBinaryB64 != "" {
			secretValue = s.SecretBinaryB64
		}
		if secretValue == "" {
			secretValue = "placeholder-value"
		}
		if existing, ok := existingByName[s.Name]; ok {
			targetID := existing.ARN
			if targetID == "" {
				targetID = s.Name
			}
			if _, err := uc.aws.UpdateSecretValue(ctx, cfg, targetID, secretValue, s.Description); err != nil {
				return fmt.Errorf("failed to update existing secret %q: %w", s.Name, err)
			}
		} else {
			if _, err := uc.aws.CreateSecret(ctx, cfg, s.Name, secretValue, s.Description); err != nil {
				return fmt.Errorf("failed to recreate secret %q: %w", s.Name, err)
			}
		}
		if onItem != nil {
			onItem()
		}
		return nil
	})
}

func (uc *SnapshotUseCase) applySQSSnapshot(ctx context.Context, cfg *domain.AWSConfig, queues []domain.SQSQueueSnapshot, onItem func()) (map[string]domain.SQSQueueSnapshot, error) {
	if len(queues) == 0 {
		return make(map[string]domain.SQSQueueSnapshot), nil
	}

	existingQueues, err := uc.aws.ListSQSQueues(ctx, cfg)
	if err != nil {
		return nil, err
	}

	existingByName := make(map[string]domain.SQSQueue, len(existingQueues))
	for _, queue := range existingQueues {
		existingByName[queue.Name] = queue
	}

	var mu sync.Mutex
	resolved := make(map[string]domain.SQSQueueSnapshot, len(queues))

	err = runWorkerPool(ctx, len(queues), snapshotConcurrency, func(ctx context.Context, i int) error {
		queue := queues[i]
		if existing, ok := existingByName[queue.Name]; ok {
			mu.Lock()
			resolved[queue.ARN] = domain.SQSQueueSnapshot{
				Name:       existing.Name,
				URL:        existing.URL,
				ARN:        existing.ARN,
				Attributes: queue.Attributes,
			}
			mu.Unlock()
			if writable := filterWritableSQSAttributes(queue.Attributes); len(writable) > 0 {
				if err := uc.aws.SetSQSQueueAttributes(ctx, cfg, existing.URL, writable); err != nil {
					return err
				}
			}
			if onItem != nil {
				onItem()
			}
			return nil
		}

		queueURL, err := uc.aws.CreateSQSQueue(ctx, cfg, queue.Name)
		if err != nil {
			return err
		}
		queueARN := queue.ARN
		if queueARN == "" {
			queueARN = domain.QueueARNFromURL(queueURL, cfg.Region)
		}
		mu.Lock()
		resolved[queueARN] = domain.SQSQueueSnapshot{
			Name:       queue.Name,
			URL:        queueURL,
			ARN:        queueARN,
			Attributes: queue.Attributes,
		}
		mu.Unlock()

		if writable := filterWritableSQSAttributes(queue.Attributes); len(writable) > 0 {
			if err := uc.aws.SetSQSQueueAttributes(ctx, cfg, queueURL, writable); err != nil {
				return err
			}
		}
		if onItem != nil {
			onItem()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return resolved, nil
}

func filterWritableSQSAttributes(attrs map[string]string) map[string]string {
	if len(attrs) == 0 {
		return nil
	}
	writableKeys := map[string]struct{}{
		"DelaySeconds":                  {},
		"MaximumMessageSize":            {},
		"MessageRetentionPeriod":        {},
		"Policy":                        {},
		"ReceiveMessageWaitTimeSeconds": {},
		"RedrivePolicy":                 {},
		"RedriveAllowPolicy":            {},
		"VisibilityTimeout":             {},
		"KmsMasterKeyId":                {},
		"KmsDataKeyReusePeriodSeconds":  {},
		"SqsManagedSseEnabled":          {},
		"ContentBasedDeduplication":     {},
		"DeduplicationScope":            {},
		"FifoThroughputLimit":           {},
	}
	filtered := make(map[string]string, len(attrs))
	for k, v := range attrs {
		if _, ok := writableKeys[k]; ok && v != "" {
			filtered[k] = v
		}
	}
	return filtered
}

func (uc *SnapshotUseCase) applySNSTopics(ctx context.Context, cfg *domain.AWSConfig, topics []domain.SNSTopicSnapshot, onItem func()) (map[string]string, error) {
	if len(topics) == 0 {
		return make(map[string]string), nil
	}

	existingTopics, err := uc.aws.ListSNSTopics(ctx, cfg)
	if err != nil {
		return nil, err
	}

	existingByName := make(map[string]domain.SNSTopic, len(existingTopics))
	for _, topic := range existingTopics {
		existingByName[topic.Name] = topic
	}

	var mu sync.Mutex
	resolved := make(map[string]string, len(topics))

	err = runWorkerPool(ctx, len(topics), snapshotConcurrency, func(ctx context.Context, i int) error {
		topic := topics[i]
		if existing, ok := existingByName[topic.Name]; ok {
			mu.Lock()
			resolved[topic.ARN] = existing.ARN
			mu.Unlock()
			if onItem != nil {
				onItem()
			}
			return nil
		}

		created, err := uc.aws.CreateSNSTopic(ctx, cfg, topic.Name)
		if err != nil {
			return err
		}
		mu.Lock()
		resolved[topic.ARN] = created.ARN
		mu.Unlock()
		if onItem != nil {
			onItem()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return resolved, nil
}

func (uc *SnapshotUseCase) downloadS3ObjectBytes(ctx context.Context, cfg *domain.AWSConfig, bucket, key string) ([]byte, error) {
	tmpFile, err := os.CreateTemp("", "monostack-s3-export-*")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("failed to close temporary S3 export: %w", err)
	}
	defer os.Remove(tmpPath)

	if err := uc.aws.DownloadS3Object(ctx, cfg, bucket, key, tmpPath); err != nil {
		return nil, err
	}
	// #nosec G304 -- tmpPath comes from os.CreateTemp above, not external input.
	return os.ReadFile(tmpPath)
}

func runWorkerPool(ctx context.Context, total int, workers int, fn func(ctx context.Context, idx int) error) error {
	if total <= 0 {
		return nil
	}
	if workers <= 0 {
		workers = 1
	}
	if workers > total {
		workers = total
	}
	if workers == 1 {
		for i := 0; i < total; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(ctx, i); err != nil {
				return err
			}
		}
		return nil
	}

	poolCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		nextIdx  atomic.Int64
		errMu    sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)

	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for {
				if poolCtx.Err() != nil {
					return
				}
				idx := int(nextIdx.Add(1) - 1)
				if idx >= total {
					return
				}
				if err := fn(poolCtx, idx); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					errMu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}

func reportProgress(fn SnapshotProgressFunc, p SnapshotProgress) {
	if fn != nil {
		fn(p)
	}
}

func countSnapshotApplyOps(snapshot *domain.AppProfile) int {
	if snapshot == nil {
		return 0
	}
	total := len(snapshot.S3) + len(snapshot.SQS) + len(snapshot.SNS) + len(snapshot.Secrets)
	for _, b := range snapshot.S3 {
		total += len(b.Objects)
	}
	for _, t := range snapshot.SNS {
		total += len(t.Subscriptions)
	}
	return total
}

func buildSnapshotStats(path string, bytes int64, compressed bool, snapshot *domain.AppProfile, duration time.Duration) *SnapshotStats {
	stats := &SnapshotStats{
		Path:       path,
		Bytes:      bytes,
		Compressed: compressed,
		Duration:   duration,
	}
	if snapshot == nil {
		return stats
	}
	stats.Buckets = len(snapshot.S3)
	for _, b := range snapshot.S3 {
		stats.Objects += len(b.Objects)
	}
	stats.Queues = len(snapshot.SQS)
	stats.Topics = len(snapshot.SNS)
	for _, t := range snapshot.SNS {
		stats.Subscriptions += len(t.Subscriptions)
	}
	if stats.Subscriptions == 0 {
		stats.Subscriptions = len(snapshot.Subscriptions)
	}
	stats.Secrets = len(snapshot.Secrets)
	return stats
}

func resolveSnapshotTarget(rawPath string, cfg *domain.AWSConfig) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" && cfg != nil {
		path = strings.TrimSpace(cfg.SnapshotPath)
	}
	if path == "" {
		path = defaultSnapshotPath()
	}

	return normalizeSnapshotPath(path), nil
}

func resolveSnapshotPathForRead(rawPath string) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", fmt.Errorf("snapshot path is required")
	}
	return normalizeSnapshotPath(path), nil
}

func defaultSnapshotPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".config", "monostack", snapshotFileName)
}

func DefaultSnapshotPath() string {
	return defaultSnapshotPath()
}

func normalizeSnapshotPath(path string) string {
	if strings.HasSuffix(path, string(os.PathSeparator)) {
		return filepath.Join(path, snapshotFileName)
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return filepath.Join(path, snapshotFileName)
	}
	lower := strings.ToLower(path)
	if filepath.Ext(path) == "" && !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") && !strings.HasSuffix(lower, ".gz") {
		return filepath.Join(path, snapshotFileName)
	}
	return path
}

func snsSubscriptionKey(topicARN, protocol, endpoint string) string {
	return domain.SNSSubscriptionKey(topicARN, protocol, endpoint)
}

func managedSubscriptionKey(topicARN, destinationARN, destinationType string, queueMap map[string]domain.SQSQueueSnapshot) string {
	return strings.Join([]string{topicARN, destinationTypeToProtocol(destinationType), normalizeSubscriptionEndpoint(destinationTypeToProtocol(destinationType), destinationARN, queueMap)}, "|")
}

func normalizeSubscriptionEndpoint(protocol, endpoint string, queueMap map[string]domain.SQSQueueSnapshot) string {
	endpoint = strings.TrimSpace(endpoint)
	if protocol == "sqs" {
		if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
			if arn := domain.QueueARNFromURL(endpoint, ""); arn != "" {
				return arn
			}
		}
		if queueMap != nil {
			if snapshot, ok := queueMap[endpoint]; ok && snapshot.ARN != "" {
				return snapshot.ARN
			}
			for _, snapshot := range queueMap {
				if snapshot.URL == endpoint && snapshot.ARN != "" {
					return snapshot.ARN
				}
			}
		}
	}
	return endpoint
}

func normalizeManagedDestinationARN(destinationARN string, queueMap map[string]domain.SQSQueueSnapshot) string {
	return normalizeSubscriptionEndpoint("sqs", destinationARN, queueMap)
}

func destinationTypeToProtocol(destinationType string) string {
	switch strings.ToLower(strings.TrimSpace(destinationType)) {
	case "sqs", "sns":
		return strings.ToLower(strings.TrimSpace(destinationType))
	default:
		return "sns"
	}
}
