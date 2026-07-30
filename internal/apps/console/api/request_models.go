package api

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/apps/console"
	"alert-forwarder/internal/apps/inspection"
	"alert-forwarder/internal/config"
	"alert-forwarder/internal/runtimecfg"
)

var sectionFieldOrder = []string{
	"context_fields",
	"description",
	"timing",
	"common_labels",
	"alert_details",
	"generator_url",
}

var sectionFieldLabels = map[string]string{
	"context_fields": "展示上下文字段",
	"description":    "展示详情描述",
	"timing":         "展示开始/结束时间",
	"common_labels":  "展示公共标签",
	"alert_details":  "展示分组告警详情",
	"generator_url":  "展示告警链接",
}

var colorFieldOrder = []string{"critical", "warning", "info", "resolved", "default"}

type testSendFormInput struct {
	ReceiverName string
	Title        string
	Content      string
	Level        string
	Status       string
}

type historyFilterInput = console.HistoryFilter

type reportFilterInput struct {
	Namespace string
	StartDate string
	EndDate   string
}

const (
	defaultAlertHistoryPageSize = 20
	defaultTestHistoryPageSize  = 10
)

func buildTemplatePageViewModel(
	cfg *config.Config,
	username string,
	csrfToken string,
	settings runtimecfg.RuntimeSettings,
	hitCount int,
	notice *noticeViewModel,
) templatePageViewModel {
	vm := templatePageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "告警配置 - Alert Forwarder",
			Heading:     "告警配置",
			Description: "当前页面只保留模板、颜色、保留策略和测试默认值这类运行时参数，正文统一使用 Jinja2 风格语法。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/template"),
		},
		DefaultEnabled:       settings.DefaultEnabled,
		HitCount:             hitCount,
		TemplateTitlePrefix:  settings.TemplateTitlePrefix,
		MessageTitleTemplate: settings.MessageTitleTemplate,
		MessageBodyTemplate:  settings.MessageBodyTemplate,
		ShowAlertButton:      settings.ShowAlertButton,
		AlertLinkEnabled:     settings.AlertLink.Enabled,
		AlertLinkLabel:       settings.AlertLinkLabel(),
		FieldLabels:          buildFieldLabelFields(cfg, settings),
		SectionVisibility:    buildSectionVisibilityFields(settings),
		ColorOverrides:       buildColorOverrideFields(cfg, settings),
		TestMessageTitle:     settings.TestMessageDefaults.Title,
		TestMessageContent:   settings.TestMessageDefaults.Content,
		LevelOptions:         buildLevelOptions(settings.TestMessageDefaults.Level),
		StatusOptions:        buildStatusOptions(settings.TestMessageDefaults.Status),
		RetentionDays:        settings.RetentionDays,
		VariableExamples:     buildTemplateVariableExamples(),
	}

	if notice != nil {
		vm.Notice = *notice
		vm.HasNotice = strings.TrimSpace(notice.Message) != ""
	}

	return vm
}

func buildTemplateListPageViewModel(
	username string,
	csrfToken string,
	settings runtimecfg.RuntimeSettings,
	hitCounts map[string]int,
	notice *noticeViewModel,
) templateListPageViewModel {
	rows := make([]templateListRowViewModel, 0, len(settings.RuntimeProfiles)+1)
	profileIndexes := make([]int, len(settings.RuntimeProfiles))
	for idx := range settings.RuntimeProfiles {
		profileIndexes[idx] = idx
	}
	sort.SliceStable(profileIndexes, func(left, right int) bool {
		return settings.RuntimeProfiles[profileIndexes[left]].Priority > settings.RuntimeProfiles[profileIndexes[right]].Priority
	})

	for _, idx := range profileIndexes {
		profile := settings.RuntimeProfiles[idx]
		deliverySummary := notificationReceiverSummary(settings, profile.ReceiverIDs)
		rows = append(rows, templateListRowViewModel{
			ConfigID:          profile.ID,
			Index:             idx,
			Name:              firstNonEmpty(profile.Name, fmt.Sprintf("告警配置 %d", idx+1)),
			Priority:          profile.Priority,
			Namespace:         firstString(profile.Namespaces),
			Enabled:           profile.Enabled,
			HitCount:          hitCounts[profile.ID],
			TitlePrefix:       profile.TemplateTitlePrefix,
			DeliverySummary:   deliverySummary,
			DetailHref:        fmt.Sprintf("/ui/template/profile/%d", idx),
			DeleteAction:      "/ui/template/profile/delete",
			DeleteFormVisible: true,
		})
	}
	rows = append(rows, templateListRowViewModel{
		IsDefault:       true,
		ConfigID:        runtimecfg.DefaultAlertConfigID,
		Name:            "默认告警配置",
		Priority:        0,
		Namespace:       "默认/兜底",
		Enabled:         settings.DefaultEnabled,
		HitCount:        hitCounts[runtimecfg.DefaultAlertConfigID],
		TitlePrefix:     settings.TemplateTitlePrefix,
		DeliverySummary: notificationReceiverSummary(settings, settings.DefaultNotificationReceiverIDs()),
		DetailHref:      "/ui/template/default",
	})

	vm := templateListPageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "告警配置 - Alert Forwarder",
			Heading:     "告警配置",
			Description: "按命名空间维护多套告警配置，支持独立模板、启用开关和飞书 webhook 覆盖。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/template"),
		},
		Rows:           rows,
		DefaultHref:    "/ui/template/default",
		NewProfileHref: "/ui/template/new",
		InitialState:   buildTemplateListInitialState(rows, "/ui/template/default", "/ui/template/new"),
	}
	if notice != nil {
		vm.Notice = *notice
		vm.HasNotice = strings.TrimSpace(notice.Message) != ""
	}
	return vm
}

