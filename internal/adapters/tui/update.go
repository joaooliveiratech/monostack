package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.refreshLogViewport()
		m.configureSecretsLayout()
		m.syncSettingsInputWidth()
		if m.showInspectionModal {
			m.configureInspectionViewport()
		}
		if m.showHelpModal {
			m.refreshHelpViewport()
		}
		return m, nil

	case splashTickMsg:
		if m.showSplash {
			m.splashFrame++
			m.maybeHideSplash()
			if m.showSplash {
				return m, m.splashTickCmd()
			}
		}
		return m, nil

	case autoRefreshTickMsg:
		if m.showSplash || m.loading || m.config == nil || m.anyModalOpen() {
			return m, m.autoRefreshTickCmd()
		}
		var refreshCmd tea.Cmd
		switch m.activeTab {
		case panelS3:
			if len(m.buckets) > 0 {
				bucket := m.selectedS3BucketName()
				if bucket != "" {
					refreshCmd = tea.Batch(m.loadS3BucketsBackgroundCmd(), m.loadS3ObjectsBypassingCacheCmd(bucket, true))
				} else {
					refreshCmd = m.loadS3BucketsBackgroundCmd()
				}
			} else {
				refreshCmd = m.loadS3BucketsCmd()
			}
		case panelSQS:
			refreshCmd = m.loadSQSQueuesCmd()
		case panelSNS:
			refreshCmd = m.loadSNSTopicsCmd()
		}
		return m, tea.Batch(refreshCmd, m.autoRefreshTickCmd())

	case serviceHealthRefreshTickMsg:
		refreshCmd := m.refreshServiceHealthCmd()
		return m, tea.Batch(refreshCmd, m.serviceHealthRefreshTickCmd())

	case configLoadedMsg:
		m.config = msg.Config
		m.loading = false
		m.leftPanelRatio = msg.Config.LeftPanelRatio
		if msg.Config.Theme != "" {
			m.ApplyTheme(Theme(msg.Config.Theme))
		}
		m.syncSettingsInputsFromConfig()
		m.ensureActiveTabVisible()
		m.appendCommandLog("config", msg.Config.ServiceName, "configuration loaded", nil)
		if !msg.Config.UseMock {
			return m, m.healthCheckCmd()
		}
		return m, m.finishConfigLoad()

	case healthCheckMsg:
		if !msg.OK {
			target := "AWS"
			if m.config != nil {
				if ep := strings.TrimSpace(m.config.EndpointURL); ep != "" {
					target = ep
				} else if m.config.Region != "" {
					target = fmt.Sprintf("AWS (%s)", m.config.Region)
				}
			}
			m.showSplash = false
			m.loading = false
			m.appendCommandLog("health", target, "connection failed", errors.New(msg.Err))
			return m, m.setErrorMessage(fmt.Sprintf("Cannot reach %s — press [5] for Settings", target))
		}
		return m, m.finishConfigLoad()

	case healthCheckAllMsg:
		m.healthCheckInFlight = false
		m.healthChecked = true
		m.serviceHealth = msg.Health
		return m, nil

	case connectionTestResultMsg:
		m.loading = false
		m.healthCheckInFlight = false
		m.lastConnTestLatency = msg.Latency
		m.lastConnTestAt = time.Now()
		m.lastConnTestErr = msg.Err
		if msg.Err != "" {
			m.appendCommandLog("test connection", msg.Endpoint, "failed", errors.New(msg.Err))
			return m, m.setErrorMessage("Connection test failed: " + msg.Err)
		}
		m.healthChecked = true
		m.serviceHealth = msg.Health
		upCount, totalCount := countHealthyEnabledServices(m.config, msg.Health)
		summary := fmt.Sprintf("%s (%s): %d/%d services ready (%dms)", msg.Provider, msg.Endpoint, upCount, totalCount, msg.Latency.Milliseconds())
		m.appendCommandLog("test connection", msg.Endpoint, summary, nil)
		if upCount == totalCount && totalCount > 0 {
			return m, m.setStatusMessage("✓ " + summary)
		}
		if upCount > 0 {
			return m, m.setStatusMessage("⚠ " + summary)
		}
		return m, m.setErrorMessage("✗ " + summary)

	case multiDeleteCompletedMsg:
		m.loading = false
		for _, entry := range msg.Logs {
			m.appendCommandLog(entry.Action, entry.Target, entry.Output, entry.Error)
		}
		m.clearMultiSelect()

		var reloadCmd tea.Cmd
		var noun string
		switch msg.Kind {
		case multiDelS3Buckets:
			noun = "bucket(s)"
			m.buckets = nil
			m.selectedBucketIndex = 0
			m.s3Focus = focusBuckets
			m.clearS3BucketCache("")
			reloadCmd = m.loadS3BucketsCmd()
		case multiDelS3Objects:
			noun = "object(s)"
			m.clearS3BucketCache(msg.Bucket)
			m.s3ObjectsLoadedFor = ""
			if msg.Bucket != "" {
				reloadCmd = m.loadS3ObjectsCmd(msg.Bucket)
			}
		case multiDelSQSQueues:
			noun = "queue(s)"
			reloadCmd = m.loadSQSQueuesCmd()
		case multiDelSNSTopics:
			noun = "topic(s)"
			reloadCmd = m.loadSNSTopicsCmd()
		case multiDelSecrets:
			noun = "secret(s)"
			reloadCmd = m.loadSecretsCmd()
		}

		var statusCmd tea.Cmd
		if msg.Failed > 0 {
			statusCmd = m.setErrorMessage(fmt.Sprintf("Deleted %d %s, %d failed (press [o] for logs)", msg.Deleted, noun, msg.Failed))
		} else {
			statusCmd = m.setStatusMessage(fmt.Sprintf("Deleted %d %s", msg.Deleted, noun))
		}
		return m, tea.Batch(reloadCmd, statusCmd)

	case configSavedMsg:
		m.config = msg.Config
		m.leftPanelRatio = msg.Config.LeftPanelRatio
		m.loading = false
		m.syncSettingsInputsFromConfig()
		if msg.Config.Theme != "" {
			m.ApplyTheme(Theme(msg.Config.Theme))
		}
		m.appendCommandLog("config", msg.Config.ServiceName, "configuration saved", nil)
		m.ensureActiveTabVisible()
		cmds = []tea.Cmd{m.setStatusMessage("Configuration saved successfully!")}
		m.serviceHealth = domain.ServiceHealth{}
		m.healthChecked = false
		if healthCmd := m.refreshServiceHealthCmd(); healthCmd != nil {
			cmds = append(cmds, healthCmd)
		}
		if reload := m.reloadTabCmd(); reload != nil {
			cmds = append(cmds, reload)
		}
		return m, tea.Batch(cmds...)

	case s3BucketsLoadedMsg:
		m.buckets = msg.Buckets
		if !msg.IsBackground {
			m.loading = false
		}
		m.errorMsg = ""
		m.markSplashReady()
		m.appendCommandLog("list", "buckets", fmt.Sprintf("%d buckets loaded", len(msg.Buckets)), nil)
		if !msg.IsBackground && len(m.buckets) > 0 && m.selectedBucketIndex < len(m.buckets) {
			bucket := m.buckets[m.selectedBucketIndex].Name
			return m, m.loadS3ObjectsCmd(bucket)
		}
		return m, nil

	case s3ObjectsLoadedMsg:
		var previousKey string
		if len(m.objects) > 0 && m.selectedObjectIndex >= 0 && m.selectedObjectIndex < len(m.objects) {
			previousKey = m.objects[m.selectedObjectIndex].Key
		}

		cacheKey := s3CacheKey(msg.Bucket, m.currentPrefix)
		m.s3ObjectsCache[cacheKey] = msg.Objects
		m.s3ObjectsLoadedFor = msg.Bucket
		m.objects = msg.Objects
		sortS3Objects(m.objects, m.s3PanelState.sort.Field(), m.s3PanelState.sort.Ascending())

		if previousKey != "" {
			found := false
			for i, obj := range m.objects {
				if obj.Key == previousKey {
					m.selectedObjectIndex = i
					found = true
					break
				}
			}
			if !found {
				if m.selectedObjectIndex >= len(m.objects) {
					if len(m.objects) > 0 {
						m.selectedObjectIndex = len(m.objects) - 1
					} else {
						m.selectedObjectIndex = 0
					}
				}
			}
		} else {
			m.selectedObjectIndex = 0
		}

		if !msg.IsBackground {
			m.loading = false
			m.appendCommandLog("list", msg.Bucket+"/"+m.currentPrefix, fmt.Sprintf("%d objects", len(msg.Objects)), nil)
		}
		m.errorMsg = ""
		return m, nil

	case s3ObjectDeletedMsg:
		m.loading = false
		m.clearS3BucketCache(msg.Bucket)
		m.appendCommandLog("delete", msg.Bucket+"/"+msg.Key, "object deleted", nil)
		if m.s3ObjectsLoadedFor == msg.Bucket {
			m.s3ObjectsLoadedFor = ""
		}
		if m.selectedBucketIndex < len(m.buckets) {
			bucket := m.buckets[m.selectedBucketIndex].Name
			return m, tea.Batch(m.setStatusMessage("Object deleted successfully!"), m.loadS3ObjectsCmd(bucket))
		}
		return m, m.setStatusMessage("Object deleted successfully!")

	case s3BucketDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete bucket", msg.Bucket, "bucket deleted", nil)
		m.clearS3BucketCache(msg.Bucket)
		m.s3ObjectsLoadedFor = ""
		m.currentPrefix = ""
		m.prefixStack = nil
		m.buckets = nil
		m.selectedBucketIndex = 0
		m.selectedObjectIndex = 0
		m.s3Focus = focusBuckets
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Bucket \"%s\" deleted successfully!", msg.Bucket)), m.loadS3BucketsCmd())

	case s3BucketCreatedMsg:
		m.loading = false
		m.appendCommandLog("create bucket", msg.Bucket, "bucket created", nil)
		m.buckets = nil
		m.selectedBucketIndex = 0
		m.selectedObjectIndex = 0
		m.currentPrefix = ""
		m.prefixStack = nil
		m.s3Focus = focusBuckets
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Bucket \"%s\" created successfully!", msg.Bucket)), m.loadS3BucketsCmd())

	case s3FolderCreatedMsg:
		m.loading = false
		m.appendCommandLog("create folder", msg.Bucket+"/"+msg.Key, "folder created", nil)
		m.clearS3BucketCache(msg.Bucket)
		m.s3ObjectsLoadedFor = ""
		if msg.Bucket != "" {
			return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Folder \"%s\" created successfully!", msg.Key)), m.loadS3ObjectsCmd(msg.Bucket))
		}
		return m, m.setStatusMessage(fmt.Sprintf("Folder \"%s\" created successfully!", msg.Key))

	case progressMsg:
		barWidth := min(m.width-10, 72)
		if barWidth < 24 {
			barWidth = 24
		}
		m.progress = newProgressBar(msg.Operation, barWidth)
		m.progress.percent = msg.Percent
		m.progress.indeterminate = msg.Indeterminate
		m.progress.tick = msg.Tick
		if !msg.Indeterminate && msg.Percent >= 100 {
			m.showProgress = false
			m.progressTracker = nil
			return m, nil
		}
		return m, m.progressTickCmd()

	case progressDoneMsg:
		m.showProgress = false
		m.progressTracker = nil
		result := msg.Result
		return m, func() tea.Msg { return result }

	case s3ObjectDownloadedMsg:
		m.loading = false
		m.appendCommandLog("download object", msg.DestPath, "object downloaded", nil)
		return m, m.setStatusMessage("File downloaded to: " + msg.DestPath)

	case s3ObjectUploadedMsg:
		m.loading = false
		m.appendCommandLog("upload object", msg.Bucket+"/"+msg.Key, "object uploaded", nil)
		m.clearS3BucketCache(msg.Bucket)
		m.s3ObjectsLoadedFor = ""
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Object %q uploaded to bucket %q", msg.Key, msg.Bucket)), m.loadS3ObjectsCmd(msg.Bucket))

	case s3VersionsLoadedMsg:
		m.loading = false
		m.errorMsg = ""
		m.objectVersions = msg.Versions
		m.versionObjectKey = msg.Key
		m.selectedVersionIndex = 0
		m.appendCommandLog("list", "versions", fmt.Sprintf("%d versions loaded", len(msg.Versions)), nil)
		return m, nil

	case s3VersionDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete version", msg.Bucket+"/"+msg.Key+":"+msg.VersionID, "version deleted", nil)
		return m, m.loadS3ObjectVersionsCmd(msg.Bucket, msg.Key)

	case sqsQueuesLoadedMsg:
		m.queues = msg.Queues
		sortQueues(m.queues, m.sqsPanelState.sort.Field(), m.sqsPanelState.sort.Ascending())
		m.allSubscriptions = msg.AllSubscriptions
		m.loading = false
		m.errorMsg = ""
		m.markSplashReady()
		m.queueSubscriptions = nil
		m.appendCommandLog("list", "queues", fmt.Sprintf("%d queues loaded", len(msg.Queues)), nil)
		if m.activeTab == panelSQS && len(m.queues) > 0 {
			q := m.queues[m.selectedQueueIndex]
			return m, m.loadSQSQueueSubscriptionsCmd(q.URL, q.ARN)
		}
		return m, nil

	case sqsQueuePurgedMsg:
		m.loading = false
		m.appendCommandLog("purge queue", msg.QueueURL, "queue purged", nil)
		return m, tea.Batch(m.setStatusMessage("SQS Queue purged successfully!"), m.loadSQSQueuesCmd())

	case sqsQueuesPurgedMsg:
		m.loading = false
		m.appendCommandLog("purge all queues", "SQS", fmt.Sprintf("%d queues purged", msg.Count), nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Purged %d SQS queues successfully!", msg.Count)), m.loadSQSQueuesCmd())

	case sqsQueueRedrivenMsg:
		m.loading = false
		m.appendCommandLog("redrive queue", msg.Source+" -> "+msg.Target, fmt.Sprintf("%d messages redriven", msg.Count), nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Successfully redriven %d messages from %s to %s!", msg.Count, msg.Source, msg.Target)), m.loadSQSQueuesCmd())

	case sqsQueueDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete queue", msg.QueueURL, "queue deleted", nil)
		if m.selectedQueueIndex >= len(m.queues)-1 && m.selectedQueueIndex > 0 {
			m.selectedQueueIndex--
		}
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Queue \"%s\" deleted successfully!", msg.Name)), m.loadSQSQueuesCmd())

	case sqsQueueCreatedMsg:
		m.loading = false
		m.appendCommandLog("create queue", msg.Name, "queue created", nil)
		m.selectedQueueIndex = 0
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Queue \"%s\" created successfully!", msg.Name)), m.loadSQSQueuesCmd())

	case sqsMessageSentMsg:
		m.loading = false
		m.appendCommandLog("send message", msg.QueueURL, "message sent", nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("SQS message published to %s successfully!", msg.QueueURL)), m.loadSQSQueuesCmd())

	case sqsMessagesLoadedMsg:
		m.peekMessages = msg.Messages
		m.selectedPeekIndex = 0
		m.showPeekModal = true
		m.loading = false
		m.errorMsg = ""
		return m, nil

	case sqsMessagesDeletedMsg:
		m.loading = false
		m.peekMessages = nil
		m.selectedPeekIndex = 0
		m.showPeekModal = false
		m.appendCommandLog("delete messages", msg.QueueURL, fmt.Sprintf("%d messages deleted", msg.Count), nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Deleted %d SQS message(s)!", msg.Count)), m.loadSQSQueuesCmd())

	case sqsSubscriptionsLoadedMsg:
		m.queueSubscriptions = msg.Subscriptions
		m.loading = false
		m.errorMsg = ""
		m.appendCommandLog("list", "queue subscriptions", fmt.Sprintf("%d subscriptions", len(msg.Subscriptions)), nil)
		return m, nil

	case snsTopicsLoadedMsg:
		m.topics = msg.Topics
		sortTopics(m.topics, m.snsPanelState.sort.Field(), m.snsPanelState.sort.Ascending())
		m.allSubscriptions = msg.AllSubscriptions
		m.loading = false
		m.errorMsg = ""
		m.markSplashReady()
		m.appendCommandLog("list", "topics", fmt.Sprintf("%d topics loaded", len(msg.Topics)), nil)
		if len(m.topics) > 0 && m.selectedTopicIndex >= len(m.topics) {
			m.selectedTopicIndex = 0
		}
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(
				m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN),
				m.loadManagedSubscriptionsCmd(),
			)
		}
		return m, m.loadManagedSubscriptionsCmd()

	case snsTopicCreatedMsg:
		m.loading = false
		m.appendCommandLog("create topic", msg.Topic.ARN, "topic created", nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("SNS topic %s created successfully!", msg.Topic.Name)), m.loadSNSTopicsCmd())

	case snsTopicDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete topic", msg.ARN, "topic deleted", nil)
		if m.selectedTopicIndex >= len(m.topics) {
			m.selectedTopicIndex = 0
		}
		return m, tea.Batch(m.setStatusMessage("SNS topic deleted successfully!"), m.loadSNSTopicsCmd())

	case secretsLoadedMsg:
		m.secrets = msg.Secrets
		sortSecrets(m.secrets, m.secretsPanelState.sort.Field(), m.secretsPanelState.sort.Ascending())
		m.loading = false
		m.errorMsg = ""
		m.markSplashReady()
		m.appendCommandLog("list", "secrets", fmt.Sprintf("%d secrets loaded", len(msg.Secrets)), nil)
		if len(m.secrets) > 0 && m.selectedSecretIndex >= len(m.secrets) {
			m.selectedSecretIndex = 0
		}
		if len(m.secrets) > 0 {
			secretID := m.secrets[m.selectedSecretIndex].ARN
			return m, m.loadSecretDetailsCmd(secretID)
		}
		return m, nil

	case secretDetailsLoadedMsg:
		m.secretDetailsLoadedFor = msg.Secret.ARN
		m.secretValueLoadedFor = msg.Secret.ARN
		m.secretVersions = orderedSecretVersions(msg.Versions)
		m.secretValue = msg.Value
		m.secretValueDisplay = formatSecretValueDisplay(msg.Value.SecretString)
		if strings.TrimSpace(m.secretValueDisplay) == "(empty)" && strings.TrimSpace(msg.Value.SecretBinaryBase64) != "" {
			m.secretValueDisplay = formatSecretValueDisplay(msg.Value.SecretBinaryBase64)
		}
		m.selectedSecretVersionIndex = 0
		if idx := m.currentSecretCurrentVersionIndex(); idx >= 0 {
			m.selectedSecretVersionIndex = idx
		}
		m.refreshSecretValueViewport()
		m.loading = false
		m.errorMsg = ""
		m.appendCommandLog("list", "secret details", fmt.Sprintf("%d versions", len(msg.Versions)), nil)
		if len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
			m.secrets[m.selectedSecretIndex] = msg.Secret
		}
		return m, nil

	case secretVersionValueLoadedMsg:
		m.loading = false
		m.secretValueLoadedFor = msg.SecretID
		m.secretValue = msg.Value
		m.secretValueDisplay = formatSecretValueDisplay(msg.Value.SecretString)
		if strings.TrimSpace(m.secretValueDisplay) == "(empty)" && strings.TrimSpace(msg.Value.SecretBinaryBase64) != "" {
			m.secretValueDisplay = formatSecretValueDisplay(msg.Value.SecretBinaryBase64)
		}
		m.configureSecretsLayout()
		m.showSecretValueModal = true
		return m, nil

	case secretCreatedMsg:
		m.loading = false
		m.appendCommandLog("create secret", msg.Secret.Name, "secret created", nil)
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Secret %q created successfully!", msg.Secret.Name)), m.loadSecretsCmd())

	case secretValueUpdatedMsg:
		m.loading = false
		m.appendCommandLog("update secret", msg.SecretID, "secret value updated", nil)
		return m, tea.Batch(m.setStatusMessage("Secret value updated successfully!"), m.loadSecretsCmd())

	case secretDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete secret", msg.Name, "secret deleted", nil)
		if m.selectedSecretIndex >= len(m.secrets)-1 && m.selectedSecretIndex > 0 {
			m.selectedSecretIndex--
		}
		return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("Secret %q deleted successfully!", msg.Name)), m.loadSecretsCmd())

	case secretRestoredMsg:
		m.loading = false
		m.appendCommandLog("restore secret", msg.SecretID, "secret restored", nil)
		return m, tea.Batch(m.setStatusMessage("Secret restored successfully!"), m.loadSecretsCmd())

	case secretStageUpdatedMsg:
		m.loading = false
		m.appendCommandLog("promote version", msg.SecretID, msg.VersionID, nil)
		return m, tea.Batch(m.setStatusMessage("Secret version promoted successfully!"), m.loadSecretsCmd())

	case snsSubscriptionsLoadedMsg:
		m.subscriptions = append(msg.Subscriptions, msg.IncomingSubscriptions...)
		if msg.AllSubscriptions != nil {
			m.allSubscriptions = msg.AllSubscriptions
		}
		m.snsOutgoingCount = len(msg.Subscriptions)
		if m.selectedSubIndex >= len(m.subscriptions) {
			m.selectedSubIndex = 0
		}
		m.loading = false
		m.errorMsg = ""
		m.appendCommandLog("list", "subscriptions", fmt.Sprintf("%d subscriptions loaded", len(m.subscriptions)), nil)
		return m, nil

	case snsSubscriptionCreatedMsg:
		m.loading = false
		m.appendCommandLog("create subscription", msg.Subscription.Endpoint, "subscription created", nil)
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(m.setStatusMessage("SNS subscription created successfully!"), m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN))
		}
		return m, m.setStatusMessage("SNS subscription created successfully!")

	case snsMessagePublishedMsg:
		m.loading = false
		m.appendCommandLog("publish message", msg.TopicARN, "message published", nil)
		return m, m.setStatusMessage(fmt.Sprintf("SNS message published to topic %s successfully!", msg.TopicARN))

	case snsSubscriptionDeletedMsg:
		m.loading = false
		m.appendCommandLog("delete subscription", msg.ARN, "subscription deleted", nil)
		if m.activeTab == panelSQS && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
			q := m.queues[m.selectedQueueIndex]
			return m, tea.Batch(m.setStatusMessage("SNS subscription deleted successfully!"), m.loadSQSQueueSubscriptionsCmd(q.URL, q.ARN), m.loadSQSQueuesCmd())
		}
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(m.setStatusMessage("SNS subscription deleted successfully!"), m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN))
		}
		return m, m.setStatusMessage("SNS subscription deleted successfully!")

	case snsSubscriptionUpdatedMsg:
		m.loading = false
		m.appendCommandLog("update subscription", msg.ARN, "filter updated", nil)
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(m.setStatusMessage("SNS subscription filter updated successfully!"), m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN))
		}
		return m, m.setStatusMessage("SNS subscription filter updated successfully!")

	case managedSubscriptionsLoadedMsg:
		m.managedSubs = msg.Subscriptions
		return m, nil

	case managedSubscriptionsUpdatedMsg:
		return m, m.loadManagedSubscriptionsCmd()

	case snsBatchSubscriptionsCreatedMsg:
		m.loading = false
		m.appendCommandLog("batch subscribe", "SNS", fmt.Sprintf("%d subscriptions created", msg.Count), nil)
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("%d SNS subscriptions created successfully!", msg.Count)), m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN))
		}
		return m, m.setStatusMessage(fmt.Sprintf("%d SNS subscriptions created successfully!", msg.Count))

	case snsYamlImportAppliedMsg:
		m.loading = false
		m.appendCommandLog("yaml import", "SNS", fmt.Sprintf("%d created, %d repaired, %d unchanged", msg.Created, msg.Repaired, msg.Unchanged), nil)
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("%d created, %d repaired from YAML!", msg.Created, msg.Repaired)), m.loadSNSSubscriptionsCmd(m.topics[m.selectedTopicIndex].ARN))
		}
		return m, m.setStatusMessage(fmt.Sprintf("%d created, %d repaired from YAML!", msg.Created, msg.Repaired))

	case sqsBatchSubscriptionsCreatedMsg:
		m.loading = false
		m.appendCommandLog("batch subscribe", "SQS", fmt.Sprintf("%d subscriptions created", msg.Count), nil)
		if len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
			q := m.queues[m.selectedQueueIndex]
			return m, tea.Batch(m.setStatusMessage(fmt.Sprintf("%d SQS subscriptions created successfully!", msg.Count)), m.loadSQSQueueSubscriptionsCmd(q.URL, q.ARN), m.loadSQSQueuesCmd())
		}
		return m, m.setStatusMessage(fmt.Sprintf("%d SQS subscriptions created successfully!", msg.Count))

	case yamlScriptLoadedMsg:
		if m.snsYamlSavedContent == nil {
			m.snsYamlSavedContent = make(map[string]string)
		}
		m.snsYamlSavedContent[msg.TopicARN] = msg.Content
		if m.snsYamlCurrentTopicARN == msg.TopicARN && msg.Content != "" {
			currentValue := m.snsYamlImportTextarea.Value()
			if strings.TrimSpace(currentValue) == "" || currentValue == m.snsYamlSavedContent[msg.TopicARN] {
				m.snsYamlImportTextarea.SetValue(msg.Content)
			}
		}
		return m, nil

	case yamlScriptSavedMsg:
		if m.snsYamlSavedContent == nil {
			m.snsYamlSavedContent = make(map[string]string)
		}
		m.snsYamlSavedContent[msg.TopicARN] = m.snsYamlImportTextarea.Value()
		return m, nil

	case inspectionLoadedMsg:
		m.loading = false
		m.errorMsg = ""
		m.inspectionTitle = msg.Title
		m.inspectionSubtitle = msg.Subtitle
		m.inspectionContent = msg.Content
		m.showInspectionModal = true
		m.configureInspectionViewport()
		return m, nil

	case profilesLoadedMsg:
		m.profileList = msg.Profiles
		m.profileCursor = 0
		return m, nil

	case profileSwitchedMsg:
		m.config = msg.Config
		m.leftPanelRatio = msg.Config.LeftPanelRatio
		m.syncSettingsInputsFromConfig()
		m.ensureActiveTabVisible()
		m.loading = false
		if msg.Config.Theme != "" {
			m.ApplyTheme(Theme(msg.Config.Theme))
		}
		m.appendCommandLog("profile", msg.Name, "profile switched", nil)
		cmds = []tea.Cmd{m.setStatusMessage("Switched to profile: " + msg.Name)}
		if reload := m.reloadTabCmd(); reload != nil {
			cmds = append(cmds, reload)
		}
		return m, tea.Batch(cmds...)

	case profileSavedMsg:
		m.config = msg.Config
		m.leftPanelRatio = msg.Config.LeftPanelRatio
		m.syncSettingsInputsFromConfig()
		m.ensureActiveTabVisible()
		m.loading = false
		m.appendCommandLog("profile", msg.Name, "profile saved", nil)
		return m, m.setStatusMessage("Profile saved: " + msg.Name)

	case profileDeletedMsg:
		m.loading = false
		m.appendCommandLog("profile", msg.Name, "profile deleted", nil)
		if msg.Name == m.config.ActiveProfile || m.config == nil {
			m.config = msg.Config
			m.leftPanelRatio = msg.Config.LeftPanelRatio
			m.syncSettingsInputsFromConfig()
			m.ensureActiveTabVisible()
		}
		m.showProfileModal = true
		m.profileDeleteName = ""
		m.profileCreateInput.Blur()
		m.profileCreateInput.SetValue("")
		cmds = []tea.Cmd{m.setStatusMessage("Profile deleted: " + msg.Name), m.listProfilesCmd()}
		if reload := m.reloadTabCmd(); reload != nil {
			cmds = append(cmds, reload)
		}
		return m, tea.Batch(cmds...)

	case profileExportedMsg:
		m.loading = false
		summary := formatSnapshotStatsSummary("Snapshot exported", msg.Path, msg.Stats)
		m.appendCommandLog("export snapshot", msg.Path, summary, nil)
		if m.config != nil {
			m.config.SnapshotPath = msg.Path
		}
		return m, m.setStatusMessage(summary)

	case singleResourceExportedMsg:
		m.loading = false
		m.appendCommandLog("export resource", msg.Path, "resource exported", nil)
		return m, m.setStatusMessage(fmt.Sprintf("Resource exported to %s", msg.Path))

	case cwLogGroupsLoadedMsg:
		m.loading = false
		m.cwLogGroups = msg.Groups
		if m.selectedCWGroupIndex >= len(m.cwLogGroups) {
			m.selectedCWGroupIndex = 0
		}
		if len(m.cwLogGroups) > 0 {
			return m, m.loadSelectedCWStreamsCmd()
		}
		m.cwLogStreams = nil
		return m, nil

	case cwLogStreamsLoadedMsg:
		m.loading = false
		if m.cwStreamsLoadedFor == "" || msg.GroupName == m.cwStreamsLoadedFor {
			m.cwLogStreams = msg.Streams
			if m.selectedCWStreamIdx >= len(m.cwLogStreams) {
				m.selectedCWStreamIdx = 0
			}
		}
		return m, nil

	case cwLogEventsLoadedMsg:
		m.loading = false
		m.cwLogEvents = msg.Events
		m.cwEventsTitle = msg.GroupName + " / " + msg.StreamName
		vpW := min(100, max(50, m.width-12))
		vpH := min(24, max(10, m.height-12))
		m.cwEventsViewport = viewport.New(vpW, vpH)
		if len(msg.Events) == 0 {
			m.cwEventsViewport.SetContent("  (no log events in this stream)")
		} else {
			var lines []string
			for _, e := range msg.Events {
				ts := formatFriendlyDate(e.Timestamp)
				lines = append(lines, fmt.Sprintf("[%s] %s", ts, e.Message))
			}
			m.cwEventsViewport.SetContent(strings.Join(lines, "\n"))
		}
		m.cwEventsViewport.GotoBottom()
		m.showCWEventsModal = true
		return m, nil

	case cwLogGroupCreatedMsg:
		m.loading = false
		m.appendCommandLog("cw create-log-group", msg.Name, "created", nil)
		return m, tea.Batch(m.loadCloudWatchLogGroupsCmd(), m.setStatusMessage("Log group created: "+msg.Name))

	case cwLogGroupDeletedMsg:
		m.loading = false
		m.appendCommandLog("cw delete-log-group", msg.Name, "deleted", nil)
		return m, tea.Batch(m.loadCloudWatchLogGroupsCmd(), m.setStatusMessage("Log group deleted: "+msg.Name))

	case ebBusesLoadedMsg:
		m.loading = false
		m.ebBuses = msg.Buses
		if m.selectedEBBusIndex >= len(m.ebBuses) {
			m.selectedEBBusIndex = 0
		}
		if len(m.ebBuses) > 0 {
			return m, m.loadSelectedEBRulesCmd()
		}
		m.ebRules = nil
		return m, nil

	case ebRulesLoadedMsg:
		m.loading = false
		if m.ebRulesLoadedFor == "" || msg.BusName == m.ebRulesLoadedFor {
			m.ebRules = msg.Rules
			if m.selectedEBRuleIndex >= len(m.ebRules) {
				m.selectedEBRuleIndex = 0
			}
		}
		return m, nil

	case ebEventPublishedMsg:
		m.loading = false
		m.appendCommandLog("eb put-events", msg.BusName+"/"+msg.DetailType, "sent", nil)
		return m, m.setStatusMessage(fmt.Sprintf("Event %q published to %s", msg.DetailType, msg.BusName))

	case ebBusCreatedMsg:
		m.loading = false
		m.appendCommandLog("eb create-event-bus", msg.Name, "created", nil)
		return m, tea.Batch(m.loadEventBridgeBusesCmd(), m.setStatusMessage("Event bus created: "+msg.Name))

	case ebBusDeletedMsg:
		m.loading = false
		m.appendCommandLog("eb delete-event-bus", msg.Name, "deleted", nil)
		return m, tea.Batch(m.loadEventBridgeBusesCmd(), m.setStatusMessage("Event bus deleted: "+msg.Name))

	case secretsSnapshotSyncedMsg:
		m.loading = false
		m.appendCommandLog("secrets snapshot", shortenHomePath(msg.Path), fmt.Sprintf("saved %d secret(s)", msg.Count), nil)
		return m, m.setStatusMessage(fmt.Sprintf("Saved %d secret(s) to snapshot %s", msg.Count, shortenHomePath(msg.Path)))

	case secretEnvExportedMsg:
		m.loading = false
		m.appendCommandLog("secrets export .env", shortenHomePath(msg.Path), "exported", nil)
		return m, m.setStatusMessage("Exported .env to " + shortenHomePath(msg.Path))

	case snapshotDirLoadedMsg:
		m.snapshotPickerLoading = false
		if msg.Err != nil {
			m.snapshotPickerErr = msg.Err.Error()
			return m, nil
		}
		m.snapshotPickerDir = msg.Dir
		m.snapshotPickerEntries = msg.Entries
		m.snapshotPickerCursor = 0
		m.snapshotPickerErr = ""
		return m, nil

	case autoSnapshotRestoredMsg:
		m.appendCommandLog("auto-restore snapshot", shortenHomePath(msg.Path), "restored on clean stack", nil)
		return m, tea.Batch(
			m.reloadTabCmd(),
			m.refreshServiceHealthCmd(),
			m.setStatusMessage("Restored last snapshot: "+shortenHomePath(msg.Path)),
		)

	case profileImportedMsg:
		if cfg := msg.Config; cfg != nil {
			m.config = cfg
			m.leftPanelRatio = cfg.LeftPanelRatio
			m.syncSettingsInputsFromConfig()
			m.ensureActiveTabVisible()
			if cfg.Theme != "" {
				m.ApplyTheme(Theme(cfg.Theme))
			}
		}
		m.loading = false
		summary := formatSnapshotStatsSummary("Snapshot loaded", msg.Path, msg.Stats)
		m.appendCommandLog("import snapshot", msg.Path, summary, nil)
		if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			cmds = []tea.Cmd{m.loadYamlScriptCmd(m.topics[m.selectedTopicIndex].ARN)}
		}
		if reload := m.reloadTabCmd(); reload != nil {
			cmds = append(cmds, reload)
		}
		return m, tea.Batch(append([]tea.Cmd{m.setStatusMessage(summary)}, cmds...)...)

	case statusMsg:
		m.loading = false
		return m, m.setStatusMessage(msg.Message)

	case sdkLogMsg:
		m.appendCommandLog("sdk", "AWS SDK", msg.Text, nil)
		return m, m.logCaptureCmd()

	case logTickMsg:
		return m, m.logCaptureCmd()

	case errMsg:
		errStr := msg.Error.Error()
		m.loading = false
		m.markSplashReady()
		m.appendCommandLog("error", m.currentResourceTarget(), errStr, msg.Error)
		if isConnectivityError(msg.Error) {
			endpoint := "localhost:4566"
			if m.config != nil && m.config.EndpointURL != "" {
				endpoint = m.config.EndpointURL
			}
			return m, m.setErrorMessage(fmt.Sprintf("Service unreachable at %s. Is MiniStack/LocalStack running? (Press [4] for Settings to configure or enable Mock Mode)", endpoint))
		} else {
			return m, m.setErrorMessage(errStr)
		}

	case clearStatusMsg:
		if m.statusMsgID == msg.id {
			m.statusMsg = ""
			m.errorMsg = ""
		}
		return m, nil

	case toastTickMsg:
		m.pruneExpiredToasts(time.Now())
		if len(m.toasts) > 0 {
			return m, m.toastTickCmd()
		}
		m.toastTimerActive = false
		return m, nil

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease {
			return m, nil
		}
		if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
			now := time.Now()
			if now.Sub(m.lastWheelTime) < 45*time.Millisecond {
				return m, nil
			}
			m.lastWheelTime = now

			delta := 1
			if msg.Button == tea.MouseButtonWheelUp {
				delta = -1
			}

			if m.showHelpModal {
				if delta < 0 {
					m.helpViewport.LineUp(1)
				} else {
					m.helpViewport.LineDown(1)
				}
				return m, nil
			}
			if m.showLogsModal {
				if delta < 0 {
					m.logViewport.LineUp(1)
				} else {
					m.logViewport.LineDown(1)
				}
				return m, nil
			}
			if m.showInspectionModal {
				if delta < 0 {
					m.inspectionViewport.LineUp(1)
				} else {
					m.inspectionViewport.LineDown(1)
				}
				return m, nil
			}
			if m.anyModalOpen() {
				return m, nil
			}

			if delta < 0 {
				m.moveSelectionUp()
			} else {
				m.moveSelectionDown()
			}
			return m, m.triggerSubpanelLoadCmd()
		}

		if m.anyModalOpen() {
			return m, nil
		}
		if msg.Action == tea.MouseActionPress {
			return m.handleMouseClick(msg)
		}
		return m, nil

	case tea.KeyMsg:

		if m.showCommandPalette {
			switch msg.String() {
			case "esc":
				m.closeCommandPalette()
				return m, nil
			case "enter":
				return m, m.executeCommandPaletteItem()
			case "up", "k", "ctrl+k":
				if m.commandPaletteCursor > 0 {
					m.commandPaletteCursor--
				}
				return m, nil
			case "down", "j", "ctrl+j":
				if m.commandPaletteCursor < len(m.commandPaletteFiltered)-1 {
					m.commandPaletteCursor++
				}
				return m, nil
			default:
				m.commandPaletteInput, _ = m.commandPaletteInput.Update(msg)
				m.filterCommandPalette(m.commandPaletteInput.Value())
				return m, nil
			}
		}

		if m.showS3CreateModal {
			switch msg.String() {
			case "esc":
				m.showS3CreateModal = false
				m.s3CreateInput.Blur()
				m.s3CreateInput.SetValue("")
				return m, nil
			case "enter":
				name := m.s3CreateInput.Value()
				m.showS3CreateModal = false
				m.s3CreateInput.Blur()
				m.s3CreateInput.SetValue("")
				if name != "" {
					m.loading = true
					return m, m.createS3BucketCmd(name)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.s3CreateInput, cmd = m.s3CreateInput.Update(msg)
				return m, cmd
			}
		}

		if m.showS3CreateFolderModal {
			switch msg.String() {
			case "esc":
				m.showS3CreateFolderModal = false
				m.s3FolderInput.Blur()
				m.s3FolderInput.SetValue("")
				return m, nil
			case "enter":
				prefix := strings.TrimSpace(m.s3FolderInput.Value())
				bucket := m.selectedS3BucketName()
				m.showS3CreateFolderModal = false
				m.s3FolderInput.Blur()
				m.s3FolderInput.SetValue("")
				if bucket != "" && prefix != "" {
					m.loading = true
					m.clearS3BucketCache(bucket)
					m.s3ObjectsLoadedFor = ""
					return m, m.createS3FolderCmd(bucket, prefix)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.s3FolderInput, cmd = m.s3FolderInput.Update(msg)
				return m, cmd
			}
		}

		if m.showS3UploadModal {
			switch msg.String() {
			case "esc":
				m.showS3UploadModal = false
				m.s3UploadFocus = 0
				m.s3UploadPathInput.Blur()
				m.s3UploadKeyInput.Blur()
				m.s3UploadPathInput.SetValue("")
				m.s3UploadKeyInput.SetValue("")
				return m, nil
			case "tab":
				if m.s3UploadFocus == 0 {
					m.s3UploadFocus = 1
					m.s3UploadPathInput.Blur()
					m.s3UploadKeyInput.Focus()
				} else {
					m.s3UploadFocus = 0
					m.s3UploadKeyInput.Blur()
					m.s3UploadPathInput.Focus()
				}
				return m, nil
			case "enter":
				filePath := expandPath(strings.TrimSpace(m.s3UploadPathInput.Value()))
				key := strings.TrimSpace(m.s3UploadKeyInput.Value())
				bucket := m.selectedS3BucketName()
				m.showS3UploadModal = false
				m.s3UploadFocus = 0
				m.s3UploadPathInput.Blur()
				m.s3UploadKeyInput.Blur()
				m.s3UploadPathInput.SetValue("")
				m.s3UploadKeyInput.SetValue("")
				if bucket != "" && filePath != "" {
					if key == "" {
						key = defaultS3ObjectKey(filePath)
					}
					m.loading = true
					m.clearS3BucketCache(bucket)
					m.s3ObjectsLoadedFor = ""
					return m, m.uploadS3ObjectCmd(bucket, filePath, key)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				if m.s3UploadFocus == 0 {
					before := m.s3UploadPathInput.Value()
					m.s3UploadPathInput, cmd = m.s3UploadPathInput.Update(msg)
					after := m.s3UploadPathInput.Value()
					if after != before && strings.TrimSpace(m.s3UploadKeyInput.Value()) == "" {
						m.s3UploadKeyInput.SetValue(defaultS3ObjectKey(after))
					}
				} else {
					m.s3UploadKeyInput, cmd = m.s3UploadKeyInput.Update(msg)
				}
				return m, cmd
			}
		}

		if m.showS3PreviewModal {
			if msg.String() == "esc" || msg.String() == "enter" || msg.String() == "v" {
				m.showS3PreviewModal = false
				return m, nil
			}
			if msg.String() == "b" {
				if bucket := m.selectedS3BucketName(); bucket != "" && m.selectedObjectIndex < len(m.objects) {
					return m, m.openPresignedURLCmd(bucket, m.objects[m.selectedObjectIndex].Key)
				}
			}
			if msg.String() == "w" {
				if bucket := m.selectedS3BucketName(); bucket != "" && m.selectedObjectIndex < len(m.objects) {
					return m, m.downloadS3ObjectCmd(bucket, m.objects[m.selectedObjectIndex].Key)
				}
			}
			return m, nil
		}

		if m.showS3VersionDeleteConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				bucket, key, versionID := m.s3VersionDeleteBucket, m.s3VersionDeleteKey, m.s3VersionDeleteID
				m.showS3VersionDeleteConfirm = false
				m.loading = true
				return m, m.deleteS3ObjectVersionCmd(bucket, key, versionID)
			}
			m.showS3VersionDeleteConfirm = false
			return m, nil
		}

		if m.showVersionsModal {
			switch msg.String() {
			case "esc", "v", "V", "ctrl+v":
				m.showVersionsModal = false
				return m, nil
			case "up", "k":
				if m.selectedVersionIndex > 0 {
					m.selectedVersionIndex--
				}
				return m, nil
			case "down", "j":
				if m.selectedVersionIndex < len(m.objectVersions)-1 {
					m.selectedVersionIndex++
				}
				return m, nil
			case "d":
				if len(m.objectVersions) > 0 && m.selectedVersionIndex < len(m.objectVersions) {
					v := m.objectVersions[m.selectedVersionIndex]
					m.s3VersionDeleteBucket = m.selectedS3BucketName()
					m.s3VersionDeleteKey = m.versionObjectKey
					m.s3VersionDeleteID = v.VersionID
					m.showS3VersionDeleteConfirm = true
					return m, nil
				}
				return m, nil
			}
			return m, nil
		}

		if m.showSqsCreateModal {
			switch msg.String() {
			case "esc":
				m.showSqsCreateModal = false
				m.sqsCreateInput.Blur()
				m.sqsCreateInput.SetValue("")
				return m, nil
			case "enter":
				name := m.sqsCreateInput.Value()
				m.showSqsCreateModal = false
				m.sqsCreateInput.Blur()
				m.sqsCreateInput.SetValue("")
				if name != "" {
					m.loading = true
					return m, m.createSQSQueueCmd(name)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.sqsCreateInput, cmd = m.sqsCreateInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSqsPurgeAllConfirm {
			switch msg.String() {
			case "y", "Y":
				queueURLs := make([]string, 0, len(m.queues))
				for _, queue := range m.queues {
					queueURLs = append(queueURLs, queue.URL)
				}
				m.showSqsPurgeAllConfirm = false
				m.loading = true
				return m, m.purgeSQSQueuesCmd(queueURLs)
			default:
				m.showSqsPurgeAllConfirm = false
				return m, nil
			}
		}

		if m.showSqsPurgeConfirm {
			switch msg.String() {
			case "y", "Y":
				queueURL := m.sqsPurgeQueueURL
				m.showSqsPurgeConfirm = false
				m.sqsPurgeQueueURL = ""
				m.sqsPurgeQueueName = ""
				m.loading = true
				return m, m.purgeSQSQueueCmd(queueURL)
			default:
				m.showSqsPurgeConfirm = false
				m.sqsPurgeQueueURL = ""
				m.sqsPurgeQueueName = ""
				return m, nil
			}
		}

		if m.showSqsSendModal {
			switch msg.String() {
			case "esc":
				m.showSqsSendModal = false
				m.sqsSendMessageInput.Blur()
				m.sqsSendMessageInput.SetValue("")
				return m, nil
			case "ctrl+s":
				body := m.sqsSendMessageInput.Value()
				m.showSqsSendModal = false
				m.sqsSendMessageInput.Blur()
				m.sqsSendMessageInput.SetValue("")
				if len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
					qURL := m.queues[m.selectedQueueIndex].URL
					return m, tea.Batch(
						m.sendSQSMessageCmd(qURL, body),
						m.loadSQSQueuesCmd(),
					)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.sqsSendMessageInput, cmd = m.sqsSendMessageInput.Update(msg)
				return m, cmd
			}
		}

		if m.showS3ConfirmDelete {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showS3ConfirmDelete = false
				m.loading = true
				if m.s3DeleteIsBucket {
					return m, m.deleteS3BucketCmd(m.s3DeleteBucket)
				}
				return m, m.deleteS3ObjectCmd(m.s3DeleteBucket, m.s3DeleteKey)
			}
			m.showS3ConfirmDelete = false
			return m, nil
		}

		if m.showSqsConfirmDelete {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSqsConfirmDelete = false
				m.loading = true
				return m, m.deleteSQSQueueCmd(m.sqsDeleteQueueURL, m.sqsDeleteQueueName)
			}
			m.showSqsConfirmDelete = false
			return m, nil
		}

		if m.showSqsRedriveModal {
			switch msg.String() {
			case "esc":
				m.showSqsRedriveModal = false
				return m, nil
			case "up", "k":
				if m.sqsRedriveTargetIndex > 0 {
					m.sqsRedriveTargetIndex--
				} else if len(m.sqsRedriveTargetList) > 0 {
					m.sqsRedriveTargetIndex = len(m.sqsRedriveTargetList) - 1
				}
				return m, nil
			case "down", "j", "tab":
				if len(m.sqsRedriveTargetList) > 0 {
					m.sqsRedriveTargetIndex = (m.sqsRedriveTargetIndex + 1) % len(m.sqsRedriveTargetList)
				}
				return m, nil
			case "enter":
				m.showSqsRedriveModal = false
				if len(m.sqsRedriveTargetList) > 0 && m.sqsRedriveTargetIndex < len(m.sqsRedriveTargetList) {
					targetQueue := m.sqsRedriveTargetList[m.sqsRedriveTargetIndex]
					m.loading = true
					return m, m.redriveSQSQueueCmd(m.sqsRedriveSourceURL, targetQueue.URL, m.sqsRedriveSourceName, targetQueue.Name)
				}
				return m, nil
			}
		}

		if m.showSqsSubDeleteConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSqsSubDeleteConfirm = false
				m.loading = true
				subARN := m.sqsDeleteSubARN
				return m, tea.Batch(
					m.deleteSNSSubscriptionCmd(subARN),
					m.removeManagedSubByARN(subARN),
				)
			}
			m.showSqsSubDeleteConfirm = false
			return m, nil
		}

		if m.showSnsPublishModal {
			switch msg.String() {
			case "esc":
				m.showSnsPublishModal = false
				m.snsPublishInput.Blur()
				m.snsPublishAttrsInput.Blur()
				m.snsPublishInput.SetValue("")
				m.snsPublishAttrsInput.SetValue("")
				return m, nil
			case "ctrl+1", "alt+1":
				m.snsPublishInput.SetValue("{\n  \"event_type\": \"user.created\",\n  \"timestamp\": \"2026-08-11T16:50:00Z\",\n  \"data\": {\n    \"userId\": \"usr_12345\",\n    \"email\": \"user@example.com\",\n    \"status\": \"ACTIVE\"\n  }\n}")
				m.snsPublishAttrsInput.SetValue("event_type=user.created")
				return m, nil
			case "ctrl+2", "alt+2":
				m.snsPublishInput.SetValue("{\n  \"version\": \"0\",\n  \"id\": \"6a7ed373-28fd-4c42-ab80-56d929d29436\",\n  \"detail-type\": \"OrderPlaced\",\n  \"source\": \"aws.partner/my-app\",\n  \"account\": \"123456789012\",\n  \"time\": \"2026-08-11T16:50:00Z\",\n  \"region\": \"us-east-1\",\n  \"resources\": [],\n  \"detail\": {\n    \"orderId\": \"ord_9901\",\n    \"amount\": 149.90,\n    \"currency\": \"BRL\"\n  }\n}")
				m.snsPublishAttrsInput.SetValue("event_type=OrderPlaced")
				return m, nil
			case "ctrl+3", "alt+3":
				m.snsPublishInput.SetValue("{\n  \"Records\": [\n    {\n      \"eventVersion\": \"2.1\",\n      \"eventSource\": \"aws:s3\",\n      \"awsRegion\": \"us-east-1\",\n      \"eventTime\": \"2026-08-11T16:50:00Z\",\n      \"eventName\": \"ObjectCreated:Put\",\n      \"s3\": {\n        \"bucket\": {\n          \"name\": \"my-app-bucket\"\n        },\n        \"object\": {\n          \"key\": \"uploads/user-avatar.png\",\n          \"size\": 24576\n        }\n      }\n    }\n  ]\n}")
				m.snsPublishAttrsInput.SetValue("event_type=ObjectCreated:Put")
				return m, nil
			case "ctrl+4", "alt+4":
				m.snsPublishInput.SetValue("{\n  \"Type\": \"Notification\",\n  \"MessageId\": \"d748f219-5432-47d3-8c11-192a543881b2\",\n  \"TopicArn\": \"arn:aws:sns:us-east-1:000000000000:dev-topic\",\n  \"Subject\": \"User Registered\",\n  \"Message\": \"{\\\"event_type\\\": \\\"user.registered\\\", \\\"id\\\": 1024}\",\n  \"Timestamp\": \"2026-08-11T16:50:00Z\"\n}")
				m.snsPublishAttrsInput.SetValue("event_type=user.registered")
				return m, nil
			case "ctrl+5", "alt+5":
				m.snsPublishInput.SetValue("")
				m.snsPublishAttrsInput.SetValue("")
				return m, nil
			case "tab":
				if m.snsPublishInput.Focused() {
					m.snsPublishInput.Blur()
					m.snsPublishAttrsInput.Focus()
				} else {
					m.snsPublishAttrsInput.Blur()
					m.snsPublishInput.Focus()
				}
				return m, nil
			case "ctrl+s":
				body := m.snsPublishInput.Value()
				attrStr := m.snsPublishAttrsInput.Value()
				m.showSnsPublishModal = false
				m.snsPublishInput.Blur()
				m.snsPublishInput.SetValue("")
				m.snsPublishAttrsInput.Blur()
				m.snsPublishAttrsInput.SetValue("")
				if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
					topicARN := m.topics[m.selectedTopicIndex].ARN
					attrs := parseMessageAttributes(attrStr)
					return m, m.publishSNSMessageCmd(topicARN, body, attrs)
				}
				return m, nil
			case "enter":
				if m.snsPublishAttrsInput.Focused() {
					body := m.snsPublishInput.Value()
					attrStr := m.snsPublishAttrsInput.Value()
					m.showSnsPublishModal = false
					m.snsPublishInput.Blur()
					m.snsPublishInput.SetValue("")
					m.snsPublishAttrsInput.Blur()
					m.snsPublishAttrsInput.SetValue("")
					if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
						topicARN := m.topics[m.selectedTopicIndex].ARN
						attrs := parseMessageAttributes(attrStr)
						return m, m.publishSNSMessageCmd(topicARN, body, attrs)
					}
					return m, nil
				}
				var cmd tea.Cmd
				m.snsPublishInput, cmd = m.snsPublishInput.Update(msg)
				return m, cmd
			default:
				var cmd tea.Cmd
				if m.snsPublishInput.Focused() {
					m.snsPublishInput, cmd = m.snsPublishInput.Update(msg)
				} else {
					m.snsPublishAttrsInput, cmd = m.snsPublishAttrsInput.Update(msg)
				}
				return m, cmd
			}
		}

		if m.showSnsCreateTopicModal {
			switch msg.String() {
			case "esc":
				m.showSnsCreateTopicModal = false
				m.snsCreateTopicInput.Blur()
				m.snsCreateTopicInput.SetValue("")
				return m, nil
			case "enter":
				name := m.snsCreateTopicInput.Value()
				m.showSnsCreateTopicModal = false
				m.snsCreateTopicInput.Blur()
				m.snsCreateTopicInput.SetValue("")
				if name != "" {
					m.loading = true
					return m, m.createSNSTopicCmd(name)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.snsCreateTopicInput, cmd = m.snsCreateTopicInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSnsSimpleSubModal {
			switch m.snsSimpleSubStep {
			case 0:
				switch msg.String() {
				case "esc":
					m.showSnsSimpleSubModal = false
					m.snsSimpleSubStep = 0
					return m, nil
				case "up", "k":
					if m.snsSimpleSubCursor > 0 {
						m.snsSimpleSubCursor--
					}
					return m, nil
				case "down", "j":
					if m.snsSimpleSubCursor < len(m.snsSimpleSubSources)-1 {
						m.snsSimpleSubCursor++
					}
					return m, nil
				case "enter":
					if m.snsSimpleSubCursor < len(m.snsSimpleSubSources) {
						m.snsSimpleSubStep = 1
						m.snsSimpleSubEventInput.Focus()
					}
					return m, nil
				}
				return m, nil
			case 1:
				switch msg.String() {
				case "esc":
					m.snsSimpleSubStep = 0
					m.snsSimpleSubEventInput.Blur()
					m.snsSimpleSubEventInput.SetValue("")
					return m, nil
				case "enter":
					m.showSnsSimpleSubModal = false
					m.snsSimpleSubEventInput.Blur()
					m.snsSimpleSubEventInput.SetValue("")
					m.snsSimpleSubStep = 0

					if m.snsSimpleSubCursor >= len(m.snsSimpleSubSources) {
						return m, nil
					}

					m.showSnsSimpleSubModal = false
					return m, m.setStatusMessage("SNS topic-to-topic subscriptions are not supported; subscribe SQS queues directly")
				default:
					var cmd tea.Cmd
					m.snsSimpleSubEventInput, cmd = m.snsSimpleSubEventInput.Update(msg)
					return m, cmd
				}
			}
		}

		if m.showSnsBatchSubModal {
			switch msg.String() {
			case "esc":
				m.showSnsBatchSubModal = false
				return m, nil
			case "up", "k":
				if m.snsBatchSubCursor > 0 {
					m.snsBatchSubCursor--
				}
				return m, nil
			case "down", "j":
				if m.snsBatchSubCursor < len(m.snsBatchSubList)-1 {
					m.snsBatchSubCursor++
				}
				return m, nil
			case " ":
				if m.snsBatchSubCursor < len(m.snsBatchSubList) {
					m.snsBatchSubList[m.snsBatchSubCursor].checked =
						!m.snsBatchSubList[m.snsBatchSubCursor].checked
				}
				return m, nil
			case "enter":
				var selected []toggleOption
				for _, opt := range m.snsBatchSubList {
					if opt.checked {
						selected = append(selected, opt)
					}
				}
				m.showSnsBatchSubModal = false
				if len(selected) > 0 && len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
					m.showSnsBatchSubModal = false
					return m, m.setStatusMessage("SNS topic-to-topic subscriptions are not supported; subscribe SQS queues directly")
				}
				return m, nil
			}
			return m, nil
		}

		if m.showSnsYamlApplyConfirm {
			switch msg.String() {
			case "esc", "n", "N":
				m.showSnsYamlApplyConfirm = false
				m.snsYamlPendingContent = ""
				return m, nil
			case "y", "Y":
				content := m.snsYamlPendingContent
				m.showSnsYamlApplyConfirm = false
				m.showSnsYamlImportModal = false
				m.snsYamlImportTextarea.Blur()
				m.snsYamlPendingContent = ""
				topicARN := m.snsYamlCurrentTopicARN
				if content != "" {
					m.loading = true
					return m, tea.Batch(
						m.saveYamlScriptCmd(topicARN, content),
						m.importSubscriptionsYamlContentCmd(content, topicARN, m.topics, m.queues),
					)
				}
				return m, m.saveYamlScriptCmd(topicARN, content)
			}
			return m, nil
		}

		if m.showSnsYamlImportModal {
			switch msg.String() {
			case "esc":

				content := m.snsYamlImportTextarea.Value()
				m.showSnsYamlImportModal = false
				m.snsYamlImportTextarea.Blur()
				return m, m.saveYamlScriptCmd(m.snsYamlCurrentTopicARN, content)
			case "ctrl+s":
				m.snsYamlPendingContent = m.snsYamlImportTextarea.Value()
				m.showSnsYamlApplyConfirm = true
				return m, nil
			case "ctrl+k":
				m.snsYamlImportTextarea.SetValue("")
				m.snsYamlImportTextarea.Blur()
				m.snsYamlImportTextarea.Focus()
				if m.snsYamlSavedContent != nil {
					m.snsYamlSavedContent[m.snsYamlCurrentTopicARN] = ""
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.snsYamlImportTextarea, cmd = m.snsYamlImportTextarea.Update(msg)
				return m, cmd
			}
		}

		if m.showSnsSubEditModal {
			switch msg.String() {
			case "esc":
				m.showSnsSubEditModal = false
				m.snsSubEditInput.Blur()
				m.snsSubEditInput.SetValue("")
				return m, nil
			case "tab", "s", "ctrl+s":
				if m.snsSubEditScope == domain.SubscriptionFilterScopeMessageBody {
					m.snsSubEditScope = domain.SubscriptionFilterScopeMessageAttributes
				} else {
					m.snsSubEditScope = domain.SubscriptionFilterScopeMessageBody
				}
				return m, nil
			case "enter":
				rawInput := m.snsSubEditInput.Value()
				filterPolicy, err := parseFilterInput(rawInput)
				if err != nil {
					return m, m.setErrorMessage("Invalid filter policy format: " + err.Error())
				}
				m.showSnsSubEditModal = false
				m.snsSubEditInput.Blur()
				m.snsSubEditInput.SetValue("")

				if m.selectedSubIndex < len(m.subscriptions) {
					subARN := m.subscriptions[m.selectedSubIndex].ARN
					m.loading = true
					return m, m.updateSNSSubscriptionCmd(subARN, filterPolicy, m.snsSubEditScope)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.snsSubEditInput, cmd = m.snsSubEditInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSnsConfirmDelete {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSnsConfirmDelete = false
				m.loading = true
				if m.snsDeleteIsTopic {
					return m, m.deleteSNSTopicCmd(m.snsDeleteARN)
				}
				return m, tea.Batch(
					m.deleteSNSSubscriptionCmd(m.snsDeleteARN),
					m.removeManagedSubByARN(m.snsDeleteARN),
				)
			}
			m.showSnsConfirmDelete = false
			return m, nil
		}

		if m.showSecretCreateModal {
			switch msg.String() {
			case "esc":
				m.showSecretCreateModal = false
				m.secretCreateStep = 0
				m.secretCreateNameInput.Blur()
				m.secretCreateValueInput.Blur()
				m.secretCreateNameInput.SetValue("")
				m.secretCreateValueInput.SetValue("")
				return m, nil
			case "tab":
				m.secretCreateStep = (m.secretCreateStep + 1) % 2
				m.secretCreateNameInput.Blur()
				m.secretCreateValueInput.Blur()
				switch m.secretCreateStep {
				case 0:
					m.secretCreateNameInput.Focus()
				case 1:
					m.secretCreateValueInput.Focus()
				}
				return m, nil
			case "ctrl+s":
				name := strings.TrimSpace(m.secretCreateNameInput.Value())
				value := m.secretCreateValueInput.Value()
				m.showSecretCreateModal = false
				m.secretCreateStep = 0
				m.secretCreateNameInput.Blur()
				m.secretCreateValueInput.Blur()
				m.secretCreateNameInput.SetValue("")
				m.secretCreateValueInput.SetValue("")
				if name != "" {
					m.loading = true
					return m, m.createSecretCmd(name, value, "")
				}
				return m, nil
			case "enter":
				if m.secretCreateStep == 0 {
					m.secretCreateStep = 1
					m.secretCreateNameInput.Blur()
					m.secretCreateValueInput.Focus()
					return m, nil
				}
				var cmd tea.Cmd
				m.secretCreateValueInput, cmd = m.secretCreateValueInput.Update(msg)
				return m, cmd
			default:
				var cmd tea.Cmd
				switch m.secretCreateStep {
				case 0:
					m.secretCreateNameInput, cmd = m.secretCreateNameInput.Update(msg)
				case 1:
					m.secretCreateValueInput, cmd = m.secretCreateValueInput.Update(msg)
				}
				return m, cmd
			}
		}

		if m.showSecretUpdateModal {
			switch msg.String() {
			case "esc":
				m.showSecretUpdateModal = false
				m.secretUpdateStep = 0
				m.secretUpdateValueInput.Blur()
				m.secretUpdateValueInput.SetValue("")
				return m, nil
			case "ctrl+l":
				m.secretUpdateValueInput.SetValue("")
				m.secretUpdateValueInput.CursorEnd()
				return m, nil
			case "ctrl+s":
				value := m.secretUpdateValueInput.Value()
				secretID := ""
				if m.selectedSecretIndex < len(m.secrets) {
					secretID = m.secrets[m.selectedSecretIndex].ARN
				}
				m.showSecretUpdateModal = false
				m.secretUpdateStep = 0
				m.secretUpdateValueInput.Blur()
				m.secretUpdateValueInput.SetValue("")
				if secretID != "" {
					m.loading = true
					return m, m.updateSecretValueCmd(secretID, value, "")
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.secretUpdateValueInput, cmd = m.secretUpdateValueInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSecretDeleteConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSecretDeleteConfirm = false
				m.loading = true
				return m, m.deleteSecretCmd(m.secretDeleteID, m.secretDeleteName)
			}
			m.showSecretDeleteConfirm = false
			return m, nil
		}

		if m.showSecretRestoreConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSecretRestoreConfirm = false
				m.loading = true
				return m, m.restoreSecretCmd(m.secretDeleteID)
			}
			m.showSecretRestoreConfirm = false
			return m, nil
		}

		if m.showSecretPromoteConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				m.showSecretPromoteConfirm = false
				m.loading = true
				return m, m.promoteSecretVersionCmd(m.secretPromoteSecretID, m.secretPromoteVersionID)
			}
			m.showSecretPromoteConfirm = false
			m.secretPromoteSecretID = ""
			m.secretPromoteVersionID = ""
			m.secretPromoteVersionLabel = ""
			m.secretPromoteCurrentID = ""
			m.secretPromoteCurrentLabel = ""
			return m, nil
		}

		if m.showSecretValueModal {
			rawVal := m.secretValueCopyText()
			kvPairs, isJSONObj := parseSecretJSONPairs(rawVal)
			kvActive := isJSONObj && m.secretValueKVMode

			switch msg.String() {
			case "esc", "enter":
				m.showSecretValueModal = false
				return m, nil
			case "tab":
				if isJSONObj {
					m.secretValueKVMode = !m.secretValueKVMode
				}
				return m, nil
			case "m":
				if kvActive {
					m.secretValueMasked = !m.secretValueMasked
				}
				return m, nil
			case "c":
				var text string
				if kvActive && m.secretValueKVCursor >= 0 && m.secretValueKVCursor < len(kvPairs) {
					text = kvPairs[m.secretValueKVCursor].Value
				} else {
					text = strings.TrimSpace(rawVal)
				}
				if text == "" {
					return m, m.setStatusMessage("Nothing to copy")
				}
				m.secretClipboardText = text
				m.showSecretClipboardConfirm = true
				return m, nil
			case "x":
				secretName := "secret"
				if len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					secretName = m.secrets[m.selectedSecretIndex].Name
				}
				return m, m.exportSecretToEnvCmd(secretName, rawVal)
			case "S":
				m.loading = true
				return m, m.syncSecretsToSnapshotCmd()
			case "e", "u":
				m.showSecretValueModal = false
				m.showSecretUpdateModal = true
				m.secretUpdateStep = 0
				m.secretUpdateValueInput.SetValue(m.secretValueDisplay)
				m.secretUpdateValueInput.CursorEnd()
				m.secretUpdateValueInput.Focus()
				m.configureSecretsLayout()
				return m, nil
			case "j", "down":
				if kvActive {
					if len(kvPairs) > 0 {
						m.secretValueKVCursor = (m.secretValueKVCursor + 1) % len(kvPairs)
					}
					return m, nil
				}
				m.secretValueViewport.LineDown(1)
				return m, nil
			case "k", "up":
				if kvActive {
					if len(kvPairs) > 0 {
						m.secretValueKVCursor = (m.secretValueKVCursor - 1 + len(kvPairs)) % len(kvPairs)
					}
					return m, nil
				}
				m.secretValueViewport.LineUp(1)
				return m, nil
			case "pgdown":
				m.secretValueViewport.HalfPageDown()
				return m, nil
			case "pgup":
				m.secretValueViewport.HalfPageUp()
				return m, nil
			}
			var cmd tea.Cmd
			m.secretValueViewport, cmd = m.secretValueViewport.Update(msg)
			return m, cmd
		}

		if m.showSecretClipboardConfirm {
			switch msg.String() {
			case "y", "Y":
				m.showSecretClipboardConfirm = false
				return m, m.copySecretValueCmd()
			default:
				m.showSecretClipboardConfirm = false
				return m, nil
			}
		}

		if handled, cmd := m.handleCloudWatchModals(msg); handled {
			return m, cmd
		}
		if handled, cmd := m.handleEventBridgeModals(msg); handled {
			return m, cmd
		}

		if m.showServicesModal {
			switch msg.String() {
			case "esc":
				m.showServicesModal = false
				m.servicesModalErr = ""
				return m, nil
			case "up", "k":
				if len(m.servicesModalList) > 0 {
					m.servicesModalCursor = (m.servicesModalCursor - 1 + len(m.servicesModalList)) % len(m.servicesModalList)
				}
				return m, nil
			case "down", "j":
				if len(m.servicesModalList) > 0 {
					m.servicesModalCursor = (m.servicesModalCursor + 1) % len(m.servicesModalList)
				}
				return m, nil
			case " ", "space":
				if m.servicesModalCursor >= 0 && m.servicesModalCursor < len(m.servicesModalList) {
					m.servicesModalList[m.servicesModalCursor].checked = !m.servicesModalList[m.servicesModalCursor].checked
					m.servicesModalErr = ""
				}
				return m, nil
			case "a":
				allChecked := true
				for _, item := range m.servicesModalList {
					if !item.checked {
						allChecked = false
						break
					}
				}
				for i := range m.servicesModalList {
					m.servicesModalList[i].checked = !allChecked
				}
				m.servicesModalErr = ""
				return m, nil
			case "enter":
				var selected []string
				for _, item := range m.servicesModalList {
					if item.checked {
						selected = append(selected, item.arn)
					}
				}
				if len(selected) == 0 {
					m.servicesModalErr = "Select at least one service"
					return m, nil
				}
				normalized := domain.NormalizeEnabledServices(selected)
				if len(m.settingsInputs) > settingsFieldEnabledServices {
					m.settingsInputs[settingsFieldEnabledServices].SetValue(strings.Join(normalized, ","))
				}
				if m.config != nil {
					m.config.EnabledServices = normalized
				}
				m.showServicesModal = false
				m.servicesModalErr = ""
				if m.configUseCase != nil {
					newCfg := m.configFromSettingsInputs()
					m.loading = true
					return m, m.saveConfigCmd(newCfg)
				}
				m.ensureActiveTabVisible()
				return m, m.setStatusMessage("Enabled services updated")
			}
			return m, nil
		}

		if m.showSnapshotPathModal {
			switch msg.String() {
			case "esc":
				m.showSnapshotPathModal = false
				m.snapshotPickerInput.Blur()
				return m, nil
			case "tab", "shift+tab":
				if m.snapshotPickerMode == 0 {
					m.snapshotPickerMode = 1
					if strings.TrimSpace(m.snapshotPickerDir) != "" {
						m.snapshotPickerInput.SetValue(shortenHomePath(m.snapshotTargetPathForDir(m.snapshotPickerDir)))
					}
					m.snapshotPickerInput.Focus()
					m.snapshotPickerInput.CursorEnd()
					return m, nil
				}
				m.snapshotPickerMode = 0
				m.snapshotPickerInput.Blur()
				m.snapshotPickerLoading = true
				return m, m.loadSnapshotDirCmd(m.snapshotPickerInput.Value())
			case "ctrl+s":
				chosen := strings.TrimSpace(m.snapshotPickerInput.Value())
				if m.snapshotPickerMode == 0 && strings.TrimSpace(m.snapshotPickerDir) != "" {
					chosen = m.snapshotTargetPathForDir(m.snapshotPickerDir)
				}
				if chosen == "" {
					m.snapshotPickerErr = "Snapshot path cannot be empty"
					return m, nil
				}
				if len(m.settingsInputs) > settingsFieldSnapshotPath {
					m.settingsInputs[settingsFieldSnapshotPath].SetValue(chosen)
				}
				m.showSnapshotPathModal = false
				m.snapshotPickerInput.Blur()
				return m, m.setStatusMessage("Snapshot path updated (press [s] to save)")
			}

			if m.snapshotPickerMode == 1 {
				if msg.String() == "enter" {
					chosen := strings.TrimSpace(m.snapshotPickerInput.Value())
					if chosen == "" {
						m.snapshotPickerErr = "Snapshot path cannot be empty"
						return m, nil
					}
					if len(m.settingsInputs) > settingsFieldSnapshotPath {
						m.settingsInputs[settingsFieldSnapshotPath].SetValue(chosen)
					}
					m.showSnapshotPathModal = false
					m.snapshotPickerInput.Blur()
					return m, m.setStatusMessage("Snapshot path updated (press [s] to save)")
				}
				var cmd tea.Cmd
				m.snapshotPickerInput, cmd = m.snapshotPickerInput.Update(msg)
				m.snapshotPickerErr = ""
				return m, cmd
			}

			// Browse folders mode (mode == 0)
			switch msg.String() {
			case "up", "k":
				if len(m.snapshotPickerEntries) > 0 {
					m.snapshotPickerCursor = (m.snapshotPickerCursor - 1 + len(m.snapshotPickerEntries)) % len(m.snapshotPickerEntries)
				}
				return m, nil
			case "down", "j":
				if len(m.snapshotPickerEntries) > 0 {
					m.snapshotPickerCursor = (m.snapshotPickerCursor + 1) % len(m.snapshotPickerEntries)
				}
				return m, nil
			case "h", "left", "backspace":
				if m.snapshotPickerDir != "" {
					parent := filepath.Dir(m.snapshotPickerDir)
					if parent != m.snapshotPickerDir {
						m.snapshotPickerLoading = true
						return m, m.loadSnapshotDirCmd(parent)
					}
				}
				return m, nil
			case "enter", "l", "right":
				if m.snapshotPickerCursor >= 0 && m.snapshotPickerCursor < len(m.snapshotPickerEntries) {
					entry := m.snapshotPickerEntries[m.snapshotPickerCursor]
					if entry.IsUse {
						chosen := m.snapshotTargetPathForDir(entry.Path)
						if len(m.settingsInputs) > settingsFieldSnapshotPath {
							m.settingsInputs[settingsFieldSnapshotPath].SetValue(chosen)
						}
						m.showSnapshotPathModal = false
						m.snapshotPickerInput.Blur()
						return m, m.setStatusMessage("Snapshot path updated (press [s] to save)")
					}
					m.snapshotPickerLoading = true
					return m, m.loadSnapshotDirCmd(entry.Path)
				}
				return m, nil
			case "~":
				m.snapshotPickerLoading = true
				return m, m.loadSnapshotDirCmd("~")
			}
			return m, nil
		}

		if m.showExportModal {
			switch msg.String() {
			case "esc":
				m.showExportModal = false
				m.exportPathInput.Blur()
				m.exportPathInput.SetValue("")
				return m, nil
			case "tab", "shift+tab":
				if m.exportModalFocus == 0 {
					m.setExportMode(1)
				} else {
					m.setExportMode(0)
				}
				return m, nil
			case "enter":
				path := strings.TrimSpace(m.exportPathInput.Value())
				opts := m.exportOptions
				m.showExportModal = false
				m.exportPathInput.Blur()
				m.exportPathInput.SetValue("")
				if path != "" {
					m.loading = true
					return m, m.exportProfileCmd(path, opts)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.exportPathInput, cmd = m.exportPathInput.Update(msg)
				lower := strings.ToLower(strings.TrimSpace(m.exportPathInput.Value()))
				if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
					m.exportModalFocus = 1
					m.exportOptions = usecase.ArchiveSnapshotExportOptions()
				} else if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
					m.exportModalFocus = 0
					m.exportOptions = usecase.StructureSnapshotExportOptions()
				}
				return m, cmd
			}
		}

		if m.showImportModal {
			switch msg.String() {
			case "esc":
				m.showImportModal = false
				m.importPathInput.Blur()
				m.importPathInput.SetValue("")
				return m, nil
			case "enter":
				path := m.importPathInput.Value()
				m.showImportModal = false
				m.importPathInput.Blur()
				m.importPathInput.SetValue("")
				if path != "" {
					m.loading = true
					return m, m.importProfileCmd(path)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.importPathInput, cmd = m.importPathInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSingleExportModal {
			switch msg.String() {
			case "esc":
				m.showSingleExportModal = false
				m.singleExportPathInput.Blur()
				m.singleExportPathInput.SetValue("")
				return m, nil
			case "enter":
				path := m.singleExportPathInput.Value()
				m.showSingleExportModal = false
				m.singleExportPathInput.Blur()
				m.singleExportPathInput.SetValue("")
				if path != "" {
					m.loading = true
					return m, m.exportSingleResourceCmd(path)
				}
				return m, nil
			default:
				var cmd tea.Cmd
				m.singleExportPathInput, cmd = m.singleExportPathInput.Update(msg)
				return m, cmd
			}
		}

		if m.showSqsBatchSubModal {
			switch msg.String() {
			case "esc":
				m.showSqsBatchSubModal = false
				return m, nil
			case "up", "k":
				if m.sqsBatchSubCursor > 0 {
					m.sqsBatchSubCursor--
				}
				return m, nil
			case "down", "j":
				if m.sqsBatchSubCursor < len(m.sqsBatchSubList)-1 {
					m.sqsBatchSubCursor++
				}
				return m, nil
			case " ":
				if m.sqsBatchSubCursor < len(m.sqsBatchSubList) {
					m.sqsBatchSubList[m.sqsBatchSubCursor].checked =
						!m.sqsBatchSubList[m.sqsBatchSubCursor].checked
				}
				return m, nil
			case "enter":
				var selected []toggleOption
				for _, opt := range m.sqsBatchSubList {
					if opt.checked {
						selected = append(selected, opt)
					}
				}
				m.showSqsBatchSubModal = false
				if len(selected) > 0 && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
					qARN := m.queues[m.selectedQueueIndex].ARN
					m.loading = true
					return m, m.batchSubscribeSQSCmd(selected, qARN)
				}
				return m, nil
			}
			return m, nil
		}

		if m.showSqsMessagesDeleteConfirm {
			if msg.String() == "y" || msg.String() == "Y" {
				queueURL := m.sqsMessagesDeleteQueueURL
				handles := append([]string(nil), m.sqsMessagesDeleteHandles...)
				m.showSqsMessagesDeleteConfirm = false
				m.sqsMessagesDeleteHandles = nil
				m.loading = true
				return m, m.deleteSQSMessagesCmd(queueURL, handles)
			}
			m.showSqsMessagesDeleteConfirm = false
			m.sqsMessagesDeleteHandles = nil
			return m, nil
		}

		if m.showPeekModal {
			if msg.String() == "esc" || msg.String() == "enter" {
				m.showPeekModal = false
				m.peekMessages = nil
				m.selectedPeekIndex = 0
				return m, nil
			}
			if msg.String() == "j" || msg.String() == "down" {
				if len(m.peekMessages) > 0 && m.selectedPeekIndex < len(m.peekMessages)-1 {
					m.selectedPeekIndex++
				}
				return m, nil
			}
			if msg.String() == "k" || msg.String() == "up" {
				if m.selectedPeekIndex > 0 {
					m.selectedPeekIndex--
				}
				return m, nil
			}
			if msg.String() == "x" || msg.String() == "X" {
				if len(m.peekMessages) == 0 {
					return m, nil
				}
				handles := []string{m.peekMessages[m.selectedPeekIndex].ReceiptHandle}
				if msg.String() == "X" {
					handles = nil
					for _, pm := range m.peekMessages {
						if pm.ReceiptHandle != "" {
							handles = append(handles, pm.ReceiptHandle)
						}
					}
				}
				if len(handles) == 0 {
					return m, nil
				}
				if len(m.queues) == 0 || m.selectedQueueIndex >= len(m.queues) {
					return m, nil
				}
				m.sqsMessagesDeleteQueueURL = m.queues[m.selectedQueueIndex].URL
				m.sqsMessagesDeleteHandles = append([]string(nil), handles...)
				m.showSqsMessagesDeleteConfirm = true
				return m, nil
			}
			return m, nil
		}

		if m.showHelpModal {
			return m.handleHelpKeys(msg)
		}

		if m.showLogsModal {
			switch msg.String() {
			case "esc", "o":
				m.showLogsModal = false
				m.clearSelection()
				return m, nil
			case "up", "k":
				if m.commandLogCursor > 0 {
					m.commandLogCursor--
					m.refreshLogViewport()
				}
				return m, nil
			case "down", "j":
				if m.commandLogCursor < len(m.commandLogs)-1 {
					m.commandLogCursor++
					m.refreshLogViewport()
				}
				return m, nil
			case "space":
				return m, m.toggleSelection()
			case "y":
				return m, m.copySelectedTextCmd()
			}
			return m, nil
		}

		if m.showProfileModal {
			switch msg.String() {
			case "esc":
				if m.profileCreateInput.Focused() {
					m.profileCreateInput.Blur()
					m.profileCreateInput.SetValue("")
					return m, nil
				}
				m.showProfileModal = false
				m.profileCreateInput.Blur()
				m.profileCreateInput.SetValue("")
				return m, nil
			case "up", "k":
				if m.profileCreateInput.Focused() {
					return m, nil
				}
				if m.profileCursor > 0 {
					m.profileCursor--
				}
				return m, nil
			case "down", "j":
				if m.profileCreateInput.Focused() {
					return m, nil
				}
				if m.profileCursor < len(m.profileList)-1 {
					m.profileCursor++
				}
				return m, nil
			case "enter":
				if m.profileCreateInput.Focused() {
					name := strings.TrimSpace(m.profileCreateInput.Value())
					m.profileCreateInput.Blur()
					m.profileCreateInput.SetValue("")
					if name == "" {
						return m, nil
					}
					m.showProfileModal = false
					m.loading = true
					return m, m.saveProfileCmd(name, m.configFromSettingsInputs())
				}
				if m.profileCursor < len(m.profileList) {
					name := m.profileList[m.profileCursor]
					m.showProfileModal = false
					m.loading = true
					return m, m.switchProfileCmd(name)
				}
				return m, nil
			case "c":
				if m.profileCreateInput.Focused() {
					var cmd tea.Cmd
					m.profileCreateInput, cmd = m.profileCreateInput.Update(msg)
					return m, cmd
				}
				m.profileCreateInput.Focus()
				return m, nil
			case "d", "delete":
				if m.profileCreateInput.Focused() {
					return m, nil
				}
				if m.profileCursor < len(m.profileList) {
					m.profileDeleteName = m.profileList[m.profileCursor]
					m.showProfileModal = false
					m.showProfileDeleteConfirm = true
				}
				return m, nil
			default:
				if m.profileCreateInput.Focused() {
					var cmd tea.Cmd
					m.profileCreateInput, cmd = m.profileCreateInput.Update(msg)
					return m, cmd
				}
				return m, nil
			}
		}

		if m.showProfileDeleteConfirm {
			switch msg.String() {
			case "y", "Y":
				name := m.profileDeleteName
				m.showProfileDeleteConfirm = false
				m.profileDeleteName = ""
				m.loading = true
				return m, m.deleteProfileCmd(name)
			default:
				m.showProfileDeleteConfirm = false
				m.profileDeleteName = ""
				return m, nil
			}
		}

		if m.showMultiDeleteConfirm {
			switch msg.String() {
			case "y", "Y":
				return m, m.executeMultiDeleteCmd()
			default:
				m.showMultiDeleteConfirm = false
				m.clearMultiSelect()
				return m, nil
			}
		}

		if m.showInspectionModal {
			switch msg.String() {
			case "esc", "enter":
				m.showInspectionModal = false
				return m, nil
			case "up", "k":
				m.inspectionViewport.LineUp(1)
				return m, nil
			case "down", "j":
				m.inspectionViewport.LineDown(1)
				return m, nil
			case "pgup", "b":
				m.inspectionViewport.HalfViewUp()
				return m, nil
			case "pgdown", "f":
				m.inspectionViewport.HalfViewDown()
				return m, nil
			case "o":
				m.showInspectionModal = false
				m.showLogsModal = true
				m.refreshLogViewport()
				return m, nil
			}
			return m, nil
		}

		if m.activeTab == panelConfig {
			if m.settingsFocus != focusSettingsFields && m.settingsFocus != focusSettingsActions {
				m.settingsFocus = focusSettingsFields
			}
			if m.settingsEditMode {
				switch msg.String() {
				case "esc":
					m.settingsInputs[m.focusedInput].Blur()
					m.settingsEditMode = false
					m.syncSettingsInputsFromConfig()
					return m, nil
				case "enter":
					m.settingsInputs[m.focusedInput].Blur()
					m.settingsEditMode = false
					newCfg := m.configFromSettingsInputs()
					m.loading = true
					return m, m.saveConfigCmd(newCfg)
				case "tab":
					m.settingsInputs[m.focusedInput].Blur()
					for range len(m.settingsInputs) {
						m.focusedInput = (m.focusedInput + 1) % len(m.settingsInputs)
						if m.focusedInput != settingsFieldUseMock && m.focusedInput != settingsFieldSnapshotPath && m.focusedInput != settingsFieldEnabledServices {
							break
						}
					}
					m.syncSettingsInputWidth()
					m.settingsInputs[m.focusedInput].Focus()
					m.settingsInputs[m.focusedInput].CursorEnd()
					return m, nil
				case "shift+tab":
					m.settingsInputs[m.focusedInput].Blur()
					for range len(m.settingsInputs) {
						m.focusedInput = (m.focusedInput - 1 + len(m.settingsInputs)) % len(m.settingsInputs)
						if m.focusedInput != settingsFieldUseMock && m.focusedInput != settingsFieldSnapshotPath && m.focusedInput != settingsFieldEnabledServices {
							break
						}
					}
					m.syncSettingsInputWidth()
					m.settingsInputs[m.focusedInput].Focus()
					m.settingsInputs[m.focusedInput].CursorEnd()
					return m, nil
				default:
					var cmd tea.Cmd
					m.settingsInputs[m.focusedInput], cmd = m.settingsInputs[m.focusedInput].Update(msg)
					return m, cmd
				}
			} else {
				actions := m.settingsQuickActions()
				switch msg.String() {
				case "tab", "shift+tab":
					if m.settingsFocus == focusSettingsFields {
						m.settingsFocus = focusSettingsActions
						if m.settingsActionIndex >= len(actions) {
							m.settingsActionIndex = 0
						}
					} else {
						m.settingsFocus = focusSettingsFields
					}
					return m, nil
				case "right", "l":
					if m.settingsFocus == focusSettingsFields {
						m.settingsFocus = focusSettingsActions
						if m.settingsActionIndex >= len(actions) {
							m.settingsActionIndex = 0
						}
					}
					return m, nil
				case "left", "h", "esc":
					if m.settingsFocus == focusSettingsActions {
						m.settingsFocus = focusSettingsFields
						return m, nil
					}
					if msg.String() == "left" || msg.String() == "h" {
						return m, nil
					}
				case "down", "j":
					if m.settingsFocus == focusSettingsActions {
						if len(actions) > 0 {
							m.settingsActionIndex = (m.settingsActionIndex + 1) % len(actions)
						}
						return m, nil
					}
					if len(m.settingsInputs) > 0 {
						m.focusedInput = (m.focusedInput + 1) % len(m.settingsInputs)
					}
					return m, nil
				case "up", "k":
					if m.settingsFocus == focusSettingsActions {
						if len(actions) > 0 {
							m.settingsActionIndex = (m.settingsActionIndex - 1 + len(actions)) % len(actions)
						}
						return m, nil
					}
					if len(m.settingsInputs) > 0 {
						m.focusedInput = (m.focusedInput - 1 + len(m.settingsInputs)) % len(m.settingsInputs)
					}
					return m, nil
				case "enter":
					if m.settingsFocus == focusSettingsActions {
						if m.settingsActionIndex >= 0 && m.settingsActionIndex < len(actions) {
							return m, m.executeSettingsAction(actions[m.settingsActionIndex].Kind)
						}
						return m, nil
					}
					switch m.focusedInput {
					case settingsFieldUseMock:
						return m, m.toggleSettingsMockMode()
					case settingsFieldEnabledServices:
						m.openServicesModal()
						return m, nil
					case settingsFieldSnapshotPath:
						return m, m.openSnapshotPathModal()
					}
					m.syncSettingsInputWidth()
					m.settingsEditMode = true
					m.settingsInputs[m.focusedInput].Focus()
					m.settingsInputs[m.focusedInput].CursorEnd()
					return m, nil
				case " ", "space":
					if m.settingsFocus == focusSettingsActions {
						if m.settingsActionIndex >= 0 && m.settingsActionIndex < len(actions) {
							return m, m.executeSettingsAction(actions[m.settingsActionIndex].Kind)
						}
						return m, nil
					}
					switch m.focusedInput {
					case settingsFieldUseMock:
						return m, m.toggleSettingsMockMode()
					case settingsFieldEnabledServices:
						m.openServicesModal()
						return m, nil
					case settingsFieldSnapshotPath:
						return m, m.openSnapshotPathModal()
					}
					return m, nil
				case "s":
					return m, m.executeSettingsAction(settingsActionSave)
				case "t":
					return m, m.executeSettingsAction(settingsActionTest)
				case "P":
					return m, m.executeSettingsAction(settingsActionPreset)
				}

				if key.Matches(msg, keys.ProfileExport) {
					return m, m.executeSettingsAction(settingsActionExport)
				}
				if key.Matches(msg, keys.ProfileImport) {
					return m, m.executeSettingsAction(settingsActionImport)
				}
			}
		}

		if m.activeTab == panelSecrets && !m.showSecretCreateModal && !m.showSecretUpdateModal && !m.showSecretDeleteConfirm && !m.showSecretRestoreConfirm && !m.showSecretPromoteConfirm && !m.showSecretClipboardConfirm && !m.showSecretValueModal {
			switch msg.String() {
			case "up", "k":
				m.moveSelectionUp()
				if m.secretsFocus == focusSecrets {
					return m, m.triggerSubpanelLoadCmd()
				}
				return m, nil
			case "down", "j":
				m.moveSelectionDown()
				if m.secretsFocus == focusSecrets {
					return m, m.triggerSubpanelLoadCmd()
				}
				return m, nil
			case "right", "l":
				if m.secretsFocus == focusSecrets && len(m.secretVersions) > 0 {
					m.secretsFocus = focusSecretVersions
					if m.selectedSecretVersionIndex >= len(m.secretVersions) {
						m.selectedSecretVersionIndex = 0
					}
					return m, nil
				}
			case "left", "h", "esc":
				if m.secretsFocus == focusSecretVersions {
					m.secretsFocus = focusSecrets
					return m, nil
				}
			case "enter", "v":
				if m.secretsFocus == focusSecrets && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					m.configureSecretsLayout()
					_, isJSON := parseSecretJSONPairs(m.secretValueCopyText())
					m.secretValueKVMode = isJSON
					m.secretValueMasked = true
					m.secretValueKVCursor = 0
					m.showSecretValueModal = true
					return m, nil
				}
				if m.secretsFocus == focusSecretVersions && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) && len(m.secretVersions) > 0 && m.selectedSecretVersionIndex < len(m.secretVersions) {
					secretID := m.secrets[m.selectedSecretIndex].ARN
					versionID := m.secretVersions[m.selectedSecretVersionIndex].VersionID
					m.loading = true
					return m, m.loadSecretVersionValueCmd(secretID, versionID)
				}
			case "c":
				m.configureSecretsLayout()
				m.showSecretCreateModal = true
				m.secretCreateStep = 0
				m.secretCreateNameInput.SetValue("")
				m.secretCreateValueInput.SetValue("")
				m.secretCreateNameInput.Focus()
				m.secretCreateValueInput.Blur()
				return m, nil
			case "u":
				if m.secretsFocus == focusSecrets && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					m.configureSecretsLayout()
					m.showSecretUpdateModal = true
					m.secretUpdateStep = 0
					m.secretUpdateValueInput.SetValue(m.secretValueDisplay)
					m.secretUpdateValueInput.CursorEnd()
					m.secretUpdateValueInput.Focus()
					return m, nil
				}
			case "d":
				if m.secretsFocus == focusSecrets && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					m.secretDeleteID = m.secrets[m.selectedSecretIndex].ARN
					m.secretDeleteName = m.secrets[m.selectedSecretIndex].Name
					m.showSecretDeleteConfirm = true
					return m, nil
				}
			case "R":
				if m.secretsFocus == focusSecrets && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					m.secretDeleteID = m.secrets[m.selectedSecretIndex].ARN
					m.secretDeleteName = m.secrets[m.selectedSecretIndex].Name
					m.showSecretRestoreConfirm = true
					return m, nil
				}
			case "S":
				m.loading = true
				return m, m.syncSecretsToSnapshotCmd()
			case "x":
				if m.secretsFocus == focusSecrets && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
					return m, m.exportSecretToEnvCmd(m.secrets[m.selectedSecretIndex].Name, m.secretValueCopyText())
				}
			case "r":
				if m.secretsFocus == focusSecretVersions && len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) && len(m.secretVersions) > 0 && m.selectedSecretVersionIndex < len(m.secretVersions) {
					version := m.secretVersions[m.selectedSecretVersionIndex]
					if m.secretVersionIsCurrent(version) {
						return m, m.setStatusMessage("Version is already current")
					}
					m.secretPromoteSecretID = m.secrets[m.selectedSecretIndex].ARN
					m.secretPromoteVersionID = version.VersionID
					m.secretPromoteVersionLabel = secretVersionVisualLabel(m.selectedSecretVersionIndex, version)
					m.secretPromoteCurrentID = m.currentSecretVersionID()
					if idx := m.currentSecretCurrentVersionIndex(); idx >= 0 {
						m.secretPromoteCurrentLabel = secretVersionVisualLabel(idx, m.secretVersions[idx])
					} else {
						m.secretPromoteCurrentLabel = ""
					}
					m.showSecretPromoteConfirm = true
					return m, nil
				}
			}
		}

		if m.activeTab == panelCloudWatch {
			if handled, cmd := m.handleCloudWatchKey(msg); handled {
				return m, cmd
			}
		}

		if m.activeTab == panelEventBridge {
			if handled, cmd := m.handleEventBridgeKey(msg); handled {
				return m, cmd
			}
		}

		if m.isFilterActive() {
			switch msg.String() {
			case "esc":
				m.deactivateFilter()
				return m, nil
			case "enter":
				m.commitFilter()
				return m, nil
			default:
				var cmd tea.Cmd
				m.updateFilterInput(msg)
				return m, cmd
			}
		}

		switch {
		case key.Matches(msg, keys.Quit):
			return m, tea.Quit

		case key.Matches(msg, keys.CommandPalette):
			return m, m.openCommandPalette()

		case msg.String() == "?":
			m.showHelpModal = !m.showHelpModal
			if m.showHelpModal {
				m.helpSearchInput.Reset()
				m.refreshHelpViewport()
				m.helpViewport.GotoTop()
				return m, m.helpSearchInput.Focus()
			}
			m.helpSearchInput.Blur()
			return m, nil

		case key.Matches(msg, keys.CommandLog):
			m.showLogsModal = true
			m.refreshLogViewport()
			return m, nil

		case key.Matches(msg, keys.Profile):
			m.showProfileModal = true
			m.profileCreateInput.SetValue("")
			m.profileCreateInput.Blur()
			return m, m.listProfilesCmd()

		case key.Matches(msg, keys.TabS3):
			if panel, ok := m.panelForTabIndex(1); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case key.Matches(msg, keys.TabSQS):
			if panel, ok := m.panelForTabIndex(2); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case key.Matches(msg, keys.TabSNS):
			if panel, ok := m.panelForTabIndex(3); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case key.Matches(msg, keys.TabSecrets):
			if panel, ok := m.panelForTabIndex(4); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case key.Matches(msg, keys.TabConfig):
			if panel, ok := m.panelForTabIndex(5); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case msg.String() == "6":
			if panel, ok := m.panelForTabIndex(6); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case msg.String() == "7":
			if panel, ok := m.panelForTabIndex(7); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case msg.String() == "8":
			if panel, ok := m.panelForTabIndex(8); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case msg.String() == "9":
			if panel, ok := m.panelForTabIndex(9); ok {
				return m, m.activatePanel(panel)
			}
			return m, nil

		case msg.String() == "0":
			return m, m.activatePanel(panelConfig)

		case msg.String() == "[":
			return m, m.cycleTab(-1)

		case msg.String() == "]":
			return m, m.cycleTab(1)

		case msg.String() == "space":
			return m, m.toggleMultiSelectCmd()

		case msg.String() == "y":
			if m.activeTab == panelS3 && !m.selectionActive {
				return m, m.copyS3PathCmd()
			}
			return m, m.copySelectedTextCmd()

		case key.Matches(msg, keys.CopyARN):
			return m, m.copyResourceARNCmd()

		case key.Matches(msg, keys.ToggleTheme):
			next := m.cycleTheme()
			return m, m.pushToastCmd(themeLabel(next)+" theme enabled", ToastInfo)

		case key.Matches(msg, keys.Filter):
			if !m.isFilterActive() && m.activeTab != panelConfig {
				m.activateFilter()
				return m, nil
			}

		case key.Matches(msg, keys.Sort):
			if m.activeTab != panelConfig {
				return m, m.cycleSort()
			}

		case msg.String() == "esc" && m.selectionActive:
			m.clearSelection()
			m.clearMultiSelect()
			return m, nil

		case msg.String() == "esc" && m.multiSelectActive:
			m.clearMultiSelect()
			return m, nil

		case msg.String() == "<" || msg.String() == ",":
			if m.activeTab != panelConfig {
				m.setActivePanelRatio(m.leftPanelRatio - 0.05)
				if m.config != nil {
					m.config.LeftPanelRatio = m.leftPanelRatio
					m.loading = true
					return m, m.saveConfigCmd(m.config)
				}
			}
			return m, nil

		case msg.String() == ">" || msg.String() == ".":
			if m.activeTab != panelConfig {
				m.setActivePanelRatio(m.leftPanelRatio + 0.05)
				if m.config != nil {
					m.config.LeftPanelRatio = m.leftPanelRatio
					m.loading = true
					return m, m.saveConfigCmd(m.config)
				}
			}
			return m, nil

		case key.Matches(msg, keys.Up):
			m.moveSelectionUp()
			return m, m.triggerSubpanelLoadCmd()

		case key.Matches(msg, keys.Down):
			m.moveSelectionDown()
			return m, m.triggerSubpanelLoadCmd()

		case key.Matches(msg, keys.Right):
			switch m.activeTab {
			case panelS3:
				if m.s3Focus == focusBuckets {
					m.s3Focus = focusObjects
					m.selectedObjectIndex = 0
				}
			case panelSQS:
				if m.sqsFocus == focusQueues && len(m.queueSubscriptions) > 0 {
					m.sqsFocus = focusQueueSubs
					m.selectedQueueSubIndex = 0
				}
			case panelSNS:
				if m.snsSubFocus == focusTopics && len(m.topics) > 0 {
					m.snsSubFocus = focusSubs
					m.selectedSubIndex = 0
				}
			}

		case key.Matches(msg, keys.Enter):
			switch m.activeTab {
			case panelSQS, panelSNS:
				m.loading = true
				return m, m.openInspectionCmd()
			case panelS3:
				if m.s3Focus == focusBuckets {
					m.s3Focus = focusObjects
					m.selectedObjectIndex = 0
				} else if m.s3Focus == focusObjects && m.selectedObjectIndex < len(m.objects) {
					obj := m.objects[m.selectedObjectIndex]
					if strings.HasSuffix(obj.Key, "/") {
						m.prefixStack = append(m.prefixStack, m.currentPrefix)
						m.currentPrefix = obj.Key
						m.s3ObjectsLoadedFor = ""
						bucket := m.selectedS3BucketName()
						return m, m.loadS3ObjectsCmd(bucket)
					}
				}
			}

		case key.Matches(msg, keys.Left) || key.Matches(msg, keys.Esc):
			if key.Matches(msg, keys.Esc) {
				if f := m.currentFilterState(); f != nil && f.HasQuery() {
					f.Clear()
					m.clampSelections()
					return m, nil
				}
			}
			switch m.activeTab {
			case panelS3:
				if m.s3Focus == focusObjects && len(m.prefixStack) > 0 {
					m.currentPrefix = m.prefixStack[len(m.prefixStack)-1]
					m.prefixStack = m.prefixStack[:len(m.prefixStack)-1]
					m.s3ObjectsLoadedFor = ""
					bucket := m.selectedS3BucketName()
					return m, m.loadS3ObjectsCmd(bucket)
				}
				if m.s3Focus == focusObjects {
					m.s3Focus = focusBuckets
				}
			case panelSQS:
				if m.sqsFocus == focusQueueSubs {
					m.sqsFocus = focusQueues
				}
			case panelSNS:
				if m.snsSubFocus == focusSubs {
					m.snsSubFocus = focusTopics
				}
			}

		case msg.String() == "backspace":
			if m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.prefixStack) > 0 {
				m.currentPrefix = m.prefixStack[len(m.prefixStack)-1]
				m.prefixStack = m.prefixStack[:len(m.prefixStack)-1]
				m.s3ObjectsLoadedFor = ""
				bucket := m.selectedS3BucketName()
				return m, m.loadS3ObjectsCmd(bucket)
			}

		case msg.String() == "tab":
			switch m.activeTab {
			case panelS3:
				if m.s3Focus == focusBuckets {
					m.s3Focus = focusObjects
					if m.selectedObjectIndex >= len(m.objects) {
						m.selectedObjectIndex = 0
					}
				} else {
					m.s3Focus = focusBuckets
				}
				return m, nil
			case panelSQS:
				if m.sqsFocus == focusQueues {
					if len(m.queueSubscriptions) > 0 {
						m.sqsFocus = focusQueueSubs
						m.selectedQueueSubIndex = 0
					}
				} else {
					m.sqsFocus = focusQueues
				}
				return m, nil
			case panelSNS:
				if m.snsSubFocus == focusTopics {
					if len(m.subscriptions) > 0 {
						m.snsSubFocus = focusSubs
						m.selectedSubIndex = 0
					}
				} else {
					m.snsSubFocus = focusTopics
				}
				return m, nil
			case panelSecrets:
				if m.secretsFocus == focusSecrets {
					if len(m.secretVersions) > 0 {
						m.secretsFocus = focusSecretVersions
						m.selectedSecretVersionIndex = 0
					}
				} else {
					m.secretsFocus = focusSecrets
				}
				return m, nil
			}

		case key.Matches(msg, keys.S3Delete) || key.Matches(msg, keys.SQSDelete) || key.Matches(msg, keys.SNSDelete) || key.Matches(msg, keys.SQSSubDelete):
			if m.multiSelectActive && m.multiSelectCountForPanel() > 0 {
				switch m.selectionContext {
				case selectionS3Buckets:
					m.showMultiDeleteConfirm = true
					m.multiDeleteLabel = fmt.Sprintf("%d bucket(s)", m.s3MultiSelected.count())
					m.multiDeleteKind = multiDelS3Buckets
					return m, nil
				case selectionS3Objects:
					m.showMultiDeleteConfirm = true
					m.multiDeleteLabel = fmt.Sprintf("%d object(s)", m.s3ObjectsMultiSelected.count())
					m.multiDeleteKind = multiDelS3Objects
					return m, nil
				case selectionSQSQueues:
					m.showMultiDeleteConfirm = true
					m.multiDeleteLabel = fmt.Sprintf("%d queue(s)", m.sqsMultiSelected.count())
					m.multiDeleteKind = multiDelSQSQueues
					return m, nil
				case selectionSNSTopics:
					m.showMultiDeleteConfirm = true
					m.multiDeleteLabel = fmt.Sprintf("%d topic(s)", m.snsMultiSelected.count())
					m.multiDeleteKind = multiDelSNSTopics
					return m, nil
				case selectionSecrets:
					m.showMultiDeleteConfirm = true
					m.multiDeleteLabel = fmt.Sprintf("%d secret(s)", m.secretsMultiSelected.count())
					m.multiDeleteKind = multiDelSecrets
					return m, nil
				default:
					m.clearMultiSelect()
				}
			}
			switch m.activeTab {
			case panelS3:
				if m.s3Focus == focusObjects && len(m.objects) > 0 && m.selectedObjectIndex < len(m.objects) && m.selectedBucketIndex < len(m.buckets) {
					m.s3DeleteBucket = m.buckets[m.selectedBucketIndex].Name
					m.s3DeleteKey = m.objects[m.selectedObjectIndex].Key
					m.s3DeleteIsBucket = false
					m.showS3ConfirmDelete = true
					return m, nil
				} else if m.s3Focus == focusBuckets && len(m.buckets) > 0 && m.selectedBucketIndex < len(m.buckets) {
					m.s3DeleteBucket = m.buckets[m.selectedBucketIndex].Name
					m.s3DeleteKey = ""
					m.s3DeleteIsBucket = true
					m.showS3ConfirmDelete = true
					return m, nil
				}
			case panelSQS:
				if m.sqsFocus == focusQueues && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
					q := m.queues[m.selectedQueueIndex]
					m.sqsDeleteQueueURL = q.URL
					m.sqsDeleteQueueName = q.Name
					m.showSqsConfirmDelete = true
					return m, nil
				} else if m.sqsFocus == focusQueueSubs && len(m.queueSubscriptions) > 0 && m.selectedQueueSubIndex < len(m.queueSubscriptions) {
					sub := m.queueSubscriptions[m.selectedQueueSubIndex]
					m.sqsDeleteSubARN = sub.ARN
					m.sqsDeleteSubLabel = sub.TopicARN
					m.showSqsSubDeleteConfirm = true
					return m, nil
				}
			case panelSNS:
				if m.snsSubFocus == focusTopics && len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
					m.snsDeleteARN = m.topics[m.selectedTopicIndex].ARN
					m.snsDeleteLabel = m.topics[m.selectedTopicIndex].Name
					m.snsDeleteIsTopic = true
					m.showSnsConfirmDelete = true
					return m, nil
				} else if m.snsSubFocus == focusSubs && len(m.subscriptions) > 0 && m.selectedSubIndex < len(m.subscriptions) {
					m.snsDeleteARN = m.subscriptions[m.selectedSubIndex].ARN
					m.snsDeleteLabel = m.subscriptions[m.selectedSubIndex].Endpoint
					m.snsDeleteIsTopic = false
					m.showSnsConfirmDelete = true
					return m, nil
				}
			}

		case key.Matches(msg, keys.S3Presign) && m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.objects) > 0 && m.selectedBucketIndex < len(m.buckets) && m.selectedObjectIndex < len(m.objects):
			bucket := m.buckets[m.selectedBucketIndex].Name
			keyStr := m.objects[m.selectedObjectIndex].Key

			return m, m.openPresignedURLCmd(bucket, keyStr)

		case key.Matches(msg, keys.S3Download):
			if m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.objects) > 0 && m.selectedBucketIndex < len(m.buckets) && m.selectedObjectIndex < len(m.objects) {
				bucket := m.buckets[m.selectedBucketIndex].Name
				keyStr := m.objects[m.selectedObjectIndex].Key
				return m, tea.Batch(m.setStatusMessage("Starting S3 download..."), m.downloadS3ObjectCmd(bucket, keyStr))
			}

		case key.Matches(msg, keys.S3Upload):
			if m.activeTab == panelS3 && len(m.buckets) > 0 {
				m.showS3UploadModal = true
				m.s3UploadFocus = 0
				m.s3UploadPathInput.Focus()
				m.s3UploadKeyInput.Blur()
				if m.selectedObjectIndex < len(m.objects) && m.s3Focus == focusObjects {
					m.s3UploadKeyInput.SetValue(m.objects[m.selectedObjectIndex].Key)
				} else {
					m.s3UploadKeyInput.SetValue("")
				}
				return m, nil
			}

		case key.Matches(msg, keys.S3Preview):
			if m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.objects) > 0 && m.selectedBucketIndex < len(m.buckets) && m.selectedObjectIndex < len(m.objects) {
				m.showS3PreviewModal = true
				return m, nil
			}

		case key.Matches(msg, keys.S3Version):
			if m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.objects) > 0 && m.selectedBucketIndex < len(m.buckets) && m.selectedObjectIndex < len(m.objects) {
				bucket := m.selectedS3BucketName()
				key := m.objects[m.selectedObjectIndex].Key
				m.showVersionsModal = true
				m.selectedVersionIndex = 0
				m.loading = true
				return m, m.loadS3ObjectVersionsCmd(bucket, key)
			}

		case key.Matches(msg, keys.S3Folder):
			if m.activeTab == panelS3 && m.s3Focus == focusObjects && len(m.buckets) > 0 {
				m.showS3CreateFolderModal = true
				if m.selectedObjectIndex < len(m.objects) {
					keyStr := m.objects[m.selectedObjectIndex].Key
					if idx := strings.LastIndex(keyStr, "/"); idx >= 0 {
						m.s3FolderInput.SetValue(keyStr[:idx+1])
					} else {
						m.s3FolderInput.SetValue("")
					}
				} else {
					m.s3FolderInput.SetValue("")
				}
				m.s3FolderInput.Focus()
				return m, nil
			}

		case key.Matches(msg, keys.SQSPurge):
			if m.activeTab == panelSQS && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
				queue := m.queues[m.selectedQueueIndex]
				m.sqsPurgeQueueURL = queue.URL
				m.sqsPurgeQueueName = queue.Name
				m.showSqsPurgeConfirm = true
				return m, nil
			}

		case key.Matches(msg, keys.SQSPurgeAll):
			if m.activeTab == panelSQS && len(m.queues) > 0 {
				m.showSqsPurgeAllConfirm = true
				return m, nil
			}

		case key.Matches(msg, keys.SQSView):
			if m.activeTab == panelSQS && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
				qURL := m.queues[m.selectedQueueIndex].URL
				m.loading = true
				return m, m.peekSQSMessagesCmd(qURL)
			}

		case key.Matches(msg, keys.SQSSend):
			if m.activeTab == panelSQS && len(m.queues) > 0 {
				m.showSqsSendModal = true
				m.sqsSendMessageInput.Focus()
				return m, nil
			} else if m.activeTab == panelSNS && len(m.topics) > 0 {
				m.showSnsPublishModal = true
				m.snsPublishInput.Focus()

				var attrHints []string
				for _, sub := range m.subscriptions {
					for attr, vals := range sub.FilterPolicy {
						attrHints = append(attrHints, attr+"="+strings.Join(vals, ","))
					}
				}
				if len(attrHints) > 0 {
					m.snsPublishAttrsInput.SetValue(strings.Join(attrHints, ", "))
				} else {
					m.snsPublishAttrsInput.SetValue("")
				}
				return m, nil
			}

		case key.Matches(msg, keys.S3Create) || key.Matches(msg, keys.SQSCreate) || key.Matches(msg, keys.SNSCreate):
			switch m.activeTab {
			case panelS3:
				if m.s3Focus == focusBuckets {
					m.showS3CreateModal = true
					m.s3CreateInput.Focus()
					return m, nil
				}
			case panelSQS:
				m.showSqsCreateModal = true
				m.sqsCreateInput.Focus()
				return m, nil
			case panelSNS:
				if m.snsSubFocus == focusTopics {
					m.showSnsCreateTopicModal = true
					m.snsCreateTopicInput.Focus()
					return m, nil
				} else if m.snsSubFocus == focusSubs && len(m.topics) > 0 {
					return m, m.setErrorMessage("Direct SNS topic-to-topic subscriptions are not supported. Subscribe the destination SQS queue from the SQS panel.")
				}
			}

		case key.Matches(msg, keys.SNSEdit):
			if m.activeTab == panelSNS && m.snsSubFocus == focusSubs && len(m.subscriptions) > 0 && m.selectedSubIndex < len(m.subscriptions) {
				sub := m.subscriptions[m.selectedSubIndex]
				currentVal := ""
				if len(sub.FilterPolicy) > 1 {
					if fpJSON, err := json.Marshal(sub.FilterPolicy); err == nil {
						currentVal = string(fpJSON)
					}
				} else if et, ok := sub.FilterPolicy["event_type"]; ok {
					currentVal = strings.Join(et, ", ")
				} else if len(sub.FilterPolicy) == 1 {
					for k, v := range sub.FilterPolicy {
						currentVal = fmt.Sprintf("%s=%s", k, strings.Join(v, ","))
					}
				}
				m.snsSubEditScope = sub.FilterScope
				if m.snsSubEditScope == "" {
					m.snsSubEditScope = domain.SubscriptionFilterScopeMessageBody
				}
				m.snsSubEditInput.SetValue(currentVal)
				m.showSnsSubEditModal = true
				m.snsSubEditInput.Focus()
				return m, nil
			}

		case key.Matches(msg, keys.SQSRedrive):
			if m.activeTab == panelSQS && m.sqsFocus == focusQueues && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
				sourceQueue := m.queues[m.selectedQueueIndex]
				var targets []domain.SQSQueue
				for _, q := range m.queues {
					if q.URL != sourceQueue.URL {
						targets = append(targets, q)
					}
				}
				if len(targets) == 0 {
					return m, m.setErrorMessage("No destination queue available for redrive.")
				}
				targetIdx := 0
				baseName := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(sourceQueue.Name), "-dlq"), "_dlq")
				baseName = strings.TrimSuffix(strings.TrimSuffix(baseName, "-dead-letter"), "_dead_letter")
				for i, t := range targets {
					if strings.EqualFold(t.Name, baseName) {
						targetIdx = i
						break
					}
				}
				m.sqsRedriveSourceURL = sourceQueue.URL
				m.sqsRedriveSourceName = sourceQueue.Name
				m.sqsRedriveTargetList = targets
				m.sqsRedriveTargetIndex = targetIdx
				m.showSqsRedriveModal = true
				return m, nil
			}

		case key.Matches(msg, keys.SNSBatch) || key.Matches(msg, keys.SQSBatchSubscribe):
			switch m.activeTab {
			case panelSNS:
				if m.snsSubFocus == focusSubs && len(m.topics) > 0 {
					return m, m.setErrorMessage("Direct SNS topic-to-topic subscriptions are not supported. Subscribe the destination SQS queue from the SQS panel.")
				}
			case panelSQS:
				if len(m.queues) > 0 && len(m.topics) > 0 {
					var opts []toggleOption
					for _, t := range m.topics {
						opts = append(opts, toggleOption{
							label: t.Name,
							arn:   t.ARN,
						})
					}
					m.sqsBatchSubList = opts
					m.sqsBatchSubCursor = 0
					m.showSqsBatchSubModal = true
					return m, nil
				}
			}

		case msg.String() == "e" && m.canSingleExport():
			m.singleExportPathInput.SetValue(usecase.DefaultSnapshotPath())
			m.showSingleExportModal = true
			m.singleExportPathInput.Focus()
			return m, nil

		case key.Matches(msg, keys.SNSImportYaml):
			if m.activeTab == panelSNS && m.snsSubFocus == focusSubs {
				if len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
					m.snsYamlCurrentTopicARN = m.topics[m.selectedTopicIndex].ARN
				}
				content := ""
				if m.snsYamlSavedContent != nil {
					content = m.snsYamlSavedContent[m.snsYamlCurrentTopicARN]
				}
				m.snsYamlImportTextarea.SetValue(content)

				taWidth := m.width - 14
				if taWidth < 40 {
					taWidth = 40
				}
				if taWidth > 100 {
					taWidth = 100
				}
				m.snsYamlImportTextarea.SetWidth(taWidth)
				taHeight := m.height - 14
				if taHeight < 8 {
					taHeight = 8
				}
				if taHeight > 24 {
					taHeight = 24
				}
				m.snsYamlImportTextarea.SetHeight(taHeight)

				m.showSnsYamlImportModal = true
				m.snsYamlImportTextarea.Focus()
				return m, m.loadYamlScriptCmd(m.snsYamlCurrentTopicARN)
			}

		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) reloadTabCmd() tea.Cmd {
	switch m.activeTab {
	case panelS3:
		m.s3ObjectsCache = make(map[string][]domain.S3Object)
		m.s3ObjectsLoadedFor = ""
		if len(m.buckets) > 0 {
			bucket := m.selectedS3BucketName()
			if bucket != "" {
				return tea.Batch(m.loadS3BucketsCmd(), m.loadS3ObjectsBypassingCacheCmd(bucket, false))
			}
		}
		return m.loadS3BucketsCmd()
	case panelSQS:
		return m.loadSQSQueuesCmd()
	case panelSNS:
		return m.loadSNSTopicsCmd()
	case panelSecrets:
		return m.loadSecretsCmd()
	case panelCloudWatch:
		return m.loadCloudWatchLogGroupsCmd()
	case panelEventBridge:
		return m.loadEventBridgeBusesCmd()
	}
	return nil
}

