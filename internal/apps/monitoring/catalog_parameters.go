package monitoring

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
