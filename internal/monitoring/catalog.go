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

func nacosParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("Nacos 镜像，建议使用明确 tag。", "nacos:v2.2.3"),
		replicaParameter("标准模板默认使用 3 节点集群，单机部署可改为 1。", "3"),
		serviceTypeParameter("ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP"),
		dbHostParameter("Nacos 配置数据库主机名或地址。", "mysql"),
		dbPortParameter("数据库端口。", "3306"),
		parameterWithDefault("db_name", "数据库名称", "text", "Nacos 配置库名称。", "nacos", true),
		dbUserParameter("数据库登录用户名。", "nacos"),
		dbPasswordParameter("数据库登录密码。"),
		parameterWithDefault("db_param", "数据库连接参数", "text", "JDBC 参数，例如字符集、超时和 SSL 选项。", "characterEncoding=utf8&connectTimeout=1000&socketTimeout=3000&autoReconnect=true&useSSL=false", true),
		parameterWithDefault("auth_enable", "鉴权开关", "text", "true 或 false。", "false", true),
		parameterWithDefault("auth_identity_key", "鉴权 Identity Key", "text", "Nacos 鉴权 identity key。", "nacos", true),
		parameterWithDefault("auth_identity_value", "鉴权 Identity Value", "text", "Nacos 鉴权 identity value。", "nacos", true),
		parameterWithDefault("auth_token", "鉴权 Token", "text", "Nacos 鉴权 token。", "YkFdyixnNhUZOp6pWw902QjBnqJH3HAmCJTAwYQgzu4=", true),
		parameterWithDefault("mode", "运行模式", "text", "standalone 或 cluster。", "cluster", true),
	}
}

func apolloParameters() []ApplicationParameter {
	return []ApplicationParameter{
		parameterWithDefault("admin_image", "AdminService 镜像", "text", "Apollo AdminService 镜像。", "docker.e6gpshk.com:8443/e6yun-common/apollo-adminservice:1.5.2", true),
		parameterWithDefault("config_image", "ConfigService 镜像", "text", "Apollo ConfigService 镜像。", "docker.e6gpshk.com:8443/e6yun-common/apollo-configservice:1.5.2", true),
		parameterWithDefault("portal_image", "Portal 镜像", "text", "Apollo Portal 镜像。", "docker.e6gpshk.com:8443/e6yun-common/apollo-portal:1.5.2", true),
		replicaParameter("Config/Admin/Portal 统一副本数。", "1"),
		serviceTypeParameter("Portal 服务暴露类型。", "NodePort"),
		dbHostParameter("Apollo 数据库主机名或地址。", "mysql"),
		dbPortParameter("Apollo 数据库端口。", "3306"),
		parameterWithDefault("config_db_name", "ConfigDB 名称", "text", "Apollo ConfigService / AdminService 使用的数据库名称。", "apolloconfigdb", true),
		parameterWithDefault("portal_db_name", "PortalDB 名称", "text", "Apollo Portal 使用的数据库名称。", "apolloportaldb", true),
		dbUserParameter("Apollo 数据库登录用户名。", "apollo"),
		dbPasswordParameter("Apollo 数据库登录密码。"),
		parameterWithDefault("jdbc_options", "JDBC 参数", "text", "Apollo JDBC 连接参数，不含前导 ?。", "useSSL=false", true),
		parameterWithDefault("service_java_opts", "Config/Admin JAVA_OPTS", "text", "ConfigService 和 AdminService 的额外 JVM/System 属性。", "-Deureka.service.url=http://localhost:8080/eureka", true),
		parameterWithDefault("portal_envs", "Portal 环境列表", "text", "例如 DEV 或 DEV,FAT,UAT。", "DEV", true),
		parameterWithDefault("dev_meta", "默认 Meta 地址", "text", "Portal 指向的默认 Meta 地址。", "http://localhost:8080/", true),
		parameterWithDefault("portal_java_opts", "Portal JAVA_OPTS", "text", "Portal 的额外 JVM/System 属性。", "-Dapollo_profile=github,auth -Deureka.service.url=http://localhost:8080/eureka", true),
	}
}

func redisParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("Redis 镜像。", "e6-redis:v5.0.13"),
		replicaParameter("单实例建议 1。", "1"),
		serviceTypeParameter("ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP"),
		storageSizeParameter("持久化卷容量。", "20Gi"),
		storageClassParameter(),
		parameter("password", "Redis 密码", "password", "Redis requirepass 密码。", true),
	}
}

func rabbitmqParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("RabbitMQ 管理版镜像。", "e6-rabbitmq:3.11-management"),
		replicaParameter("单实例建议 1。", "1"),
		serviceTypeParameter("ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP"),
		storageSizeParameter("持久化卷容量。", "20Gi"),
		storageClassParameter(),
		parameterWithDefault("username", "管理账号", "text", "默认登录用户。", "rabbitmq", true),
		parameter("password", "管理密码", "password", "默认登录密码。", true),
	}
}

func zookeeperParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("ZooKeeper 镜像。", "e6-zookeeper:3.9"),
		replicaParameter("标准模板默认使用 3 节点集群。", "3"),
		serviceTypeParameter("客户端访问 Service 类型。", "ClusterIP"),
		storageSizeParameter("持久化卷容量。", "20Gi"),
		storageClassParameter(),
		parameterWithDefault("heap", "JVM Heap", "text", "ZooKeeper 启动脚本中的 heap 参数。", "300M", true),
	}
}

func zkuiParameters() []ApplicationParameter {
	return []ApplicationParameter{
		parameterWithDefault("image", "镜像", "text", "zkui 镜像。", "zkui:v2.0", true),
		parameterWithDefault("service_type", "Service 类型", "text", "ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP", true),
		parameterWithDefault("zookeeper_address", "ZooKeeper 地址", "text", "例如 zookeeper-headless:2181。", "zookeeper-headless:2181", true),
		parameterWithDefault("admin_password", "管理员密码", "password", "zkui 管理员密码。", "admin!123", true),
		parameterWithDefault("config_password", "配置密码", "password", "zkui 应用配置密码。", "admin!cfg", true),
	}
}

func stormParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("Storm 基础镜像。", "base-storm:v1.2.4"),
		parameterWithDefault("nimbus_replicas", "Nimbus 副本数", "number", "标准模板默认使用 3 个 Nimbus 副本。", "3", true),
		parameterWithDefault("supervisor_replicas", "Supervisor 副本数", "number", "按节点资源和并发量调整。", "2", true),
		parameterWithDefault("ui_replicas", "UI 副本数", "number", "通常为 1。", "1", true),
		serviceTypeParameter("Storm UI 暴露方式。", "ClusterIP"),
		parameterWithDefault("zookeeper_address", "ZooKeeper 地址", "text", "例如 zookeeper:2181。", "zookeeper:2181", true),
	}
}

func xxljobParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("XXL-JOB Admin 镜像。", "xxl-job:v2.2.1"),
		replicaParameter("通常为 1。", "1"),
		serviceTypeParameter("ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP"),
		dbHostParameter("数据库主机名或地址。", "mysql"),
		dbPortParameter("数据库端口。", "3306"),
		parameterWithDefault("db_name", "数据库名称", "text", "XXL-JOB 数据库名称。", "xxl_job", true),
		dbUserParameter("数据库用户名。", "xxl_job"),
		dbPasswordParameter("数据库密码。"),
	}
}

func vsftpdParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("vsftpd 镜像。", "vsftpd:v1.0"),
		replicaParameter("通常为 1。", "1"),
		serviceTypeParameter("建议 NodePort 或 LoadBalancer。", "NodePort"),
		storageSizeParameter("FTP 数据目录容量。", "50Gi"),
		storageClassParameter(),
		parameterWithDefault("ftp_user", "FTP 用户", "text", "FTP 登录用户名。", "ftpuser", true),
		parameter("ftp_password", "FTP 密码", "password", "FTP 登录密码。", true),
		parameterWithDefault("pasv_address", "被动模式外网地址", "text", "客户端访问 FTP 时使用的外部地址。", "127.0.0.1", true),
		parameterWithDefault("pasv_min_port", "被动端口起始", "text", "建议和 Service 端口范围保持一致。", "30051", true),
		parameterWithDefault("pasv_max_port", "被动端口结束", "text", "建议和 Service 端口范围保持一致。", "30055", true),
	}
}

