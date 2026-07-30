package renderer

import (
	"errors"
	"fmt"
	"strings"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/runtimecfg"
)

func RenderFeishuCard(settings runtimecfg.RuntimeSettings, n model.Notification) (map[string]any, error) {
	if len(settings.FieldLabels) == 0 {
		return nil, errors.New("runtime settings are required")
	}

	content, err := buildRenderContent(n, settings)
	if err != nil {
		return nil, err
	}
	elements := buildFeishuElements(content)

	return map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"header": map[string]any{
				"template": content.Color,
				"title": map[string]any{
					"tag":     "plain_text",
					"content": content.Title,
				},
			},
			"elements": elements,
		},
	}, nil
}

func buildFeishuElements(content renderContent) []map[string]any {
	if content.HasCustomBody {
		elements := feishuTemplateElements(content.CustomBody)
		if content.HasAlertButton {
			elements = append(elements, map[string]any{
				"tag": "action",
				"actions": []map[string]any{
					{
						"tag": "button",
						"text": map[string]any{
							"tag":     "plain_text",
							"content": "查看告警",
						},
						"type": "primary",
						"url":  content.GeneratorURL,
					},
				},
			})
		}
		return elements
	}

	overviewLines := []string{
		fmt.Sprintf("**当前结论：** %s", content.Summary),
		fmt.Sprintf("**%s：** %s", levelHeading(content.fieldLabel("level")), content.Level),
		fmt.Sprintf("**%s：** %s", statusHeading(content.fieldLabel("status")), content.Status),
		fmt.Sprintf("**影响实例：** %d 个", content.AlertCount),
	}
	if content.HasInstanceSummary {
		overviewLines = append(overviewLines, fmt.Sprintf("**实例概况：** %s", content.InstanceSummary))
	}
	if content.HasContextSummary {
		overviewLines = append(overviewLines, fmt.Sprintf("**%s：** %s", content.fieldLabel("context_fields"), content.ContextSummary))
	}

	elements := []map[string]any{feishuMarkdownElement(strings.Join(overviewLines, "\n"))}

	if content.HasDescription {
		elements = append(elements, feishuMarkdownElement("**"+content.fieldLabel("description")+"：** "+content.Description))
	}

	if content.HasStartsAt || content.HasEndsAt {
		timingLines := make([]string, 0, 2)
		if content.HasStartsAt {
			timingLines = append(timingLines, "**首次触发时间：** "+content.StartsAt)
		}
		if content.HasEndsAt {
			timingLines = append(timingLines, "**最近恢复时间：** "+content.EndsAt)
		}
		elements = append(elements, feishuMarkdownElement(strings.Join(timingLines, "\n")))
	}

	if content.HasCommonLabels {
		elements = append(elements, feishuMarkdownElement("**"+content.fieldLabel("common_labels")+"：**\n"+renderMarkdownFields(content.CommonLabels)))
	}

	if content.HasAlertDetails {
		lines := []string{"**" + content.fieldLabel("alert_details") + "：**"}
		appendAlertGroupLines(&lines, "告警中实例", content.FiringAlerts, content)
		appendAlertGroupLines(&lines, "已恢复实例", content.ResolvedAlerts, content)
		appendAlertGroupLines(&lines, "其他状态实例", content.OtherAlerts, content)
		elements = append(elements, feishuMarkdownElement(strings.Join(lines, "\n")))
	}

	if content.HasGeneratorURL {
		elements = append(elements, feishuMarkdownElement("**"+content.fieldLabel("generator_url")+"：** "+content.GeneratorURL))
		if content.HasAlertButton {
			elements = append(elements, map[string]any{
				"tag": "action",
				"actions": []map[string]any{
					{
						"tag": "button",
						"text": map[string]any{
							"tag":     "plain_text",
							"content": "查看告警",
						},
						"type": "primary",
						"url":  content.GeneratorURL,
					},
				},
			})
		}
	}

	return elements
}