func (m *Model) moveSelectionUp() {
	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusBuckets {
			if m.selectedBucketIndex > 0 {
				m.selectedBucketIndex--
			}
		} else {
			if m.selectedObjectIndex > 0 {
				m.selectedObjectIndex--
			}
		}
	case panelSQS:
		if m.sqsFocus == focusQueues {
			if m.selectedQueueIndex > 0 {
				m.selectedQueueIndex--
			}
		} else if m.sqsFocus == focusQueueSubs {
			if m.selectedQueueSubIndex > 0 {
				m.selectedQueueSubIndex--
			}
		}
	case panelSNS:
		if m.snsSubFocus == focusTopics {
			if m.selectedTopicIndex > 0 {
				m.selectedTopicIndex--
			}
		} else {
			if m.selectedSubIndex > 0 {
				m.selectedSubIndex--
			}
		}
	case panelSecrets:
		if m.secretsFocus == focusSecretVersions {
			if m.selectedSecretVersionIndex > 0 {
				m.selectedSecretVersionIndex--
			}
		} else {
			if m.selectedSecretIndex > 0 {
				m.selectedSecretIndex--
			}
		}
	}
}

func (m *Model) moveSelectionDown() {
	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusBuckets {
			if m.selectedBucketIndex < len(m.filteredBuckets())-1 {
				m.selectedBucketIndex++
			}
		} else {
			if m.selectedObjectIndex < len(m.filteredObjects())-1 {
				m.selectedObjectIndex++
			}
		}
	case panelSQS:
		if m.sqsFocus == focusQueues {
			if m.selectedQueueIndex < len(m.filteredQueues())-1 {
				m.selectedQueueIndex++
			}
		} else if m.sqsFocus == focusQueueSubs {
			if m.selectedQueueSubIndex < len(m.filteredQueueSubs())-1 {
				m.selectedQueueSubIndex++
			}
		}
	case panelSNS:
		if m.snsSubFocus == focusTopics {
			if m.selectedTopicIndex < len(m.filteredTopics())-1 {
				m.selectedTopicIndex++
			}
		} else {
			if m.selectedSubIndex < len(m.filteredSubscriptions())-1 {
				m.selectedSubIndex++
			}
		}
	case panelSecrets:
		if m.secretsFocus == focusSecretVersions {
			if m.selectedSecretVersionIndex < len(m.filteredSecretVersions())-1 {
				m.selectedSecretVersionIndex++
			}
		} else {
			if m.selectedSecretIndex < len(m.filteredSecrets())-1 {
				m.selectedSecretIndex++
			}
		}
	}
}

