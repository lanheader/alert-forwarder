package api

import "html/template"

type navItemViewModel struct {
	Label  string
	Href   string
	Active bool
}

type pageLinkViewModel struct {
	Label  string
	Href   string
	Active bool
}

type paginationViewModel struct {
	HasPagination bool
	Page          int
	TotalPages    int
	TotalItems    int
	HasPrev       bool
	HasNext       bool
	PrevHref      string
	NextHref      string
	Links         []pageLinkViewModel
}

type pageShellViewModel struct {
	Title       string
	Heading     string
	Description string
	Username    string
	CSRFToken   string
	Navigation  []navItemViewModel
}

type noticeViewModel struct {
	Message string
	IsError bool
}

type loginPageViewModel struct {
	Title        string
	Username     string
	ErrorMessage string
}

type historyRecordViewModel struct {
	ID         int64
	Time       string
	ConfigName string
	AlertName  string
	Level      string
	Status     string
	App        string
	Instance   string
	Summary    string
	Channels   string
	Result     string
	DetailHref string
}

type historyFilterViewModel struct {
	StartDate     string
	EndDate       string
	AlertName     string
	App           string
	StatusOptions []selectOptionViewModel
	LevelOptions  []selectOptionViewModel
	Receiver      string
	ResultOptions []selectOptionViewModel
}

type testHistoryRecordViewModel struct {
	Time     string
	Title    string
	Level    string
	Status   string
	Receiver string
	Provider string
	Result   string
	Error    string
	Content  string
}

type historyPageViewModel struct {
	pageShellViewModel
	Filters         historyFilterViewModel
	Records         []historyRecordViewModel
	EmptyState      string
	AlertPagination paginationViewModel
	TestRecords     []testHistoryRecordViewModel
	TestEmptyState  string
	TestPagination  paginationViewModel
}

type deliveryAttemptViewModel struct {
	DeliveredAt string
	Provider    string
	Receiver    string
	Status      string
	Error       string
	PayloadJSON string
}

type historyDetailPageViewModel struct {
	pageShellViewModel
	EventID            int64
	RequestID          string
	CreatedAt          string
	Source             string
	ConfigName         string
	AlertName          string
	Level              string
	Status             string
	Cluster            string
	Namespace          string
	App                string
	Instance           string
	Summary            string
	Description        string
	StartsAt           string
	EndsAt             string
	GeneratorURL       string
	RawLabelsJSON      string
	RawAnnotationsJSON string
	RawPayloadJSON     string
	Attempts           []deliveryAttemptViewModel
	ErrorMessages      []string
}

type formTextFieldViewModel struct {
	Name  string
	Label string
	Value string
	Help  string
}

type checkboxFieldViewModel struct {
	Name    string
	Label   string
	Checked bool
}

type selectOptionViewModel struct {
	Value    string
	Label    string
	Selected bool
}

type templateVariableExampleViewModel struct {
	Category    string
	Expression  string
	Description string
}

type templatePageViewModel struct {
	pageShellViewModel
	Notice               noticeViewModel
	HasNotice            bool
	DefaultEnabled       bool
	HitCount             int
	TemplateTitlePrefix  string
	MessageTitleTemplate string
	MessageBodyTemplate  string
	ShowAlertButton      bool
	AlertLinkEnabled     bool
	AlertLinkLabel       string
	FieldLabels          []formTextFieldViewModel
	SectionVisibility    []checkboxFieldViewModel
	ColorOverrides       []formTextFieldViewModel
	TestMessageTitle     string
	TestMessageContent   string
	LevelOptions         []selectOptionViewModel
	StatusOptions        []selectOptionViewModel
	RetentionDays        int
	VariableExamples     []templateVariableExampleViewModel
	InitialState         template.JS
}

type templateListRowViewModel struct {
	IsDefault         bool
	ConfigID          string
	Index             int
	Name              string
	Priority          int
	Namespace         string
	Enabled           bool
	HitCount          int
	TitlePrefix       string
	DeliverySummary   string
	DetailHref        string
	DeleteAction      string
	DeleteFormVisible bool
}

type templateListPageViewModel struct {
	pageShellViewModel
	Notice         noticeViewModel
	HasNotice      bool
	Rows           []templateListRowViewModel
	DefaultHref    string
	NewProfileHref string
	InitialState   template.JS
}

type runtimeProfileDetailPageViewModel struct {
	pageShellViewModel
	Notice               noticeViewModel
	HasNotice            bool
	IsNew                bool
	ID                   string
	Index                int
	Name                 string
	Priority             int
	Enabled              bool
	ShowAlertButton      bool
	AlertLinkEnabled     bool
	AlertLinkLabel       string
	HitCount             int
	Namespace            string
	NamespaceOptions     []selectOptionViewModel
	TemplateTitlePrefix  string
	MessageTitleTemplate string
	MessageBodyTemplate  string
	ColorOverrides       []formTextFieldViewModel
	ReceiverIDs          []string
	ReceiverOptions      []receiverOptionViewModel
	VariableExamples     []templateVariableExampleViewModel
	SaveAction           string
	DeleteAction         string
	InitialState         template.JS
}

type receiverOptionViewModel struct {
	ID       string
	Name     string
	Type     string
	Target   string
	Enabled  bool
	Default  bool
	Selected bool
}

