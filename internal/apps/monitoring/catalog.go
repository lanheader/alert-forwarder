package monitoring

import "strings"

// DefaultApplicationCatalog 返回平台预置的标准应用目录。
// 这些模板优先覆盖常见的高频配置项；更复杂的拓扑仍然可以直接编辑 YAML。
func DefaultApplicationCatalog() map[string]ApplicationSpec {
	return map[string]ApplicationSpec{
		"nacos": standardMiddlewareApplication(
			"nacos", "Nacos", "配置中心",
			"标准化 Nacos 起步模板，适合按数据库、镜像、副本和访问方式快速落地；更复杂的集群参数可继续编辑 YAML。",
			nacosParameters(), nacosManifest(), nil,
		),
		"apollo": standardMiddlewareApplication(
			"apollo", "Apollo", "配置中心",
			"内置 ConfigService、AdminService 和 Portal 的标准化模板，适合抽象数据库与 Meta 地址等常改项。",
			apolloParameters(), apolloManifest(), nil,
		),
		"redis": standardMiddlewareApplication(
			"redis", "Redis", "缓存中间件",
			"Redis 单实例标准模板，优先抽象镜像、密码、持久化容量和存储类。",
			redisParameters(), redisManifest(), nil,
		),
		"rabbitmq": standardMiddlewareApplication(
			"rabbitmq", "RabbitMQ", "消息中间件",
			"RabbitMQ 管理版标准模板，抽象账号、密码、存储和 Service 类型。",
			rabbitmqParameters(), rabbitmqManifest(), nil,
		),
		"zookeeper": standardMiddlewareApplication(
			"zookeeper", "ZooKeeper", "协调中间件",
			"ZooKeeper 标准起步模板，默认单节点，支持按镜像、容量和访问方式扩展。",
			zookeeperParameters(), zookeeperManifest(), nil,
		),
		"zkui": standardMiddlewareApplication(
			"zkui", "zkui", "中间件管理",
			"ZooKeeper 可视化管理页面，默认连接同命名空间中的 ZooKeeper 服务。",
			zkuiParameters(), zkuiManifest(), []string{"zookeeper"},
		),
		"storm": standardMiddlewareApplication(
			"storm", "Storm 集群", "计算中间件",
			"包含 Nimbus、Supervisor 和 UI 的标准 Storm 模板，适合先标准化副本和 ZooKeeper 地址。",
			stormParameters(), stormManifest(), []string{"zookeeper"},
		),
		"xxljob": standardMiddlewareApplication(
			"xxljob", "XXL-JOB", "任务调度",
			"XXL-JOB Admin 标准模板，抽象数据库地址、用户名、密码、镜像和 Service 暴露方式。",
			xxljobParameters(), xxljobManifest(), nil,
		),
		"vsftpd": standardMiddlewareApplication(
			"vsftpd", "vsftpd", "文件传输",
			"FTP 文件服务标准模板，抽象账号、口令、外网地址、被动端口范围和持久化卷。",
			vsftpdParameters(), vsftpdManifest(), nil,
		),
		"nginx": standardMiddlewareApplication(
			"nginx", "Nginx", "网关代理",
			"Nginx 标准模板，默认内置一份可运行的 ConfigMap，适合统一镜像、副本和 Service 类型。",
			nginxParameters(), nginxManifest(), nil,
		),
	}
}

func standardApplication(key, name, category, description string, parameters []ApplicationParameter, manifest string, dependencies []string) ApplicationSpec {
	return ApplicationSpec{
		Key:          key,
		Name:         name,
		Category:     category,
		Description:  description,
		BuiltIn:      true,
		Dependencies: append([]string(nil), dependencies...),
		Enabled:      false,
		Manifest:     normalizeYAML(manifest),
		Parameters:   append([]ApplicationParameter(nil), parameters...),
		Values:       parameterDefaults(parameters),
	}
}

type middlewareMonitoringHints struct {
	Scrape      string
	MetricsMode string
	MetricsJob  string
	MetricsPath string
	MetricsPort string
}

