package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"gopkg.in/yaml.v3"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

const transientMessageDuration = 3 * time.Second

func (m *Model) autoRefreshTickCmd() tea.Cmd {
	return tea.Tick(autoRefreshInterval, func(time.Time) tea.Msg {
		return autoRefreshTickMsg{}
	})
}

func (m *Model) serviceHealthRefreshTickCmd() tea.Cmd {
	return tea.Tick(serviceHealthRefreshInterval, func(time.Time) tea.Msg {
		return serviceHealthRefreshTickMsg{}
	})
}

func (m *Model) loadConfigCmd() tea.Cmd {
	return func() tea.Msg {
		cfg, err := m.configUseCase.GetConfig()
		if err != nil {
			return errMsg{Error: err}
		}
		return configLoadedMsg{Config: cfg}
	}
}

func (m *Model) saveConfigCmd(cfg *domain.AWSConfig) tea.Cmd {
	return func() tea.Msg {
		err := m.configUseCase.SaveConfig(cfg)
		if err != nil {
			return errMsg{Error: err}
		}
		return configSavedMsg{Config: cfg}
	}
}

func splitCSVList(value string) []string {
	var items []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			items = append(items, part)
		}
	}
	return items
}

func parseFilterInput(input string) (map[string][]string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, nil
	}
	var policy map[string][]string
	if err := json.Unmarshal([]byte(input), &policy); err == nil {
		return policy, nil
	}
	var rawPolicy map[string]interface{}
	if err := json.Unmarshal([]byte(input), &rawPolicy); err == nil {
		policy = make(map[string][]string)
		for k, v := range rawPolicy {
			switch val := v.(type) {
			case []interface{}:
				var strs []string
				for _, item := range val {
					strs = append(strs, fmt.Sprintf("%v", item))
				}
				policy[k] = strs
			case string:
				policy[k] = []string{val}
			default:
				policy[k] = []string{fmt.Sprintf("%v", val)}
			}
		}
		return policy, nil
	}
	if strings.Contains(input, "=") {
		policy = make(map[string][]string)
		pairs := strings.Split(input, "|")
		for _, pair := range pairs {
			kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
			if len(kv) == 2 {
				k := strings.TrimSpace(kv[0])
				vals := splitCSVList(kv[1])
				if k != "" && len(vals) > 0 {
					policy[k] = vals
				}
			}
		}
		if len(policy) > 0 {
			return policy, nil
		}
	}
	eventTypes := splitCSVList(input)
	if len(eventTypes) > 0 {
		return map[string][]string{"event_type": eventTypes}, nil
	}
	return nil, fmt.Errorf("invalid filter policy format")
}

func normalizeSubscriptionScopeWithDefault(scope, defaultScope string) (string, error) {
	defaultScope = strings.TrimSpace(defaultScope)
	if defaultScope == "" {
		defaultScope = domain.SubscriptionFilterScopeMessageBody
	}
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "":
		return domain.NormalizeFilterScopeStrict(defaultScope)
	case domain.SubscriptionFilterScopeMessageAttributes, domain.SubscriptionFilterScopeMessageBody:
		return domain.NormalizeFilterScopeStrict(scope)
	default:
		return "", fmt.Errorf("invalid filter_scope %q", scope)
	}
}

func snsSubscriptionKey(topicARN, protocol, endpoint string) string {
	return domain.SNSSubscriptionKey(topicARN, protocol, endpoint)
}

func managedSubscriptionKey(topicARN, destinationARN, destinationType string, queueMap map[string]string) string {
	return strings.Join([]string{topicARN, destinationType, normalizeSubscriptionEndpoint(destinationType, destinationARN, queueMap)}, "|")
}

func normalizeSubscriptionEndpoint(destinationType, endpoint string, queueMap map[string]string) string {
	endpoint = strings.TrimSpace(endpoint)
	if strings.EqualFold(strings.TrimSpace(destinationType), "sqs") {
		if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
			if arn := domain.QueueARNFromURL(endpoint, ""); arn != "" {
				return arn
			}
		}
		if queueMap != nil {
			if arn, ok := queueMap[endpoint]; ok && arn != "" {
				return arn
			}
			for _, arn := range queueMap {
				if arn == endpoint {
					return arn
				}
			}
		}
	}
	return endpoint
}

func topicScriptFileName(topicARN string) (string, error) {
	trimmed := strings.TrimSpace(topicARN)
	if trimmed == "" {
		return "", fmt.Errorf("topic arn is required")
	}
	safe := strings.NewReplacer(":", "_", "/", "_").Replace(trimmed)
	return safe + ".yaml", nil
}

func yamlScriptPathForTopic(topicARN string) (string, error) {
	fileName, err := topicScriptFileName(topicARN)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot find home dir: %w", err)
	}
	return filepath.Join(home, ".config", "monostack", "subscription_scripts", fileName), nil
}

func inferredQueueRefFromTopic(topicName string) string {
	trimmed := strings.TrimSpace(topicName)
	if trimmed == "" {
		return ""
	}
	if strings.HasSuffix(trimmed, "-sns") {
		return strings.TrimSuffix(trimmed, "-sns") + "-sqs"
	}
	return strings.TrimSuffix(trimmed, "-topics") + "-sqs"
}

func resolveYamlSubscriptionTopic(entryTopic, currentTopicARN string, topicMap map[string]string) (string, error) {
	currentTopicARN = strings.TrimSpace(currentTopicARN)
	if entryTopic != "" {
		srcARN, ok := topicMap[strings.TrimSpace(entryTopic)]
		if !ok {
			return "", fmt.Errorf("topic %q not found in LocalStack", entryTopic)
		}
		return srcARN, nil
	}
	if currentTopicARN == "" {
		return "", fmt.Errorf("topic is required when the subscription script is not tied to an active SNS topic")
	}
	return currentTopicARN, nil
}

