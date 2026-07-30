package monitoring

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
)

//go:embed templates/default-vmalert-rules.yaml
var defaultVMAlertRulesYAML string

func DefaultConfig() Config {
	config := Config{
		Stack: StackSpec{
			Namespace:       "monitoring",
			ControlPlaneURL: "http://alert-forwarder.monitoring.svc:8080",
			ImageRegistry:   "docker.e6gpshk.com:8443/e6yun-common",
			ImagePullSecret: "",
			ServiceType:     "ClusterIP",
			Common: CommonConfigSpec{
				SelectedEnvironment: "default",
				Environments: []CommonEnvironmentSpec{
					{
						Key:             "default",
						Name:            "默认环境",
						Namespace:       "monitoring",
						ControlPlaneURL: "http://alert-forwarder.monitoring.svc:8080",
						ImageRegistry:   "docker.e6gpshk.com:8443/e6yun-common",
						ImagePullSecret: "",
						ServiceType:     "ClusterIP",
						Database: CommonDatabaseSpec{
							Port:               "3306",
							User:               "root",
							NacosDBName:        "nacos",
							XXLJobDBName:       "xxl_job",
							ApolloConfigDBName: "apolloconfigdb",
							ApolloPortalDBName: "apolloportaldb",
						},
					},
				},
				Database: CommonDatabaseSpec{
					Port:               "3306",
					User:               "root",
					NacosDBName:        "nacos",
					XXLJobDBName:       "xxl_job",
					ApolloConfigDBName: "apolloconfigdb",
					ApolloPortalDBName: "apolloportaldb",
				},
			},
			RedisExporter: RedisExporterSpec{
				Address:              "redis://redis:6379",
				PasswordSecretKey:    "REDIS_PASSWORD",
				SkipLatencyHistogram: true,
			},
			Modules: ModuleSpec{
				VMAgent:          true,
				VictoriaMetrics:  true,
				VMAlert:          true,
				Alertmanager:     true,
				KubeStateMetrics: true,
				NodeExporter:     true,
				Grafana:          true,
				Loki:             true,
				Alloy:            true,
				RedisExporter:    true,
			},
			Storage: StorageSpec{
				VictoriaMetricsSize: "100Gi",
				VMAgentQueueSize:    "10Gi",
				AlertmanagerSize:    "10Gi",
				LokiSize:            "100Gi",
				GrafanaSize:         "10Gi",
			},
			Images: ImageSpec{
				VMAgent:          "vmagent:v1.144.0",
				VictoriaMetrics:  "victoria-metrics:v1.144.0",
				VMAlert:          "vmalert:v1.144.0",
				Alertmanager:     "alertmanager:v0.31.0",
				KubeStateMetrics: "kube-state-metrics:v2.18.0",
				NodeExporter:     "node-exporter:v1.9.1",
				Grafana:          "grafana:13.1.0",
				Loki:             "loki:3.7.2",
				Alloy:            "alloy:v1.16.1",
				MetricsServer:    "metrics-server:v0.8.0",
				RedisExporter:    "redis_exporter:v1.77.0",
				ConfigSync:       "alert-forwarder:v2026072917",
			},
			Resources: ComponentLimits{
				VMAgent:          ResourceSpec{RequestCPU: "100m", RequestMemory: "128Mi", LimitCPU: "1", LimitMemory: "1Gi"},
				VictoriaMetrics:  ResourceSpec{RequestCPU: "250m", RequestMemory: "512Mi", LimitCPU: "2", LimitMemory: "4Gi"},
				VMAlert:          ResourceSpec{RequestCPU: "50m", RequestMemory: "128Mi", LimitCPU: "500m", LimitMemory: "512Mi"},
				Alertmanager:     ResourceSpec{RequestCPU: "100m", RequestMemory: "128Mi", LimitCPU: "500m", LimitMemory: "512Mi"},
				KubeStateMetrics: ResourceSpec{RequestCPU: "50m", RequestMemory: "128Mi", LimitCPU: "500m", LimitMemory: "1Gi"},
				NodeExporter:     ResourceSpec{RequestCPU: "50m", RequestMemory: "32Mi", LimitCPU: "250m", LimitMemory: "128Mi"},
				Grafana:          ResourceSpec{RequestCPU: "100m", RequestMemory: "256Mi", LimitCPU: "1", LimitMemory: "1Gi"},
				Loki:             ResourceSpec{RequestCPU: "200m", RequestMemory: "512Mi", LimitCPU: "2", LimitMemory: "4Gi"},
				Alloy:            ResourceSpec{RequestCPU: "50m", RequestMemory: "128Mi", LimitCPU: "500m", LimitMemory: "512Mi"},
				MetricsServer:    ResourceSpec{RequestCPU: "100m", RequestMemory: "200Mi", LimitCPU: "500m", LimitMemory: "512Mi"},
				RedisExporter:    ResourceSpec{RequestCPU: "50m", RequestMemory: "50Mi", LimitCPU: "100m", LimitMemory: "100Mi"},
			},
			MonitoringComponents: map[string]ApplicationSpec{},
			Manifests:            map[string]string{},
			Applications:         seededApplicationCatalog(),
		},
		VictoriaMetrics: VictoriaMetricsSpec{
			ConfigMode:          ModeForm,
			RulesMode:           ModeForm,
			EvaluationInterval:  "15s",
			ScrapeInterval:      "15s",
			ConfigCheckInterval: "30s",
			Retention:           "15d",
			Jobs: []ScrapeJob{
				{ID: "vmagent", Name: "vmagent", Enabled: true, Type: "static", Scheme: "http", MetricsPath: "/metrics", Interval: "15s", Timeout: "10s", StaticTargets: []string{"localhost:8429"}},
				{ID: "victoria-metrics", Name: "victoria-metrics", Enabled: true, Type: "static", Scheme: "http", MetricsPath: "/metrics", Interval: "15s", Timeout: "10s", StaticTargets: []string{"victoria-metrics:8428"}},
				{ID: "vmalert", Name: "vmalert", Enabled: true, Type: "static", Scheme: "http", MetricsPath: "/metrics", Interval: "15s", Timeout: "10s", StaticTargets: []string{"vmalert:8880"}},
				{ID: "alertmanager", Name: "alertmanager", Enabled: true, Type: "static", Scheme: "http", MetricsPath: "/metrics", Interval: "15s", Timeout: "10s", StaticTargets: []string{"alertmanager:9093"}},
				{ID: "alert-forwarder", Name: "alert-forwarder", Enabled: true, Type: "kubernetes_endpoints", Scheme: "http", MetricsPath: "/metrics", Interval: "30s", Timeout: "10s", AppLabel: "app", AppPattern: "alert-forwarder", PortName: "http", HonorLabels: true},
				{ID: "kube-state-metrics", Name: "kube-state-metrics", Enabled: true, Type: "static", Scheme: "http", MetricsPath: "/metrics", Interval: "30s", Timeout: "10s", StaticTargets: []string{"kube-state-metrics:8080"}},
				{ID: "node-exporter", Name: "node-exporter", Enabled: true, Type: "kubernetes_endpoints", Scheme: "http", MetricsPath: "/metrics", Interval: "30s", Timeout: "10s", AppLabel: "app", AppPattern: "node-exporter", PortName: "metrics"},
				{
					ID: "spring-boot-microservices", Name: "spring-boot-microservices", Enabled: true, Type: "kubernetes_endpoints",
					Scheme: "http", MetricsPath: "/actuator/prometheus", Interval: "30s", Timeout: "10s", PortName: "http|http-.*",
					MetricsPathAnnotation: "monitoring.e6yun.com/metrics-path",
					SelectorLabels: map[string]string{
						"monitoring.e6yun.com/workload-type": "microservice",
						"monitoring.e6yun.com/scrape":        "true",
					},
					LabelMappings: map[string]string{
						"app":           "app.kubernetes.io/name",
						"workload_type": "monitoring.e6yun.com/workload-type",
						"environment":   "alert-forwarder.e6yun.com/environment",
						"route_scope":   "alert-forwarder.e6yun.com/route-scope",
						"category":      "alert-forwarder.e6yun.com/category",
					},
				},
				{
					ID: "spring-boot-middlewares", Name: "spring-boot-middlewares", Enabled: true, Type: "kubernetes_endpoints",
					Scheme: "http", MetricsPath: "/actuator/prometheus", Interval: "30s", Timeout: "10s",
					PortNameLabel: "monitoring.e6yun.com/metrics-port-name", MetricsPathAnnotation: "monitoring.e6yun.com/metrics-path",
					SelectorLabels: map[string]string{
						"monitoring.e6yun.com/workload-type": "middleware",
						"monitoring.e6yun.com/metrics-job":   "spring-boot-middlewares",
						"monitoring.e6yun.com/scrape":        "true",
					},
					LabelMappings: map[string]string{
						"app":             "app.kubernetes.io/name",
						"workload_type":   "monitoring.e6yun.com/workload-type",
						"middleware_type": "monitoring.e6yun.com/middleware-type",
						"application":     "alert-forwarder.e6yun.com/application",
						"environment":     "alert-forwarder.e6yun.com/environment",
						"route_scope":     "alert-forwarder.e6yun.com/route-scope",
						"category":        "alert-forwarder.e6yun.com/category",
					},
				},
				{
					ID: "middleware-prometheus-endpoints", Name: "middleware-prometheus-endpoints", Enabled: true, Type: "kubernetes_endpoints",
					Scheme: "http", MetricsPath: "/metrics", Interval: "30s", Timeout: "10s",
					PortNameLabel: "monitoring.e6yun.com/metrics-port-name", MetricsPathAnnotation: "monitoring.e6yun.com/metrics-path",
					SelectorLabels: map[string]string{
						"monitoring.e6yun.com/workload-type": "middleware",
						"monitoring.e6yun.com/metrics-mode":  "prometheus",
						"monitoring.e6yun.com/scrape":        "true",
					},
					LabelMappings: map[string]string{
						"app":             "app.kubernetes.io/name",
						"workload_type":   "monitoring.e6yun.com/workload-type",
						"middleware_type": "monitoring.e6yun.com/middleware-type",
						"application":     "alert-forwarder.e6yun.com/application",
						"environment":     "alert-forwarder.e6yun.com/environment",
						"route_scope":     "alert-forwarder.e6yun.com/route-scope",
						"category":        "alert-forwarder.e6yun.com/category",
					},
				},
			},
			RuleGroups:   defaultVMAlertRuleGroups(),
			RawRulesYAML: defaultVMAlertRulesYAML,
		},
		Loki: LokiSpec{
			RulesMode:          ModeForm,
			EvaluationInterval: "30s",
			PollInterval:       "30s",
			RuleGroups:         []RuleGroup{},
		},
		Alertmanager: AlertmanagerSpec{
			Mode:            ModeForm,
			ResolveTimeout:  "5m",
			GroupBy:         []string{"alertname", "dimension", "severity", "namespace", "app", "node"},
			GroupWait:       "30s",
			GroupInterval:   "5m",
			RepeatInterval:  "4h",
			DefaultReceiver: "alert-forwarder",
			Receivers: []AMReceiver{
				{Name: "alert-forwarder", WebhookURL: "http://alert-forwarder.monitoring.svc:8080/prometheusalert", SendResolved: true},
			},
			InhibitRules: []InhibitRule{
				{
					ID: "critical-inhibits-warning", Name: "严重告警抑制同对象警告", Enabled: true,
					SourceMatchers: []Matcher{{Label: "severity", Operator: "=", Value: "critical"}},
					TargetMatchers: []Matcher{{Label: "severity", Operator: "=", Value: "warning"}},
					Equal:          []string{"alertname", "namespace", "app", "instance"},
				},
			},
		},
		SyncToken: randomToken(),
	}
	config.Stack.MonitoringComponents = buildMonitoringComponentCatalogFromStack(config.Stack)
	return config
}

