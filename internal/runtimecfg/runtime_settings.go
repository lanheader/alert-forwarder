package runtimecfg

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
	"sync"

	"alert-forwarder/internal/config"
	"alert-forwarder/internal/kubeaccess"
)

const (
	defaultTemplateTitle   = "监控告警通知"
	defaultRetentionDays   = 15
	DefaultAlertConfigID   = "__default__"
	DefaultAlertConfigName = "默认告警配置"

	sectionContextFields = "context_fields"
	sectionDescription   = "description"
	sectionTiming        = "timing"
	sectionCommonLabels  = "common_labels"
	sectionAlertDetails  = "alert_details"
	sectionGeneratorURL  = "generator_url"
)

var defaultFieldLabels = map[string]string{
	"status":         "状态",
	"level":          "级别",
	"alert_count":    "告警数量",
	"cluster":        "集群",
	"namespace":      "命名空间",
	"app":            "应用",
	"instance":       "实例",
	"pod":            "Pod",
	"container":      "容器",
	"job":            "采集任务",
	"alertname":      "告警规则",
	"severity":       "严重级别",
	"dimension":      "维度",
	"team":           "责任团队",
	"summary":        "摘要",
	"description":    "补充说明",
	"starts_at":      "开始时间",
	"ends_at":        "恢复时间",
	"common_labels":  "补充标签",
	"alert_details":  "实例明细",
	"generator_url":  "定位链接",
	"context_fields": "影响范围",
	"fingerprint":    "指纹",
	"labels":         "补充标签",
}

var defaultSectionVisibility = map[string]bool{
	sectionContextFields: true,
	sectionDescription:   true,
	sectionTiming:        true,
	sectionCommonLabels:  true,
	sectionAlertDetails:  true,
	sectionGeneratorURL:  true,
}

var defaultColorOverrides = map[string]string{
	"critical": "red",
	"warning":  "orange",
	"info":     "blue",
	"resolved": "green",
	"default":  "grey",
}

const defaultTestMessageContent = "这是一条测试告警消息，用于验证渠道配置是否正常。"

const defaultMessageTitleTemplate = `{% if webhook.status == "resolved" %}【已恢复】{% elif webhook.commonLabels.severity == "critical" %}【严重告警】{% elif webhook.commonLabels.severity == "warning" %}【告警】{% else %}【监控通知】{% endif %} {{ webhook.commonLabels.alertname }}`

const defaultMessageBodyTemplate = `**告警范围**
{% if webhook.commonLabels.app %}- **应用：** {{ webhook.commonLabels.app }}{% endif %}
{% if webhook.commonLabels.namespace %}- **命名空间：** {{ webhook.commonLabels.namespace }}{% endif %}
- **告警对象：** {{ webhook.alerts|length }} 个

---

**告警明细**
{% for alert in webhook.alerts %}
**{{ forloop.Counter }}. {% if alert.status == "resolved" %}已恢复{% elif alert.status == "firing" %}告警中{% else %}{{ alert.status }}{% endif %}{% if alert.labels.middleware_type %} · {{ alert.labels.middleware_type }}{% elif alert.labels.service %} · {{ alert.labels.service }}{% elif alert.labels.application %} · {{ alert.labels.application }}{% elif alert.labels.app %} · {{ alert.labels.app }}{% elif alert.labels.pod %} · {{ alert.labels.pod }}{% elif alert.labels.node %} · {{ alert.labels.node }}{% elif alert.labels.nodename %} · {{ alert.labels.nodename }}{% elif alert.labels.container %} · {{ alert.labels.container }}{% else %} · {{ alert.labels.alertname }}{% endif %}**
{% if alert.labels.instance %}- **采集目标：** {{ alert.labels.instance }}{% endif %}
{% if alert.labels.container %}- **容器：** {{ alert.labels.container }}{% endif %}
{% if alert.labels.pod %}- **Pod：** {{ alert.labels.pod }}{% endif %}
{% if alert.annotations.summary %}- **摘要：** {{ alert.annotations.summary }}{% endif %}
{% if alert.annotations.description and alert.annotations.description != alert.annotations.summary %}- **详情：** {{ alert.annotations.description }}{% endif %}
{% if not forloop.Last %}
---
{% endif %}
{% empty %}
暂无告警明细
{% endfor %}`

// DefaultMessageTemplates 返回新增告警配置使用的内置标题和正文模板。
// 返回字符串是不可变值，调用方可以直接填充表单或作为空配置的回退值。
func DefaultMessageTemplates() (string, string) {
	return defaultMessageTitleTemplate, defaultMessageBodyTemplate
}

// Provider 表示当前运行时配置快照的读取接口。
type Provider interface {
	Current() RuntimeSettings
}

// Snapshot 表示驻留内存中的运行时配置快照。
type Snapshot struct {
	mu       sync.RWMutex
	settings RuntimeSettings
}

