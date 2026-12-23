package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/pkg/ui"
	"github.com/joaooliveiratech/monostack/internal/usecase"
)

type activePanel int

const (
	panelS3 activePanel = iota
	panelSQS
	panelSNS
	panelSecrets
	panelCloudWatch
	panelEventBridge
	panelConfig
)

type focusArea int

const (
	focusBuckets focusArea = iota
	focusObjects
	focusTopics
	focusSubs
	focusQueues
	focusQueueSubs
	focusSecrets
	focusSecretVersions
	focusCWGroups
	focusCWStreams
	focusEBBuses
	focusEBRules
	focusSettingsFields
	focusSettingsActions
)

type selectionContext string

const (
	selectionNone           selectionContext = ""
	selectionS3Buckets      selectionContext = "s3_buckets"
	selectionS3Objects      selectionContext = "s3_objects"
	selectionSQSQueues      selectionContext = "sqs_queues"
	selectionSQSSubs        selectionContext = "sqs_subscriptions"
	selectionSQSTopics      selectionContext = "sqs_topics"
	selectionSNSTopics      selectionContext = "sns_topics"
	selectionSNSSubs        selectionContext = "sns_subscriptions"
	selectionSecrets        selectionContext = "secrets"
	selectionSecretVersions selectionContext = "secret_versions"
	selectionSettings       selectionContext = "settings"
	selectionCommandLogs    selectionContext = "command_logs"
)

type toggleOption struct {
	label   string
	arn     string
	checked bool
}

type Model struct {
	awsUseCase      *usecase.AWSUseCase
	configUseCase   *usecase.ConfigUseCase
	snapshotUseCase *usecase.SnapshotUseCase
	config          *domain.AWSConfig
	program         *tea.Program
	logCh           chan string

	s3PanelState
	sqsPanelState
	snsPanelState
	secretsPanelState
	cloudWatchPanelState
	eventBridgePanelState

	activeTab   activePanel
	width       int
	height      int
	loading     bool
	statusMsg   string
	errorMsg    string
	statusMsgID int

	leftPanelRatio      float64
	showHelpModal       bool
	showLogsModal       bool
	showInspectionModal bool
	showSplash          bool
	splashStartedAt     time.Time
	splashReady         bool
	splashFrame         int
	lastWheelTime       time.Time

	commandLogs        []CommandLogEntry
	commandLogCursor   int
	logViewport        viewport.Model
	helpViewport       viewport.Model
	helpSearchInput    textinput.Model
	inspectionTitle    string
	inspectionSubtitle string
	inspectionContent  string
	inspectionViewport viewport.Model
	selectionActive    bool
	selectionContext   selectionContext
	selectionStart     int
	selectionEnd       int

	showExportModal       bool
	showImportModal       bool
	exportPathInput       textinput.Model
	importPathInput       textinput.Model
	exportOptions         usecase.SnapshotExportOptions
	exportModalFocus      int // 0 = path input, 1 = options checklist
	exportOptionCursor    int
	showSingleExportModal bool
	singleExportPathInput textinput.Model
	autoSnapshotChecked   bool
	showProgress          bool
	progress              progressBar
	progressTracker       *progressTracker

	settingsInputs      []textinput.Model
	focusedInput        int
	settingsEditMode    bool
	settingsFocus       focusArea
	settingsActionIndex int

	showServicesModal   bool
	servicesModalList   []toggleOption
	servicesModalCursor int
	servicesModalErr    string

	showSnapshotPathModal bool
	snapshotPickerMode    int // 0 = browse folders, 1 = type custom path
	snapshotPickerDir     string
	snapshotPickerFile    string
	snapshotPickerEntries []snapshotDirEntry
	snapshotPickerCursor  int
	snapshotPickerInput   textinput.Model
	snapshotPickerLoading bool
	snapshotPickerErr     string

	showProfileModal         bool
	profileList              []string
	profileCursor            int
	profileCreateInput       textinput.Model
	showProfileDeleteConfirm bool
	profileDeleteName        string

	toasts           []Toast
	toastTimerActive bool

	showCommandPalette     bool
	commandPaletteInput    textinput.Model
	commandPaletteItems    []CommandPaletteItem
	commandPaletteFiltered []CommandPaletteItem
	commandPaletteCursor   int

	multiSelectActive      bool
	s3MultiSelected        multiSelectSet
	s3ObjectsMultiSelected multiSelectSet
	sqsMultiSelected       multiSelectSet
	sqsTopMultiSelected    multiSelectSet
	snsMultiSelected       multiSelectSet
	snsSubsMultiSelected   multiSelectSet
	secretsMultiSelected   multiSelectSet

	showMultiDeleteConfirm bool
	multiDeleteLabel       string
	multiDeleteKind        multiDeleteKind

	styles     styles

	serviceHealth       domain.ServiceHealth
	healthChecked       bool
	healthCheckInFlight bool
	lastConnTestLatency time.Duration
	lastConnTestAt      time.Time
	lastConnTestErr     string
}