func buildRuntimeProfileDetailPageViewModel(
	username string,
	csrfToken string,
	profile runtimecfg.RuntimeProfile,
	settings runtimecfg.RuntimeSettings,
	namespaceOptions []string,
	hitCount int,
	isNew bool,
	notice *noticeViewModel,
) runtimeProfileDetailPageViewModel {
	name := profile.Name
	if isNew && strings.TrimSpace(name) == "" {
		name = "新告警配置"
	}
	alertLink := profile.AlertLink
	if alertLink == (runtimecfg.AlertLinkSettings{}) {
		alertLink = settings.AlertLink
	}

	vm := runtimeProfileDetailPageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "告警配置详情 - Alert Forwarder",
			Heading:     "告警配置详情",
			Description: "按命名空间配置独立模板、通知接收器和启用开关；未匹配时会回退到默认告警配置。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/template"),
		},
		IsNew:                isNew,
		ID:                   profile.ID,
		Index:                0,
		Name:                 name,
		Priority:             profile.Priority,
		Enabled:              profile.Enabled,
		ShowAlertButton:      profile.ShowAlertButton,
		AlertLinkEnabled:     alertLink.Enabled,
		AlertLinkLabel:       firstNonEmpty(alertLink.Label, "定位链接"),
		HitCount:             hitCount,
		Namespace:            firstString(profile.Namespaces),
		NamespaceOptions:     buildNamespaceOptions(firstString(profile.Namespaces), namespaceOptions),
		TemplateTitlePrefix:  profile.TemplateTitlePrefix,
		MessageTitleTemplate: profile.MessageTitleTemplate,
		MessageBodyTemplate:  profile.MessageBodyTemplate,
		ColorOverrides:       buildRuntimeProfileColorOverrideFields(settings.ColorOverrides, profile),
		ReceiverIDs:          cloneStringSlice(profile.ReceiverIDs),
		ReceiverOptions:      buildReceiverOptions(settings, profile.ReceiverIDs, false),
		VariableExamples:     buildTemplateVariableExamples(),
		SaveAction:           "/ui/template/profile/save",
		DeleteAction:         "/ui/template/profile/delete",
		InitialState:         buildRuntimeProfileInitialState(isNew, profile, namespaceOptions),
	}

	if notice != nil {
		vm.Notice = *notice
		vm.HasNotice = strings.TrimSpace(notice.Message) != ""
	}
	return vm
}

func buildTemplateListInitialState(rows []templateListRowViewModel, defaultHref, newProfileHref string) template.JS {
	payload := map[string]any{
		"rows":           rows,
		"defaultHref":    defaultHref,
		"newProfileHref": newProfileHref,
	}
	return mustTemplateJSON(payload)
}

func buildRuntimeProfileInitialState(isNew bool, profile runtimecfg.RuntimeProfile, namespaceOptions []string) template.JS {
	payload := map[string]any{
		"isNew":            isNew,
		"profile":          profile,
		"namespaceOptions": namespaceOptions,
	}
	return mustTemplateJSON(payload)
}

func mustTemplateJSON(value any) template.JS {
	data, err := json.Marshal(value)
	if err != nil {
		return template.JS("{}")
	}
	return template.JS(data)
}

func buildHistoryFilterViewModel(cfg *config.Config, input historyFilterInput) historyFilterViewModel {
	return historyFilterViewModel{
		StartDate:     input.StartDate,
		EndDate:       input.EndDate,
		AlertName:     input.AlertName,
		App:           input.App,
		StatusOptions: buildHistoryStatusOptions(input.Status),
		LevelOptions:  buildHistoryLevelOptions(input.Level),
		Receiver:      input.Receiver,
		ResultOptions: buildHistoryResultOptions(input.Result),
	}
}

func buildReportFilterViewModel(input reportFilterInput, namespaceOptions []string) reportFilterViewModel {
	return reportFilterViewModel{
		Namespace:        input.Namespace,
		StartDate:        input.StartDate,
		EndDate:          input.EndDate,
		NamespaceOptions: buildNamespaceOptions(input.Namespace, namespaceOptions),
	}
}