// RuntimeSettings 表示 Web 页面允许在运行时覆盖的配置快照。
type RuntimeSettings struct {
	DefaultEnabled        bool                   `json:"default_enabled"`
	TemplateTitlePrefix   string                 `json:"template_title_prefix"`
	MessageTitleTemplate  string                 `json:"message_title_template"`
	MessageBodyTemplate   string                 `json:"message_body_template"`
	ShowAlertButton       bool                   `json:"show_alert_button"`
	AlertLink             AlertLinkSettings      `json:"alert_link"`
	FieldLabels           map[string]string      `json:"field_labels"`
	SectionVisibility     map[string]bool        `json:"section_visibility"`
	ColorOverrides        map[string]string      `json:"color_overrides"`
	TestMessageDefaults   TestMessageDefaults    `json:"test_message_defaults"`
	Inspect               InspectSettings        `json:"inspect"`
	AlertFilters          AlertFilterSettings    `json:"alert_filters"`
	NotificationReceivers []NotificationReceiver `json:"notification_receivers"`
	RuntimeProfiles       []RuntimeProfile       `json:"runtime_profiles"`
	RetentionDays         int                    `json:"retention_days"`
}

// TestMessageDefaults 表示测试发送页面的默认消息内容。
type TestMessageDefaults struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Level   string `json:"level"`
	Status  string `json:"status"`
}

type AlertLinkSettings struct {
	Enabled bool   `json:"enabled"`
	Label   string `json:"label"`
}

type InspectSettings struct {
	ClusterName        string                  `json:"cluster_name"`
	DefaultNamespace   string                  `json:"default_namespace"`
	DefaultWindowHours int                     `json:"default_window_hours"`
	MicroserviceJob    string                  `json:"microservice_job"`
	MiddlewareApps     []string                `json:"middleware_apps"`
	Prometheus         InspectEndpointSettings `json:"prometheus"`
	Loki               InspectEndpointSettings `json:"loki"`
	Kubernetes         InspectEndpointSettings `json:"kubernetes"`
}

type InspectEndpointSettings struct {
	ConnectionMode     string `json:"connection_mode,omitempty"`
	URL                string `json:"url"`
	Timeout            string `json:"timeout"`
	BearerToken        string `json:"bearer_token"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	CAFile             string `json:"ca_file"`
}

type AlertFilterSettings struct {
	Enabled            bool     `json:"enabled"`
	ExcludedNamespaces []string `json:"excluded_namespaces"`
}

type NotificationReceiver struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Type    string                 `json:"type"`
	Enabled bool                   `json:"enabled"`
	Default bool                   `json:"default"`
	Timeout string                 `json:"timeout"`
	Feishu  FeishuReceiverSettings `json:"feishu"`
	Email   EmailReceiverSettings  `json:"email"`
}

type FeishuReceiverSettings struct {
	Webhook            string `json:"webhook"`
	Secret             string `json:"secret"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	CAFile             string `json:"ca_file"`
}

type EmailReceiverSettings struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	UseTLS   bool     `json:"use_tls"`
}

type RuntimeProfile struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Priority             int               `json:"priority"`
	Enabled              bool              `json:"enabled"`
	Namespaces           []string          `json:"namespaces"`
	TemplateTitlePrefix  string            `json:"template_title_prefix"`
	MessageTitleTemplate string            `json:"message_title_template"`
	MessageBodyTemplate  string            `json:"message_body_template"`
	ShowAlertButton      bool              `json:"show_alert_button"`
	AlertLink            AlertLinkSettings `json:"alert_link"`
	ColorOverrides       map[string]string `json:"color_overrides"`
	ReceiverIDs          []string          `json:"receiver_ids"`
	FeishuWebhook        string            `json:"feishu_webhook"`
	FeishuSecret         string            `json:"feishu_secret"`
}