func resolveYamlSubscriptionQueue(entryQueue, defaultQueue, inferredQueue string, queueMap map[string]string) (string, string, error) {
	queueRef := strings.TrimSpace(entryQueue)
	if queueRef == "" {
		queueRef = strings.TrimSpace(defaultQueue)
	}
	if queueRef == "" {
		queueRef = strings.TrimSpace(inferredQueue)
	}
	if queueRef == "" {
		return "", "", fmt.Errorf("queue is required (set queue, default_queue, or use a topic name that maps to a queue)")
	}
	if strings.HasPrefix(queueRef, "arn:aws:sqs:") {
		return queueRef, queueRef, nil
	}
	if endpoint, ok := queueMap[queueRef]; ok && endpoint != "" {
		return queueRef, endpoint, nil
	}
	return "", "", fmt.Errorf("queue %q not found in the loaded SQS queues", queueRef)
}

func (m *Model) logCaptureCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg {
		select {
		case text := <-m.logCh:
			return sdkLogMsg{Text: text}
		default:
			return logTickMsg{}
		}
	})
}

func clearStatusCmd(id int) tea.Cmd {
	return tea.Tick(transientMessageDuration, func(time.Time) tea.Msg {
		return clearStatusMsg{id: id}
	})
}

func (m *Model) logWarn(action, target string, err error) {
	if err == nil || m.logCh == nil {
		return
	}
	select {
	case m.logCh <- fmt.Sprintf("[%s@%s] %v", action, target, err):
	default:
	}
}

func (m *Model) setStatusMessage(message string) tea.Cmd {
	m.statusMsg = message
	m.errorMsg = ""
	m.statusMsgID++
	m.pushToast(message, ToastSuccess)
	if !m.toastTimerActive {
		m.toastTimerActive = true
		return tea.Batch(clearStatusCmd(m.statusMsgID), m.toastTickCmd())
	}
	return clearStatusCmd(m.statusMsgID)
}

func (m *Model) setErrorMessage(message string) tea.Cmd {
	m.errorMsg = message
	m.statusMsg = ""
	m.statusMsgID++
	m.pushToast(message, ToastError)
	if !m.toastTimerActive {
		m.toastTimerActive = true
		return tea.Batch(clearStatusCmd(m.statusMsgID), m.toastTickCmd())
	}
	return clearStatusCmd(m.statusMsgID)
}

func (m *Model) healthCheckCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if m.config == nil {
			return healthCheckMsg{OK: false, Err: "no configuration loaded"}
		}
		if err := m.awsUseCase.HealthCheck(ctx, m.config); err != nil {
			return healthCheckMsg{OK: false, Err: err.Error()}
		}
		return healthCheckMsg{OK: true}
	}
}

func (m *Model) healthCheckAllCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if m.config == nil {
			return healthCheckAllMsg{}
		}
		return healthCheckAllMsg{Health: m.awsUseCase.HealthCheckAll(ctx, m.config)}
	}
}

func (m *Model) refreshServiceHealthCmd() tea.Cmd {
	if m.config == nil || m.config.UseMock || m.healthCheckInFlight {
		return nil
	}
	m.healthCheckInFlight = true
	return m.healthCheckAllCmd()
}

func (m *Model) testConnectionCmd(cfg *domain.AWSConfig) tea.Cmd {
	if cfg == nil {
		return func() tea.Msg {
			return connectionTestResultMsg{Err: "no configuration loaded"}
		}
	}
	cfgCopy := *cfg
	return func() tea.Msg {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		provider := providerName(&cfgCopy)
		endpoint := strings.TrimSpace(cfgCopy.EndpointURL)
		if endpoint == "" {
			region := cfgCopy.Region
			if region == "" {
				region = "default region"
			}
			endpoint = "AWS (" + region + ")"
		}
		if cfgCopy.UseMock {
			return connectionTestResultMsg{
				Health:   domain.ServiceHealth{S3: true, SQS: true, SNS: true, Secrets: true},
				Latency:  time.Since(start),
				Provider: "Mock",
				Endpoint: "local mock",
			}
		}

		health := m.awsUseCase.HealthCheckAll(ctx, &cfgCopy)
		return connectionTestResultMsg{
			Health:   health,
			Latency:  time.Since(start),
			Provider: provider,
			Endpoint: endpoint,
		}
	}
}

func (m *Model) loadS3BucketsCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		buckets, err := m.awsUseCase.ListS3Buckets(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3BucketsLoadedMsg{Buckets: buckets}
	}
}

func (m *Model) loadS3BucketsBackgroundCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		buckets, err := m.awsUseCase.ListS3Buckets(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3BucketsLoadedMsg{Buckets: buckets, IsBackground: true}
	}
}

func (m *Model) loadS3ObjectsCmd(bucket string) tea.Cmd {
	return func() tea.Msg {
		prefix := m.currentPrefix
		cacheKey := s3CacheKey(bucket, prefix)
		if cached, ok := m.s3ObjectsCache[cacheKey]; ok {
			return s3ObjectsLoadedMsg{Bucket: bucket, Objects: cached}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		objects, err := m.awsUseCase.ListS3Objects(ctx, m.config, bucket, prefix)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3ObjectsLoadedMsg{Bucket: bucket, Objects: objects}
	}
}

func (m *Model) loadS3ObjectsBypassingCacheCmd(bucket string, isBackground bool) tea.Cmd {
	return func() tea.Msg {
		prefix := m.currentPrefix
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		objects, err := m.awsUseCase.ListS3Objects(ctx, m.config, bucket, prefix)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3ObjectsLoadedMsg{Bucket: bucket, Objects: objects, IsBackground: isBackground}
	}
}

func (m *Model) deleteS3ObjectCmd(bucket, key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteS3Object(ctx, m.config, bucket, key)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3ObjectDeletedMsg{Bucket: bucket, Key: key}
	}
}

func (m *Model) loadS3ObjectVersionsCmd(bucket, key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		versions, err := m.awsUseCase.ListS3ObjectVersions(ctx, m.config, bucket, key)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3VersionsLoadedMsg{Bucket: bucket, Key: key, Versions: versions}
	}
}

func (m *Model) deleteS3ObjectVersionCmd(bucket, key, versionID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteS3ObjectVersion(ctx, m.config, bucket, key, versionID)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3VersionDeletedMsg{Bucket: bucket, Key: key, VersionID: versionID}
	}
}

func (m *Model) deleteS3BucketCmd(bucket string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteS3Bucket(ctx, m.config, bucket)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3BucketDeletedMsg{Bucket: bucket}
	}
}