func buildPaginationViewModel(values url.Values, pageParam string, currentPage, pageSize, totalItems int) paginationViewModel {
	if pageSize <= 0 {
		pageSize = 20
	}
	if currentPage <= 0 {
		currentPage = 1
	}

	totalPages := totalItems / pageSize
	if totalItems%pageSize != 0 {
		totalPages++
	}
	if totalPages <= 1 {
		return paginationViewModel{
			Page:       currentPage,
			TotalPages: maxInt(totalPages, 1),
			TotalItems: totalItems,
		}
	}
	if currentPage > totalPages {
		currentPage = totalPages
	}

	vm := paginationViewModel{
		HasPagination: true,
		Page:          currentPage,
		TotalPages:    totalPages,
		TotalItems:    totalItems,
		HasPrev:       currentPage > 1,
		HasNext:       currentPage < totalPages,
	}
	if vm.HasPrev {
		vm.PrevHref = buildPageHref(values, pageParam, currentPage-1)
	}
	if vm.HasNext {
		vm.NextHref = buildPageHref(values, pageParam, currentPage+1)
	}

	start := currentPage - 2
	if start < 1 {
		start = 1
	}
	end := start + 4
	if end > totalPages {
		end = totalPages
		start = end - 4
		if start < 1 {
			start = 1
		}
	}

	links := make([]pageLinkViewModel, 0, end-start+1)
	for page := start; page <= end; page++ {
		links = append(links, pageLinkViewModel{
			Label:  strconv.Itoa(page),
			Href:   buildPageHref(values, pageParam, page),
			Active: page == currentPage,
		})
	}
	vm.Links = links

	return vm
}

func buildTestSendPageViewModel(
	username string,
	csrfToken string,
	settings runtimecfg.RuntimeSettings,
	input testSendFormInput,
	notice *noticeViewModel,
) testSendPageViewModel {
	input = normalizeTestSendInput(input, settings)

	vm := testSendPageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "发送测试 - Alert Forwarder",
			Heading:     "发送测试",
			Description: "从真实接收器发出测试消息，用来验证渠道连通性、模板效果和历史入库是否正常。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/test"),
		},
		Receivers:        buildReceiverOptions(settings, []string{input.ReceiverName}, true),
		SelectedReceiver: input.ReceiverName,
		TitleValue:       input.Title,
		ContentValue:     input.Content,
		LevelOptions:     buildLevelOptions(input.Level),
		StatusOptions:    buildStatusOptions(input.Status),
	}

	if notice != nil {
		vm.Notice = *notice
		vm.HasNotice = strings.TrimSpace(notice.Message) != ""
	}

	return vm
}

func buildSettingsPageViewModel(
	username string,
	csrfToken string,
	settings runtimecfg.RuntimeSettings,
	namespaceOptions []string,
	notice *noticeViewModel,
) settingsPageViewModel {
	vm := settingsPageViewModel{
		pageShellViewModel: pageShellViewModel{
			Title:       "基础设置 - Alert Forwarder",
			Heading:     "基础设置",
			Description: "配置巡检数据源、Kubernetes API、默认命名空间和告警过滤规则，保存后立即生效。",
			Username:    username,
			CSRFToken:   csrfToken,
			Navigation:  buildNavigation("/ui/settings"),
		},
		ClusterName:              settings.Inspect.ClusterName,
		DefaultNamespace:         settings.Inspect.DefaultNamespace,
		NamespaceOptions:         buildNamespaceOptions(settings.Inspect.DefaultNamespace, namespaceOptions),
		DefaultWindowHours:       settings.Inspect.DefaultWindowHours,
		MicroserviceJob:          settings.Inspect.MicroserviceJob,
		MiddlewareApps:           strings.Join(settings.Inspect.MiddlewareApps, "\n"),
		PrometheusURL:            settings.Inspect.Prometheus.URL,
		PrometheusTimeout:        settings.Inspect.Prometheus.Timeout,
		PrometheusBearerToken:    settings.Inspect.Prometheus.BearerToken,
		PrometheusCAFile:         settings.Inspect.Prometheus.CAFile,
		PrometheusSkipTLSVerify:  settings.Inspect.Prometheus.InsecureSkipVerify,
		LokiURL:                  settings.Inspect.Loki.URL,
		LokiTimeout:              settings.Inspect.Loki.Timeout,
		LokiBearerToken:          settings.Inspect.Loki.BearerToken,
		LokiCAFile:               settings.Inspect.Loki.CAFile,
		LokiSkipTLSVerify:        settings.Inspect.Loki.InsecureSkipVerify,
		KubernetesConnectionMode: settings.Inspect.Kubernetes.ConnectionMode,
		KubernetesURL:            settings.Inspect.Kubernetes.URL,
		KubernetesTimeout:        settings.Inspect.Kubernetes.Timeout,
		KubernetesBearerToken:    settings.Inspect.Kubernetes.BearerToken,
		KubernetesCAFile:         settings.Inspect.Kubernetes.CAFile,
		KubernetesSkipTLSVerify:  settings.Inspect.Kubernetes.InsecureSkipVerify,
		AlertFilterEnabled:       settings.AlertFilters.Enabled,
		AlertFilterNamespaces:    strings.Join(settings.AlertFilters.ExcludedNamespaces, "\n"),
		AlertLinkEnabled:         settings.AlertLink.Enabled,
		AlertLinkLabel:           settings.AlertLinkLabel(),
	}

	if notice != nil {
		vm.Notice = *notice
		vm.HasNotice = strings.TrimSpace(notice.Message) != ""
	}

	return vm
}

