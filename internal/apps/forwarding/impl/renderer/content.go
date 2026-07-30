package renderer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/runtimecfg"
)

var contextLabelKeys = []string{"namespace", "app", "container", "job", "cluster", "instance"}

var commonLabelExcludedKeys = []string{
	"alertname",
	"severity",
	"level",
	"priority",
	"namespace",
	"app",
	"container",
	"job",
	"cluster",
	"instance",
	"pod",
	"dimension",
}

var alertDetailLabelExcludedKeys = []string{
	"alertname",
	"severity",
	"level",
	"priority",
	"namespace",
	"app",
	"container",
	"job",
	"cluster",
	"instance",
	"pod",
	"dimension",
}

type renderLabel struct {
	Key        string
	DisplayKey string
	Value      string
}

type renderAlertDetail struct {
	Name            string
	Status          string
	RawStatus       string
	Instance        string
	Pod             string
	Summary         string
	Description     string
	StartsAt        string
	EndsAt          string
	Fingerprint     string
	LabelSummary    string
	HasInstance     bool
	HasPod          bool
	HasDescription  bool
	HasStartsAt     bool
	HasEndsAt       bool
	HasFingerprint  bool
	HasLabelSummary bool
}

type renderContent struct {
	Title              string
	CustomBody         string
	Status             string
	RawStatus          string
	Level              string
	RawLevel           string
	AlertCount         int
	Summary            string
	Description        string
	StartsAt           string
	EndsAt             string
	GeneratorURL       string
	Color              string
	FieldLabels        map[string]string
	ContextFields      []renderLabel
	CommonLabels       []renderLabel
	AlertDetails       []renderAlertDetail
	FiringAlerts       []renderAlertDetail
	ResolvedAlerts     []renderAlertDetail
	OtherAlerts        []renderAlertDetail
	ContextSummary     string
	InstanceSummary    string
	HasDescription     bool
	HasStartsAt        bool
	HasEndsAt          bool
	HasGeneratorURL    bool
	HasAlertButton     bool
	HasContext         bool
	HasCommonLabels    bool
	HasAlertDetails    bool
	HasContextSummary  bool
	HasInstanceSummary bool
	HasCustomBody      bool
}

func buildRenderContent(n model.Notification, settings runtimecfg.RuntimeSettings) (renderContent, error) {
	contextFields := buildContextFields(n.CommonLabels, settings)
	commonLabels := buildCommonLabels(n.CommonLabels, settings)
	alertDetails := buildAlertDetails(n.Alerts, settings)
	firingAlerts, resolvedAlerts, otherAlerts := splitAlertDetails(alertDetails)

	count := n.AlertCount
	if count == 0 && len(n.Alerts) > 0 {
		count = len(n.Alerts)
	}

	contextSummary := buildContextSummary(contextFields)
	instanceSummary := buildInstanceSummary(count, firingAlerts, resolvedAlerts, otherAlerts)
	rawStatus := firstNonEmpty(n.Status, "unknown")
	rawLevel := firstNonEmpty(n.Level, "info")

	hasDescription := settings.SectionEnabled("description") && strings.TrimSpace(n.Description) != ""
	hasStartsAt := settings.SectionEnabled("timing") && !n.StartsAt.IsZero()
	hasEndsAt := settings.SectionEnabled("timing") && !n.EndsAt.IsZero()
	hasGeneratorURL := settings.AlertLink.Enabled && strings.TrimSpace(n.GeneratorURL) != ""
	hasContext := settings.SectionEnabled("context_fields") && len(contextFields) > 0
	hasCommonLabels := settings.SectionEnabled("common_labels") && len(commonLabels) > 0
	hasAlertDetails := settings.SectionEnabled("alert_details") && len(alertDetails) > 0

	baseTitle := firstNonEmpty(n.Title, "Alert")
	content := renderContent{
		Title:              settings.ResolveTitle(baseTitle),
		Status:             displayAlertStatus(rawStatus),
		RawStatus:          rawStatus,
		Level:              displayAlertLevel(rawLevel),
		RawLevel:           rawLevel,
		AlertCount:         count,
		Summary:            firstNonEmpty(n.Summary, "Alert"),
		Description:        n.Description,
		StartsAt:           formatRenderTime(n.StartsAt),
		EndsAt:             formatRenderTime(n.EndsAt),
		GeneratorURL:       n.GeneratorURL,
		Color:              settings.ResolveColor(n.Status, n.Level, n.Color),
		FieldLabels:        cloneRenderFieldLabels(settings.FieldLabels, settings.AlertLinkLabel()),
		ContextFields:      contextFields,
		CommonLabels:       commonLabels,
		AlertDetails:       alertDetails,
		FiringAlerts:       firingAlerts,
		ResolvedAlerts:     resolvedAlerts,
		OtherAlerts:        otherAlerts,
		ContextSummary:     contextSummary,
		InstanceSummary:    instanceSummary,
		HasDescription:     hasDescription,
		HasStartsAt:        hasStartsAt,
		HasEndsAt:          hasEndsAt,
		HasGeneratorURL:    hasGeneratorURL,
		HasAlertButton:     hasGeneratorURL && settings.ShowAlertButton,
		HasContext:         hasContext,
		HasCommonLabels:    hasCommonLabels,
		HasAlertDetails:    hasAlertDetails,
		HasContextSummary:  strings.TrimSpace(contextSummary) != "",
		HasInstanceSummary: strings.TrimSpace(instanceSummary) != "",
	}

	renderedTitle, err := renderTemplateStringWithError(settings.MessageTitleTemplate, n, content)
	if err != nil {
		return renderContent{}, fmt.Errorf("render message title template: %w", err)
	}
	if renderedTitle = strings.TrimSpace(renderedTitle); renderedTitle != "" {
		content.Title = settings.ResolveTitle(renderedTitle)
	}

	renderedBody, err := renderTemplateStringWithError(settings.MessageBodyTemplate, n, content)
	if err != nil {
		return renderContent{}, fmt.Errorf("render message body template: %w", err)
	}
	content.CustomBody = strings.TrimSpace(renderedBody)
	content.HasCustomBody = content.CustomBody != ""

	return content, nil
}

