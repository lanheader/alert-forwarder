package monitoring

import _ "embed"

//go:embed manifests/redis.yaml
var redisManifestYAML string

//go:embed manifests/rabbitmq.yaml
var rabbitmqManifestYAML string

func redisManifest() string {
	return redisManifestYAML
}

func rabbitmqManifest() string {
	return rabbitmqManifestYAML
}