func (m *Model) triggerSubpanelLoadCmd() tea.Cmd {
	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusBuckets && len(m.buckets) > 0 && m.selectedBucketIndex < len(m.buckets) {
			bucket := m.buckets[m.selectedBucketIndex].Name
			if m.s3ObjectsLoadedFor == bucket {
				cacheKey := s3CacheKey(bucket, m.currentPrefix)
				m.objects = m.s3ObjectsCache[cacheKey]
				return nil
			}
			return m.loadS3ObjectsCmd(bucket)
		}
	case panelSQS:
		if m.sqsFocus == focusQueues && len(m.queues) > 0 && m.selectedQueueIndex < len(m.queues) {
			q := m.queues[m.selectedQueueIndex]
			return m.loadSQSQueueSubscriptionsCmd(q.URL, q.ARN)
		}
	case panelSNS:
		if m.snsSubFocus == focusTopics && len(m.topics) > 0 && m.selectedTopicIndex < len(m.topics) {
			topicARN := m.topics[m.selectedTopicIndex].ARN
			return tea.Batch(
				m.loadSNSSubscriptionsCmd(topicARN),
				m.loadManagedSubscriptionsCmd(),
			)
		}
	case panelSecrets:
		if len(m.secrets) > 0 && m.selectedSecretIndex < len(m.secrets) {
			secretID := m.secrets[m.selectedSecretIndex].ARN
			if secretID != m.secretDetailsLoadedFor {
				return m.loadSecretDetailsCmd(secretID)
			}
		}
	}
	return nil
}