func parseTemplateSettings(form url.Values, cfg *config.Config, current runtimecfg.RuntimeSettings) (runtimecfg.RuntimeSettings, error) {
	defaults := runtimecfg.DefaultRuntimeSettings(cfg)
	settings := current
	settings.DefaultEnabled = form.Has("default_enabled")
	settings.TemplateTitlePrefix = strings.TrimSpace(form.Get("template_title_prefix"))
	settings.MessageTitleTemplate = strings.TrimSpace(form.Get("message_title_template"))
	settings.MessageBodyTemplate = strings.TrimSpace(form.Get("message_body_template"))
	settings.ShowAlertButton = form.Has("show_alert_button")
	settings.AlertLink = runtimecfg.AlertLinkSettings{
		Enabled: form.Has("alert_link_enabled"),
		Label:   defaultAlertLinkLabel(form.Get("alert_link_label")),
	}
	settings.FieldLabels = make(map[string]string)
	settings.SectionVisibility = make(map[string]bool)
	settings.ColorOverrides = make(map[string]string)
	settings.TestMessageDefaults = runtimecfg.TestMessageDefaults{
		Title:   strings.TrimSpace(form.Get("test_message_defaults.title")),
		Content: strings.TrimSpace(form.Get("test_message_defaults.content")),
		Level:   strings.TrimSpace(form.Get("test_message_defaults.level")),
		Status:  strings.TrimSpace(form.Get("test_message_defaults.status")),
	}

	for _, key := range orderedStringKeys(defaults.FieldLabels, nil) {
		value := strings.TrimSpace(form.Get("field_labels." + key))
		if value == "" {
			continue
		}
		settings.FieldLabels[key] = value
	}

	if hasFormKeyPrefix(form, "section_visibility.") {
		for _, key := range orderedSectionKeys(defaults.SectionVisibility) {
			settings.SectionVisibility[key] = form.Has("section_visibility." + key)
		}
	}

	for _, key := range orderedColorKeys(defaults.ColorOverrides, nil) {
		value := strings.TrimSpace(form.Get("color_overrides." + key))
		if value == "" {
			continue
		}
		settings.ColorOverrides[key] = value
	}

	retentionRaw := strings.TrimSpace(form.Get("retention_days"))
	retentionDays, err := strconv.Atoi(retentionRaw)
	if err != nil || retentionDays <= 0 {
		return runtimecfg.RuntimeSettings{}, fmt.Errorf("retention_days must be a positive integer")
	}
	settings.RetentionDays = retentionDays

	return settings, nil
}

func buildNamespaceOptions(selected string, namespaceOptions []string) []selectOptionViewModel {
	values := uniqueNormalizedStrings(append(cloneStringSlice(namespaceOptions), selected))
	sort.Strings(values)

	options := make([]selectOptionViewModel, 0, len(values)+1)
	options = append(options, selectOptionViewModel{
		Value:    "",
		Label:    "请选择命名空间",
		Selected: strings.TrimSpace(selected) == "",
	})
	for _, value := range values {
		options = append(options, selectOptionViewModel{
			Value:    value,
			Label:    value,
			Selected: strings.TrimSpace(selected) == value,
		})
	}

	return options
}