// DefaultRuntimeSettings 根据启动配置生成运行时默认配置。
func DefaultRuntimeSettings(cfg *config.Config) RuntimeSettings {
	settings := RuntimeSettings{
		DefaultEnabled:       true,
		TemplateTitlePrefix:  "",
		MessageTitleTemplate: defaultMessageTitleTemplate,
		MessageBodyTemplate:  defaultMessageBodyTemplate,
		ShowAlertButton:      true,
		AlertLink: AlertLinkSettings{
			Enabled: true,
			Label:   defaultFieldLabels["generator_url"],
		},
		FieldLabels:       cloneStringMap(defaultFieldLabels),
		SectionVisibility: cloneBoolMap(defaultSectionVisibility),
		ColorOverrides:    cloneStringMap(defaultColorOverrides),
		TestMessageDefaults: TestMessageDefaults{
			Title:   defaultTemplateTitle,
			Content: defaultTestMessageContent,
			Level:   "warning",
			Status:  "firing",
		},
		Inspect: InspectSettings{
			ClusterName:        "",
			DefaultNamespace:   "",
			DefaultWindowHours: 168,
			MicroserviceJob:    "spring-boot-microservices",
			MiddlewareApps:     nil,
			Prometheus:         InspectEndpointSettings{Timeout: "5s"},
			Loki:               InspectEndpointSettings{Timeout: "5s"},
			Kubernetes: InspectEndpointSettings{
				ConnectionMode: kubeaccess.ModeInCluster,
				Timeout:        "5s",
			},
		},
		AlertFilters: AlertFilterSettings{
			Enabled:            false,
			ExcludedNamespaces: nil,
		},
		NotificationReceivers: legacyNotificationReceivers(cfg),
		RuntimeProfiles:       nil,
		RetentionDays:         defaultRetentionDays,
	}

	if cfg != nil {
		settings.TestMessageDefaults.Title = firstNonEmpty(cfg.Render.Title, settings.TestMessageDefaults.Title)
		for key, value := range cfg.Render.Colors {
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			if key == "" || value == "" {
				continue
			}
			settings.ColorOverrides[key] = value
		}
		if cfg.Storage.RetentionDaysDefault > 0 {
			settings.RetentionDays = cfg.Storage.RetentionDaysDefault
		}
		settings.Inspect = normalizeInspectSettings(InspectSettings{
			ClusterName:        cfg.Inspect.ClusterName,
			DefaultNamespace:   cfg.Inspect.DefaultNamespace,
			DefaultWindowHours: cfg.Inspect.DefaultWindowHours,
			MicroserviceJob:    cfg.Inspect.MicroserviceJob,
			MiddlewareApps:     cloneStringSlice(cfg.Inspect.MiddlewareApps),
			Prometheus: InspectEndpointSettings{
				URL:                cfg.Inspect.Prometheus.URL,
				Timeout:            cfg.Inspect.Prometheus.Timeout,
				BearerToken:        cfg.Inspect.Prometheus.BearerToken,
				InsecureSkipVerify: cfg.Inspect.Prometheus.InsecureSkipVerify,
				CAFile:             cfg.Inspect.Prometheus.CAFile,
			},
			Loki: InspectEndpointSettings{
				URL:                cfg.Inspect.Loki.URL,
				Timeout:            cfg.Inspect.Loki.Timeout,
				BearerToken:        cfg.Inspect.Loki.BearerToken,
				InsecureSkipVerify: cfg.Inspect.Loki.InsecureSkipVerify,
				CAFile:             cfg.Inspect.Loki.CAFile,
			},
			Kubernetes: InspectEndpointSettings{
				ConnectionMode:     kubeaccess.NormalizeMode(cfg.Inspect.Kubernetes.ConnectionMode, cfg.Inspect.Kubernetes.URL),
				URL:                cfg.Inspect.Kubernetes.URL,
				Timeout:            cfg.Inspect.Kubernetes.Timeout,
				BearerToken:        cfg.Inspect.Kubernetes.BearerToken,
				InsecureSkipVerify: cfg.Inspect.Kubernetes.InsecureSkipVerify,
				CAFile:             cfg.Inspect.Kubernetes.CAFile,
			},
		}, settings.Inspect)
	}

	return normalizeRuntimeSettings(settings, RuntimeSettings{})
}

// NewSnapshot 创建一个内存中的运行时配置快照。
func NewSnapshot(settings RuntimeSettings) *Snapshot {
	return &Snapshot{
		settings: cloneRuntimeSettings(normalizeRuntimeSettings(settings, RuntimeSettings{})),
	}
}

// Current 返回当前运行时配置快照的副本。
func (s *Snapshot) Current() RuntimeSettings {
	if s == nil {
		return normalizeRuntimeSettings(RuntimeSettings{}, RuntimeSettings{})
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return cloneRuntimeSettings(s.settings)
}

// Replace 用新的运行时配置替换当前快照。
func (s *Snapshot) Replace(settings RuntimeSettings) {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.settings = cloneRuntimeSettings(normalizeRuntimeSettings(settings, RuntimeSettings{}))
}

// FieldLabel 返回字段的人类可读名称，不存在时回退为原始 key。
func (s RuntimeSettings) FieldLabel(key string) string {
	if value := strings.TrimSpace(s.FieldLabels[key]); value != "" {
		return value
	}
	return key
}

// SectionEnabled 返回指定区块是否展示；未知区块默认展示。
func (s RuntimeSettings) SectionEnabled(key string) bool {
	enabled, ok := s.SectionVisibility[key]
	if !ok {
		return true
	}
	return enabled
}

// ResolveColor 根据运行时颜色映射返回最终渲染颜色。
func (s RuntimeSettings) ResolveColor(status, level, fallback string) string {
	colors := cloneStringMap(s.ColorOverrides)
	status = strings.ToLower(strings.TrimSpace(status))
	level = strings.ToLower(strings.TrimSpace(level))

	if status == "resolved" {
		if color := strings.TrimSpace(colors["resolved"]); color != "" {
			return color
		}
	}
	if color := strings.TrimSpace(colors[level]); color != "" {
		return color
	}
	return firstNonEmpty(colors["default"], fallback, "grey")
}

// ResolveTitle 将标题前缀追加到原始标题前面；前缀为空时保持原始标题。
func (s RuntimeSettings) ResolveTitle(title string) string {
	prefix := strings.TrimSpace(s.TemplateTitlePrefix)
	trimmedTitle := strings.TrimSpace(title)

	if prefix == "" {
		return trimmedTitle
	}
	if trimmedTitle == "" {
		return prefix
	}

	return prefix + " " + trimmedTitle
}

func (s RuntimeSettings) DefaultConfigName() string {
	return DefaultAlertConfigName
}

func (s RuntimeSettings) AlertLinkLabel() string {
	if value := strings.TrimSpace(s.AlertLink.Label); value != "" {
		return value
	}
	if value := strings.TrimSpace(s.FieldLabels["generator_url"]); value != "" {
		return value
	}
	return defaultFieldLabels["generator_url"]
}

func (s RuntimeSettings) FindRuntimeProfileByID(id string) (RuntimeProfile, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return RuntimeProfile{}, false
	}

	for _, profile := range s.RuntimeProfiles {
		if strings.TrimSpace(profile.ID) == id {
			return profile, true
		}
	}

	return RuntimeProfile{}, false
}