func (m Model) selectedS3BucketName() string {
	buckets := m.filteredBuckets()
	if m.selectedBucketIndex >= 0 && m.selectedBucketIndex < len(buckets) {
		return buckets[m.selectedBucketIndex].Name
	}
	return ""
}

func (m Model) selectedS3Object() *domain.S3Object {
	objs := m.filteredObjects()
	if m.selectedObjectIndex >= 0 && m.selectedObjectIndex < len(objs) {
		return &objs[m.selectedObjectIndex]
	}
	return nil
}

func (m Model) selectedQueue() *domain.SQSQueue {
	qs := m.filteredQueues()
	if m.selectedQueueIndex >= 0 && m.selectedQueueIndex < len(qs) {
		return &qs[m.selectedQueueIndex]
	}
	return nil
}

func (m Model) selectedQueueSub() *domain.SNSSubscription {
	subs := m.filteredQueueSubs()
	if m.selectedQueueSubIndex >= 0 && m.selectedQueueSubIndex < len(subs) {
		return &subs[m.selectedQueueSubIndex]
	}
	return nil
}

func (m Model) selectedTopic() *domain.SNSTopic {
	topics := m.filteredTopics()
	if m.selectedTopicIndex >= 0 && m.selectedTopicIndex < len(topics) {
		return &topics[m.selectedTopicIndex]
	}
	return nil
}

