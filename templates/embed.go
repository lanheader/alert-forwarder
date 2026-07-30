package templates

import "embed"

const EmailHTMLTemplate = "email.html.tmpl"

//go:embed email.html.tmpl
var FS embed.FS