func firstString(values []string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func parseRuntimeProfiles(form url.Values) []runtimecfg.RuntimeProfile {
	count, err := strconv.Atoi(strings.TrimSpace(form.Get("runtime_profile_count")))
	if err != nil || count < 0 {
		count = 0
	}

	profiles := make([]runtimecfg.RuntimeProfile, 0, count)
	for idx := 0; idx < count; idx++ {
		prefix := fmt.Sprintf("runtime_profiles.%d.", idx)
		profiles = append(profiles, runtimecfg.RuntimeProfile{
			Name:                 strings.TrimSpace(form.Get(prefix + "name")),
			Enabled:              form.Has(prefix + "enabled"),
			Namespaces:           parseMultilineList(form.Get(prefix + "namespaces")),
			TemplateTitlePrefix:  strings.TrimSpace(form.Get(prefix + "template_title_prefix")),
			MessageTitleTemplate: strings.TrimSpace(form.Get(prefix + "message_title_template")),
			MessageBodyTemplate:  strings.TrimSpace(form.Get(prefix + "message_body_template")),
			ShowAlertButton:      form.Has(prefix + "show_alert_button"),
			AlertLink: runtimecfg.AlertLinkSettings{
				Enabled: form.Has(prefix + "alert_link_enabled"),
				Label:   defaultAlertLinkLabel(form.Get(prefix + "alert_link_label")),
			},
			FeishuWebhook: strings.TrimSpace(form.Get(prefix + "feishu_webhook")),
			FeishuSecret:  strings.TrimSpace(form.Get(prefix + "feishu_secret")),
		})
	}

	return profiles
}

func parseRuntimeProfileDetail(form url.Values) (runtimecfg.RuntimeProfile, int, error) {
	indexRaw := strings.TrimSpace(form.Get("profile_index"))
	index := -1
	if indexRaw != "" {
		parsed, err := strconv.Atoi(indexRaw)
		if err != nil {
			return runtimecfg.RuntimeProfile{}, 0, fmt.Errorf("profile_index is invalid")
		}
		index = parsed
	}

	profile := runtimecfg.RuntimeProfile{
		ID:                   strings.TrimSpace(form.Get("id")),
		Name:                 strings.TrimSpace(form.Get("name")),
		Priority:             parseOptionalInt(strings.TrimSpace(form.Get("priority"))),
		Enabled:              form.Has("enabled"),
		Namespaces:           nil,
		TemplateTitlePrefix:  strings.TrimSpace(form.Get("template_title_prefix")),
		MessageTitleTemplate: strings.TrimSpace(form.Get("message_title_template")),
		MessageBodyTemplate:  strings.TrimSpace(form.Get("message_body_template")),
		ShowAlertButton:      form.Has("show_alert_button"),
		AlertLink: runtimecfg.AlertLinkSettings{
			Enabled: form.Has("alert_link_enabled"),
			Label:   defaultAlertLinkLabel(form.Get("alert_link_label")),
		},
		ColorOverrides: make(map[string]string),
		FeishuWebhook:  strings.TrimSpace(form.Get("feishu_webhook")),
		FeishuSecret:   strings.TrimSpace(form.Get("feishu_secret")),
	}

	namespace := strings.TrimSpace(form.Get("namespace"))
	if namespace == "" {
		return runtimecfg.RuntimeProfile{}, 0, fmt.Errorf("namespace is required")
	}
	profile.Namespaces = []string{namespace}

	for _, key := range orderedColorKeys(runtimecfg.DefaultRuntimeSettings(nil).ColorOverrides, nil) {
		value := strings.TrimSpace(form.Get("color_overrides." + key))
		if value == "" {
			continue
		}
		profile.ColorOverrides[key] = value
	}

	return profile, index, nil
}

func buildRuntimeProfileColorOverrideFields(defaults map[string]string, profile runtimecfg.RuntimeProfile) []formTextFieldViewModel {
	keys := orderedColorKeys(defaults, profile.ColorOverrides)
	fields := make([]formTextFieldViewModel, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, formTextFieldViewModel{
			Name:  "color_overrides." + key,
			Label: colorDisplayName(key),
			Value: profile.ColorOverrides[key],
		})
	}
	return fields
}

func parseSettingsPage(form url.Values, current runtimecfg.RuntimeSettings) (runtimecfg.RuntimeSettings, error) {
	settings := current

	settings.Inspect.ClusterName = strings.TrimSpace(form.Get("inspect.cluster_name"))
	settings.Inspect.DefaultNamespace = strings.TrimSpace(form.Get("inspect.default_namespace"))
	settings.Inspect.MicroserviceJob = strings.TrimSpace(form.Get("inspect.microservice_job"))
	settings.Inspect.MiddlewareApps = parseMultilineList(form.Get("inspect.middleware_apps"))

	windowRaw := strings.TrimSpace(form.Get("inspect.default_window_hours"))
	if windowRaw == "" {
		settings.Inspect.DefaultWindowHours = 168
	} else {
		value, err := strconv.Atoi(windowRaw)
		if err != nil || value <= 0 {
			return runtimecfg.RuntimeSettings{}, fmt.Errorf("inspect.default_window_hours must be a positive integer")
		}
		settings.Inspect.DefaultWindowHours = value
	}

	settings.Inspect.Prometheus = runtimecfg.InspectEndpointSettings{
		URL:                strings.TrimSpace(form.Get("inspect.prometheus.url")),
		Timeout:            strings.TrimSpace(form.Get("inspect.prometheus.timeout")),
		BearerToken:        strings.TrimSpace(form.Get("inspect.prometheus.bearer_token")),
		CAFile:             strings.TrimSpace(form.Get("inspect.prometheus.ca_file")),
		InsecureSkipVerify: form.Has("inspect.prometheus.insecure_skip_verify"),
	}
	settings.Inspect.Loki = runtimecfg.InspectEndpointSettings{
		URL:                strings.TrimSpace(form.Get("inspect.loki.url")),
		Timeout:            strings.TrimSpace(form.Get("inspect.loki.timeout")),
		BearerToken:        strings.TrimSpace(form.Get("inspect.loki.bearer_token")),
		CAFile:             strings.TrimSpace(form.Get("inspect.loki.ca_file")),
		InsecureSkipVerify: form.Has("inspect.loki.insecure_skip_verify"),
	}
	settings.Inspect.Kubernetes = runtimecfg.InspectEndpointSettings{
		URL:                strings.TrimSpace(form.Get("inspect.kubernetes.url")),
		Timeout:            strings.TrimSpace(form.Get("inspect.kubernetes.timeout")),
		BearerToken:        strings.TrimSpace(form.Get("inspect.kubernetes.bearer_token")),
		CAFile:             strings.TrimSpace(form.Get("inspect.kubernetes.ca_file")),
		InsecureSkipVerify: form.Has("inspect.kubernetes.insecure_skip_verify"),
	}

	settings.AlertFilters = runtimecfg.AlertFilterSettings{
		Enabled:            form.Has("alert_filters.enabled"),
		ExcludedNamespaces: parseMultilineList(form.Get("alert_filters.excluded_namespaces")),
	}

	return settings, nil
}