func (m *Model) createS3BucketCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.CreateS3Bucket(ctx, m.config, name)
		if err != nil {
			return errMsg{Error: err}
		}
		return s3BucketCreatedMsg{Bucket: name}
	}
}

func (m *Model) createS3FolderCmd(bucket, prefix string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if err := m.awsUseCase.CreateS3Folder(ctx, m.config, bucket, prefix); err != nil {
			return errMsg{Error: err}
		}
		key := strings.TrimSpace(prefix)
		if !strings.HasSuffix(key, "/") {
			key += "/"
		}
		return s3FolderCreatedMsg{Bucket: bucket, Key: key}
	}
}

func (m *Model) downloadS3ObjectCmd(bucket, key string) tea.Cmd {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	destDir := filepath.Join(home, "Downloads", "monostack")
	destPath := filepath.Join(destDir, filepath.Base(key))

	var totalSize int64
	for _, obj := range m.objects {
		if obj.Key == key {
			totalSize = obj.Size
			break
		}
	}

	opName := fmt.Sprintf("Downloading %s", filepath.Base(key))
	tracker := &progressTracker{
		operation: opName,
		total:     totalSize,
		destPath:  destPath,
	}
	m.progressTracker = tracker
	m.showProgress = true
	m.progress = newProgressBar(opName, m.width-4)
	cfg := m.config
	awsUC := m.awsUseCase

	return func() tea.Msg {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()

			err := awsUC.DownloadS3Object(ctx, cfg, bucket, key, destPath)

			tracker.mu.Lock()
			tracker.done = true
			if err != nil {
				tracker.result = errMsg{Error: err}
			} else {
				tracker.result = s3ObjectDownloadedMsg{DestPath: destPath}
			}
			tracker.mu.Unlock()
		}()

		return progressMsg{Operation: opName, Percent: 0}
	}
}

func (m *Model) uploadS3ObjectCmd(bucket, filePath, key string) tea.Cmd {
	expandedPath := expandPath(filePath)
	var totalSize int64
	if info, err := os.Stat(expandedPath); err == nil {
		totalSize = info.Size()
	}

	opName := fmt.Sprintf("Uploading %s", filepath.Base(filePath))
	tracker := &progressTracker{
		operation: opName,
		total:     totalSize,
		destPath:  expandedPath,
	}
	m.progressTracker = tracker
	m.showProgress = true
	m.progress = newProgressBar(opName, m.width-4)
	cfg := m.config
	awsUC := m.awsUseCase

	return func() tea.Msg {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()

			var err error
			if totalSize >= 5*1024*1024 {
				err = awsUC.UploadS3ObjectMultipart(ctx, cfg, bucket, key, expandedPath)
			} else {
				err = awsUC.UploadS3Object(ctx, cfg, bucket, key, expandedPath)
			}

			tracker.mu.Lock()
			tracker.done = true
			if err != nil {
				tracker.result = errMsg{Error: err}
			} else {
				tracker.result = s3ObjectUploadedMsg{Bucket: bucket, Key: key}
			}
			tracker.mu.Unlock()
		}()

		return progressMsg{Operation: opName, Percent: 0}
	}
}

func (m *Model) loadSQSQueuesCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		queues, err := m.awsUseCase.ListSQSQueues(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		allSubs, err := m.awsUseCase.ListAllSNSSubscriptions(ctx, m.config)
		if err != nil {
			m.logWarn("list", "subscriptions", err)
			allSubs = nil
		} else if allSubs == nil {
			allSubs = []domain.SNSSubscription{}
		}
		return sqsQueuesLoadedMsg{Queues: queues, AllSubscriptions: allSubs}
	}
}

func (m *Model) purgeSQSQueueCmd(queueURL string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err := m.awsUseCase.PurgeSQSQueue(ctx, m.config, queueURL)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsQueuePurgedMsg{QueueURL: queueURL}
	}
}

func (m *Model) redriveSQSQueueCmd(sourceURL, destURL, sourceName, destName string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		count, err := m.awsUseCase.RedriveSQSQueue(ctx, m.config, sourceURL, destURL, 100)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsQueueRedrivenMsg{Source: sourceName, Target: destName, Count: count}
	}
}

func (m *Model) purgeSQSQueuesCmd(queueURLs []string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := m.awsUseCase.PurgeSQSQueues(ctx, m.config, queueURLs); err != nil {
			return errMsg{Error: err}
		}
		return sqsQueuesPurgedMsg{Count: len(queueURLs)}
	}
}

func (m *Model) deleteSQSQueueCmd(queueURL, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteSQSQueue(ctx, m.config, queueURL)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsQueueDeletedMsg{QueueURL: queueURL, Name: name}
	}
}

func (m *Model) createSQSQueueCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_, err := m.awsUseCase.CreateSQSQueue(ctx, m.config, name)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsQueueCreatedMsg{Name: name}
	}
}

func (m *Model) peekSQSMessagesCmd(queueURL string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		messages, err := m.awsUseCase.ReceiveSQSMessages(ctx, m.config, queueURL, 5)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsMessagesLoadedMsg{QueueURL: queueURL, Messages: messages}
	}
}

func (m *Model) deleteSQSMessagesCmd(queueURL string, handles []string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if err := m.awsUseCase.DeleteSQSMessages(ctx, m.config, queueURL, handles); err != nil {
			return errMsg{Error: err}
		}
		return sqsMessagesDeletedMsg{QueueURL: queueURL, Count: len(handles)}
	}
}

func (m *Model) sendSQSMessageCmd(queueURL, body string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.SendSQSMessage(ctx, m.config, queueURL, body)
		if err != nil {
			return errMsg{Error: err}
		}
		return sqsMessageSentMsg{QueueURL: queueURL}
	}
}

func (m *Model) loadSNSTopicsCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		topics, err := m.awsUseCase.ListSNSTopics(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		allSubs, err := m.awsUseCase.ListAllSNSSubscriptions(ctx, m.config)
		if err != nil {
			m.logWarn("list", "all subscriptions", err)
			allSubs = nil
		} else if allSubs == nil {
			allSubs = []domain.SNSSubscription{}
		}
		return snsTopicsLoadedMsg{Topics: topics, AllSubscriptions: allSubs}
	}
}