func nginxParameters() []ApplicationParameter {
	return []ApplicationParameter{
		imageParameter("Nginx 镜像。", "nginx:v1.23.1"),
		replicaParameter("按流量和可用性需求调整。", "1"),
		serviceTypeParameter("ClusterIP、NodePort 或 LoadBalancer。", "ClusterIP"),
		parameterWithDefault("config_default_conf", "default.conf 内容", "textarea", "Nginx ConfigMap 中的 default.conf 内容。", defaultNginxConfigText(), true),
	}
}

func nacosManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: nacos
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: nacos
  ports:
    - name: http
      port: 8848
      targetPort: 8848
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: nacos-cm
  annotations:
    originName: nacos-cm
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
data:
  mysql.db.host: "{{APP_PARAM:db_host}}"
  mysql.db.name: "{{APP_PARAM:db_name}}"
  mysql.param: "{{APP_PARAM:db_param}}"
  mysql.password: "{{APP_PARAM:db_password}}"
  mysql.port: "{{APP_PARAM:db_port}}"
  mysql.user: "{{APP_PARAM:db_user}}"
  nacos.auth.enable: "{{APP_PARAM:auth_enable}}"
  nacos.auth.identity.key: "{{APP_PARAM:auth_identity_key}}"
  nacos.auth.identity.value: "{{APP_PARAM:auth_identity_value}}"
  nacos.auth.token: "{{APP_PARAM:auth_token}}"
---
apiVersion: v1
kind: Service
metadata:
  name: nacos-headless
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: nacos
  ports:
    - name: http
      port: 8848
      targetPort: 8848
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: nacos
  labels:
    app.kubernetes.io/name: nacos
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nacos
spec:
  serviceName: nacos-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: nacos
  template:
    metadata:
      labels:
        app.kubernetes.io/name: nacos
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: nacos
    spec:
      containers:
        - name: nacos
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: MYSQL_SERVICE_HOST
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.db.host
            - name: MYSQL_SERVICE_DB_NAME
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.db.name
            - name: MYSQL_SERVICE_PORT
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.port
            - name: MYSQL_SERVICE_USER
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.user
            - name: MYSQL_SERVICE_PASSWORD
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.password
            - name: MYSQL_SERVICE_DB_PARAM
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: mysql.param
            - name: NACOS_AUTH_ENABLE
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.enable
            - name: NACOS_AUTH_IDENTITY_KEY
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.identity.key
            - name: NACOS_AUTH_IDENTITY_VALUE
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.identity.value
            - name: NACOS_AUTH_TOKEN
              valueFrom:
                configMapKeyRef:
                  name: nacos-cm
                  key: nacos.auth.token
            - name: SPRING_DATASOURCE_PLATFORM
              value: mysql
            - name: MODE
              value: "{{APP_PARAM:mode}}"
            - name: NACOS_SERVER_PORT
              value: "8848"
            - name: PREFER_HOST_MODE
              value: hostname
            - name: NACOS_SERVERS
              value: "{{APP_PARAM:nacos_servers_generated}}"
          ports:
            - name: http
              containerPort: 8848
            - name: client-rpc
              containerPort: 9848
            - name: raft-rpc
              containerPort: 9849
            - name: old-raft-rpc
              containerPort: 7848
          readinessProbe:
            httpGet:
              path: /nacos/actuator/health
              port: http
            initialDelaySeconds: 20
            periodSeconds: 10
          livenessProbe:
            httpGet:
              path: /nacos/actuator/health
              port: http
            initialDelaySeconds: 60
            periodSeconds: 20