func (s RuntimeSettings) FindNotificationReceiver(id string) (NotificationReceiver, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return NotificationReceiver{}, false
	}
	for _, receiver := range s.NotificationReceivers {
		if strings.EqualFold(strings.TrimSpace(receiver.ID), id) || strings.EqualFold(strings.TrimSpace(receiver.Name), id) {
			return receiver, true
		}
	}
	return NotificationReceiver{}, false
}

func (s RuntimeSettings) DefaultNotificationReceiverIDs() []string {
	ids := make([]string, 0)
	for _, receiver := range s.NotificationReceivers {
		if receiver.Enabled && receiver.Default {
			ids = append(ids, receiver.ID)
		}
	}
	return ids
}

func normalizeRuntimeSettings(settings RuntimeSettings, defaults RuntimeSettings) RuntimeSettings {
	base := cloneRuntimeSettings(defaults)

	if !base.DefaultEnabled {
		base.DefaultEnabled = true
	}
	base.TemplateTitlePrefix = strings.TrimSpace(base.TemplateTitlePrefix)
	base.MessageTitleTemplate = firstNonEmpty(strings.TrimSpace(base.MessageTitleTemplate), defaultMessageTitleTemplate)
	base.MessageBodyTemplate = firstNonEmpty(strings.TrimSpace(base.MessageBodyTemplate), defaultMessageBodyTemplate)
	if !base.ShowAlertButton {
		base.ShowAlertButton = true
	}
	base.FieldLabels = mergeStringMaps(defaultFieldLabels, base.FieldLabels)
	base.SectionVisibility = mergeBoolMaps(defaultSectionVisibility, base.SectionVisibility)
	base.AlertLink = normalizeAlertLinkSettings(base.AlertLink, AlertLinkSettings{
		Enabled: base.SectionVisibility[sectionGeneratorURL],
		Label:   base.FieldLabels["generator_url"],
	})
	base.FieldLabels["generator_url"] = base.AlertLink.Label
	base.SectionVisibility[sectionGeneratorURL] = base.AlertLink.Enabled
	base.ColorOverrides = mergeStringMaps(defaultColorOverrides, normalizeColorOverrides(base.ColorOverrides))
	base.TestMessageDefaults = normalizeTestMessageDefaults(base.TestMessageDefaults, base.TemplateTitlePrefix)
	base.Inspect = normalizeInspectSettings(base.Inspect, InspectSettings{})
	base.AlertFilters = normalizeAlertFilterSettings(base.AlertFilters, AlertFilterSettings{})
	base.NotificationReceivers = normalizeNotificationReceivers(base.NotificationReceivers)
	base.RuntimeProfiles = normalizeRuntimeProfiles(base.RuntimeProfiles)
	if base.RetentionDays <= 0 {
		base.RetentionDays = defaultRetentionDays
	}

	normalized := RuntimeSettings{
		DefaultEnabled:        settings.DefaultEnabled,
		TemplateTitlePrefix:   strings.TrimSpace(settings.TemplateTitlePrefix),
		MessageTitleTemplate:  strings.TrimSpace(settings.MessageTitleTemplate),
		MessageBodyTemplate:   strings.TrimSpace(settings.MessageBodyTemplate),
		ShowAlertButton:       settings.ShowAlertButton,
		FieldLabels:           mergeStringMaps(base.FieldLabels, settings.FieldLabels),
		SectionVisibility:     mergeBoolMaps(base.SectionVisibility, settings.SectionVisibility),
		AlertLink:             normalizeAlertLinkSettings(settings.AlertLink, base.AlertLink),
		ColorOverrides:        mergeStringMaps(base.ColorOverrides, normalizeColorOverrides(settings.ColorOverrides)),
		TestMessageDefaults:   normalizeTestMessageDefaults(settings.TestMessageDefaults, base.TestMessageDefaults.Title),
		Inspect:               normalizeInspectSettings(settings.Inspect, base.Inspect),
		AlertFilters:          normalizeAlertFilterSettings(settings.AlertFilters, base.AlertFilters),
		NotificationReceivers: normalizeNotificationReceivers(settings.NotificationReceivers),
		RuntimeProfiles:       normalizeRuntimeProfiles(settings.RuntimeProfiles),
		RetentionDays:         settings.RetentionDays,
	}

	if normalized.RetentionDays <= 0 {
		normalized.RetentionDays = base.RetentionDays
	}
	if settings.NotificationReceivers == nil {
		normalized.NotificationReceivers = cloneNotificationReceivers(base.NotificationReceivers)
	}
	if normalized.TemplateTitlePrefix == "" {
		normalized.TemplateTitlePrefix = base.TemplateTitlePrefix
	}
	if normalized.MessageTitleTemplate == "" {
		normalized.MessageTitleTemplate = base.MessageTitleTemplate
	}
	if normalized.MessageBodyTemplate == "" {
		normalized.MessageBodyTemplate = base.MessageBodyTemplate
	}
	normalized.TestMessageDefaults = mergeTestMessageDefaults(base.TestMessageDefaults, normalized.TestMessageDefaults)
	if label := strings.TrimSpace(settings.FieldLabels["generator_url"]); label != "" {
		normalized.AlertLink.Label = label
	}
	if enabled, ok := settings.SectionVisibility[sectionGeneratorURL]; ok {
		normalized.AlertLink.Enabled = enabled
	}
	normalized.FieldLabels["generator_url"] = normalized.AlertLink.Label
	normalized.SectionVisibility[sectionGeneratorURL] = normalized.AlertLink.Enabled

	return normalized
}