func parseTestSendInput(form url.Values) testSendFormInput {
	return testSendFormInput{
		ReceiverName: strings.TrimSpace(form.Get("receiver_name")),
		Title:        strings.TrimSpace(form.Get("title")),
		Content:      strings.TrimSpace(form.Get("content")),
		Level:        strings.TrimSpace(form.Get("level")),
		Status:       strings.TrimSpace(form.Get("status")),
	}
}

func parseHistoryFilterInput(values url.Values) historyFilterInput {
	return historyFilterInput{
		StartDate: strings.TrimSpace(values.Get("start_date")),
		EndDate:   strings.TrimSpace(values.Get("end_date")),
		Status:    strings.ToLower(strings.TrimSpace(values.Get("status"))),
		Level:     strings.ToLower(strings.TrimSpace(values.Get("level"))),
		AlertName: strings.TrimSpace(values.Get("alert_name")),
		App:       strings.TrimSpace(values.Get("app")),
		Receiver:  strings.TrimSpace(values.Get("receiver")),
		Result:    strings.ToLower(strings.TrimSpace(values.Get("result"))),
	}
}

func parseReportFilterInput(values url.Values, cfg *config.Config) reportFilterInput {
	namespace := strings.TrimSpace(values.Get("namespace"))
	if namespace == "" && cfg != nil {
		namespace = strings.TrimSpace(cfg.Inspect.DefaultNamespace)
	}

	return reportFilterInput{
		Namespace: namespace,
		StartDate: strings.TrimSpace(values.Get("start_date")),
		EndDate:   strings.TrimSpace(values.Get("end_date")),
	}
}

func buildReportRequest(input reportFilterInput) inspection.GenerateRequest {
	return inspection.GenerateRequest{
		Namespace: strings.TrimSpace(input.Namespace),
		Start:     parseOptionalDate(input.StartDate, false),
		End:       parseOptionalDate(input.EndDate, true),
	}
}

func parseOptionalDate(raw string, exclusiveEnd bool) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}

	loc := time.FixedZone("CST", 8*60*60)
	parsed, err := time.ParseInLocation("2006-01-02", raw, loc)
	if err != nil {
		return time.Time{}
	}
	if exclusiveEnd {
		parsed = parsed.AddDate(0, 0, 1).Add(-time.Nanosecond)
	}

	return parsed.UTC()
}

func parseMultilineList(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == ',' || r == ';'
	})
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		result = append(result, part)
	}
	return result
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

func uniqueNormalizedStrings(values []string) []string {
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
	return result
}

func parsePositivePage(values url.Values, key string) int {
	raw := strings.TrimSpace(values.Get(key))
	if raw == "" {
		return 1
	}
	page, err := strconv.Atoi(raw)
	if err != nil || page <= 0 {
		return 1
	}
	return page
}

func parseOptionalInt(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return value
}

func normalizeTestSendInput(input testSendFormInput, settings runtimecfg.RuntimeSettings) testSendFormInput {
	if strings.TrimSpace(input.Title) == "" {
		input.Title = settings.TestMessageDefaults.Title
	}
	if strings.TrimSpace(input.Content) == "" {
		input.Content = settings.TestMessageDefaults.Content
	}
	if strings.TrimSpace(input.Level) == "" {
		input.Level = settings.TestMessageDefaults.Level
	}
	if strings.TrimSpace(input.Status) == "" {
		input.Status = settings.TestMessageDefaults.Status
	}

	return input
}

func buildFieldLabelFields(cfg *config.Config, settings runtimecfg.RuntimeSettings) []formTextFieldViewModel {
	defaults := runtimecfg.DefaultRuntimeSettings(cfg)
	keys := orderedStringKeys(defaults.FieldLabels, settings.FieldLabels)
	fields := make([]formTextFieldViewModel, 0, len(keys))

	for _, key := range keys {
		label := key
		if defaults.FieldLabels[key] != "" {
			label = fmt.Sprintf("%s (%s)", defaults.FieldLabels[key], key)
		}
		fields = append(fields, formTextFieldViewModel{
			Name:  "field_labels." + key,
			Label: label,
			Value: settings.FieldLabels[key],
		})
	}

	return fields
}

func buildSectionVisibilityFields(settings runtimecfg.RuntimeSettings) []checkboxFieldViewModel {
	fields := make([]checkboxFieldViewModel, 0, len(sectionFieldOrder))

	for _, key := range sectionFieldOrder {
		fields = append(fields, checkboxFieldViewModel{
			Name:    "section_visibility." + key,
			Label:   firstNonEmpty(sectionFieldLabels[key], key),
			Checked: settings.SectionEnabled(key),
		})
	}

	return fields
}

func buildColorOverrideFields(cfg *config.Config, settings runtimecfg.RuntimeSettings) []formTextFieldViewModel {
	defaults := runtimecfg.DefaultRuntimeSettings(cfg)
	keys := orderedColorKeys(defaults.ColorOverrides, settings.ColorOverrides)
	fields := make([]formTextFieldViewModel, 0, len(keys))

	for _, key := range keys {
		label := colorDisplayName(key)
		fields = append(fields, formTextFieldViewModel{
			Name:  "color_overrides." + key,
			Label: label,
			Value: settings.ColorOverrides[key],
		})
	}

	return fields
}