func appendAlertGroupLines(lines *[]string, heading string, alerts []renderAlertDetail, content renderContent) {
	if len(alerts) == 0 {
		return
	}

	*lines = append(*lines, fmt.Sprintf("**%s（%d）**", heading, len(alerts)))
	for idx, alert := range alerts {
		title := alert.Summary
		if alert.HasInstance {
			title = alert.Instance
		}
		if alert.HasPod {
			title += fmt.Sprintf("（%s %s）", content.fieldLabel("pod"), alert.Pod)
		}

		line := fmt.Sprintf("%d. **%s**", idx+1, title)
		if alert.HasInstance && strings.TrimSpace(alert.Summary) != "" && strings.TrimSpace(alert.Summary) != strings.TrimSpace(alert.Instance) {
			line += fmt.Sprintf("\n   - 摘要：%s", alert.Summary)
		}
		if alert.HasStartsAt {
			line += fmt.Sprintf("\n   - 开始时间：%s", alert.StartsAt)
		}
		if alert.HasEndsAt {
			line += fmt.Sprintf("\n   - 恢复时间：%s", alert.EndsAt)
		}
		if alert.HasDescription {
			line += fmt.Sprintf("\n   - %s：%s", content.fieldLabel("description"), alert.Description)
		}
		if alert.HasLabelSummary {
			line += fmt.Sprintf("\n   - %s：%s", content.fieldLabel("labels"), alert.LabelSummary)
		}
		*lines = append(*lines, line)
	}
}

func feishuMarkdownElement(content string) map[string]any {
	return map[string]any{
		"tag": "div",
		"text": map[string]any{
			"tag":     "lark_md",
			"content": content,
		},
	}
}

func feishuTemplateMarkdownElement(content string) map[string]any {
	return map[string]any{
		"tag":     "markdown",
		"content": normalizeFeishuMarkdown(content),
	}
}

func feishuTemplateElements(content string) []map[string]any {
	lines := strings.Split(content, "\n")
	elements := make([]map[string]any, 0, 3)
	chunk := make([]string, 0, len(lines))
	inFence := false

	flushChunk := func() {
		markdown := strings.TrimSpace(strings.Join(chunk, "\n"))
		chunk = chunk[:0]
		if markdown != "" {
			elements = append(elements, feishuTemplateMarkdownElement(markdown))
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			chunk = append(chunk, line)
			continue
		}
		if !inFence && (trimmed == "---" || trimmed == "***" || trimmed == "___") {
			flushChunk()
			if len(elements) > 0 && elements[len(elements)-1]["tag"] != "hr" {
				elements = append(elements, map[string]any{"tag": "hr"})
			}
			continue
		}
		chunk = append(chunk, line)
	}
	flushChunk()

	if len(elements) > 0 && elements[len(elements)-1]["tag"] == "hr" {
		elements = elements[:len(elements)-1]
	}
	return elements
}

func normalizeFeishuMarkdown(content string) string {
	lines := strings.Split(content, "\n")
	inFence := false
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		heading, ok := feishuMarkdownHeading(line)
		if ok {
			// Feishu card Markdown does not render ATX headings. Bold text keeps
			// template headings readable without exposing the leading # marker.
			lines[index] = "**" + heading + "**"
		}
	}

	return strings.Join(lines, "\n")
}

func feishuMarkdownHeading(line string) (string, bool) {
	line = strings.TrimSuffix(line, "\r")
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return "", false
	}

	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level == len(trimmed) || (trimmed[level] != ' ' && trimmed[level] != '\t') {
		return "", false
	}

	heading := strings.TrimSpace(trimmed[level:])
	if heading == "" {
		return "", false
	}
	closingStart := len(heading)
	for closingStart > 0 && heading[closingStart-1] == '#' {
		closingStart--
	}
	if closingStart > 0 && closingStart < len(heading) && (heading[closingStart-1] == ' ' || heading[closingStart-1] == '\t') {
		withoutClosing := strings.TrimSpace(heading[:closingStart])
		if withoutClosing != "" {
			heading = withoutClosing
		}
	}
	return heading, true
}

func renderMarkdownFields(fields []renderLabel) string {
	lines := make([]string, 0, len(fields))
	for _, field := range fields {
		lines = append(lines, fmt.Sprintf("- %s：%s", field.DisplayKey, field.Value))
	}

	return strings.Join(lines, "\n")
}

func statusHeading(label string) string {
	label = strings.TrimSpace(label)
	if label == "" || label == "状态" {
		return "当前状态"
	}
	return label
}

func levelHeading(label string) string {
	label = strings.TrimSpace(label)
	if label == "" || label == "级别" {
		return "告警级别"
	}
	return label
}