func (m *Model) loadSecretsCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		secrets, err := m.awsUseCase.ListSecrets(ctx, m.config)
		if err != nil {
			return errMsg{Error: err}
		}
		return secretsLoadedMsg{Secrets: secrets}
	}
}

func (m *Model) loadSecretDetailsCmd(secretID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		secret, err := m.awsUseCase.DescribeSecret(ctx, m.config, secretID)
		if err != nil {
			return errMsg{Error: err}
		}
		versions, err := m.awsUseCase.ListSecretVersions(ctx, m.config, secretID)
		if err != nil {
			m.logWarn("list", "secret versions", err)
			versions = nil
		}
		value, err := m.awsUseCase.GetSecretValue(ctx, m.config, secretID, "", "AWSCURRENT")
		if err != nil {
			m.logWarn("get", "secret value", err)
			value = domain.SecretValue{}
		}
		return secretDetailsLoadedMsg{Secret: secret, Versions: versions, Value: value}
	}
}

func (m *Model) loadSecretVersionValueCmd(secretID, versionID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		value, err := m.awsUseCase.GetSecretValue(ctx, m.config, secretID, versionID, "")
		if err != nil {
			return errMsg{Error: err}
		}
		return secretVersionValueLoadedMsg{SecretID: secretID, VersionID: versionID, Value: value}
	}
}

func (m *Model) createSecretCmd(name, value, description string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		secret, err := m.awsUseCase.CreateSecret(ctx, m.config, name, value, description)
		if err != nil {
			return errMsg{Error: err}
		}
		return secretCreatedMsg{Secret: secret}
	}
}

func (m *Model) updateSecretValueCmd(secretID, value, description string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		secretValue, err := m.awsUseCase.UpdateSecretValue(ctx, m.config, secretID, value, description)
		if err != nil {
			return errMsg{Error: err}
		}
		return secretValueUpdatedMsg{SecretID: secretID, Value: secretValue}
	}
}

func (m Model) currentSecretVersionID() string {
	for _, version := range m.secretVersions {
		for _, stage := range version.Stages {
			if stage == "AWSCURRENT" {
				return version.VersionID
			}
		}
	}
	return ""
}

func (m *Model) promoteSecretVersionCmd(secretID, versionID string) tea.Cmd {
	currentVersionID := m.currentSecretVersionID()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		if err := m.awsUseCase.UpdateSecretVersionStage(ctx, m.config, secretID, "AWSCURRENT", versionID, currentVersionID); err != nil {
			return errMsg{Error: err}
		}
		return secretStageUpdatedMsg{SecretID: secretID, VersionID: versionID}
	}
}

func (m *Model) deleteSecretCmd(secretID, name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteSecret(ctx, m.config, secretID, 7, false)
		if err != nil {
			return errMsg{Error: err}
		}
		return secretDeletedMsg{SecretID: secretID, Name: name}
	}
}

func (m *Model) restoreSecretCmd(secretID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.RestoreSecret(ctx, m.config, secretID)
		if err != nil {
			return errMsg{Error: err}
		}
		return secretRestoredMsg{SecretID: secretID}
	}
}

func (m *Model) publishSNSMessageCmd(topicARN, body string, attrs map[string]string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.PublishSNSMessage(ctx, m.config, topicARN, body, "Published from Monostack TUI", attrs)
		if err != nil {
			return errMsg{Error: err}
		}
		return snsMessagePublishedMsg{TopicARN: topicARN}
	}
}

func (m *Model) createSNSTopicCmd(name string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		topic, err := m.awsUseCase.CreateSNSTopic(ctx, m.config, name)
		if err != nil {
			return errMsg{Error: err}
		}
		return snsTopicCreatedMsg{Topic: topic}
	}
}

func (m *Model) deleteSNSTopicCmd(topicARN string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteSNSTopic(ctx, m.config, topicARN)
		if err != nil {
			return errMsg{Error: err}
		}
		return snsTopicDeletedMsg{ARN: topicARN}
	}
}

func (m *Model) loadSNSSubscriptionsCmd(topicARN string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		outgoing, err := m.awsUseCase.ListSNSSubscriptions(ctx, m.config, topicARN)
		if err != nil {
			return errMsg{Error: err}
		}

		allSubs, err := m.awsUseCase.ListAllSNSSubscriptions(ctx, m.config)
		if err != nil {
			m.logWarn("list", "all subscriptions", err)
			return snsSubscriptionsLoadedMsg{Subscriptions: outgoing, IncomingSubscriptions: nil}
		}
		if allSubs == nil {
			allSubs = []domain.SNSSubscription{}
		}

		var incoming []domain.SNSSubscription
		for _, sub := range allSubs {
			if sub.Endpoint == topicARN && sub.TopicARN != topicARN {
				incoming = append(incoming, sub)
			}
		}

		return snsSubscriptionsLoadedMsg{Subscriptions: outgoing, IncomingSubscriptions: incoming, AllSubscriptions: allSubs}
	}
}

func (m *Model) loadManagedSubscriptionsCmd() tea.Cmd {
	return func() tea.Msg {
		subs, err := m.configUseCase.LoadSubscriptions()
		if err != nil {
			return errMsg{Error: err}
		}
		if subs == nil {
			subs = []domain.ManagedSubscription{}
		}

		needsCleanup := false
		for i := range subs {
			if subs[i].Name == "sqs-batch" || subs[i].Name == "batch" {
				if idx := strings.LastIndex(subs[i].TopicARN, ":"); idx >= 0 {
					subs[i].Name = subs[i].TopicARN[idx+1:]
					needsCleanup = true
				}
			}
		}
		if needsCleanup {
			_ = m.configUseCase.SaveSubscriptions(subs)
		}
		return managedSubscriptionsLoadedMsg{Subscriptions: subs}
	}
}

func (m *Model) deleteSNSSubscriptionCmd(subARN string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		err := m.awsUseCase.DeleteSNSSubscription(ctx, m.config, subARN)
		if err != nil {
			return errMsg{Error: err}
		}
		return snsSubscriptionDeletedMsg{ARN: subARN}
	}
}