func standardMiddlewareApplication(key, name, category, description string, parameters []ApplicationParameter, manifest string, dependencies []string) ApplicationSpec {
	return standardApplication(key, name, category, description, parameters, finalizeStandardMiddlewareManifest(key, decorateStandardMiddlewareManifest(key, manifest)), dependencies)
}

func decorateStandardMiddlewareManifest(app, manifest string) string {
	hints := middlewareMonitoringHintsFor(app)
	for _, indent := range []string{"    ", "        "} {
		old := indent + "app.kubernetes.io/managed-by: alert-forwarder\n" +
			indent + "alert-forwarder.e6yun.com/application: " + app
		new := old + "\n" +
			indent + "app.kubernetes.io/part-of: middleware\n" +
			indent + "alert-forwarder.e6yun.com/category: middleware\n" +
			indent + "alert-forwarder.e6yun.com/environment: \"{{APP_PARAM:environment_key}}\"\n" +
			indent + "alert-forwarder.e6yun.com/namespace: \"{{APP_PARAM:namespace}}\"\n" +
			indent + "alert-forwarder.e6yun.com/route-scope: \"{{APP_PARAM:route_scope}}\"\n" +
			indent + "monitoring.e6yun.com/workload-type: middleware\n" +
			indent + "monitoring.e6yun.com/middleware-type: " + app + "\n" +
			indent + "monitoring.e6yun.com/scrape: \"" + hints.Scrape + "\"\n" +
			indent + "monitoring.e6yun.com/metrics-mode: " + hints.MetricsMode + "\n" +
			indent + "monitoring.e6yun.com/metrics-job: " + hints.MetricsJob + "\n" +
			indent + "monitoring.e6yun.com/metrics-port-name: " + hints.MetricsPort
		manifest = strings.ReplaceAll(manifest, old, new)
	}
	return manifest
}

func middlewareMonitoringHintsFor(app string) middlewareMonitoringHints {
	switch strings.TrimSpace(app) {
	case "rabbitmq":
		return middlewareMonitoringHints{
			Scrape:      "true",
			MetricsMode: "prometheus",
			MetricsJob:  "rabbitmq",
			MetricsPath: "/metrics",
			MetricsPort: "metrics",
		}
	case "redis":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "external-exporter",
			MetricsJob:  "redis",
			MetricsPath: "",
			MetricsPort: "",
		}
	case "zookeeper":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "external-exporter",
			MetricsJob:  "zookeeper",
			MetricsPath: "",
			MetricsPort: "",
		}
	case "nginx":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "nginx-exporter",
			MetricsJob:  "nginx",
			MetricsPath: "",
			MetricsPort: "",
		}
	case "apollo":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "spring-boot-manual",
			MetricsJob:  "spring-boot-middlewares",
			MetricsPath: "/metrics",
			MetricsPort: "portal",
		}
	case "nacos":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "spring-boot-manual",
			MetricsJob:  "spring-boot-middlewares",
			MetricsPath: "/nacos/actuator/health",
			MetricsPort: "http",
		}
	case "xxljob":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "spring-boot-manual",
			MetricsJob:  "spring-boot-middlewares",
			MetricsPath: "/xxl-job-admin/",
			MetricsPort: "http",
		}
	case "zkui":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "http-ui",
			MetricsJob:  "zkui",
			MetricsPath: "",
			MetricsPort: "",
		}
	case "storm":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "external-exporter",
			MetricsJob:  "storm",
			MetricsPath: "",
			MetricsPort: "",
		}
	case "vsftpd":
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "none",
			MetricsJob:  "vsftpd",
			MetricsPath: "",
			MetricsPort: "",
		}
	default:
		return middlewareMonitoringHints{
			Scrape:      "false",
			MetricsMode: "unknown",
			MetricsJob:  app,
			MetricsPath: "",
			MetricsPort: "",
		}
	}
}