func (m Model) selectedSubscription() *domain.SNSSubscription {
	subs := m.filteredSubscriptions()
	if m.selectedSubIndex >= 0 && m.selectedSubIndex < len(subs) {
		return &subs[m.selectedSubIndex]
	}
	return nil
}

func (m Model) selectedSecret() *domain.Secret {
	secrets := m.filteredSecrets()
	if m.selectedSecretIndex >= 0 && m.selectedSecretIndex < len(secrets) {
		return &secrets[m.selectedSecretIndex]
	}
	return nil
}

func (m Model) selectedSecretVersion() *domain.SecretVersion {
	versions := m.filteredSecretVersions()
	if m.selectedSecretVersionIndex >= 0 && m.selectedSecretVersionIndex < len(versions) {
		return &versions[m.selectedSecretVersionIndex]
	}
	return nil
}

func (m *Model) removeManagedSubByARN(arn string) tea.Cmd {
	return func() tea.Msg {
		var updated []domain.ManagedSubscription
		for _, s := range m.managedSubs {
			if s.SubscriptionARN != arn && s.DestinationARN != arn {
				updated = append(updated, s)
			}
		}
		err := m.configUseCase.SaveSubscriptions(updated)
		if err != nil {
			return errMsg{Error: err}
		}
		return managedSubscriptionsUpdatedMsg{}
	}
}