func (s RuntimeSettings) MatchRuntimeProfile(namespace string) (RuntimeProfile, bool) {
	namespace = strings.TrimSpace(namespace)
	if namespace == "" {
		return RuntimeProfile{}, false
	}

	var (
		matched    RuntimeProfile
		foundMatch bool
	)

	for _, profile := range s.RuntimeProfiles {
		for _, item := range profile.Namespaces {
			if strings.EqualFold(strings.TrimSpace(item), namespace) {
				if !foundMatch || profile.Priority > matched.Priority {
					matched = profile
					foundMatch = true
				}
				break
			}
		}
	}

	if !foundMatch {
		return RuntimeProfile{}, false
	}

	return matched, true
}

func (s RuntimeSettings) ApplyRuntimeProfile(profile RuntimeProfile) RuntimeSettings {
	merged := cloneRuntimeSettings(s)
	merged.TemplateTitlePrefix = firstNonEmpty(profile.TemplateTitlePrefix, merged.TemplateTitlePrefix)
	merged.MessageTitleTemplate = firstNonEmpty(profile.MessageTitleTemplate, merged.MessageTitleTemplate)
	merged.MessageBodyTemplate = firstNonEmpty(profile.MessageBodyTemplate, merged.MessageBodyTemplate)
	merged.ShowAlertButton = profile.ShowAlertButton
	if profile.AlertLink != (AlertLinkSettings{}) {
		merged.AlertLink = normalizeAlertLinkSettings(profile.AlertLink, merged.AlertLink)
		merged.FieldLabels["generator_url"] = merged.AlertLink.Label
		merged.SectionVisibility[sectionGeneratorURL] = merged.AlertLink.Enabled
	}
	merged.ColorOverrides = mergeStringMaps(merged.ColorOverrides, normalizeColorOverrides(profile.ColorOverrides))
	return merged
}

func normalizeAlertLinkSettings(settings AlertLinkSettings, defaults AlertLinkSettings) AlertLinkSettings {
	label := firstNonEmpty(settings.Label, defaults.Label, defaultFieldLabels["generator_url"])
	enabled := settings.Enabled
	if settings == (AlertLinkSettings{}) {
		enabled = defaults.Enabled
	}
	return AlertLinkSettings{
		Enabled: enabled,
		Label:   strings.TrimSpace(label),
	}
}