func finalizeStandardMiddlewareManifest(app, manifest string) string {
	switch strings.TrimSpace(app) {
	case "apollo":
		manifest = strings.ReplaceAll(manifest, "\n    - name: config\n      port: 8080\n      targetPort: 8080", "\n    - name: config-internal\n      port: 8080\n      targetPort: 8080")
		manifest = strings.ReplaceAll(manifest, "\n    - name: admin\n      port: 8090\n      targetPort: 8090", "\n    - name: admin-internal\n      port: 8090\n      targetPort: 8090")
	case "rabbitmq":
		manifest = markHeadlessServiceNotScraped(manifest, "rabbitmq-headless")
	case "redis":
		manifest = markHeadlessServiceNotScraped(manifest, "redis-headless")
	case "zookeeper":
		manifest = markHeadlessServiceNotScraped(manifest, "zookeeper-headless")
	case "nacos":
		manifest = markHeadlessServiceNotScraped(manifest, "nacos-headless")
	case "storm":
		manifest = markHeadlessServiceNotScraped(manifest, "storm-nimbus-headless")
	}
	manifest = addMetricsPathAnnotation(manifest, app)
	return manifest
}

func markHeadlessServiceNotScraped(manifest, serviceName string) string {
	needle := "kind: Service\nmetadata:\n  name: " + serviceName + "\n"
	index := strings.Index(manifest, needle)
	if index < 0 {
		return manifest
	}
	tail := manifest[index:]
	next := strings.Index(tail[len(needle):], "\n---\n")
	end := len(manifest)
	if next >= 0 {
		end = index + len(needle) + next + 1
	}
	block := manifest[index:end]
	block = strings.ReplaceAll(block, "monitoring.e6yun.com/scrape: \"true\"", "monitoring.e6yun.com/scrape: \"false\"")
	return manifest[:index] + block + manifest[end:]
}

func addMetricsPathAnnotation(manifest, app string) string {
	hints := middlewareMonitoringHintsFor(app)
	if strings.TrimSpace(hints.MetricsPath) == "" {
		return manifest
	}
	serviceNames := []string{app}
	for _, serviceName := range serviceNames {
		needle := "kind: Service\nmetadata:\n  name: " + serviceName + "\n  labels:\n"
		replacement := "kind: Service\nmetadata:\n  name: " + serviceName + "\n  annotations:\n    monitoring.e6yun.com/metrics-path: " + hints.MetricsPath + "\n  labels:\n"
		manifest = strings.Replace(manifest, needle, replacement, 1)
	}
	return manifest
}

func parameter(key, label, kind, description string, required bool) ApplicationParameter {
	return ApplicationParameter{Key: key, Label: label, Type: kind, Description: description, Required: required}
}

func parameterWithDefault(key, label, kind, description, defaultValue string, required bool) ApplicationParameter {
	item := parameter(key, label, kind, description, required)
	item.Default = defaultValue
	return item
}

func parameterDefaults(parameters []ApplicationParameter) map[string]string {
	values := make(map[string]string, len(parameters))
	for _, item := range parameters {
		if item.Key != "" && item.Default != "" {
			values[item.Key] = item.Default
		}
	}
	return values
}

func imageParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("image", "镜像", "text", description, defaultValue, true)
}

func replicaParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("replicas", "副本数", "number", description, defaultValue, true)
}

func serviceTypeParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("service_type", "Service 类型", "text", description, defaultValue, true)
}

func storageSizeParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("storage_size", "数据卷容量", "text", description, defaultValue, true)
}

func storageClassParameter() ApplicationParameter {
	return parameterWithDefault("storage_class", "StorageClass", "text", "留空时使用集群默认 StorageClass。", "", false)
}

func dbHostParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("db_host", "数据库地址", "text", description, defaultValue, true)
}

func dbPortParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("db_port", "数据库端口", "text", description, defaultValue, true)
}

func dbUserParameter(description, defaultValue string) ApplicationParameter {
	return parameterWithDefault("db_user", "数据库用户", "text", description, defaultValue, true)
}

func dbPasswordParameter(description string) ApplicationParameter {
	return parameter("db_password", "数据库密码", "password", description, true)
}