func (m *Model) openPresignedURLCmd(bucket, keyStr string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		url, err := m.awsUseCase.GetS3PresignedURL(ctx, m.config, bucket, keyStr)
		if err != nil {
			return errMsg{Error: err}
		}

		if err := openURL(url); err != nil {
			return errMsg{Error: err}
		}

		return statusMsg{Message: "Object link opened in your default browser!"}
	}
}

func parseMessageAttributes(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	attrs := make(map[string]string)
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n'
	})
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		eq := strings.IndexByte(p, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(p[:eq])
		val := strings.TrimSpace(p[eq+1:])
		if key != "" {
			attrs[key] = val
		}
	}
	return attrs
}

func (m *Model) currentFilterState() *filterState {
	switch m.activeTab {
	case panelS3:
		if m.s3Focus == focusObjects {
			return &m.s3PanelState.objectFilter
		}
		return &m.s3PanelState.bucketFilter
	case panelSQS:
		if m.sqsFocus == focusQueueSubs {
			return &m.sqsPanelState.subFilter
		}
		return &m.sqsPanelState.queueFilter
	case panelSNS:
		if m.snsSubFocus == focusSubs {
			return &m.snsPanelState.subFilter
		}
		return &m.snsPanelState.topicFilter
	case panelSecrets:
		if m.secretsFocus == focusSecretVersions {
			return &m.secretsPanelState.versionFilter
		}
		return &m.secretsPanelState.secretFilter
	}
	return nil
}

