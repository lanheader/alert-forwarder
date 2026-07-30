package renderer

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"sync"

	model "alert-forwarder/internal/apps/forwarding"
	"alert-forwarder/internal/runtimecfg"
	embeddedtemplates "alert-forwarder/templates"
)

var (
	emailTemplateOnce sync.Once
	emailTemplate     *template.Template
	emailTemplateErr  error
)

type emailTemplateData struct {
	renderContent
}

func RenderEmailSubject(settings runtimecfg.RuntimeSettings, n model.Notification) (string, error) {
	content, err := buildRenderContent(n, settings)
	if err != nil {
		return "", err
	}
	return content.Title, nil
}

func RenderEmailHTML(settings runtimecfg.RuntimeSettings, n model.Notification) (string, error) {
	if len(settings.FieldLabels) == 0 {
		return "", errors.New("runtime settings are required")
	}

	tmpl, err := loadEmailTemplate()
	if err != nil {
		return "", err
	}

	content, err := buildRenderContent(n, settings)
	if err != nil {
		return "", err
	}

	data := emailTemplateData{
		renderContent: content,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render email template: %w", err)
	}

	return buf.String(), nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func loadEmailTemplate() (*template.Template, error) {
	emailTemplateOnce.Do(func() {
		emailTemplate, emailTemplateErr = template.ParseFS(embeddedtemplates.FS, embeddedtemplates.EmailHTMLTemplate)
	})

	return emailTemplate, emailTemplateErr
}
