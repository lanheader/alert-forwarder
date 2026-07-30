package templates

import "embed"

const EmailHTMLTemplate = "email.html.tmpl"
const WebTemplateGlob = "web/*.html.tmpl"
const WebAssetsGlob = "web/assets/*"

//go:embed email.html.tmpl web/*.html.tmpl web/assets/*
var FS embed.FS