func (m *Model) filterStateForPanel() *filterState {
	return m.currentFilterState()
}

func (m *Model) isFilterActive() bool {
	if f := m.currentFilterState(); f != nil {
		return f.IsActive()
	}
	return false
}

func (m *Model) activateFilter() {
	if f := m.currentFilterState(); f != nil {
		f.Activate()
	}
}

func (m *Model) deactivateFilter() {
	if f := m.currentFilterState(); f != nil {
		f.Deactivate()
		m.clampSelections()
	}
}

func (m *Model) commitFilter() {
	if f := m.currentFilterState(); f != nil {
		f.Commit()
		m.clampSelections()
	}
}

func (m *Model) updateFilterInput(msg tea.KeyMsg) {
	if f := m.currentFilterState(); f != nil {
		f.Update(msg)
		m.clampSelections()
	}
}

func (m *Model) clampSelections() {
	switch m.activeTab {
	case panelS3:
		bLen := len(m.filteredBuckets())
		if bLen == 0 {
			m.selectedBucketIndex = 0
		} else if m.selectedBucketIndex >= bLen {
			m.selectedBucketIndex = bLen - 1
		}
		oLen := len(m.filteredObjects())
		if oLen == 0 {
			m.selectedObjectIndex = 0
		} else if m.selectedObjectIndex >= oLen {
			m.selectedObjectIndex = oLen - 1
		}
	case panelSQS:
		qLen := len(m.filteredQueues())
		if qLen == 0 {
			m.selectedQueueIndex = 0
		} else if m.selectedQueueIndex >= qLen {
			m.selectedQueueIndex = qLen - 1
		}
		qsLen := len(m.filteredQueueSubs())
		if qsLen == 0 {
			m.selectedQueueSubIndex = 0
		} else if m.selectedQueueSubIndex >= qsLen {
			m.selectedQueueSubIndex = qsLen - 1
		}
	case panelSNS:
		tLen := len(m.filteredTopics())
		if tLen == 0 {
			m.selectedTopicIndex = 0
		} else if m.selectedTopicIndex >= tLen {
			m.selectedTopicIndex = tLen - 1
		}
		sLen := len(m.filteredSubscriptions())
		if sLen == 0 {
			m.selectedSubIndex = 0
		} else if m.selectedSubIndex >= sLen {
			m.selectedSubIndex = sLen - 1
		}
	case panelSecrets:
		sLen := len(m.filteredSecrets())
		if sLen == 0 {
			m.selectedSecretIndex = 0
		} else if m.selectedSecretIndex >= sLen {
			m.selectedSecretIndex = sLen - 1
		}
		vLen := len(m.filteredSecretVersions())
		if vLen == 0 {
			m.selectedSecretVersionIndex = 0
		} else if m.selectedSecretVersionIndex >= vLen {
			m.selectedSecretVersionIndex = vLen - 1
		}
	}
}