`
}

func apolloManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: apollo
  labels:
    app.kubernetes.io/name: apollo
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: apollo
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: apollo
  ports:
    - name: portal
      port: 8070
      targetPort: 8070
    - name: config
      port: 8080
      targetPort: 8080
    - name: admin
      port: 8090
      targetPort: 8090
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: apollo
  labels:
    app.kubernetes.io/name: apollo
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: apollo
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: apollo
  template:
    metadata:
      labels:
        app.kubernetes.io/name: apollo
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: apollo
    spec:
      containers:
        - name: apollo-configservice
          image: "{{APP_PARAM:config_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:config_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:service_java_opts}}"
          ports:
            - name: config
              containerPort: 8080
        - name: apollo-adminservice
          image: "{{APP_PARAM:admin_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:config_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:service_java_opts}}"
          ports:
            - name: admin
              containerPort: 8090
        - name: apollo-portal
          image: "{{APP_PARAM:portal_image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: APOLLO_PORTAL_ENVS
              value: "{{APP_PARAM:portal_envs}}"
            - name: DS_URL
              value: "jdbc:mysql://{{APP_PARAM:db_host}}:{{APP_PARAM:db_port}}/{{APP_PARAM:portal_db_name}}?{{APP_PARAM:jdbc_options}}"
            - name: DS_USERNAME
              value: "{{APP_PARAM:db_user}}"
            - name: DS_PASSWORD
              value: "{{APP_PARAM:db_password}}"
            - name: DEV_META
              value: "{{APP_PARAM:dev_meta}}"
            - name: JAVA_OPTS
              value: "{{APP_PARAM:portal_java_opts}}"
          ports:
            - name: portal
              containerPort: 8070
`
}

func redisManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: redis
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: redis
  ports:
    - name: redis
      port: 6379
      targetPort: 6379
---
apiVersion: v1
kind: Service
metadata:
  name: redis-headless
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: redis
  ports:
    - name: redis
      port: 6379
      targetPort: 6379
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: redis
  labels:
    app.kubernetes.io/name: redis
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: redis
spec:
  serviceName: redis-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: redis
  template:
    metadata:
      labels:
        app.kubernetes.io/name: redis
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: redis
    spec:
      containers:
        - name: redis
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["sh", "-c"]
          args:
            - "redis-server --appendonly yes --protected-mode no --requirepass {{APP_PARAM:password}}"
          ports:
            - name: redis
              containerPort: 6379
          volumeMounts:
            - name: data
              mountPath: /data
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        {{APP_PARAM:storage_class_block}}
        resources:
          requests:
            storage: "{{APP_PARAM:storage_size}}"
`
}

func rabbitmqManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: rabbitmq
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: rabbitmq
  ports:
    - name: amqp
      port: 5672
      targetPort: 5672
    - name: http
      port: 15672
      targetPort: 15672
    - name: metrics
      port: 15692
      targetPort: 15692
    - name: cluster
      port: 25672
      targetPort: 25672
    - name: epmd
      port: 4369
      targetPort: 4369
---
apiVersion: v1
kind: Service
metadata:
  name: rabbitmq-headless
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: rabbitmq
  ports:
    - name: amqp
      port: 5672
      targetPort: 5672
    - name: http
      port: 15672
      targetPort: 15672
    - name: metrics
      port: 15692
      targetPort: 15692
    - name: cluster
      port: 25672
      targetPort: 25672
    - name: epmd
      port: 4369
      targetPort: 4369
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: rabbitmq
  labels:
    app.kubernetes.io/name: rabbitmq
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: rabbitmq
spec:
  serviceName: rabbitmq-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: rabbitmq
  template:
    metadata:
      labels:
        app.kubernetes.io/name: rabbitmq
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: rabbitmq
    spec:
      containers:
        - name: rabbitmq
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: RABBITMQ_DEFAULT_USER
              value: "{{APP_PARAM:username}}"
            - name: RABBITMQ_DEFAULT_PASS
              value: "{{APP_PARAM:password}}"
          ports:
            - name: amqp
              containerPort: 5672
            - name: http
              containerPort: 15672
            - name: metrics
              containerPort: 15692
            - name: cluster
              containerPort: 25672
            - name: epmd
              containerPort: 4369
          volumeMounts:
            - name: data
              mountPath: /var/lib/rabbitmq
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        {{APP_PARAM:storage_class_block}}
        resources:
          requests:
            storage: "{{APP_PARAM:storage_size}}"
`
}

func zookeeperManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: zookeeper
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: zookeeper
  ports:
    - name: client
      port: 2181
      targetPort: 2181
    - name: server
      port: 2888
      targetPort: 2888
    - name: leader-election
      port: 3888
      targetPort: 3888