func normalizeInspectSettings(settings InspectSettings, defaults InspectSettings) InspectSettings {
	kubernetes := normalizeInspectEndpointSettings(settings.Kubernetes, defaults.Kubernetes)
	mode := strings.TrimSpace(settings.Kubernetes.ConnectionMode)
	if mode == "" && (strings.TrimSpace(settings.Kubernetes.URL) != "" || strings.TrimSpace(settings.Kubernetes.BearerToken) != "" || strings.TrimSpace(settings.Kubernetes.CAFile) != "") {
		mode = kubeaccess.ModeConfigured
	}
	if mode == "" {
		mode = defaults.Kubernetes.ConnectionMode
	}
	kubernetes.ConnectionMode = kubeaccess.NormalizeMode(mode, kubernetes.URL)
	normalized := InspectSettings{
		ClusterName:        firstNonEmpty(settings.ClusterName, defaults.ClusterName),
		DefaultNamespace:   firstNonEmpty(settings.DefaultNamespace, defaults.DefaultNamespace),
		DefaultWindowHours: settings.DefaultWindowHours,
		MicroserviceJob:    firstNonEmpty(settings.MicroserviceJob, defaults.MicroserviceJob, "spring-boot-microservices"),
		MiddlewareApps:     mergeStringSlices(defaults.MiddlewareApps, settings.MiddlewareApps),
		Prometheus:         normalizeInspectEndpointSettings(settings.Prometheus, defaults.Prometheus),
		Loki:               normalizeInspectEndpointSettings(settings.Loki, defaults.Loki),
		Kubernetes:         kubernetes,
	}
	if normalized.DefaultWindowHours <= 0 {
		normalized.DefaultWindowHours = firstPositiveInt(defaults.DefaultWindowHours, 168)
	}
	return normalized
}

func normalizeInspectEndpointSettings(settings InspectEndpointSettings, defaults InspectEndpointSettings) InspectEndpointSettings {
	normalized := InspectEndpointSettings{
		ConnectionMode:     firstNonEmpty(settings.ConnectionMode, defaults.ConnectionMode),
		URL:                firstNonEmpty(settings.URL, defaults.URL),
		Timeout:            firstNonEmpty(settings.Timeout, defaults.Timeout, "5s"),
		BearerToken:        firstNonEmpty(settings.BearerToken, defaults.BearerToken),
		InsecureSkipVerify: settings.InsecureSkipVerify || defaults.InsecureSkipVerify && strings.TrimSpace(settings.CAFile) == "",
		CAFile:             firstNonEmpty(settings.CAFile, defaults.CAFile),
	}
	if strings.TrimSpace(settings.URL) != "" || strings.TrimSpace(settings.BearerToken) != "" || strings.TrimSpace(settings.CAFile) != "" || settings.InsecureSkipVerify || strings.TrimSpace(settings.Timeout) != "" {
		normalized.InsecureSkipVerify = settings.InsecureSkipVerify
	}
	return normalized
}

func normalizeAlertFilterSettings(settings AlertFilterSettings, defaults AlertFilterSettings) AlertFilterSettings {
	normalized := AlertFilterSettings{
		Enabled:            settings.Enabled || defaults.Enabled && len(settings.ExcludedNamespaces) == 0,
		ExcludedNamespaces: mergeStringSlices(defaults.ExcludedNamespaces, settings.ExcludedNamespaces),
	}
	if len(settings.ExcludedNamespaces) > 0 {
		normalized.Enabled = settings.Enabled
	}
	normalized.ExcludedNamespaces = uniqueNormalizedStrings(normalized.ExcludedNamespaces)
	return normalized
}

func normalizeRuntimeProfiles(profiles []RuntimeProfile) []RuntimeProfile {
	if len(profiles) == 0 {
		return nil
	}

	normalized := make([]RuntimeProfile, 0, len(profiles))
	for _, profile := range profiles {
		item := RuntimeProfile{
			ID:                   ensureRuntimeProfileID(profile),
			Name:                 strings.TrimSpace(profile.Name),
			Priority:             profile.Priority,
			Enabled:              profile.Enabled,
			Namespaces:           uniqueNormalizedStrings(profile.Namespaces),
			TemplateTitlePrefix:  strings.TrimSpace(profile.TemplateTitlePrefix),
			MessageTitleTemplate: strings.TrimSpace(profile.MessageTitleTemplate),
			MessageBodyTemplate:  strings.TrimSpace(profile.MessageBodyTemplate),
			ShowAlertButton:      profile.ShowAlertButton,
			AlertLink:            profile.AlertLink,
			ColorOverrides:       normalizeColorOverrides(profile.ColorOverrides),
			ReceiverIDs:          uniqueNormalizedStrings(profile.ReceiverIDs),
			FeishuWebhook:        strings.TrimSpace(profile.FeishuWebhook),
			FeishuSecret:         strings.TrimSpace(profile.FeishuSecret),
		}
		if len(item.ColorOverrides) == 0 {
			item.ColorOverrides = nil
		}

		if item.Name == "" && len(item.Namespaces) == 0 && item.TemplateTitlePrefix == "" &&
			item.MessageTitleTemplate == "" && item.MessageBodyTemplate == "" &&
			len(item.ColorOverrides) == 0 && len(item.ReceiverIDs) == 0 && item.FeishuWebhook == "" && item.FeishuSecret == "" {
			continue
		}

		normalized = append(normalized, item)
	}

	return normalized
}

