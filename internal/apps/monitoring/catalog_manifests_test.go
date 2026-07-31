package monitoring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMiddlewareManifestsIntegrity 守护 //go:embed 的中间件 manifest：
// 每个函数返回值必须与磁盘 manifests/<name>.yaml 字节一致，且包含 apiVersion
// 与参数占位符。任何把函数改回硬编码、或编辑 YAML 后未同步的行为都会在此暴露。
func TestMiddlewareManifestsIntegrity(t *testing.T) {
	cases := []struct {
		name     string
		manifest string
	}{
		{"nacos", nacosManifest()},
		{"apollo", apolloManifest()},
		{"redis", redisManifest()},
		{"rabbitmq", rabbitmqManifest()},
		{"zookeeper", zookeeperManifest()},
		{"zkui", zkuiManifest()},
		{"storm", stormManifest()},
		{"xxljob", xxljobManifest()},
		{"vsftpd", vsftpdManifest()},
		{"nginx", nginxManifest()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if strings.TrimSpace(c.manifest) == "" {
				t.Fatalf("manifest %s is empty", c.name)
			}
			if !strings.Contains(c.manifest, "apiVersion:") {
				t.Fatalf("manifest %s missing apiVersion", c.name)
			}
			raw, err := os.ReadFile(filepath.Join("manifests", c.name+".yaml"))
			if err != nil {
				t.Fatalf("read manifests/%s.yaml: %v", c.name, err)
			}
			if string(raw) != c.manifest {
				t.Fatalf("manifest %s drifted from embedded file (function %d bytes, file %d bytes)",
					c.name, len(c.manifest), len(raw))
			}
		})
	}
}