---
apiVersion: v1
kind: Service
metadata:
  name: zookeeper-headless
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: zookeeper
  ports:
    - name: client
      port: 2181
      targetPort: 2181
    - name: server
      port: 2888
      targetPort: 2888
    - name: leader-election
      port: 3888
      targetPort: 3888
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: zookeeper
  labels:
    app.kubernetes.io/name: zookeeper
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zookeeper
spec:
  serviceName: zookeeper-headless
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: zookeeper
  template:
    metadata:
      labels:
        app.kubernetes.io/name: zookeeper
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: zookeeper
    spec:
      containers:
        - name: zookeeper
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command:
            - sh
            - -ec
            - |
              export ZOO_DATA_DIR=/var/lib/zookeeper/data
              export ZOO_DATA_LOG_DIR=/var/lib/zookeeper/data/log
              export ZOO_LOG_DIR=/var/lib/zookeeper/logs
              mkdir -p "$ZOO_DATA_DIR" "$ZOO_DATA_LOG_DIR" "$ZOO_LOG_DIR"
              export ZOO_MY_ID="$((${HOSTNAME##*-} + 1))"
              export ZOO_SERVERS="{{APP_PARAM:zookeeper_servers_generated}}"
              exec /docker-entrypoint.sh zkServer.sh start-foreground
          env:
            - name: TZ
              value: Asia/Shanghai
            - name: ZK_SERVER_HEAP
              value: "{{APP_PARAM:heap_mb_generated}}"
            - name: ZOO_INIT_LIMIT
              value: "10"
            - name: ZOO_SYNC_LIMIT
              value: "5"
            - name: ZOO_TICK_TIME
              value: "2000"
            - name: ZOO_MAX_CLIENT_CNXNS
              value: "2048"
            - name: ZOO_AUTOPURGE_SNAPRETAINCOUNT
              value: "3"
            - name: ZOO_AUTOPURGE_PURGEINTERVAL
              value: "1"
            - name: ZOO_CFG_EXTRA
              value: "maxSessionTimeout=40000 minSessionTimeout=4000"
            - name: ZOO_4LW_COMMANDS_WHITELIST
              value: "ruok,mntr,conf,stat,srvr"
          livenessProbe:
            exec:
              command:
                - sh
                - -ec
                - echo ruok | nc -w 2 127.0.0.1 2181 | grep imok
            failureThreshold: 3
            initialDelaySeconds: 10
            periodSeconds: 10
            successThreshold: 1
            timeoutSeconds: 5
          readinessProbe:
            exec:
              command:
                - sh
                - -ec
                - echo ruok | nc -w 2 127.0.0.1 2181 | grep imok
            failureThreshold: 3
            initialDelaySeconds: 10
            periodSeconds: 10
            successThreshold: 1
            timeoutSeconds: 5
          resources:
            limits:
              cpu: "500m"
              memory: "384Mi"
            requests:
              cpu: "100m"
              memory: "384Mi"
          ports:
            - name: client
              containerPort: 2181
            - name: server
              containerPort: 2888
            - name: leader-election
              containerPort: 3888
          volumeMounts:
            - name: data
              mountPath: /var/lib/zookeeper
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        {{APP_PARAM:storage_class_block}}
        resources:
          requests:
            storage: "{{APP_PARAM:storage_size}}"
`
}

func zkuiManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: zkui
  labels:
    app.kubernetes.io/name: zkui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zkui
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: zkui
  ports:
    - name: http
      port: 9090
      targetPort: 9090
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: zkui
  labels:
    app.kubernetes.io/name: zkui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: zkui
spec:
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: zkui
  template:
    metadata:
      labels:
        app.kubernetes.io/name: zkui
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: zkui
    spec:
      containers:
        - name: zkui
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: ZK_SERVER
              value: "{{APP_PARAM:zookeeper_address}}"
            - name: ZKUI_ADMIN_PSW
              value: "{{APP_PARAM:admin_password}}"
            - name: ZKUI_APPCONFIG_PSW
              value: "{{APP_PARAM:config_password}}"
          ports:
            - name: http
              containerPort: 9090
`
}

