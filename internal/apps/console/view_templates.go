package console

import (
	"fmt"
	"html/template"
	"net/http"

	embeddedtemplates "alert-forwarder/templates"
)

const (
	loginTemplateName           = "login"
	historyTemplateName         = "history"
	historyDetailTemplateName   = "history_detail"
	reportTemplateName          = "report"
	settingsTemplateName        = "settings"
	templateListTemplateName    = "template_list"
	templateDefaultTemplateName = "template_default"
	templateProfileTemplateName = "template_profile"
	testSendTemplateName        = "test_send"
)

type templateRenderer struct {
	pages map[string]*template.Template
}

func newTemplateRenderer() *templateRenderer {
	pages := map[string]string{
		loginTemplateName:           "web/login.html.tmpl",
		historyTemplateName:         "web/history.html.tmpl",
		historyDetailTemplateName:   "web/history_detail.html.tmpl",
		reportTemplateName:          "web/report.html.tmpl",
		settingsTemplateName:        "web/settings.html.tmpl",
		templateListTemplateName:    "web/template_list.html.tmpl",
		templateDefaultTemplateName: "web/template.html.tmpl",
		templateProfileTemplateName: "web/template_profile.html.tmpl",
		testSendTemplateName:        "web/test_send.html.tmpl",
	}

	renderer := &templateRenderer{
		pages: make(map[string]*template.Template, len(pages)),
	}

	for name, file := range pages {
		renderer.pages[name] = template.Must(template.ParseFS(embeddedtemplates.FS, file))
	}

	return renderer
}

func (r *templateRenderer) render(w http.ResponseWriter, name string, data any) error {
	return r.renderStatus(w, name, http.StatusOK, data)
}

func (r *templateRenderer) renderStatus(w http.ResponseWriter, name string, statusCode int, data any) error {
	tmpl, ok := r.pages[name]
	if !ok {
		return fmt.Errorf("unknown template %q", name)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}
	return tmpl.Execute(w, data)
}