type testSendPageViewModel struct {
	pageShellViewModel
	Notice           noticeViewModel
	HasNotice        bool
	Receivers        []receiverOptionViewModel
	SelectedReceiver string
	TitleValue       string
	ContentValue     string
	LevelOptions     []selectOptionViewModel
	StatusOptions    []selectOptionViewModel
}

type reportFilterViewModel struct {
	Namespace        string
	StartDate        string
	EndDate          string
	NamespaceOptions []selectOptionViewModel
}

type reportSummaryCardViewModel struct {
	Label string
	Value string
	Tone  string
}

type reportScopeRowViewModel struct {
	Module  string
	Target  string
	Status  string
	Summary string
}

type reportCheckRowViewModel struct {
	Item    string
	Status  string
	Summary string
	Source  string
}

type reportMetricRowViewModel struct {
	Item      string
	Current   string
	Threshold string
	Status    string
	Source    string
	Note      string
}

type reportComponentRowViewModel struct {
	Category string
	Name     string
	Status   string
	Summary  string
	Source   string
}

type reportNodeRowViewModel struct {
	Name           string
	Status         string
	KubeletVersion string
	PodCount       int
	Uptime         string
	CPU            string
	Memory         string
	Disk           string
	Source         string
}

type reportWorkloadRowViewModel struct {
	Namespace               string
	Kind                    string
	Name                    string
	Desired                 int
	Available               int
	PodCount                int
	RestartCount            int
	LastRestartAt           string
	LastRestartReason       string
	Uptime                  string
	CPU                     string
	CPUUsage                string
	CPUUsageValue           *float64
	CPURequest              string
	CPURequestValue         *float64
	CPULimit                string
	CPULimitValue           *float64
	CPURequestRatio         string
	CPURequestRatioValue    *float64
	CPULimitRatio           string
	CPULimitRatioValue      *float64
	Memory                  string
	MemoryUsage             string
	MemoryUsageValue        *float64
	MemoryRequest           string
	MemoryRequestValue      *float64
	MemoryLimit             string
	MemoryLimitValue        *float64
	MemoryRequestRatio      string
	MemoryRequestRatioValue *float64
	MemoryLimitRatio        string
	MemoryLimitRatioValue   *float64
	PVC                     string
	Status                  string
	Summary                 string
	Source                  string
}

type reportRuleRowViewModel struct {
	RuleName string
	Count    int
}

type reportAlertRowViewModel struct {
	AlertName string
	Level     string
	Status    string
	StartedAt string
	UpdatedAt string
	Scope     string
	Summary   string
	Advice    string
}

type reportIssueRowViewModel struct {
	Title       string
	ImpactScope string
	Status      string
	Advice      string
	Source      string
}

type reportLogRowViewModel struct {
	Time    string
	Labels  string
	Message string
	Source  string
}

type reportPageViewModel struct {
	pageShellViewModel
	Filters            reportFilterViewModel
	HasReport          bool
	ReportID           string
	ClusterName        string
	Namespace          string
	GeneratedAt        string
	PeriodStart        string
	PeriodEnd          string
	OverallStatus      string
	SummaryCards       []reportSummaryCardViewModel
	Summary            []string
	FallbackNotes      []string
	Scope              []reportScopeRowViewModel
	ClusterChecks      []reportCheckRowViewModel
	ResourceMetrics    []reportMetricRowViewModel
	Monitoring         []reportComponentRowViewModel
	Nodes              []reportNodeRowViewModel
	ClusterComponents  []reportWorkloadRowViewModel
	Microservices      []reportWorkloadRowViewModel
	Middleware         []reportWorkloadRowViewModel
	TopRules           []reportRuleRowViewModel
	HighlightedAlerts  []reportAlertRowViewModel
	Issues             []reportIssueRowViewModel
	RecentLogs         []reportLogRowViewModel
	MarkdownPreview    string
	ExportMarkdownHref string
	ExportJSONHref     string
}

type settingsPageViewModel struct {
	pageShellViewModel
	Notice                   noticeViewModel
	HasNotice                bool
	ClusterName              string
	DefaultNamespace         string
	NamespaceOptions         []selectOptionViewModel
	DefaultWindowHours       int
	MicroserviceJob          string
	MiddlewareApps           string
	PrometheusURL            string
	PrometheusTimeout        string
	PrometheusBearerToken    string
	PrometheusCAFile         string
	PrometheusSkipTLSVerify  bool
	LokiURL                  string
	LokiTimeout              string
	LokiBearerToken          string
	LokiCAFile               string
	LokiSkipTLSVerify        bool
	KubernetesURL            string
	KubernetesConnectionMode string
	KubernetesTimeout        string
	KubernetesBearerToken    string
	KubernetesCAFile         string
	KubernetesSkipTLSVerify  bool
	AlertFilterEnabled       bool
	AlertFilterNamespaces    string
	AlertLinkEnabled         bool
	AlertLinkLabel           string
	InitialState             template.JS
}

func buildNavigation(activePath string) []navItemViewModel {
	items := []navItemViewModel{
		{Label: "巡检报告", Href: "/ui/report"},
		{Label: "告警历史", Href: "/ui/history"},
		{Label: "告警配置", Href: "/ui/template"},
		{Label: "基础设置", Href: "/ui/settings"},
	}

	for idx := range items {
		items[idx].Active = items[idx].Href == activePath
	}

	return items
}