func stormManifest() string {
	return `
apiVersion: v1
kind: ConfigMap
metadata:
  name: storm-config
  labels:
    app.kubernetes.io/name: storm
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
data:
  storm.yaml: |
    storm.zookeeper.servers:
{{APP_PARAM:storm_zookeeper_servers_generated}}
    nimbus.seeds:
{{APP_PARAM:storm_nimbus_seeds_generated}}
    storm.local.dir: "/usr/local/storm/data"
    supervisor.slots.ports:
      - 6700
      - 6701
      - 6702
      - 6703
      - 6704
      - 6705
      - 6706
      - 6707
      - 6708
      - 6709
      - 6710
      - 6711
      - 6712
      - 6713
      - 6714
      - 6715
      - 6716
      - 6717
      - 6718
      - 6719
      - 6720
      - 6721
      - 6722
      - 6723
      - 6724
      - 6725
      - 6726
      - 6727
      - 6728
      - 6729
      - 6730
    topology.workers: 1
    nimbus.childopts: "-Xmx1024m"
    supervisor.childopts: "-Xmx1024m"
    worker.childopts: "-Xmx2048m"
    storm.log.dir: "/usr/local/storm/logs"
    drpc.servers:
      - "{{APP_PARAM:storm_drpc_servers_generated}}"
    storm.log4j2.conf.dir: "log4j2"
    supervisor.blobstore.class: "org.apache.storm.blobstore.NimbusBlobStore"
    supervisor.blobstore.download.thread.count: 5
    supervisor.blobstore.download.max_retries: 3
    supervisor.localizer.cache.target.size.mb: 10240
    supervisor.localizer.cleanup.interval.ms: 600000
    nimbus.blobstore.class: "org.apache.storm.blobstore.LocalFsBlobStore"
    nimbus.blobstore.expiration.secs: 600
    storm.blobstore.inputstream.buffer.size.bytes: 65536
    client.blobstore.class: "org.apache.storm.blobstore.NimbusBlobStore"
    storm.blobstore.replication.factor: 3
    storm.blobstore.acl.validation.enabled: false
    ui.host: 0.0.0.0
    ui.port: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: storm-nimbus
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  selector:
    app.kubernetes.io/name: storm-nimbus
  ports:
    - name: nimbus
      port: 6627
      targetPort: 6627
---
apiVersion: v1
kind: Service
metadata:
  name: storm-nimbus-headless
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  clusterIP: None
  selector:
    app.kubernetes.io/name: storm-nimbus
  ports:
    - name: nimbus
      port: 6627
      targetPort: 6627
---
apiVersion: v1
kind: Service
metadata:
  name: storm-ui
  labels:
    app.kubernetes.io/name: storm-ui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: storm-ui
  ports:
    - name: http
      port: 8080
      targetPort: 8080
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: storm-nimbus
  labels:
    app.kubernetes.io/name: storm-nimbus
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  serviceName: storm-nimbus-headless
  replicas: "{{APP_PARAM:nimbus_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-nimbus
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-nimbus
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: nimbus
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "nimbus", "-c", "storm.local.hostname=$(STORM_LOCAL_HOSTNAME).storm-nimbus-headless"]
          env:
            - name: STORM_LOCAL_HOSTNAME
              valueFrom:
                fieldRef:
                  apiVersion: v1
                  fieldPath: metadata.name
          ports:
            - name: nimbus
              containerPort: 6627
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: storm-supervisor
  labels:
    app.kubernetes.io/name: storm-supervisor
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  replicas: "{{APP_PARAM:supervisor_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-supervisor
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-supervisor
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: supervisor
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "supervisor"]
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: storm-ui
  labels:
    app.kubernetes.io/name: storm-ui
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: storm
spec:
  replicas: "{{APP_PARAM:ui_replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: storm-ui
  template:
    metadata:
      labels:
        app.kubernetes.io/name: storm-ui
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: storm
    spec:
      containers:
        - name: ui
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          command: ["storm", "ui"]
          ports:
            - name: http
              containerPort: 8080
          volumeMounts:
            - name: config
              mountPath: /usr/local/storm/conf/storm.yaml
              subPath: storm.yaml
      volumes:
        - name: config
          configMap:
            name: storm-config
`
}