func (m Model) filteredBuckets() []domain.S3Bucket {
	q := m.s3PanelState.bucketFilter.Query()
	if q == "" {
		return m.buckets
	}
	return filterBuckets(m.buckets, q)
}

func (m Model) filteredObjects() []domain.S3Object {
	q := m.s3PanelState.objectFilter.Query()
	if q == "" {
		return m.objects
	}
	return filterObjects(m.objects, q)
}

func (m Model) filteredQueues() []domain.SQSQueue {
	q := m.sqsPanelState.queueFilter.Query()
	if q == "" {
		return m.queues
	}
	return filterQueues(m.queues, q)
}

func (m Model) filteredQueueSubs() []domain.SNSSubscription {
	q := m.sqsPanelState.subFilter.Query()
	if q == "" {
		return m.queueSubscriptions
	}
	return filterSubscriptions(m.queueSubscriptions, q)
}

func (m Model) filteredTopics() []domain.SNSTopic {
	q := m.snsPanelState.topicFilter.Query()
	if q == "" {
		return m.topics
	}
	return filterTopics(m.topics, q)
}

func (m Model) filteredSubscriptions() []domain.SNSSubscription {
	q := m.snsPanelState.subFilter.Query()
	if q == "" {
		return m.subscriptions
	}
	return filterSubscriptions(m.subscriptions, q)
}

func (m Model) filteredSecrets() []domain.Secret {
	q := m.secretsPanelState.secretFilter.Query()
	if q == "" {
		return m.secrets
	}
	return filterSecrets(m.secrets, q)
}

func (m Model) filteredSecretVersions() []domain.SecretVersion {
	q := m.secretsPanelState.versionFilter.Query()
	if q == "" {
		return m.secretVersions
	}
	return filterSecretVersions(m.secretVersions, q)
}

func (m *Model) cycleSort() tea.Cmd {
	fieldNames := map[int]string{}
	var maxField int
	s := m.sortStateForPanel()
	if s == nil {
		return nil
	}
	switch m.activeTab {
	case panelS3:
		fieldNames = map[int]string{0: "name", 1: "size", 2: "date"}
		maxField = 2
	case panelSQS:
		fieldNames = map[int]string{0: "name", 1: "available", 2: "delayed", 3: "in-flight"}
		maxField = 3
	case panelSNS:
		fieldNames = map[int]string{0: "name"}
		maxField = 0
	case panelSecrets:
		fieldNames = map[int]string{0: "name", 1: "date"}
		maxField = 1
	}
	s.Cycle(maxField)
	switch m.activeTab {
	case panelS3:
		sortS3Objects(m.objects, s.Field(), s.Ascending())
	case panelSQS:
		sortQueues(m.queues, s.Field(), s.Ascending())
	case panelSNS:
		sortTopics(m.topics, s.Field(), s.Ascending())
	case panelSecrets:
		sortSecrets(m.secrets, s.Field(), s.Ascending())
	}
	arrow := "↑"
	if !s.Ascending() {
		arrow = "↓"
	}
	name := fieldNames[s.Field()]
	return m.setStatusMessage(fmt.Sprintf("Sorting by %s %s", name, arrow))
}

func isValidHelpSearchKey(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyBackspace, tea.KeyDelete, tea.KeyLeft, tea.KeyRight, tea.KeySpace:
		return true
	}
	str := msg.String()
	if strings.HasPrefix(str, "ctrl+") {
		return str == "ctrl+w"
	}
	runes := msg.Runes
	if len(runes) != 1 {
		return false
	}
	r := runes[0]
	if strings.ContainsRune("[]<>;~\\`^=", r) {
		return false
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return strings.ContainsRune(" -_/+.:@", r)
}

func (m *Model) handleHelpKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	str := msg.String()

	switch str {
	case "esc":
		if m.helpSearchInput.Value() != "" {
			m.helpSearchInput.Reset()
			m.refreshHelpViewport()
			m.helpViewport.GotoTop()
			return *m, nil
		}
		m.showHelpModal = false
		m.helpSearchInput.Blur()
		return *m, nil

	case "?", "ctrl+p":
		m.showHelpModal = false
		m.helpSearchInput.Reset()
		m.helpSearchInput.Blur()
		return *m, nil

	case "ctrl+c":
		return *m, tea.Quit

	case "enter":
		return *m, nil

	case "up":
		m.helpViewport.LineUp(2)
		return *m, nil

	case "down":
		m.helpViewport.LineDown(2)
		return *m, nil

	case "pgup":
		m.helpViewport.LineUp(6)
		return *m, nil

	case "pgdown":
		m.helpViewport.LineDown(6)
		return *m, nil

	case "ctrl+u":
		if m.helpSearchInput.Value() != "" {
			m.helpSearchInput.Reset()
			m.refreshHelpViewport()
			m.helpViewport.GotoTop()
			return *m, nil
		}
		m.helpViewport.HalfViewUp()
		return *m, nil

	case "ctrl+d":
		m.helpViewport.HalfViewDown()
		return *m, nil

	case "home":
		m.helpViewport.GotoTop()
		return *m, nil

	case "end":
		m.helpViewport.GotoBottom()
		return *m, nil
	}

	if !isValidHelpSearchKey(msg) {
		return *m, nil
	}

	oldVal := m.helpSearchInput.Value()
	var cmd tea.Cmd
	m.helpSearchInput, cmd = m.helpSearchInput.Update(msg)
	if m.helpSearchInput.Value() != oldVal {
		m.refreshHelpViewport()
		m.helpViewport.GotoTop()
	}
	return *m, cmd
}

func (m *Model) handleMouseClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	x, y := msg.X, msg.Y

	headerHeight := lipgloss.Height(m.renderHeader())
	tabBarHeight := lipgloss.Height(m.renderTabBar())

	if y >= headerHeight && y < headerHeight+tabBarHeight {
		return m.handleTabBarClick(x)
	}

	if y < headerHeight {
		return m, nil
	}

	footerLine := m.height - 1
	if y >= footerLine {
		return m, nil
	}

	bodyStartY := headerHeight + tabBarHeight
	if y < bodyStartY {
		return m, nil
	}

	relY := y - bodyStartY

	if m.activeTab == panelS3 && m.s3Focus == focusObjects {
		if m.handleBreadcrumbClick(x) {
			return m, nil
		}
	}

	return m.handleListClick(x, relY)
}

func (m *Model) handleTabBarClick(x int) (tea.Model, tea.Cmd) {
	layout := m.computeTabBarLayout()
	if layout.hasLeft && x >= layout.leftStartX && x < layout.leftEndX {
		return *m, m.cycleTab(-1)
	}
	if layout.hasRight && x >= layout.rightStartX && x < layout.rightEndX {
		return *m, m.cycleTab(1)
	}
	for _, slot := range layout.slots {
		if x >= slot.startX && x < slot.endX {
			return *m, m.activatePanel(slot.panel)
		}
	}
	return *m, nil
}

func (m *Model) handleBreadcrumbClick(x int) bool {
	if len(m.breadcrumbPositions) == 0 {
		return false
	}

	cumulativePrefix := ""
	for i := len(m.breadcrumbPositions) - 1; i >= 0; i-- {
		pos := m.breadcrumbPositions[i]
		if x >= pos {
			if i == 0 {
				m.currentPrefix = ""
				m.prefixStack = nil
			} else {
				segments := strings.Split(strings.TrimSuffix(m.currentPrefix, "/"), "/")
				if i-1 < len(segments) {
					m.currentPrefix = strings.Join(segments[:i-1], "/")
					if m.currentPrefix != "" {
						m.currentPrefix += "/"
					}
				}
				m.prefixStack = m.prefixStack[:0]
			}
			_ = cumulativePrefix
			m.s3ObjectsLoadedFor = ""
			return true
		}
	}
	return false
}

func (m Model) itemsStartRelY(panel activePanel, focus focusArea, filterActive, filterHasQuery bool) int {
	contentLines := 4
	switch {
	case panel == panelS3 && focus == focusBuckets:
		contentLines = 4
	case panel == panelS3 && focus == focusObjects:
		contentLines = 6
	case panel == panelSQS && focus == focusQueues:
		contentLines = 4
	case panel == panelSQS && focus == focusQueueSubs:
		contentLines = 4
	case panel == panelSNS && focus == focusTopics:
		contentLines = 4
	case panel == panelSNS && focus == focusSubs:
		contentLines = 5
	case panel == panelSecrets && focus == focusSecrets:
		contentLines = 4
	case panel == panelSecrets && focus == focusSecretVersions:
		contentLines = 9
	}
	if filterActive {
		contentLines += 2
		if filterHasQuery {
			contentLines++
		}
	}
	return 1 + contentLines
}

func (m *Model) handleListClick(x, relY int) (tea.Model, tea.Cmd) {
	innerHeight := m.mainPanelHeight() - 2
	leftWidth := int(float64(m.width-4) * m.panelRatioFor(m.activeTab))

	var filterActive, filterHasQuery bool
	var dataLen int
	var selectedIdx int
	var panelFocus focusArea
	isRight := x >= leftWidth

	switch m.activeTab {
	case panelS3:
		panelFocus = m.s3Focus
		if panelFocus == focusObjects && isRight {
			filterActive = m.s3PanelState.objectFilter.IsActive()
			filterHasQuery = m.s3PanelState.objectFilter.HasQuery()
			dataLen = len(m.filteredObjects())
			selectedIdx = m.selectedObjectIndex
		} else if panelFocus == focusBuckets && !isRight {
			filterActive = m.s3PanelState.bucketFilter.IsActive()
			filterHasQuery = m.s3PanelState.bucketFilter.HasQuery()
			dataLen = len(m.filteredBuckets())
			selectedIdx = m.selectedBucketIndex
		} else {
			return *m, nil
		}
	case panelSQS:
		panelFocus = m.sqsFocus
		if panelFocus == focusQueues && !isRight {
			filterActive = m.sqsPanelState.queueFilter.IsActive()
			filterHasQuery = m.sqsPanelState.queueFilter.HasQuery()
			dataLen = len(m.filteredQueues())
			selectedIdx = m.selectedQueueIndex
		} else if panelFocus == focusQueueSubs && isRight {
			filterActive = m.sqsPanelState.subFilter.IsActive()
			filterHasQuery = m.sqsPanelState.subFilter.HasQuery()
			dataLen = len(m.filteredQueueSubs())
			selectedIdx = m.selectedQueueSubIndex
		} else {
			return *m, nil
		}
	case panelSNS:
		panelFocus = m.snsSubFocus
		if panelFocus == focusTopics && !isRight {
			filterActive = m.snsPanelState.topicFilter.IsActive()
			filterHasQuery = m.snsPanelState.topicFilter.HasQuery()
			dataLen = len(m.filteredTopics())
			selectedIdx = m.selectedTopicIndex
		} else if panelFocus == focusSubs && isRight {
			filterActive = m.snsPanelState.subFilter.IsActive()
			filterHasQuery = m.snsPanelState.subFilter.HasQuery()
			dataLen = len(m.filteredSubscriptions())
			selectedIdx = m.selectedSubIndex
		} else {
			return *m, nil
		}
	case panelSecrets:
		panelFocus = m.secretsFocus
		if panelFocus == focusSecrets && !isRight {
			filterActive = m.secretsPanelState.secretFilter.IsActive()
			filterHasQuery = m.secretsPanelState.secretFilter.HasQuery()
			dataLen = len(m.filteredSecrets())
			selectedIdx = m.selectedSecretIndex
		} else if panelFocus == focusSecretVersions && isRight {
			filterActive = m.secretsPanelState.versionFilter.IsActive()
			filterHasQuery = m.secretsPanelState.versionFilter.HasQuery()
			dataLen = len(m.filteredSecretVersions())
			selectedIdx = m.selectedSecretVersionIndex
		} else {
			return *m, nil
		}
	case panelConfig:
		totalWidth := m.width - 4
		if totalWidth >= 92 {
			cfgLeftW := m.settingsLeftPanelWidth(totalWidth)
			if x >= cfgLeftW {
				m.settingsFocus = focusSettingsActions
				actions := m.settingsQuickActions()
				if m.settingsActionIndex >= len(actions) {
					m.settingsActionIndex = 0
				}
			} else {
				m.settingsFocus = focusSettingsFields
			}
		} else {
			m.settingsFocus = focusSettingsFields
		}
		return *m, nil
	default:
		return *m, nil
	}

	if dataLen == 0 {
		return *m, nil
	}

	maxVisible := innerHeight - 7
	if filterActive {
		maxVisible -= 3
	}
	if maxVisible < 1 {
		maxVisible = 1
	}
	start, end := visibleRange(dataLen, selectedIdx, maxVisible)

	itemStartY := m.itemsStartRelY(m.activeTab, panelFocus, filterActive, filterHasQuery)
	idx := start + (relY - itemStartY)

	if idx < start || idx >= end {
		return *m, nil
	}

	switch m.activeTab {
	case panelS3:
		if panelFocus == focusBuckets {
			if idx < len(m.filteredBuckets()) {
				m.selectedBucketIndex = idx
				return *m, m.triggerSubpanelLoadCmd()
			}
		} else if panelFocus == focusObjects {
			if idx < len(m.filteredObjects()) {
				m.selectedObjectIndex = idx
			}
		}
	case panelSQS:
		if panelFocus == focusQueues {
			if idx < len(m.filteredQueues()) {
				m.selectedQueueIndex = idx
				return *m, m.triggerSubpanelLoadCmd()
			}
		} else if panelFocus == focusQueueSubs {
			if idx < len(m.filteredQueueSubs()) {
				m.selectedQueueSubIndex = idx
			}
		}
	case panelSNS:
		if panelFocus == focusTopics {
			if idx < len(m.filteredTopics()) {
				m.selectedTopicIndex = idx
				return *m, m.triggerSubpanelLoadCmd()
			}
		} else if panelFocus == focusSubs {
			if idx < len(m.filteredSubscriptions()) {
				m.selectedSubIndex = idx
			}
		}
	case panelSecrets:
		if panelFocus == focusSecrets {
			if idx < len(m.filteredSecrets()) {
				m.selectedSecretIndex = idx
				return *m, m.triggerSubpanelLoadCmd()
			}
		} else if panelFocus == focusSecretVersions {
			if idx < len(m.filteredSecretVersions()) {
				m.selectedSecretVersionIndex = idx
			}
		}
	}

	return *m, nil
}

func isConnectivityError(err error) bool {
	var connErr *domain.ConnectionError
	if errors.As(err, &connErr) {
		return true
	}
	errStr := err.Error()
	return strings.Contains(errStr, "connect: connection refused") ||
		strings.Contains(errStr, "request send failed") ||
		strings.Contains(errStr, "dial tcp") ||
		strings.Contains(errStr, "no such host") ||
		strings.Contains(errStr, "i/o timeout")
}