func normalizeNotificationReceivers(receivers []NotificationReceiver) []NotificationReceiver {
	if len(receivers) == 0 {
		return nil
	}
	normalized := make([]NotificationReceiver, 0, len(receivers))
	seen := make(map[string]struct{}, len(receivers))
	for _, receiver := range receivers {
		item := receiver
		item.Name = strings.TrimSpace(item.Name)
		item.Type = strings.ToLower(strings.TrimSpace(item.Type))
		item.ID = ensureNotificationReceiverID(item)
		item.Timeout = firstNonEmpty(item.Timeout, "10s")
		item.Feishu.Webhook = strings.TrimSpace(item.Feishu.Webhook)
		item.Feishu.Secret = strings.TrimSpace(item.Feishu.Secret)
		item.Feishu.CAFile = strings.TrimSpace(item.Feishu.CAFile)
		item.Email.Host = strings.TrimSpace(item.Email.Host)
		item.Email.Username = strings.TrimSpace(item.Email.Username)
		item.Email.Password = strings.TrimSpace(item.Email.Password)
		item.Email.From = strings.TrimSpace(item.Email.From)
		item.Email.To = uniqueNormalizedStrings(item.Email.To)
		key := strings.ToLower(item.ID)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, item)
	}
	return normalized
}

func normalizeTestMessageDefaults(settings TestMessageDefaults, defaultTitle string) TestMessageDefaults {
	normalized := TestMessageDefaults{
		Title:   firstNonEmpty(settings.Title, defaultTitle, defaultTemplateTitle),
		Content: firstNonEmpty(settings.Content, defaultTestMessageContent),
		Level:   strings.ToLower(firstNonEmpty(settings.Level, "warning")),
		Status:  strings.ToLower(firstNonEmpty(settings.Status, "firing")),
	}

	return normalized
}

func mergeTestMessageDefaults(base, override TestMessageDefaults) TestMessageDefaults {
	return TestMessageDefaults{
		Title:   firstNonEmpty(override.Title, base.Title),
		Content: firstNonEmpty(override.Content, base.Content),
		Level:   firstNonEmpty(override.Level, base.Level),
		Status:  firstNonEmpty(override.Status, base.Status),
	}
}

func normalizeColorOverrides(colors map[string]string) map[string]string {
	normalized := make(map[string]string, len(colors))
	for key, value := range colors {
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		normalized[key] = value
	}
	return normalized
}

func cloneRuntimeSettings(settings RuntimeSettings) RuntimeSettings {
	return RuntimeSettings{
		DefaultEnabled:        settings.DefaultEnabled,
		TemplateTitlePrefix:   settings.TemplateTitlePrefix,
		MessageTitleTemplate:  settings.MessageTitleTemplate,
		MessageBodyTemplate:   settings.MessageBodyTemplate,
		ShowAlertButton:       settings.ShowAlertButton,
		AlertLink:             settings.AlertLink,
		FieldLabels:           cloneStringMap(settings.FieldLabels),
		SectionVisibility:     cloneBoolMap(settings.SectionVisibility),
		ColorOverrides:        cloneStringMap(settings.ColorOverrides),
		TestMessageDefaults:   settings.TestMessageDefaults,
		Inspect:               cloneInspectSettings(settings.Inspect),
		AlertFilters:          cloneAlertFilterSettings(settings.AlertFilters),
		NotificationReceivers: cloneNotificationReceivers(settings.NotificationReceivers),
		RuntimeProfiles:       cloneRuntimeProfiles(settings.RuntimeProfiles),
		RetentionDays:         settings.RetentionDays,
	}
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return map[string]string{}
	}

	dst := make(map[string]string, len(src))
	for key, value := range src {
		dst[key] = value
	}

	return dst
}

func cloneBoolMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return map[string]bool{}
	}

	dst := make(map[string]bool, len(src))
	for key, value := range src {
		dst[key] = value
	}

	return dst
}

func cloneInspectSettings(settings InspectSettings) InspectSettings {
	return InspectSettings{
		ClusterName:        settings.ClusterName,
		DefaultNamespace:   settings.DefaultNamespace,
		DefaultWindowHours: settings.DefaultWindowHours,
		MicroserviceJob:    settings.MicroserviceJob,
		MiddlewareApps:     cloneStringSlice(settings.MiddlewareApps),
		Prometheus:         settings.Prometheus,
		Loki:               settings.Loki,
		Kubernetes:         settings.Kubernetes,
	}
}

func cloneAlertFilterSettings(settings AlertFilterSettings) AlertFilterSettings {
	return AlertFilterSettings{
		Enabled:            settings.Enabled,
		ExcludedNamespaces: cloneStringSlice(settings.ExcludedNamespaces),
	}
}

func cloneStringSlice(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, 0, len(src))
	for _, item := range src {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		dst = append(dst, item)
	}
	return dst
}