func buildLevelOptions(selected string) []selectOptionViewModel {
	selected = strings.ToLower(strings.TrimSpace(selected))
	options := []selectOptionViewModel{
		{Value: "critical", Label: "严重（critical）"},
		{Value: "warning", Label: "警告（warning）"},
		{Value: "info", Label: "提示（info）"},
	}

	return markSelectedOption(options, selected, "warning")
}

func buildStatusOptions(selected string) []selectOptionViewModel {
	selected = strings.ToLower(strings.TrimSpace(selected))
	options := []selectOptionViewModel{
		{Value: "firing", Label: "告警中（firing）"},
		{Value: "resolved", Label: "已恢复（resolved）"},
	}

	return markSelectedOption(options, selected, "firing")
}

func buildHistoryStatusOptions(selected string) []selectOptionViewModel {
	options := []selectOptionViewModel{
		{Value: "", Label: "全部状态"},
		{Value: "firing", Label: "告警中（firing）"},
		{Value: "resolved", Label: "已恢复（resolved）"},
	}

	return markSelectedOption(options, strings.ToLower(strings.TrimSpace(selected)), "")
}

func buildHistoryLevelOptions(selected string) []selectOptionViewModel {
	options := []selectOptionViewModel{
		{Value: "", Label: "全部级别"},
		{Value: "critical", Label: "严重（critical）"},
		{Value: "warning", Label: "警告（warning）"},
		{Value: "info", Label: "提示（info）"},
	}

	return markSelectedOption(options, strings.ToLower(strings.TrimSpace(selected)), "")
}

func buildHistoryResultOptions(selected string) []selectOptionViewModel {
	options := []selectOptionViewModel{
		{Value: "", Label: "全部结果"},
		{Value: "success", Label: "成功"},
		{Value: "failed", Label: "失败"},
	}

	return markSelectedOption(options, strings.ToLower(strings.TrimSpace(selected)), "")
}

func buildReceiverOptions(settings runtimecfg.RuntimeSettings, selected []string, enabledOnly bool) []receiverOptionViewModel {
	selectedSet := make(map[string]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[strings.ToLower(strings.TrimSpace(id))] = struct{}{}
	}
	receivers := append([]runtimecfg.NotificationReceiver(nil), settings.NotificationReceivers...)
	sort.SliceStable(receivers, func(left, right int) bool {
		if receivers[left].Default != receivers[right].Default {
			return receivers[left].Default
		}
		return receivers[left].Name < receivers[right].Name
	})
	options := make([]receiverOptionViewModel, 0, len(receivers))
	for _, receiver := range receivers {
		if enabledOnly && !receiver.Enabled {
			continue
		}
		_, isSelected := selectedSet[strings.ToLower(receiver.ID)]
		options = append(options, receiverOptionViewModel{
			ID:       receiver.ID,
			Name:     receiver.Name,
			Type:     receiver.Type,
			Target:   runtimeReceiverTarget(receiver),
			Enabled:  receiver.Enabled,
			Default:  receiver.Default,
			Selected: isSelected,
		})
	}

	if len(options) > 0 {
		hasSelected := false
		for _, option := range options {
			if option.Selected {
				hasSelected = true
				break
			}
		}
		if !hasSelected {
			options[0].Selected = true
		}
	}

	return options
}

func notificationReceiverSummary(settings runtimecfg.RuntimeSettings, receiverIDs []string) string {
	if len(receiverIDs) == 0 {
		receiverIDs = settings.DefaultNotificationReceiverIDs()
	}
	names := make([]string, 0, len(receiverIDs))
	for _, id := range receiverIDs {
		if receiver, ok := settings.FindNotificationReceiver(id); ok {
			names = append(names, receiver.Name)
		}
	}
	if len(names) == 0 {
		return "未配置接收器"
	}
	return strings.Join(names, "、")
}

func newRuntimeProfile(settings runtimecfg.RuntimeSettings) runtimecfg.RuntimeProfile {
	defaultTitleTemplate, defaultBodyTemplate := runtimecfg.DefaultMessageTemplates()
	titleTemplate := firstNonEmpty(strings.TrimSpace(settings.MessageTitleTemplate), defaultTitleTemplate)
	bodyTemplate := firstNonEmpty(strings.TrimSpace(settings.MessageBodyTemplate), defaultBodyTemplate)

	return runtimecfg.RuntimeProfile{
		Enabled:              true,
		MessageTitleTemplate: titleTemplate,
		MessageBodyTemplate:  bodyTemplate,
		ShowAlertButton:      settings.ShowAlertButton,
		AlertLink:            settings.AlertLink,
		ColorOverrides:       cloneAPIStringMap(settings.ColorOverrides),
		ReceiverIDs:          settings.DefaultNotificationReceiverIDs(),
	}
}

func markSelectedOption(options []selectOptionViewModel, selected, fallback string) []selectOptionViewModel {
	target := firstNonEmpty(selected, fallback)
	found := false
	for idx := range options {
		options[idx].Selected = options[idx].Value == target
		if options[idx].Selected {
			found = true
		}
	}
	if !found && len(options) > 0 {
		options[0].Selected = true
	}

	return options
}

