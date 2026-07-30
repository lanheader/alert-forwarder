package console

import (
	"io/fs"
	"net/http"

	embeddedtemplates "alert-forwarder/templates"
)

func assetHandler() http.Handler {
	subFS, err := fs.Sub(embeddedtemplates.FS, "web/assets")
	if err != nil {
		return http.NotFoundHandler()
	}

	return http.FileServer(http.FS(subFS))
}
