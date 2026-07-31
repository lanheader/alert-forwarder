package monitoring

import _ "embed"

//go:embed manifests/nacos.yaml
var nacosManifestYAML string

//go:embed manifests/apollo.yaml
var apolloManifestYAML string

func nacosManifest() string {
	return nacosManifestYAML
}

func apolloManifest() string {
	return apolloManifestYAML
}
