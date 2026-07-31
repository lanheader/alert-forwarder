package inspection

import "time"

type GenerateRequest struct {
	Namespace string
	Start     time.Time
	End       time.Time
}

type InspectionReport struct {
	ReportID             string
	ClusterName          string
	Namespace            string
	GeneratedAt          time.Time
	PeriodStart          time.Time
	PeriodEnd            time.Time
	OverallStatus        string
	Summary              []string
	FallbackNotes        []string
	Scope                []ScopeItem
	ClusterChecks        []CheckItem
	ResourceMetrics      []MetricItem
	MonitoringComponents []ComponentStatus
	Nodes                []NodeStatus
	ClusterComponents    []WorkloadStatus
	Microservices        []WorkloadStatus
	Middleware           []WorkloadStatus
	AlertSummary         AlertSummary
	Issues               []IssueItem
	RecentLogs           []LogEntry
}

type ScopeItem struct {
	Module  string
	Target  string
	Status  string
	Summary string
}

type CheckItem struct {
	Item    string
	Status  string
	Summary string
	Source  string
}

type MetricItem struct {
	Item      string
	Current   string
	Threshold string
	Status    string
	Source    string
	Note      string
}

type ComponentStatus struct {
	Category string
	Name     string
	Status   string
	Summary  string
	Source   string
}

type NodeStatus struct {
	Name                string
	Status              string
	Ready               bool
	KubeletVersion      string
	PodCount            int
	BootTime            time.Time
	Uptime              string
	CPUCapacityCores    float64
	CPUUsagePercent     float64
	MemoryCapacityBytes float64
	MemoryUsageBytes    float64
	MemoryUsagePercent  float64
	DiskCapacityBytes   float64
	DiskUsageBytes      float64
	DiskUsagePercent    float64
	Source              string
}

type WorkloadStatus struct {
	Namespace              string
	Kind                   string
	Name                   string
	Labels                 map[string]string
	Desired                int
	Available              int
	PodCount               int
	PodNames               []string
	RestartCount           int
	LastRestartAt          time.Time
	LastRestartReason      string
	StartedAt              time.Time
	Uptime                 string
	CPURequestMilli        float64
	CPULimitMilli          float64
	CPUUsageMilli          float64
	MemoryRequestBytes     float64
	MemoryLimitBytes       float64
	MemoryUsageBytes       float64
	ResourceUsageAvailable bool
	PVCs                   []PVCUsage
	Status                 string
	Summary                string
	Source                 string
	LastAlertStatus        string
}

type PVCUsage struct {
	Name           string
	VolumeName     string
	Phase          string
	RequestedBytes float64
	CapacityBytes  float64
	UsedBytes      float64
	UsagePercent   float64
	Source         string
}

type AlertSummary struct {
	TotalAlerts     int
	FiringAlerts    int
	ResolvedAlerts  int
	TopRules        []AlertRuleCount
	HighlightedRows []AlertHighlight
}

type AlertRuleCount struct {
	RuleName string
	Count    int
}

type AlertHighlight struct {
	AlertName string
	Level     string
	Status    string
	StartedAt time.Time
	UpdatedAt time.Time
	Namespace string
	App       string
	Summary   string
	Advice    string
}

type IssueItem struct {
	Title       string
	ImpactScope string
	Status      string
	Advice      string
	Source      string
}

type LogEntry struct {
	Time    time.Time
	Labels  map[string]string
	Message string
	Source  string
}