func orderedStringKeys(base, extra map[string]string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	keys := make([]string, 0, len(base)+len(extra))

	for key := range base {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key := range extra {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}

	sort.Strings(keys)
	return keys
}

func orderedSectionKeys(base map[string]bool) []string {
	seen := make(map[string]struct{}, len(sectionFieldOrder)+len(base))
	keys := make([]string, 0, len(sectionFieldOrder)+len(base))

	for _, key := range sectionFieldOrder {
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key := range base {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}

	return keys
}

func orderedColorKeys(base, extra map[string]string) []string {
	seen := make(map[string]struct{}, len(colorFieldOrder)+len(base)+len(extra))
	keys := make([]string, 0, len(colorFieldOrder)+len(base)+len(extra))

	for _, key := range colorFieldOrder {
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key := range base {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key := range extra {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}

	return keys
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

func colorDisplayName(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "critical":
		return "严重（critical）"
	case "warning":
		return "警告（warning）"
	case "info":
		return "提示（info）"
	case "resolved":
		return "恢复（resolved）"
	case "default":
		return "默认（default）"
	default:
		return key
	}
}

func buildTemplateVariableExamples() []templateVariableExampleViewModel {
	return []templateVariableExampleViewModel{
		{Category: "variable", Expression: "{{ webhook.status }}", Description: "Alertmanager 分组后的整体状态"},
		{Category: "variable", Expression: "{{ webhook.receiver }}", Description: "Alertmanager 命中的接收器名称"},
		{Category: "variable", Expression: "{{ webhook.groupLabels.alertname }}", Description: "当前分组的告警规则名"},
		{Category: "variable", Expression: "{{ webhook.groupLabels.app }}", Description: "当前分组的应用名"},
		{Category: "variable", Expression: "{{ webhook.commonLabels.namespace }}", Description: "所有告警共有的命名空间"},
		{Category: "variable", Expression: "{{ webhook.commonLabels.app }}", Description: "所有告警共有的应用名"},
		{Category: "variable", Expression: "{{ webhook.commonAnnotations.summary }}", Description: "所有告警共有的摘要"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.labels.instance }}", Description: "第一条告警的实例地址"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.labels.pod }}", Description: "第一条告警的 Pod 名称"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.annotations.summary }}", Description: "第一条告警的摘要"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.annotations.description }}", Description: "第一条告警的详细说明"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.generatorURL }}", Description: "第一条告警的指标定位链接"},
		{Category: "variable", Expression: "{{ webhook.alerts.0.fingerprint }}", Description: "第一条告警的唯一指纹"},
		{Category: "variable", Expression: "{{ webhook.commonLabels[\"app.kubernetes.io/name\"] }}", Description: "读取名称中包含点或斜杠的标签"},
		{Category: "control", Expression: "{% for alert in webhook.alerts %} ... {% endfor %}", Description: "遍历全部告警；循环内通过 alert 访问当前告警"},
		{Category: "control", Expression: "{% if webhook.commonLabels.app %} ... {% else %} ... {% endif %}", Description: "根据字段是否存在选择显示内容"},
		{Category: "control", Expression: "{{ alert.annotations.summary }}", Description: "循环内访问当前告警；webhook 公共字段仍可同时使用"},
		{Category: "legacy", Expression: "${...} / ${for ...}${end}", Description: "旧版语法已停用，请统一使用 Jinja2 风格写法"},
	}
}

func buildReportExportHref(values url.Values, format string) string {
	cloned := cloneURLValues(values)
	cloned.Set("format", format)
	encoded := cloned.Encode()
	if encoded == "" {
		return "/ui/report/export"
	}
	return "/ui/report/export?" + encoded
}

func buildPageHref(values url.Values, key string, page int) string {
	cloned := cloneURLValues(values)
	if page <= 1 {
		cloned.Del(key)
	} else {
		cloned.Set(key, strconv.Itoa(page))
	}
	encoded := cloned.Encode()
	if encoded == "" {
		return "/ui/history"
	}
	return "/ui/history?" + encoded
}

func cloneURLValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, list := range values {
		copied := make([]string, len(list))
		copy(copied, list)
		cloned[key] = copied
	}
	return cloned
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func hasFormKeyPrefix(values url.Values, prefix string) bool {
	for key := range values {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func displayProviderText(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "feishu":
		return "飞书"
	case "email":
		return "邮件"
	default:
		return firstNonEmpty(provider, "-")
	}
}

func displayStatusText(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "firing":
		return "告警中"
	case "resolved":
		return "已恢复"
	case "success":
		return "成功"
	case "failed":
		return "失败"
	default:
		return firstNonEmpty(status, "-")
	}
}

func displayLevelText(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return "严重"
	case "warning":
		return "警告"
	case "info":
		return "提示"
	default:
		return firstNonEmpty(level, "-")
	}
}

func displayResultText(success bool) string {
	if success {
		return "成功"
	}
	return "失败"
}

func displaySourceText(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "alertmanager":
		return "Alertmanager"
	case "web_console_test":
		return "Web 控制台测试"
	default:
		return firstNonEmpty(source, "-")
	}
}