type multiDeleteKind int

const (
	multiDelS3Buckets multiDeleteKind = iota
	multiDelS3Objects
	multiDelSQSQueues
	multiDelSNSTopics
	multiDelSecrets
)

type CommandLogEntry struct {
	Time   time.Time
	Action string
	Target string
	Output string
	Error  error
}

func (m Model) anyModalOpen() bool {
	return m.showS3ConfirmDelete ||
		m.showS3CreateModal ||
		m.showS3CreateFolderModal ||
		m.showS3UploadModal ||
		m.showS3PreviewModal ||
		m.showVersionsModal ||
		m.showS3VersionDeleteConfirm ||
		m.showSqsConfirmDelete ||
		m.showSqsPurgeConfirm ||
		m.showSqsPurgeAllConfirm ||
		m.showSqsCreateModal ||
		m.showSqsSendModal ||
		m.showSqsBatchSubModal ||
		m.showSqsSubDeleteConfirm ||
		m.showPeekModal ||
		m.showSqsMessagesDeleteConfirm ||
		m.showSqsRedriveModal ||
		m.showSnsPublishModal ||
		m.showSnsCreateTopicModal ||
		m.showSnsSimpleSubModal ||
		m.showSnsBatchSubModal ||
		m.showSnsYamlImportModal ||
		m.showSnsYamlApplyConfirm ||
		m.showSnsConfirmDelete ||
		m.showSnsSubEditModal ||
		m.showSecretCreateModal ||
		m.showSecretUpdateModal ||
		m.showSecretDeleteConfirm ||
		m.showSecretRestoreConfirm ||
		m.showSecretPromoteConfirm ||
		m.showSecretClipboardConfirm ||
		m.showSecretValueModal ||
		m.showExportModal ||
		m.showImportModal ||
		m.showSingleExportModal ||
		m.showHelpModal ||
		m.showLogsModal ||
		m.showInspectionModal ||
		m.showProfileModal ||
		m.showProfileDeleteConfirm ||
		m.showServicesModal ||
		m.showSnapshotPathModal ||
		m.showCWCreateGroupModal ||
		m.showCWDeleteGroupConfirm ||
		m.showCWEventsModal ||
		m.showEBCreateBusModal ||
		m.showEBDeleteBusConfirm ||
		m.showEBPutEventModal ||
		m.settingsEditMode ||
		m.showCommandPalette ||
		m.showMultiDeleteConfirm
}