func (m *Model) updateSNSSubscriptionCmd(subARN string, filterPolicy map[string][]string, filterScope string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		filterPayload := "{}"
		if len(filterPolicy) > 0 {
			fpJSON, err := json.Marshal(filterPolicy)
			if err != nil {
				return errMsg{Error: err}
			}
			filterPayload = string(fpJSON)
		}

		if err := m.awsUseCase.SetSNSSubscriptionAttributes(ctx, m.config, subARN, "FilterPolicy", filterPayload); err != nil {
			return errMsg{Error: err}
		}
		scopeValue := "MessageAttributes"
		if strings.EqualFold(strings.TrimSpace(filterScope), domain.SubscriptionFilterScopeMessageBody) {
			scopeValue = "MessageBody"
		}
		if err := m.awsUseCase.SetSNSSubscriptionAttributes(ctx, m.config, subARN, "FilterPolicyScope", scopeValue); err != nil {
			return errMsg{Error: err}
		}
		return snsSubscriptionUpdatedMsg{ARN: subARN}
	}
}

func (m *Model) importSubscriptionsYamlContentCmd(yamlContent string, currentTopicARN string, topics []domain.SNSTopic, queues []domain.SQSQueue) tea.Cmd {
	return func() tea.Msg {
		var script domain.SubscriptionScript
		if err := yaml.Unmarshal([]byte(yamlContent), &script); err != nil {
			return errMsg{Error: fmt.Errorf("failed to parse YAML: %w", err)}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		topicMap := make(map[string]string)
		for _, t := range topics {
			topicMap[t.Name] = t.ARN
		}
		queueMap := make(map[string]string)
		for _, q := range queues {
			queueMap[q.Name] = q.ARN
		}

		existingSubs, err := m.awsUseCase.ListAllSNSSubscriptions(ctx, m.config)
		if err != nil {
			return errMsg{Error: fmt.Errorf("failed to inspect existing subscriptions: %w", err)}
		}
		existingIndex := make(map[string]domain.SNSSubscription, len(existingSubs))
		for _, sub := range existingSubs {
			key := snsSubscriptionKey(sub.TopicARN, sub.Protocol, normalizeSubscriptionEndpoint(sub.Protocol, sub.Endpoint, queueMap))
			existingIndex[key] = sub
		}

		currentSubs, _ := m.configUseCase.LoadSubscriptions()
		managedByKey := make(map[string]int, len(currentSubs))
		for i, sub := range currentSubs {
			key := managedSubscriptionKey(sub.TopicARN, sub.DestinationARN, sub.DestinationType, queueMap)
			managedByKey[key] = i
		}

		var createdCount int
		var repairedCount int
		var unchangedCount int

		for _, entry := range script.Subscriptions {
			srcARN, err := resolveYamlSubscriptionTopic(entry.Topic, currentTopicARN, topicMap)
			if err != nil {
				return errMsg{Error: err}
			}
			srcTopicName := shortResourceName(srcARN)

			var filterPolicy map[string][]string
			if len(entry.EventType) > 0 {
				filterPolicy = map[string][]string{"event_type": entry.EventType}
			}
			normalizedScope, err := normalizeSubscriptionScopeWithDefault(entry.FilterScope, script.DefaultFilterScope)
			if err != nil {
				return errMsg{Error: fmt.Errorf("subscription %q: %w", entry.Name, err)}
			}

			_, endpoint, err := resolveYamlSubscriptionQueue(entry.Queue, script.DefaultQueue, inferredQueueRefFromTopic(srcTopicName), queueMap)
			if err != nil {
				return errMsg{Error: fmt.Errorf("subscription %q: %w", entry.Name, err)}
			}

			protocol := "sqs"
			key := snsSubscriptionKey(srcARN, protocol, endpoint)
			desiredManaged := domain.ManagedSubscription{
				Name:            entry.Name,
				TopicARN:        srcARN,
				DestinationARN:  endpoint,
				DestinationType: "sqs",
				EventTypes:      entry.EventType,
				FilterScope:     normalizedScope,
			}

			if existing, ok := existingIndex[key]; ok && existing.ARN != "" {
				routeRepaired := false
				if !filterPolicyEqual(existing.FilterPolicy, filterPolicy) {
					fpPayload := "{}"
					if len(filterPolicy) > 0 {
						fpJSON, marshalErr := json.Marshal(filterPolicy)
						if marshalErr != nil {
							return errMsg{Error: marshalErr}
						}
						fpPayload = string(fpJSON)
					}
					if err := m.awsUseCase.SetSNSSubscriptionAttributes(ctx, m.config, existing.ARN, "FilterPolicy", fpPayload); err != nil {
						return errMsg{Error: fmt.Errorf("failed to update filter policy for %s: %w", srcTopicName, err)}
					}
					routeRepaired = true
				}

				if !strings.EqualFold(existing.FilterScope, normalizedScope) {
					scopeValue := "MessageAttributes"
					if normalizedScope == domain.SubscriptionFilterScopeMessageBody {
						scopeValue = "MessageBody"
					}
					if err := m.awsUseCase.SetSNSSubscriptionAttributes(ctx, m.config, existing.ARN, "FilterPolicyScope", scopeValue); err != nil {
						return errMsg{Error: fmt.Errorf("failed to update filter scope for %s: %w", srcTopicName, err)}
					}
					routeRepaired = true
				}

				if routeRepaired {
					repairedCount++
				} else {
					unchangedCount++
				}
				desiredManaged.SubscriptionARN = existing.ARN
			} else {
				sub, err := m.awsUseCase.CreateSNSSubscription(ctx, m.config, srcARN, protocol, endpoint, filterPolicy, normalizedScope)
				if err != nil {
					return errMsg{Error: fmt.Errorf("failed to subscribe to %q: %w", srcTopicName, err)}
				}
				desiredManaged.SubscriptionARN = sub.ARN
				createdCount++
			}

			managedKey := managedSubscriptionKey(desiredManaged.TopicARN, desiredManaged.DestinationARN, desiredManaged.DestinationType, nil)
			if idx, ok := managedByKey[managedKey]; ok {
				currentSubs[idx] = desiredManaged
			} else {
				managedByKey[managedKey] = len(currentSubs)
				currentSubs = append(currentSubs, desiredManaged)
			}
		}

		_ = m.configUseCase.SaveSubscriptions(currentSubs)

		return snsYamlImportAppliedMsg{Created: createdCount, Repaired: repairedCount, Unchanged: unchangedCount}
	}
}

func filterPolicyEqual(a, b map[string][]string) bool {
	return reflect.DeepEqual(a, b)
}

func (m *Model) saveYamlScriptCmd(topicARN string, content string) tea.Cmd {
	return func() tea.Msg {
		path, err := yamlScriptPathForTopic(topicARN)
		if err != nil {
			return errMsg{Error: err}
		}
		if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
			return errMsg{Error: err}
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			return errMsg{Error: err}
		}
		return yamlScriptSavedMsg{TopicARN: topicARN}
	}
}