func defaultVMAlertRuleGroups() []RuleGroup {
	groups, err := ImportRuleGroups(defaultVMAlertRulesYAML)
	if err != nil {
		panic("invalid embedded default vmalert rules: " + err.Error())
	}
	return groups
}

func defaultRuleGroups() []RuleGroup {
	return []RuleGroup{
		{
			ID: "availability", Name: "availability", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "target-down", Name: "TargetDown", Enabled: true,
					Expr: `up == 0`, For: "3m", Severity: "critical", Dimension: "availability",
					Summary:     `采集目标 {{ $labels.instance }} 不可达`,
					Description: `采集任务 {{ $labels.job }} 的实例 {{ $labels.instance }} 已连续 3 分钟无法抓取指标。`,
				},
			},
		},
		{
			ID: "node", Name: "node_alerts", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "node-down", Name: "NodeDown", Enabled: true,
					Expr: `up{job="node-exporter"} == 0`, For: "3m", Severity: "critical", Dimension: "node",
					Summary: `节点 {{ $labels.instance }} 不可达`, Description: `vmagent 已连续 3 分钟无法抓取该节点的 node-exporter 指标，请检查节点状态、网络和 exporter 进程。`,
				},
				{
					ID: "node-cpu", Name: "NodeCPUHigh", Enabled: true,
					Expr: `100 - avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100 > 85`, For: "10m", Severity: "warning", Dimension: "node",
					Summary: `节点 {{ $labels.instance }} CPU 使用率过高`, Description: `节点 CPU 使用率已连续 10 分钟超过 85%，当前值为 {{ $value | printf "%.1f" }}%。`,
				},
				{
					ID: "node-memory", Name: "NodeMemoryHigh", Enabled: true,
					Expr: `(1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) * 100 > 90`, For: "10m", Severity: "warning", Dimension: "node",
					Summary: `节点 {{ $labels.instance }} 内存使用率过高`, Description: `节点内存使用率已连续 10 分钟超过 90%，当前值为 {{ $value | printf "%.1f" }}%。`,
				},
				{
					ID: "node-disk", Name: "NodeDiskHigh", Enabled: true,
					Expr: `(1 - node_filesystem_avail_bytes{fstype=~"ext4|xfs",mountpoint!~"/var/lib/kubelet/pods/.+"} / node_filesystem_size_bytes{fstype=~"ext4|xfs",mountpoint!~"/var/lib/kubelet/pods/.+"}) * 100 > 85`, For: "10m", Severity: "warning", Dimension: "node",
					Summary: `节点 {{ $labels.instance }} 磁盘 {{ $labels.mountpoint }} 使用率过高`, Description: `文件系统使用率已连续 10 分钟超过 85%，当前值为 {{ $value | printf "%.1f" }}%。`,
				},
			},
		},
		{
			ID: "kubernetes-workload", Name: "kubernetes_workload", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "deployment-no-ready", Name: "DeploymentNoReadyReplicas", Enabled: true,
					Expr: `kube_deployment_spec_replicas > 0 and on(namespace, deployment) kube_deployment_status_replicas_available == 0`,
					For:  "5m", Severity: "critical", Dimension: "kubernetes",
					Summary:     `Deployment {{ $labels.namespace }}/{{ $labels.deployment }} 无可用副本`,
					Description: `期望运行的 Deployment 当前没有可用副本，请检查 Pod 状态、事件和容器日志。`,
				},
				{
					ID: "container-restarts", Name: "ContainerRestartFrequently", Enabled: true,
					Expr: `increase(kube_pod_container_status_restarts_total[30m]) >= 3`, For: "5m", Severity: "warning", Dimension: "kubernetes",
					Summary:     `容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 频繁重启`,
					Description: `该容器最近 30 分钟新增重启次数达到阈值，请结合终止原因、事件和日志定位。`,
				},
				{
					ID: "container-oom", Name: "ContainerOOMKilled", Enabled: true,
					Expr: `(kube_pod_container_status_last_terminated_reason{reason="OOMKilled"} == 1) and on(namespace,pod,container) (increase(kube_pod_container_status_restarts_total[15m]) > 0)`, For: "1m", Severity: "critical", Dimension: "kubernetes",
					Summary: `容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 发生 OOMKilled`, Description: `该容器最近 15 分钟发生了新的 OOMKilled 重启，请检查内存限制、实际使用量和应用堆配置。`,
				},
				{
					ID: "pod-crash-loop", Name: "PodCrashLooping", Enabled: true,
					Expr: `kube_pod_container_status_waiting_reason{reason="CrashLoopBackOff"} == 1`, For: "5m", Severity: "warning", Dimension: "kubernetes",
					Summary: `Pod {{ $labels.namespace }}/{{ $labels.pod }} 反复启动失败`, Description: `容器 {{ $labels.container }} 已持续处于 CrashLoopBackOff，请检查上一次退出原因、事件和启动日志。`,
				},
				{
					ID: "pod-not-ready", Name: "PodNotReady", Enabled: true,
					Expr: `(kube_pod_status_ready{condition="false"} == 1) and on(namespace,pod) (kube_pod_status_phase{phase="Running"} == 1)`, For: "10m", Severity: "warning", Dimension: "kubernetes",
					Summary: `Pod {{ $labels.namespace }}/{{ $labels.pod }} 长时间未就绪`, Description: `Pod 已进入 Running，但连续 10 分钟未通过就绪检查，请检查探针、依赖服务和容器日志。`,
				},
				{
					ID: "pvc-pending", Name: "PVCPending", Enabled: true,
					Expr: `kube_persistentvolumeclaim_status_phase{phase="Pending"} == 1`, For: "10m", Severity: "warning", Dimension: "kubernetes",
					Summary: `PVC {{ $labels.namespace }}/{{ $labels.persistentvolumeclaim }} 长时间未绑定`, Description: `PVC 已连续 10 分钟处于 Pending，请检查 StorageClass、容量配额和底层存储。`,
				},
			},
		},
		{
			ID: "middleware", Name: "middleware_alerts", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "rabbitmq-down", Name: "RabbitMQDown", Enabled: true,
					Expr: `up{job="rabbitmq"} == 0`, For: "3m", Severity: "critical", Dimension: "middleware",
					Summary: `RabbitMQ 实例 {{ $labels.instance }} 不可达`, Description: `vmagent 已连续 3 分钟无法抓取 RabbitMQ 指标，请检查节点、管理端口和网络。`,
				},
				{
					ID: "rabbitmq-queue", Name: "RabbitMQQueueHighMessages", Enabled: true,
					Expr: `rabbitmq_queue_messages_ready > 1000 and rabbitmq_queue_consumers > 0`, For: "10m", Severity: "warning", Dimension: "middleware",
					Summary: `RabbitMQ 队列 {{ $labels.queue }} 消息堆积`, Description: `队列 Ready 消息数已连续 10 分钟超过 1000，当前值为 {{ $value | printf "%.0f" }}。`,
				},
				{
					ID: "zookeeper-down", Name: "ZooKeeperDown", Enabled: true,
					Expr: `up{job="zookeeper"} == 0`, For: "3m", Severity: "critical", Dimension: "middleware",
					Summary: `ZooKeeper 实例 {{ $labels.instance }} 不可达`, Description: `vmagent 已连续 3 分钟无法抓取 ZooKeeper 指标，请检查进程、端口和网络。`,
				},
				{
					ID: "redis-down", Name: "RedisDown", Enabled: true,
					Expr: `redis_up == 0`, For: "3m", Severity: "critical", Dimension: "middleware",
					Summary: `Redis 实例 {{ $labels.instance }} 不可用`, Description: `Redis Exporter 无法连接目标实例，请检查 Redis 进程、网络、认证和主从状态。`,
				},
			},
		},
		{
			ID: "microservice", Name: "microservice_alerts", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "service-down", Name: "ServiceInstanceDown", Enabled: true,
					Expr: `up{job="spring-boot-microservices"} == 0`, For: "3m", Severity: "critical", Dimension: "microservice",
					Summary: `服务 {{ $labels.app }} 的实例 {{ $labels.instance }} 不可达`, Description: `vmagent 已连续 3 分钟无法抓取该实例的 /actuator/prometheus，请检查 Pod、探针、端口和网络。`,
				},
				{
					ID: "service-jvm-heap", Name: "ServiceJvmHeapHighUsage", Enabled: true,
					Expr: `(sum by(namespace,app,pod,instance) (jvm_memory_used_bytes{area="heap"}) / clamp_min(sum by(namespace,app,pod,instance) (jvm_memory_max_bytes{area="heap"}), 1)) > 0.85`, For: "10m", Severity: "warning", Dimension: "microservice",
					Summary: `服务 {{ $labels.app }} JVM 堆内存使用率过高`, Description: `JVM 堆内存使用率已连续 10 分钟超过 85%，当前值为 {{ $value | humanizePercentage }}。`,
				},
				{
					ID: "service-http-slow", Name: "ServiceHttpRequestSlow", Enabled: true,
					Expr: `(histogram_quantile(0.95, sum by(le,namespace,app,uri,method) (rate(http_server_requests_seconds_bucket{uri!~"/actuator.*|UNKNOWN"}[5m]))) > 2) and on(namespace,app,uri,method) (sum by(namespace,app,uri,method) (rate(http_server_requests_seconds_count{uri!~"/actuator.*|UNKNOWN"}[5m])) > 0.1)`, For: "10m", Severity: "warning", Dimension: "microservice",
					Summary: `服务 {{ $labels.app }} P95 响应时间过长`, Description: `接口 {{ $labels.method }} {{ $labels.uri }} 的 P95 延迟已连续 10 分钟超过 2 秒，当前值为 {{ $value | printf "%.3f" }} 秒。`,
				},
				{
					ID: "service-http-5xx", Name: "ServiceHttp5xxHighErrorRate", Enabled: true,
					Expr: `((sum by(namespace,app) (rate(http_server_requests_seconds_count{status=~"5.."}[5m])) / clamp_min(sum by(namespace,app) (rate(http_server_requests_seconds_count[5m])), 0.001)) > 0.05) and on(namespace,app) (sum by(namespace,app) (rate(http_server_requests_seconds_count[5m])) > 0.1)`, For: "5m", Severity: "critical", Dimension: "microservice",
					Summary: `服务 {{ $labels.app }} HTTP 5xx 错误率过高`, Description: `最近 5 分钟 HTTP 5xx 错误率持续超过 5%，当前值为 {{ $value | humanizePercentage }}，请检查应用日志和下游依赖。`,
				},
			},
		},
		{
			ID: "storm", Name: "storm_alerts", Interval: "30s", Enabled: true,
			Rules: []AlertRule{
				{
					ID: "storm-exporter-down", Name: "StormNimbusDown", Enabled: true,
					Expr: `up{job="storm-exporter"} == 0`, For: "3m", Severity: "critical", Dimension: "middleware",
					Summary: `Storm 指标实例 {{ $labels.instance }} 不可达`, Description: `vmagent 已连续 3 分钟无法抓取 Storm 指标，请检查 Exporter、Storm UI 和 Nimbus。`,
				},
				{
					ID: "storm-nimbus-leader", Name: "StormNimbusLeaderDown", Enabled: true,
					Expr: `storm_nimbus_leader == 0`, For: "3m", Severity: "critical", Dimension: "middleware",
					Summary: `Storm Nimbus Leader 不可用`, Description: `集群已连续 3 分钟没有活跃的 Nimbus Leader，请检查 Nimbus 进程和 ZooKeeper 连接。`,
				},
			},
		},
	}
}

func randomToken() string {
	var value [24]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "change-me-before-production"
	}
	return hex.EncodeToString(value[:])
}