func cloneRuntimeProfiles(src []RuntimeProfile) []RuntimeProfile {
	if len(src) == 0 {
		return nil
	}

	dst := make([]RuntimeProfile, 0, len(src))
	for _, item := range src {
		dst = append(dst, RuntimeProfile{
			ID:                   item.ID,
			Name:                 item.Name,
			Priority:             item.Priority,
			Enabled:              item.Enabled,
			Namespaces:           cloneStringSlice(item.Namespaces),
			TemplateTitlePrefix:  item.TemplateTitlePrefix,
			MessageTitleTemplate: item.MessageTitleTemplate,
			MessageBodyTemplate:  item.MessageBodyTemplate,
			ShowAlertButton:      item.ShowAlertButton,
			AlertLink:            item.AlertLink,
			ColorOverrides:       cloneStringMap(item.ColorOverrides),
			ReceiverIDs:          cloneStringSlice(item.ReceiverIDs),
			FeishuWebhook:        item.FeishuWebhook,
			FeishuSecret:         item.FeishuSecret,
		})
	}

	return dst
}

func cloneNotificationReceivers(src []NotificationReceiver) []NotificationReceiver {
	if len(src) == 0 {
		return nil
	}
	dst := make([]NotificationReceiver, 0, len(src))
	for _, item := range src {
		cloned := item
		cloned.Email.To = cloneStringSlice(item.Email.To)
		dst = append(dst, cloned)
	}
	return dst
}

func mergeStringSlices(base, override []string) []string {
	if len(override) == 0 {
		return cloneStringSlice(base)
	}
	return cloneStringSlice(override)
}

func uniqueNormalizedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func firstPositiveInt(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func mergeStringMaps(base, override map[string]string) map[string]string {
	merged := cloneStringMap(base)
	for key, value := range override {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		merged[key] = value
	}
	return merged
}

func mergeBoolMaps(base, override map[string]bool) map[string]bool {
	merged := cloneBoolMap(base)
	for key, value := range override {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		merged[key] = value
	}
	return merged
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func ensureRuntimeProfileID(profile RuntimeProfile) string {
	if id := strings.TrimSpace(profile.ID); id != "" {
		return id
	}

	parts := []string{
		strings.TrimSpace(profile.Name),
		strings.Join(uniqueNormalizedStrings(profile.Namespaces), ","),
		strings.TrimSpace(profile.TemplateTitlePrefix),
		strings.Join(uniqueNormalizedStrings(profile.ReceiverIDs), ","),
		strings.TrimSpace(profile.FeishuWebhook),
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return "cfg-" + hex.EncodeToString(sum[:8])
}

func ensureNotificationReceiverID(receiver NotificationReceiver) string {
	if id := strings.TrimSpace(receiver.ID); id != "" {
		return id
	}
	parts := []string{strings.TrimSpace(receiver.Name), strings.TrimSpace(receiver.Type), strings.TrimSpace(receiver.Feishu.Webhook), strings.TrimSpace(receiver.Email.Host)}
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return "receiver-" + hex.EncodeToString(sum[:8])
}

func legacyNotificationReceivers(cfg *config.Config) []NotificationReceiver {
	if cfg == nil || len(cfg.Receivers) == 0 {
		return nil
	}
	defaultSet := make(map[string]struct{}, len(cfg.Routing.DefaultReceivers))
	for _, name := range cfg.Routing.DefaultReceivers {
		defaultSet[strings.TrimSpace(name)] = struct{}{}
	}
	names := make([]string, 0, len(cfg.Receivers))
	for name := range cfg.Receivers {
		names = append(names, name)
	}
	sort.Strings(names)
	result := make([]NotificationReceiver, 0, len(names))
	for _, name := range names {
		legacy := cfg.Receivers[name]
		_, isDefault := defaultSet[name]
		item := NotificationReceiver{ID: name, Name: name, Type: legacy.Type, Default: isDefault}
		switch legacy.Type {
		case "feishu":
			item.Enabled = cfg.Providers.Feishu.Enabled
			item.Timeout = firstNonEmpty(legacy.Timeout, cfg.Providers.Feishu.Timeout, "10s")
			item.Feishu = FeishuReceiverSettings{Webhook: legacy.Webhook, Secret: legacy.Secret, InsecureSkipVerify: legacy.InsecureSkipVerify || cfg.Providers.Feishu.InsecureSkipVerify, CAFile: firstNonEmpty(legacy.CAFile, cfg.Providers.Feishu.CAFile)}
		case "email":
			item.Enabled = cfg.Providers.Email.Enabled
			item.Timeout = firstNonEmpty(legacy.Timeout, cfg.Providers.Email.Timeout, "10s")
			smtp := legacy.SMTP
			if strings.TrimSpace(smtp.Host) == "" {
				smtp = cfg.Providers.Email.SMTP
			}
			item.Email = EmailReceiverSettings{Host: smtp.Host, Port: smtp.Port, Username: smtp.Username, Password: smtp.Password, From: smtp.From, To: legacy.To, UseTLS: smtp.UseTLS}
		}
		result = append(result, item)
	}
	return normalizeNotificationReceivers(result)
}