func (m *Model) loadYamlScriptCmd(topicARN string) tea.Cmd {
	return func() tea.Msg {
		path, err := yamlScriptPathForTopic(topicARN)
		if err != nil {
			return yamlScriptLoadedMsg{TopicARN: topicARN, Content: ""}
		}
		// #nosec G304 -- path is derived from sanitized topic ARN under Monostack config dir.
		data, err := os.ReadFile(path)
		if err != nil {
			return yamlScriptLoadedMsg{TopicARN: topicARN, Content: ""}
		}
		return yamlScriptLoadedMsg{TopicARN: topicARN, Content: string(data)}
	}
}

func (m *Model) exportProfileCmd(rawPath string, opts usecase.SnapshotExportOptions) tea.Cmd {
	snapUC := m.snapshotUseCase
	expanded := expandPath(rawPath)
	opName := "Exporting snapshot"
	tracker := &progressTracker{
		operation:     opName,
		indeterminate: true,
	}
	m.progressTracker = tracker
	m.showProgress = true
	m.progress = newProgressBar(opName, m.width-4)
	m.progress.indeterminate = true

	return func() tea.Msg {
		if snapUC == nil {
			tracker.mu.Lock()
			tracker.done = true
			tracker.result = errMsg{Error: fmt.Errorf("snapshot usecase is not configured")}
			tracker.mu.Unlock()
			return progressDoneMsg{Operation: opName, Result: tracker.result}
		}

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()

			stats, err := snapUC.ExportWithOptions(ctx, expanded, opts, func(p usecase.SnapshotProgress) {
				tracker.mu.Lock()
				if p.Detail != "" {
					tracker.operation = fmt.Sprintf("%s · %s", p.Stage, p.Detail)
				} else if p.Stage != "" {
					tracker.operation = p.Stage
				}
				if p.Total > 0 {
					tracker.total = int64(p.Total)
					tracker.current = int64(p.Completed)
					tracker.indeterminate = false
				} else {
					tracker.total = 0
					tracker.indeterminate = true
				}
				tracker.mu.Unlock()
			})

			tracker.mu.Lock()
			tracker.done = true
			if err != nil {
				tracker.result = errMsg{Error: err}
			} else {
				tracker.result = profileExportedMsg{Path: stats.Path, Stats: stats}
			}
			tracker.mu.Unlock()
		}()

		return progressMsg{Operation: opName, Percent: 0, Indeterminate: true}
	}
}

func (m *Model) importProfileCmd(rawPath string) tea.Cmd {
	snapUC := m.snapshotUseCase
	expanded := expandPath(rawPath)
	opName := "Loading snapshot"
	tracker := &progressTracker{
		operation:     opName,
		indeterminate: true,
	}
	m.progressTracker = tracker
	m.showProgress = true
	m.progress = newProgressBar(opName, m.width-4)
	m.progress.indeterminate = true

	return func() tea.Msg {
		if snapUC == nil {
			tracker.mu.Lock()
			tracker.done = true
			tracker.result = errMsg{Error: fmt.Errorf("snapshot usecase is not configured")}
			tracker.mu.Unlock()
			return progressDoneMsg{Operation: opName, Result: tracker.result}
		}

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()

			profile, stats, err := snapUC.ImportWithProgress(ctx, expanded, func(p usecase.SnapshotProgress) {
				tracker.mu.Lock()
				if p.Detail != "" {
					tracker.operation = fmt.Sprintf("%s · %s", p.Stage, p.Detail)
				} else if p.Stage != "" {
					tracker.operation = p.Stage
				}
				if p.Total > 0 {
					tracker.total = int64(p.Total)
					tracker.current = int64(p.Completed)
					tracker.indeterminate = false
				} else {
					tracker.total = 0
					tracker.indeterminate = true
				}
				tracker.mu.Unlock()
			})

			tracker.mu.Lock()
			tracker.done = true
			if err != nil {
				tracker.result = errMsg{Error: err}
			} else {
				tracker.result = profileImportedMsg{
					Config:    profile.Config,
					SubsCount: len(profile.Subscriptions),
					Path:      expanded,
					Stats:     stats,
				}
			}
			tracker.mu.Unlock()
		}()

		return progressMsg{Operation: opName, Percent: 0, Indeterminate: true}
	}
}

func (m *Model) autoRestoreLastSnapshotCmd() tea.Cmd {
	snapUC := m.snapshotUseCase
	rawPath := ""
	if m.config != nil {
		rawPath = m.config.SnapshotPath
	}
	return func() tea.Msg {
		if snapUC == nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		restoredPath, restored, err := snapUC.AutoRestoreIfClean(ctx, expandPath(rawPath))
		if err != nil || !restored {
			return nil
		}
		return autoSnapshotRestoredMsg{Path: restoredPath}
	}
}

func (m Model) canSingleExport() bool {
	if m.anyModalOpen() {
		return false
	}
	if m.activeTab == panelConfig {
		return false
	}
	if m.activeTab == panelSNS && m.snsSubFocus == focusSubs {
		return false
	}
	return true
}

func expandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func (m *Model) loadSnapshotDirCmd(rawDir string) tea.Cmd {
	return func() tea.Msg {
		dir := strings.TrimSpace(expandPath(rawDir))
		if dir == "" {
			if home, err := os.UserHomeDir(); err == nil && home != "" {
				dir = home
			} else {
				dir = "."
			}
		}

		// If the user passed a file path (e.g. ~/.config/monostack/monostack-snapshot.yaml), browse its parent dir.
		info, err := os.Stat(dir)
		if err != nil {
			parent := filepath.Dir(dir)
			if pInfo, pErr := os.Stat(parent); pErr == nil && pInfo.IsDir() {
				dir = parent
			} else if home, hErr := os.UserHomeDir(); hErr == nil && home != "" {
				dir = home
			}
		} else if !info.IsDir() {
			dir = filepath.Dir(dir)
		}

		if abs, absErr := filepath.Abs(dir); absErr == nil {
			dir = abs
		}

		dirEntries, readErr := os.ReadDir(dir)
		if readErr != nil {
			return snapshotDirLoadedMsg{Dir: dir, Err: readErr}
		}

		entries := []snapshotDirEntry{
			{Name: "Use this directory", Path: dir, IsUse: true},
		}

		parent := filepath.Dir(dir)
		if parent != dir {
			entries = append(entries, snapshotDirEntry{
				Name: ".. (parent folder)",
				Path: parent,
				IsUp: true,
			})
		}

		// Collect subdirectories (skip hidden folders except .config).
		var subdirs []snapshotDirEntry
		for _, de := range dirEntries {
			if !de.IsDir() {
				continue
			}
			name := de.Name()
			if strings.HasPrefix(name, ".") && name != ".config" {
				continue
			}
			subdirs = append(subdirs, snapshotDirEntry{
				Name: name + "/",
				Path: filepath.Join(dir, name),
			})
		}
		entries = append(entries, subdirs...)

		return snapshotDirLoadedMsg{Dir: dir, Entries: entries}
	}
}

func s3CacheKey(bucket, prefix string) string {
	return bucket + "|" + prefix
}

func (m *Model) clearS3BucketCache(bucket string) {
	if bucket == "" {
		clear(m.s3ObjectsCache)
		return
	}
	prefix := bucket + "|"
	for k := range m.s3ObjectsCache {
		if strings.HasPrefix(k, prefix) {
			delete(m.s3ObjectsCache, k)
		}
	}
}

func defaultS3ObjectKey(filePath string) string {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return ""
	}
	return path.Base(expandPath(trimmed))
}

func openURL(rawURL string) error {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("unsafe URL: only absolute http/https URLs are allowed")
	}

	switch runtime.GOOS {
	case "darwin":
		// #nosec G204 -- rawURL is validated as an absolute HTTP(S) URL above.
		return exec.Command("open", rawURL).Start()
	case "windows":
		// #nosec G204 -- rawURL is validated; rundll32 avoids cmd.exe parsing.
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start()
	default:
		// #nosec G204 -- rawURL is validated as an absolute HTTP(S) URL above.
		return exec.Command("xdg-open", rawURL).Start()
	}
}

func (m *Model) loadSQSQueueSubscriptionsCmd(queueURL string, queueARN string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		allSubs, err := m.awsUseCase.ListAllSNSSubscriptions(ctx, m.config)
		if err != nil {
			return errMsg{Error: fmt.Errorf("failed to list subscriptions: %w", err)}
		}

		var filtered []domain.SNSSubscription
		for _, sub := range allSubs {
			if sub.Endpoint == queueURL || sub.Endpoint == queueARN {
				filtered = append(filtered, sub)
			}
		}
		return sqsSubscriptionsLoadedMsg{Subscriptions: filtered}
	}
}

func (m *Model) batchSubscribeSQSCmd(topics []toggleOption, queueARN string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		var createdSubs []domain.SNSSubscription
		var managedSubs []domain.ManagedSubscription

		for _, t := range topics {
			sub, err := m.awsUseCase.CreateSNSSubscription(ctx, m.config, t.arn, "sqs", queueARN, nil, domain.SubscriptionFilterScopeMessageAttributes)
			if err != nil {
				return errMsg{Error: fmt.Errorf("failed to subscribe %s: %w", t.arn, err)}
			}
			createdSubs = append(createdSubs, sub)
			managedSubs = append(managedSubs, domain.ManagedSubscription{
				Name:            t.label,
				TopicARN:        t.arn,
				DestinationARN:  queueARN,
				DestinationType: "sqs",
				SubscriptionARN: sub.ARN,
			})
		}

		currentSubs, _ := m.configUseCase.LoadSubscriptions()
		currentSubs = append(currentSubs, managedSubs...)
		_ = m.configUseCase.SaveSubscriptions(currentSubs)

		return sqsBatchSubscriptionsCreatedMsg{Count: len(createdSubs)}
	}
}

