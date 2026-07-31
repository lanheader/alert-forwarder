package monitoring

import _ "embed"

//go:embed manifests/storm.yaml
var stormManifestYAML string

func stormManifest() string {
	return stormManifestYAML
}