func buildContextFields(labels map[string]string, settings runtimecfg.RuntimeSettings) []renderLabel {
	fields := make([]renderLabel, 0, len(contextLabelKeys))

	for _, key := range contextLabelKeys {
		value := strings.TrimSpace(labels[key])
		if value == "" {
			continue
		}
		fields = append(fields, renderLabel{
			Key:        key,
			DisplayKey: settings.FieldLabel(key),
			Value:      value,
		})
	}

	return fields
}

func buildCommonLabels(labels map[string]string, settings runtimecfg.RuntimeSettings) []renderLabel {
	if len(labels) == 0 {
		return nil
	}

	excluded := newExcludedKeySet(commonLabelExcludedKeys...)
	return buildLabelFields(labels, excluded, settings)
}

func buildLabelFields(labels map[string]string, excluded map[string]struct{}, settings runtimecfg.RuntimeSettings) []renderLabel {
	if len(labels) == 0 {
		return nil
	}

	keys := make([]string, 0, len(labels))
	for key, value := range labels {
		if excluded != nil {
			if _, ok := excluded[key]; ok {
				continue
			}
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		keys = append(keys, key)
	}

	sort.Strings(keys)

	fields := make([]renderLabel, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, renderLabel{
			Key:        key,
			DisplayKey: settings.FieldLabel(key),
			Value:      labels[key],
		})
	}

	return fields
}