func (m *Model) exportSingleResourceCmd(rawPath string) tea.Cmd {
	return func() tea.Msg {
		if m.snapshotUseCase == nil {
			return errMsg{Error: fmt.Errorf("snapshot usecase is not configured")}
		}

		if m.config == nil {
			return errMsg{Error: fmt.Errorf("no configuration loaded")}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		var snapshot *domain.AppProfile
		var err error

		switch m.activeTab {
		case panelS3:
			bucketName := m.selectedS3BucketName()
			if bucketName == "" {
				return errMsg{Error: fmt.Errorf("no bucket selected")}
			}
			snapshot, err = m.snapshotUseCase.ExportS3Bucket(ctx, m.config, bucketName)
		case panelSQS:
			queueName := ""
			queues := m.filteredQueues()
			if m.selectedQueueIndex < len(queues) {
				queueName = queues[m.selectedQueueIndex].Name
			}
			if queueName == "" {
				return errMsg{Error: fmt.Errorf("no queue selected")}
			}
			snapshot, err = m.snapshotUseCase.ExportSQSQueue(ctx, m.config, queueName)
		case panelSNS:
			topicARN := ""
			topics := m.filteredTopics()
			if m.selectedTopicIndex < len(topics) {
				topicARN = topics[m.selectedTopicIndex].ARN
			}
			if topicARN == "" {
				return errMsg{Error: fmt.Errorf("no topic selected")}
			}
			snapshot, err = m.snapshotUseCase.ExportSNSTopic(ctx, m.config, topicARN)
		case panelSecrets:
			secretID := ""
			secrets := m.filteredSecrets()
			if m.selectedSecretIndex < len(secrets) {
				secretID = secrets[m.selectedSecretIndex].ARN
			}
			if secretID == "" {
				return errMsg{Error: fmt.Errorf("no secret selected")}
			}
			snapshot, err = m.snapshotUseCase.ExportSecret(ctx, m.config, secretID)
		default:
			return errMsg{Error: fmt.Errorf("single export is not supported in this panel")}
		}

		if err != nil {
			return errMsg{Error: err}
		}

		path, err := m.snapshotUseCase.ExportSingleResourceToPath(ctx, expandPath(rawPath), m.config, snapshot)
		if err != nil {
			return errMsg{Error: err}
		}

		return singleResourceExportedMsg{Path: path}
	}
}

func (m *Model) listProfilesCmd() tea.Cmd {
	return func() tea.Msg {
		profiles, err := m.configUseCase.ListProfiles()
		if err != nil {
			return errMsg{Error: err}
		}
		return profilesLoadedMsg{Profiles: profiles}
	}
}

func (m *Model) switchProfileCmd(name string) tea.Cmd {
	return func() tea.Msg {
		err := m.configUseCase.SwitchProfile(name)
		if err != nil {
			return errMsg{Error: err}
		}
		cfg, loadErr := m.configUseCase.GetConfig()
		if loadErr != nil {
			return errMsg{Error: loadErr}
		}
		return profileSwitchedMsg{Name: name, Config: cfg}
	}
}

func (m *Model) saveProfileCmd(name string, cfg *domain.AWSConfig) tea.Cmd {
	return func() tea.Msg {
		err := m.configUseCase.SaveProfile(name, cfg)
		if err != nil {
			return errMsg{Error: err}
		}
		loaded, loadErr := m.configUseCase.GetConfig()
		if loadErr != nil {
			return errMsg{Error: loadErr}
		}
		return profileSavedMsg{Name: name, Config: loaded}
	}
}

func (m *Model) deleteProfileCmd(name string) tea.Cmd {
	return func() tea.Msg {
		err := m.configUseCase.DeleteProfile(name)
		if err != nil {
			return errMsg{Error: err}
		}
		cfg, loadErr := m.configUseCase.GetConfig()
		if loadErr != nil {
			return errMsg{Error: loadErr}
		}
		return profileDeletedMsg{Name: name, Config: cfg}
	}
}

func (m *Model) toggleMultiSelectCmd() tea.Cmd {
	m.toggleMultiSelect()
	if m.multiSelectActive {
		count := m.multiSelectCountForPanel()
		return m.pushToastCmd(fmt.Sprintf("Multi-select: %d item(s) selected (d=delete, esc=clear)", count), ToastInfo)
	}
	return m.pushToastCmd("Multi-select cleared", ToastInfo)
}

func (m *Model) pushToastCmd(message string, t ToastType) tea.Cmd {
	m.pushToast(message, t)
	if !m.toastTimerActive {
		m.toastTimerActive = true
		return m.toastTickCmd()
	}
	return nil
}

func (m *Model) executeMultiDeleteCmd() tea.Cmd {
	m.showMultiDeleteConfirm = false
	m.loading = true
	kind := m.multiDeleteKind
	cfg := m.config
	awsUC := m.awsUseCase

	// Snapshot targets on the main event loop to avoid data races with the background command.
	type deleteTarget struct {
		id    string
		label string
	}
	var targets []deleteTarget
	bucket := m.selectedS3BucketName()

	switch kind {
	case multiDelS3Buckets:
		buckets := m.filteredBuckets()
		for idx := range m.s3MultiSelected {
			if idx >= 0 && idx < len(buckets) {
				targets = append(targets, deleteTarget{id: buckets[idx].Name, label: buckets[idx].Name})
			}
		}
	case multiDelS3Objects:
		objects := m.filteredObjects()
		for idx := range m.s3ObjectsMultiSelected {
			if idx >= 0 && idx < len(objects) {
				targets = append(targets, deleteTarget{id: objects[idx].Key, label: bucket + "/" + objects[idx].Key})
			}
		}
	case multiDelSQSQueues:
		queues := m.filteredQueues()
		for idx := range m.sqsMultiSelected {
			if idx >= 0 && idx < len(queues) {
				targets = append(targets, deleteTarget{id: queues[idx].URL, label: queues[idx].Name})
			}
		}
	case multiDelSNSTopics:
		topics := m.filteredTopics()
		for idx := range m.snsMultiSelected {
			if idx >= 0 && idx < len(topics) {
				targets = append(targets, deleteTarget{id: topics[idx].ARN, label: topics[idx].Name})
			}
		}
	case multiDelSecrets:
		secrets := m.filteredSecrets()
		for idx := range m.secretsMultiSelected {
			if idx >= 0 && idx < len(secrets) {
				targets = append(targets, deleteTarget{id: secrets[idx].ARN, label: secrets[idx].Name})
			}
		}
	}

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		var deleted, failed int
		var logs []CommandLogEntry

		for _, target := range targets {
			var err error
			switch kind {
			case multiDelS3Buckets:
				err = awsUC.DeleteS3Bucket(ctx, cfg, target.id)
			case multiDelS3Objects:
				err = awsUC.DeleteS3Object(ctx, cfg, bucket, target.id)
			case multiDelSQSQueues:
				err = awsUC.DeleteSQSQueue(ctx, cfg, target.id)
			case multiDelSNSTopics:
				err = awsUC.DeleteSNSTopic(ctx, cfg, target.id)
			case multiDelSecrets:
				err = awsUC.DeleteSecret(ctx, cfg, target.id, 7, false)
			}

			if err != nil {
				failed++
				logs = append(logs, CommandLogEntry{Time: time.Now(), Action: "batch delete", Target: target.label, Output: "failed", Error: err})
			} else {
				deleted++
				logs = append(logs, CommandLogEntry{Time: time.Now(), Action: "batch delete", Target: target.label, Output: "deleted"})
			}
		}

		return multiDeleteCompletedMsg{
			Kind:    kind,
			Bucket:  bucket,
			Deleted: deleted,
			Failed:  failed,
			Logs:    logs,
		}
	}
}
