package monitoring

import _ "embed"

//go:embed manifests/zookeeper.yaml
var zookeeperManifestYAML string

//go:embed manifests/zkui.yaml
var zkuiManifestYAML string

func zookeeperManifest() string {
	return zookeeperManifestYAML
}

func zkuiManifest() string {
	return zkuiManifestYAML
}