func buildAlertDetails(alerts []model.NormalizedAlert, settings runtimecfg.RuntimeSettings) []renderAlertDetail {
	if len(alerts) == 0 {
		return nil
	}

	excluded := newExcludedKeySet(alertDetailLabelExcludedKeys...)
	details := make([]renderAlertDetail, 0, len(alerts))
	for idx, alert := range alerts {
		labelFields := buildLabelFields(alert.Labels, excluded, settings)
		instance := firstNonEmpty(alert.Labels["instance"], alert.Labels["pod"], alert.Labels["job"])
		detail := renderAlertDetail{
			Name:            firstNonEmpty(alert.Labels["alertname"], alert.Annotations["summary"], alert.Fingerprint, fmt.Sprintf("Alert %d", idx+1)),
			Status:          displayAlertStatus(alert.Status),
			RawStatus:       firstNonEmpty(alert.Status, "unknown"),
			Instance:        instance,
			Pod:             alert.Labels["pod"],
			Summary:         firstNonEmpty(alert.Annotations["summary"], alert.Labels["alertname"], "Alert"),
			Description:     alert.Annotations["description"],
			StartsAt:        formatRenderTime(alert.StartsAt),
			EndsAt:          formatRenderTime(alert.EndsAt),
			Fingerprint:     alert.Fingerprint,
			LabelSummary:    joinLabelSummary(labelFields),
			HasInstance:     strings.TrimSpace(instance) != "",
			HasPod:          strings.TrimSpace(alert.Labels["pod"]) != "",
			HasDescription:  strings.TrimSpace(alert.Annotations["description"]) != "" && strings.TrimSpace(alert.Annotations["description"]) != strings.TrimSpace(alert.Annotations["summary"]),
			HasStartsAt:     !alert.StartsAt.IsZero(),
			HasEndsAt:       !alert.EndsAt.IsZero(),
			HasFingerprint:  strings.TrimSpace(alert.Fingerprint) != "",
			HasLabelSummary: len(labelFields) > 0,
		}
		details = append(details, detail)
	}

	return details
}

func joinLabelSummary(fields []renderLabel) string {
	if len(fields) == 0 {
		return ""
	}

	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, fmt.Sprintf("%s：%s", field.DisplayKey, field.Value))
	}

	return strings.Join(parts, "；")
}

func formatRenderTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.Local().Format("2006-01-02 15:04:05")
}

func cloneRenderFieldLabels(src map[string]string, generatorURLLabel string) map[string]string {
	if len(src) == 0 {
		dst := map[string]string{}
		if strings.TrimSpace(generatorURLLabel) != "" {
			dst["generator_url"] = generatorURLLabel
		}
		return dst
	}

	dst := make(map[string]string, len(src))
	for key, value := range src {
		dst[key] = value
	}
	if strings.TrimSpace(generatorURLLabel) != "" {
		dst["generator_url"] = strings.TrimSpace(generatorURLLabel)
	}

	return dst
}

func (c renderContent) fieldLabel(key string) string {
	if value := strings.TrimSpace(c.FieldLabels[key]); value != "" {
		return value
	}
	return key
}

func splitAlertDetails(details []renderAlertDetail) ([]renderAlertDetail, []renderAlertDetail, []renderAlertDetail) {
	firing := make([]renderAlertDetail, 0)
	resolved := make([]renderAlertDetail, 0)
	other := make([]renderAlertDetail, 0)

	for _, detail := range details {
		switch strings.ToLower(strings.TrimSpace(detail.RawStatus)) {
		case "firing":
			firing = append(firing, detail)
		case "resolved":
			resolved = append(resolved, detail)
		default:
			other = append(other, detail)
		}
	}

	return firing, resolved, other
}

func buildContextSummary(fields []renderLabel) string {
	if len(fields) == 0 {
		return ""
	}

	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field.Value) == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s", field.DisplayKey, field.Value))
	}

	return strings.Join(parts, " / ")
}

func buildInstanceSummary(total int, firing, resolved, other []renderAlertDetail) string {
	if total <= 0 {
		return ""
	}

	parts := []string{fmt.Sprintf("共 %d 个实例", total)}
	if len(firing) > 0 {
		parts = append(parts, fmt.Sprintf("告警中 %d 个", len(firing)))
	}
	if len(resolved) > 0 {
		parts = append(parts, fmt.Sprintf("已恢复 %d 个", len(resolved)))
	}
	if len(other) > 0 {
		parts = append(parts, fmt.Sprintf("其他状态 %d 个", len(other)))
	}

	return strings.Join(parts, "，")
}

func newExcludedKeySet(keys ...string) map[string]struct{} {
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		seen[key] = struct{}{}
	}

	return seen
}

func displayAlertStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "firing":
		return "告警中"
	case "resolved":
		return "已恢复"
	default:
		return firstNonEmpty(raw, "未知")
	}
}

func displayAlertLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical":
		return "严重"
	case "warning":
		return "警告"
	case "info":
		return "提示"
	case "error":
		return "错误"
	default:
		return strings.ToUpper(firstNonEmpty(raw, "INFO"))
	}
}