type styles struct {
	Header              lipgloss.Style
	Subtitle            lipgloss.Style
	Footer              lipgloss.Style
	ActiveTab           lipgloss.Style
	InactiveTab         lipgloss.Style
	BorderPanel         lipgloss.Style
	FocusedPanel        lipgloss.Style
	Card                lipgloss.Style
	Cursor              lipgloss.Style
	ToastSuccess        lipgloss.Style
	ToastWarning        lipgloss.Style
	ToastError          lipgloss.Style
	ToastInfo           lipgloss.Style
	Title               lipgloss.Style
	Highlight           lipgloss.Style
	ListItem            lipgloss.Style
	SelectedListItem    lipgloss.Style
	MultiSelectedMarker lipgloss.Style
	CPCategory          lipgloss.Style
	CPItem              lipgloss.Style
	CPSelected          lipgloss.Style
	CPKey               lipgloss.Style
	InputLabel          lipgloss.Style
	InputFocused        lipgloss.Style
	InputUnfocused      lipgloss.Style
	Modal               lipgloss.Style
	SuccessBadge        lipgloss.Style
	WarningBadge        lipgloss.Style
	ErrorBadge          lipgloss.Style
	InfoText            lipgloss.Style
	BrandMono           lipgloss.Style
	BrandStack          lipgloss.Style
	FooterKey           lipgloss.Style
	FooterAction        lipgloss.Style
}

var Version = "0.1.6"

const (
	splashMinDuration            = 2 * time.Second
	autoRefreshInterval          = 5 * time.Second
	serviceHealthRefreshInterval = 30 * time.Second
)

