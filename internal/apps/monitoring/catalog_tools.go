package monitoring

import (
	_ "embed"
	"strings"
)

//go:embed manifests/xxljob.yaml
var xxljobManifestYAML string

//go:embed manifests/vsftpd.yaml
var vsftpdManifestYAML string

//go:embed manifests/nginx.yaml
var nginxManifestYAML string

func xxljobManifest() string {
	return xxljobManifestYAML
}

func vsftpdManifest() string {
	return vsftpdManifestYAML
}

func nginxManifest() string {
	return nginxManifestYAML
}

func applyApplicationValueDefaults(application ApplicationSpec) ApplicationSpec {
	defaults := parameterDefaults(application.Parameters)
	if application.Values == nil {
		application.Values = map[string]string{}
	}
	for key, value := range defaults {
		if _, ok := application.Values[key]; !ok {
			application.Values[key] = value
		}
	}
	application.Values["storage_class_block"] = storageClassBlock(application.Values["storage_class"])
	return application
}

func defaultNginxConfigText() string {
	return `server {
  listen 80;
  server_name _;
  location / {
    root /usr/share/nginx/html;
    index index.html index.htm;
  }
}`
}

func storageClassBlock(storageClass string) string {
	storageClass = strings.TrimSpace(storageClass)
	if storageClass == "" {
		return ""
	}
	return "storageClassName: " + storageClass
}