func xxljobManifest() string {
	return `
apiVersion: v1
kind: Service
metadata:
  name: xxljob
  labels:
    app.kubernetes.io/name: xxljob
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: xxljob
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: xxljob
  ports:
    - name: http
      port: 8080
      targetPort: 8080
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: xxljob
  labels:
    app.kubernetes.io/name: xxljob
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: xxljob
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: xxljob
  template:
    metadata:
      labels:
        app.kubernetes.io/name: xxljob
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: xxljob
    spec:
      containers:
        - name: xxljob
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: DB_HOST
              value: "{{APP_PARAM:db_host}}"
            - name: DB_NAME
              value: "{{APP_PARAM:db_name}}"
            - name: DB_USR
              value: "{{APP_PARAM:db_user}}"
            - name: DB_PSW
              value: "{{APP_PARAM:db_password}}"
            - name: DB_PORT
              value: "{{APP_PARAM:db_port}}"
          ports:
            - name: http
              containerPort: 8080
`
}

func vsftpdManifest() string {
	return `
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: vsftpd-data
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  accessModes: ["ReadWriteOnce"]
  {{APP_PARAM:storage_class_block}}
  resources:
    requests:
      storage: "{{APP_PARAM:storage_size}}"
---
apiVersion: v1
kind: Service
metadata:
  name: vsftpd
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: vsftpd
  ports:
    - name: ftp
      port: 21
      targetPort: 21
    - name: pasv-1
      port: 30051
      targetPort: 30051
    - name: pasv-2
      port: 30052
      targetPort: 30052
    - name: pasv-3
      port: 30053
      targetPort: 30053
    - name: pasv-4
      port: 30054
      targetPort: 30054
    - name: pasv-5
      port: 30055
      targetPort: 30055
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vsftpd
  labels:
    app.kubernetes.io/name: vsftpd
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: vsftpd
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: vsftpd
  template:
    metadata:
      labels:
        app.kubernetes.io/name: vsftpd
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: vsftpd
    spec:
      containers:
        - name: vsftpd
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          env:
            - name: FTP_USER
              value: "{{APP_PARAM:ftp_user}}"
            - name: FTP_PASS
              value: "{{APP_PARAM:ftp_password}}"
            - name: PASV_ADDRESS
              value: "{{APP_PARAM:pasv_address}}"
            - name: PASV_MIN_PORT
              value: "{{APP_PARAM:pasv_min_port}}"
            - name: PASV_MAX_PORT
              value: "{{APP_PARAM:pasv_max_port}}"
          volumeMounts:
            - name: data
              mountPath: /home/vsftpd
      volumes:
        - name: data
          persistentVolumeClaim:
            claimName: vsftpd-data
`
}

func nginxManifest() string {
	return `
apiVersion: v1
kind: ConfigMap
metadata:
  name: nginx-config
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
data:
  default.conf: |
    {{APP_PARAM:config_default_conf}}
---
apiVersion: v1
kind: Service
metadata:
  name: nginx
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
spec:
  type: "{{APP_PARAM:service_type}}"
  selector:
    app.kubernetes.io/name: nginx
  ports:
    - name: http
      port: 80
      targetPort: 80
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx
  labels:
    app.kubernetes.io/name: nginx
    app.kubernetes.io/managed-by: alert-forwarder
    alert-forwarder.e6yun.com/application: nginx
spec:
  replicas: "{{APP_PARAM:replicas}}"
  selector:
    matchLabels:
      app.kubernetes.io/name: nginx
  template:
    metadata:
      labels:
        app.kubernetes.io/name: nginx
        app.kubernetes.io/managed-by: alert-forwarder
        alert-forwarder.e6yun.com/application: nginx
    spec:
      containers:
        - name: nginx
          image: "{{APP_PARAM:image}}"
          imagePullPolicy: IfNotPresent
          ports:
            - name: http
              containerPort: 80
          volumeMounts:
            - name: config
              mountPath: /etc/nginx/conf.d/default.conf
              subPath: default.conf
      volumes:
        - name: config
          configMap:
            name: nginx-config
`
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