func NewModel(awsUseCase *usecase.AWSUseCase, configUseCase *usecase.ConfigUseCase, snapshotUseCase *usecase.SnapshotUseCase) Model {
	s := makeDefaultStyles()

	sqsInput := textarea.New()
	sqsInput.Placeholder = `{"body": "payload"}`
	sqsInput.SetWidth(60)
	sqsInput.SetHeight(10)
	sqsInput.ShowLineNumbers = false
	sqsInput.KeyMap.InsertNewline.SetKeys("enter")
	sqsInput.FocusedStyle.CursorLine = lipgloss.NewStyle()
	sqsInput.FocusedStyle.Base = lipgloss.NewStyle()

	snsInput := textarea.New()
	snsInput.Placeholder = "Message body to publish"
	snsInput.SetWidth(60)
	snsInput.SetHeight(10)
	snsInput.ShowLineNumbers = false
	snsInput.KeyMap.InsertNewline.SetKeys("enter")
	snsInput.FocusedStyle.CursorLine = lipgloss.NewStyle()
	snsInput.FocusedStyle.Base = lipgloss.NewStyle()

	snsAttrsInput := textinput.New()
	snsAttrsInput.Placeholder = "event_type=pix_received"
	snsAttrsInput.Width = 50

	createTopicInput := textinput.New()
	createTopicInput.Placeholder = "topic-name"
	createTopicInput.Width = 50

	s3CInput := textinput.New()
	s3CInput.Placeholder = "bucket-name"
	s3CInput.Width = 50

	s3UploadPath := textinput.New()
	s3UploadPath.Placeholder = "/absolute/path/to/file.png"
	s3UploadPath.Width = 56

	s3UploadKey := textinput.New()
	s3UploadKey.Placeholder = "folder/file.png"
	s3UploadKey.Width = 56

	s3FolderInput := textinput.New()
	s3FolderInput.Placeholder = "reports/2026/"
	s3FolderInput.Width = 56

	sqsCInput := textinput.New()
	sqsCInput.Placeholder = "queue-name"
	sqsCInput.Width = 50

	subEventInput := textinput.New()
	subEventInput.Placeholder = "pix_received, pix_sent (or leave empty for all)"
	subEventInput.Width = 50

	subEditInput := textarea.New()
	subEditInput.Placeholder = "{\n  \"event_type\": [\"tenant_created\"]\n}"
	subEditInput.SetWidth(54)
	subEditInput.SetHeight(4)
	subEditInput.ShowLineNumbers = false
	subEditInput.KeyMap.InsertNewline.SetKeys("enter")
	subEditInput.FocusedStyle.CursorLine = lipgloss.NewStyle()
	subEditInput.FocusedStyle.Base = lipgloss.NewStyle()

	secretNameInput := textinput.New()
	secretNameInput.Placeholder = "secret-name"
	secretNameInput.Width = 54

	secretValueTA := textarea.New()
	secretValueTA.Placeholder = "{\n  \"token\": \"...\"\n}"
	secretValueTA.SetWidth(60)
	secretValueTA.SetHeight(10)
	secretValueTA.ShowLineNumbers = false
	secretValueTA.KeyMap.InsertNewline.SetKeys("enter")
	secretValueTA.FocusedStyle.CursorLine = lipgloss.NewStyle()
	secretValueTA.FocusedStyle.Base = lipgloss.NewStyle()

	secretUpdateValueTA := textarea.New()
	secretUpdateValueTA.Placeholder = "{\n  \"token\": \"new-value\"\n}"
	secretUpdateValueTA.SetWidth(60)
	secretUpdateValueTA.SetHeight(10)
	secretUpdateValueTA.ShowLineNumbers = false
	secretUpdateValueTA.KeyMap.InsertNewline.SetKeys("enter")
	secretUpdateValueTA.FocusedStyle.CursorLine = lipgloss.NewStyle()
	secretUpdateValueTA.FocusedStyle.Base = lipgloss.NewStyle()

	yamlTA := textarea.New()
	yamlTA.Placeholder = "version: 1\n\nsubscriptions:\n  - name: my-service\n    topic: my-topic-sns\n    event_type:\n      - event_created"
	yamlTA.SetWidth(60)
	yamlTA.SetHeight(18)
	yamlTA.ShowLineNumbers = false
	yamlTA.KeyMap.InsertNewline.SetKeys("enter")
	yamlTA.FocusedStyle.CursorLine = lipgloss.NewStyle()
	yamlTA.FocusedStyle.Base = lipgloss.NewStyle()

	s3BucketFilterInput := textinput.New()
	s3BucketFilterInput.Placeholder = "Filter buckets..."
	s3BucketFilterInput.Width = 30

	s3ObjectFilterInput := textinput.New()
	s3ObjectFilterInput.Placeholder = "Filter objects..."
	s3ObjectFilterInput.Width = 30

	sqsQueueFilterInput := textinput.New()
	sqsQueueFilterInput.Placeholder = "Filter queues..."
	sqsQueueFilterInput.Width = 30

	sqsSubFilterInput := textinput.New()
	sqsSubFilterInput.Placeholder = "Filter routes..."
	sqsSubFilterInput.Width = 30

	snsTopicFilterInput := textinput.New()
	snsTopicFilterInput.Placeholder = "Filter topics..."
	snsTopicFilterInput.Width = 30

	snsSubFilterInput := textinput.New()
	snsSubFilterInput.Placeholder = "Filter subscriptions..."
	snsSubFilterInput.Width = 30

	secretsFilterInput := textinput.New()
	secretsFilterInput.Placeholder = "Filter secrets..."
	secretsFilterInput.Width = 30

	secretsVersionFilterInput := textinput.New()
	secretsVersionFilterInput.Placeholder = "Filter versions..."
	secretsVersionFilterInput.Width = 30

	helpSearch := textinput.New()
	helpSearch.Placeholder = "Type to filter shortcuts..."
	helpSearch.Prompt = "🔍 "
	helpSearch.CharLimit = 32
	helpSearch.Width = 26

	exportInput := textinput.New()
	exportInput.Placeholder = shortenHomePath(usecase.DefaultSnapshotPath())
	exportInput.Width = 56

	importInput := textinput.New()
	importInput.Placeholder = shortenHomePath(usecase.DefaultSnapshotPath())
	importInput.Width = 56

	singleExportInput := textinput.New()
	singleExportInput.Placeholder = usecase.DefaultSnapshotPath()
	singleExportInput.Width = 50

	settingsInputs := make([]textinput.Model, settingsFieldCount)
	for i := range settingsInputs {
		settingsInputs[i] = textinput.New()
		settingsInputs[i].Width = 44
	}

	snapshotPickerInput := textinput.New()
	snapshotPickerInput.Placeholder = usecase.DefaultSnapshotPath()
	snapshotPickerInput.Width = 52

	profileCreateInput := textinput.New()
	profileCreateInput.Placeholder = "profile-name"
	profileCreateInput.Width = 40

	cpInput := textinput.New()
	cpInput.Placeholder = "Type a command..."
	cpInput.Width = 40
	cpInput.Prompt = "> "
	cpInput.PromptStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(DarkColors().Accent)).
		Bold(true)

	return Model{
		awsUseCase:      awsUseCase,
		configUseCase:   configUseCase,
		snapshotUseCase: snapshotUseCase,
		logCh:           make(chan string, 256),
		activeTab:       panelS3,
		s3PanelState: s3PanelState{
			s3Focus:           focusBuckets,
			s3ObjectsCache:    make(map[string][]domain.S3Object),
			s3CreateInput:     s3CInput,
			s3UploadPathInput: s3UploadPath,
			s3UploadKeyInput:  s3UploadKey,
			s3FolderInput:     s3FolderInput,
			bucketFilter:      newFilterState(s3BucketFilterInput),
			objectFilter:      newFilterState(s3ObjectFilterInput),
		},
		sqsPanelState: sqsPanelState{
			sqsSendMessageInput: sqsInput,
			sqsCreateInput:      sqsCInput,
			sqsFocus:            focusQueues,
			queueFilter:         newFilterState(sqsQueueFilterInput),
			subFilter:           newFilterState(sqsSubFilterInput),
		},
		snsPanelState: snsPanelState{
			snsPublishInput:         snsInput,
			snsPublishAttrsInput:    snsAttrsInput,
			snsCreateTopicInput:     createTopicInput,
			snsSimpleSubEventInput:  subEventInput,
			snsSubEditInput:         subEditInput,
			snsYamlImportTextarea:   yamlTA,
			snsYamlSavedContent:     make(map[string]string),
			snsSubFocus:             focusTopics,
			showSnsYamlApplyConfirm: false,
			topicFilter:             newFilterState(snsTopicFilterInput),
			subFilter:               newFilterState(snsSubFilterInput),
		},
		secretsPanelState: secretsPanelState{
			secretsFocus:           focusSecrets,
			secretCreateNameInput:  secretNameInput,
			secretCreateValueInput: secretValueTA,
			secretUpdateValueInput: secretUpdateValueTA,
			secretValueViewport:    viewport.New(0, 0),
			secretFilter:           newFilterState(secretsFilterInput),
			versionFilter:          newFilterState(secretsVersionFilterInput),
		},
		cloudWatchPanelState:  newCloudWatchPanelState(),
		eventBridgePanelState: newEventBridgePanelState(),
		styles:                 s,
		helpSearchInput:        helpSearch,
		exportPathInput:        exportInput,
		importPathInput:        importInput,
		exportOptions:          usecase.DefaultSnapshotExportOptions(),
		singleExportPathInput:  singleExportInput,
		settingsInputs:         settingsInputs,
		settingsFocus:          focusSettingsFields,
		snapshotPickerInput:    snapshotPickerInput,
		loading:                true,
		leftPanelRatio:         0.5,
		showHelpModal:          false,
		showLogsModal:          false,
		showInspectionModal:    false,
		showSplash:             true,
		splashStartedAt:        time.Now(),
		logViewport:            viewport.New(0, 0),
		inspectionViewport:     viewport.New(0, 0),
		profileCreateInput:     profileCreateInput,
		commandPaletteInput:    cpInput,
		s3MultiSelected:        newMultiSelectSet(),
		s3ObjectsMultiSelected: newMultiSelectSet(),
		sqsMultiSelected:       newMultiSelectSet(),
		sqsTopMultiSelected:    newMultiSelectSet(),
		snsMultiSelected:       newMultiSelectSet(),
		snsSubsMultiSelected:   newMultiSelectSet(),
		secretsMultiSelected:   newMultiSelectSet(),
	}
}

func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
}

func (m *Model) LogCh() chan<- string {
	return m.logCh
}

func (m Model) spinnerView() string {
	return ui.SpinnerFrames[m.splashFrame%len(ui.SpinnerFrames)]
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.loadConfigCmd(),
		m.splashTickCmd(),
		m.autoRefreshTickCmd(),
		m.serviceHealthRefreshTickCmd(),
		m.logCaptureCmd(),
	)
}

func makeDefaultStyles() styles {
	return buildThemeStyles(DarkColors())
}
