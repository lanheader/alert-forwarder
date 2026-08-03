# alert-forwarder

`alert-forwarder` 是一套告警转发与监控配置控制平台。它保留 `POST /prometheusalert` 主链路，并通过带登录保护的 Web 控制台管理告警历史、通知模板、巡检报告，以及 VictoriaMetrics、Alertmanager 和配套监控组件。

## 能力概览

- 接收标准 Alertmanager webhook JSON
- 将告警归一化后路由到飞书和邮件
- 持久化告警事件、投递明细、运行时配置和监控配置版本
- 提供 Web 登录、会话和基础 CSRF 防护
- 提供带筛选和分页的告警历史、历史详情与渠道投递结果
- 提供表单化模板配置页，保存后立即生效，无需重启
- 提供测试发送页，走真实渲染与发送链路，并写入测试发送审计
- 提供可配置的历史保留策略，默认 15 天
- 服务启动后会先执行一次过期数据清理，随后每小时自动清理一次
- 暴露 `/healthz`、`/readyz`、`/status`、`/metrics`
- 在页面中安装或更新 vmagent、VictoriaMetrics、vmalert、Alertmanager、Grafana、Loki、Grafana Alloy、kube-state-metrics、node-exporter 和 redis-exporter
- 通过表单或 YAML 双模式维护采集任务、告警规则、聚合路由和抑制规则
- 动态配置保存时自动生成内部审计版本，无需手动发布
- vmagent 配置和 vmalert 规则由带鉴权的配置代理动态拉取，保存后自动加载
- Loki Ruler 规则由 Sidecar 从 Alert Forwarder 动态同步，保存后无需重启 Loki
- Alertmanager 使用 Sidecar 拉取生效配置，校验成功后热加载，失败时继续使用上一版本
- 独立应用商店按监控链路分组，支持全部、分组和单应用安装；每个应用都有可编辑且可校验的安装清单，安装记录保留为单独页签

监控系统的部署边界、操作流程和维护方式见 [监控系统管理说明](docs/监控系统管理.md)。

## 代码架构

项目采用参考 `service-cmdb/apps` 的模块化单体结构，每个 App 由“根契约 + `api` + `impl`”组成：

- `forwarding`：告警接收、归一化、路由、通知和消息渲染。
- `console`：登录、设置、模板、历史、接收器和控制台 API。
- `monitoring`：监控栈、应用商店、采集任务、告警规则和 Kubernetes 发布。
- `inspection`：Kubernetes、VictoriaMetrics、Loki 巡检与报告渲染。

控制台页面已统一由 Vue 提供，Go 后端不再维护服务端 HTML View。详细目录和依赖规则见 [多 App 架构说明](docs/架构说明-MVC多App.md)，当前文件规模、热点和后续拆分边界见 [代码分布与深层优化](docs/代码分布与深层优化.md)。

## 接口与页面

服务接口：

- `POST /prometheusalert`
- `GET /healthz`
- `GET /readyz`
- `GET /status`
- `GET /metrics`
- `GET /api/config/v1/vmagent/scrape.yml`（Bearer Token，返回当前生效的采集配置）
- `GET /api/config/v1/vmalert/rules.yml`（Bearer Token，返回当前生效的 MetricsQL 规则）
- `GET /api/config/v1/bundle/{vmagent|vmalert|alertmanager|loki}`（Bearer Token，仅供配置代理使用）

Web 控制台：

- `GET /login`
- `POST /login`
- `POST /logout`
- `GET /ui/report`
- `GET /ui/app-store`
- `GET /ui/monitoring/jobs`
- `GET /ui/monitoring/rules`
- `GET /ui/monitoring/alertmanager`
- `GET /ui/history`
- `GET /ui/history/{id}`
- `GET /ui/template`
- `GET /ui/receivers`
- `GET /ui/settings`

兼容入口：

- `GET /ui`
  会进入巡检报告首页
- `GET /ui/test`
  会跳转到告警配置页，测试发送已合并到告警配置

## 配置分层

配置分成两层：

1. 启动配置
   通过 YAML 文件加载，决定服务监听、SQLite 路径、Web 管理员和巡检数据源等启动参数。
2. 运行配置
   保存在 SQLite 的 `runtime_settings` 表里，包含接收器、告警配置、模板和颜色，可通过 Web 控制台在线修改并立即生效。

启动配置示例见 [config/config.example.yaml](config/config.example.yaml)。

### 启动配置

启动配置由 `-config` 指定，默认容器内路径为 `/app/config.yaml`。

主要字段：

- `server`
  监听地址和 HTTP 超时
- `render`
  标题、颜色、级别字段候选
- `web`
  Web 控制台开关、管理员账号、密码哈希、session secret
- `storage`
  SQLite 路径和默认保留天数
- `inspect`
  VictoriaMetrics、Loki、Kubernetes 和巡检组件地址；兼容字段名仍为 `prometheus`

支持 `${VAR_NAME}` 环境变量展开。

### 运行配置

运行配置包括飞书/邮件接收器、默认兜底接收器、按命名空间匹配的多套告警配置、消息模板、颜色、告警按钮和历史保留天数。

运行配置的行为：

- 保存到 SQLite `runtime_settings`
- 立即刷新内存快照
- 立即影响 Feishu / Email 渲染
- `retention_days` 更新后，会同步影响已有告警事件的过期时间

## Web 控制台说明

### 登录

- 登录地址：`/login`
- 示例配置默认账号：`admin`
- 示例配置默认密码：`change-me`

这组默认值只用于本地演示，实际部署前请修改：

- `web.admin_username`
- `web.admin_password_hash`
- `web.session_secret`

POST 页面使用 cookie 会话 + CSRF token 双重校验，不对仅 cookie 登录状态裸露写操作。

### 历史页

`/ui/history` 只展示 Alertmanager 实际转发到本程序的告警历史。

真实告警历史包含：

- 时间
- 告警名
- 级别
- 状态
- 应用 / 实例
- 摘要
- 发送渠道
- 发送结果

页面支持按以下条件筛选：

- 开始日期 / 结束日期
- 状态
- 级别
- 告警名
- 应用
- 接收器
- 发送结果

### 历史详情页

`/ui/history/{id}` 至少展示：

- 归一化摘要
- 原始 labels
- 原始 annotations
- 发送尝试记录
- 错误信息
- 原始 webhook 请求体

### 告警配置页

`/ui/template` 是告警配置列表，可新增多套按命名空间和优先级匹配的告警配置；默认配置作为最终兜底。每套配置可从接收器管理数据中选择一个或多个通知渠道。

保存后立即生效，影响：

- 告警标题前缀
- 字段展示名
- 分区显示开关
- 颜色覆盖
- 测试消息默认值
- 历史保留天数

正文模板建议优先使用 Jinja2 风格模板语法。如果需要遍历 Alertmanager 聚合后的多条告警，可以使用循环块：

```text
{% for alert in webhook.alerts %}
实例：{{ alert.labels.instance }}
Pod：{{ alert.labels.pod }}
摘要：{{ alert.annotations.summary }}
详情：{{ alert.annotations.description }}
{% endfor %}
```

说明：

- `{{ webhook.commonLabels.app }}` 这种变量写法可直接访问原始 webhook 数据
- `{% if webhook.commonLabels.app %}...{% endif %}` 可按字段是否存在做条件判断
- `{% for alert in webhook.alerts %}...{% endfor %}` 可遍历多条告警
- `alert` 是循环里自定义的别名，可以换成别的名字
- `{{ webhook.alerts.0.labels.instance }}` 这种按索引取值也支持
- `{{ webhook.commonLabels["app.kubernetes.io/name"] }}` 这种特殊 key 也支持
- 旧版 `${...}` 和 `${for ...}${end}` 语法已不再支持，请统一使用 Jinja2 风格

### 测试发送

测试发送入口位于告警配置列表和配置详情页，使用当前配置的模板与接收器执行真实渲染和发送；页面不展示测试发送历史。

## SQLite 与保留策略

SQLite 由 `storage.sqlite_path` 指定。示例配置默认使用：

```yaml
storage:
  sqlite_path: "/data/alert-forwarder.db"
  retention_days_default: 15
```

会使用到的主要表：

- `runtime_settings`
- `alert_events`
- `delivery_attempts`
- `monitoring_configs`
- `monitoring_revisions`
- `monitoring_deployments`

保留策略：

- 默认保留 15 天
- 新写入的告警历史会按当前 `retention_days` 计算 `expire_at`
- Web 修改保留天数后，已有告警历史的 `expire_at` 会同步更新
- 服务启动时会立即清理一次过期数据，后续每小时自动清理一次

## 接收器与路由行为

- 飞书和邮件凭据统一在 Web 控制台的“接收器管理”中维护，不再写入 `config.yaml`
- 可同时启用多个默认接收器，作为未单独选择渠道时的兜底通知配置
- 每套告警配置可按命名空间选择一个或多个接收器
- 告警配置选择的接收器不可用时，会回退到当前已启用的默认接收器
- 同一飞书 Webhook 会串行节流发送；遇到 `9499` 或 HTTP `429` 时按 1s、2s、4s 自动退避重试
- 接收器保存后立即生效，配置持久化在 SQLite 的 `runtime_settings` 中

## 本地运行

最简单的本地启动方式：

```bash
export WEB_SESSION_SECRET="dev-session-secret"
go run ./cmd/alert-forwarder -config ./config/config.example.yaml
```

首次启动后，登录 Web 控制台，在“接收器管理”中新增飞书或邮件接收器并设置默认兜底渠道。

## Docker

构建镜像：

```bash
cd frontend && pnpm run build && cd ..
docker build --build-arg VERSION=dev -t alert-forwarder:latest .
```

运行示例：

```bash
docker run --rm -p 8080:8080 \
  -v "$(pwd)/config/config.example.yaml:/app/config.yaml:ro" \
  -v "$(pwd)/data:/data" \
  -e WEB_SESSION_SECRET="dev-session-secret" \
  alert-forwarder:latest
```

当前 [Dockerfile](Dockerfile) 特点：

- 多阶段构建
- 复制已构建的 Vue `frontend/dist` 静态资源
- 运行时镜像为 Alpine
- 以非 root 用户运行
- 默认挂载 `/data` 用于 SQLite 文件
- 默认容器配置路径为 `/app/config.yaml`

如果需要多架构镜像，可以使用：

```bash
cd frontend && pnpm run build && cd ..
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --build-arg VERSION=v2026072401 \
  -t your-registry/alert-forwarder:latest \
  --push .
```

在无法访问公网基础镜像的内网环境中，可以先交叉编译二进制，再使用离线发布 Dockerfile。该方式复用上一版多架构运行时底座，只覆盖新程序、前端资源和配置校验工具：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -ldflags="-s -w -X main.version=v2026072401" -o build/release/amd64/alert-forwarder ./cmd/alert-forwarder
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -ldflags="-s -w -X main.version=v2026072401" -o build/release/arm64/alert-forwarder ./cmd/alert-forwarder
docker buildx build --platform linux/amd64,linux/arm64 -f Dockerfile.release -t your-registry/alert-forwarder:version --push .
```

## Docker Compose

[docker-compose.yaml](docker-compose.yaml) 默认启动 `alert-forwarder`，通知接收器在 Web 控制台中配置。

启动：

```bash
docker compose up --build
```

默认行为：

- Web 控制台可直接访问
- SQLite 数据落到 `./data`
- `WEB_SESSION_SECRET` 有 compose 内默认值

## 部署建议

生产部署前至少修改：

- `web.admin_username`
- `web.admin_password_hash`
- `web.session_secret`
- `storage.sqlite_path`

启动后还需要在 Web 控制台中配置至少一个已启用的默认接收器。

建议：

- 将 SQLite 文件放到持久卷
- 限制 Web 控制台和 SQLite 持久卷的访问权限，飞书/SMTP 凭据由接收器管理页面保存
- 使用 HTTPS 或放在受信任反向代理后面
- SMTP 参数确认可用后再启用对应邮件接收器

## Kubernetes

Alert Forwarder 支持两种 Kubernetes 部署与连接方式：

| 模式 | 部署清单 | Kubernetes 连接来源 | 当前集群 RBAC |
| --- | --- | --- | --- |
| 集群内管理 | [`k8s/alert-forwarder-in-cluster.yaml`](k8s/alert-forwarder-in-cluster.yaml) | Pod ServiceAccount | 需要 |
| 外部集群管理 | [`k8s/alert-forwarder-external-cluster.yaml`](k8s/alert-forwarder-external-cluster.yaml) | 基础设置/Secret 中的目标集群 URL、Token、CA | 不需要 |

两套清单使用相同的 Namespace、Deployment、Service 和 PVC 名称，只能选择其中一套部署，不能同时执行。默认命名空间是 `logging`，默认 NodePort 是 `30751`，PVC 默认使用 `ebs-ssd` 存储类；部署到其他环境前可按实际情况调整。

### 集群内管理模式

该模式用于管理 Alert Forwarder 所在的 Kubernetes 集群。应用安装、更新、卸载、监控配置和巡检都通过 `alert-forwarder-inspector` ServiceAccount 执行。

1. 创建命名空间和 Web Session Secret：

```bash
kubectl create namespace logging --dry-run=client -o yaml | kubectl apply -f -
kubectl -n logging create secret generic alert-forwarder-secret \
  --from-literal=WEB_SESSION_SECRET="$(openssl rand -hex 32)" \
  --dry-run=client -o yaml | kubectl apply -f -
```

2. 部署并等待服务就绪：

```bash
kubectl apply -f k8s/alert-forwarder-in-cluster.yaml
kubectl -n logging rollout status deployment/alert-forwarder --timeout=300s
```

3. 检查运行状态并访问控制台：

```bash
kubectl -n logging get pod,service,pvc -l app=alert-forwarder
kubectl -n logging port-forward service/alert-forwarder 8080:8080
```

浏览器访问 `http://127.0.0.1:8080`，进入“基础设置 / Kubernetes”，确认连接来源为“Alert Forwarder 当前集群”，然后执行连接测试。

### 外部集群管理模式

该模式用于让 Alert Forwarder 管理另一个 Kubernetes 集群。当前集群不会创建 Alert Forwarder 的 Role、ClusterRole 或绑定关系，并通过 `automountServiceAccountToken: false` 禁止 Pod 使用当前集群 Token。

目标集群 Token 仍然需要具备业务应用安装、更新、卸载、监控组件管理和巡检所需权限。请在目标集群单独创建专用 ServiceAccount 和最小权限 RBAC，不要直接使用个人 kubeconfig 或长期有效的集群管理员凭据。

1. 准备目标集群 Kubernetes API 地址、Bearer Token 和 CA 证书文件。

2. 在运行 Alert Forwarder 的集群创建 Secret：

```bash
kubectl create namespace logging --dry-run=client -o yaml | kubectl apply -f -
kubectl -n logging create secret generic alert-forwarder-secret \
  --from-literal=WEB_SESSION_SECRET="$(openssl rand -hex 32)" \
  --from-literal=KUBERNETES_API_URL="https://TARGET_KUBERNETES_API:6443" \
  --from-literal=KUBERNETES_BEARER_TOKEN="TARGET_CLUSTER_BEARER_TOKEN" \
  --from-file=KUBERNETES_CA_PEM=/path/to/target-cluster-ca.crt \
  --dry-run=client -o yaml | kubectl apply -f -
```

3. 部署并等待服务就绪：

```bash
kubectl apply -f k8s/alert-forwarder-external-cluster.yaml
kubectl -n logging rollout status deployment/alert-forwarder --timeout=300s
```

4. 访问控制台并验证目标集群：

```bash
kubectl -n logging port-forward service/alert-forwarder 8080:8080
```

浏览器访问 `http://127.0.0.1:8080`，进入“基础设置 / Kubernetes”，确认连接来源为“基础设置中的 Kubernetes 配置”，检查 API 地址后执行连接测试。连接成功后，应用商店、监控配置和巡检报告都会使用该目标集群。

### 已有数据切换模式

Kubernetes 连接设置会持久化在 PVC 中的 SQLite 数据库。复用已有 `alert-forwarder-data` PVC 时，ConfigMap 不会覆盖数据库中已经保存的连接模式；部署完成后必须在“基础设置 / Kubernetes”中手动选择连接来源、保存并测试。新安装且数据库为空时，系统会使用所选清单中的默认连接模式初始化。

从集群内模式切换到外部集群模式时，应用外部集群清单不会自动删除旧 RBAC。确认没有其他 Alert Forwarder 实例复用这些资源后，可手动清理：

```bash
kubectl -n logging delete rolebinding/alert-forwarder-stack-manager role/alert-forwarder-stack-manager --ignore-not-found
kubectl delete clusterrolebinding/alert-forwarder-inspector clusterrole/alert-forwarder-inspector --ignore-not-found
kubectl -n logging delete serviceaccount/alert-forwarder-inspector --ignore-not-found
```

### 更新和卸载

更新镜像或配置后重新应用对应模式的清单：

```bash
kubectl apply -f k8s/alert-forwarder-in-cluster.yaml
# 或者
kubectl apply -f k8s/alert-forwarder-external-cluster.yaml
kubectl -n logging rollout status deployment/alert-forwarder --timeout=300s
```

卸载应用但保留 SQLite 数据：

```bash
kubectl -n logging delete deployment/alert-forwarder service/alert-forwarder configmap/alert-forwarder-config
```

如果确认不再需要历史数据，再单独删除 PVC 和 Secret。集群内模式还可以删除对应的 Role、RoleBinding、ClusterRole 和 ClusterRoleBinding。

仓库还附带一套可通过 Kustomize 调整的基础示例，位于 [`k8s/`](k8s/)；包含：

- `namespace.yaml`
- `configmap.yaml`
- `secret.example.yaml`
- `rbac.yaml`
- `pvc.yaml`
- `deployment.yaml`
- `service.yaml`
- `kustomization.yaml`

基础应用方式：

```bash
kubectl apply -k alert-forwarder/k8s/
```

与当前线上版本一致的单文件快速部署清单为 [`k8s/alert-forwarder-quick-deploy-v2026080308.yaml`](k8s/alert-forwarder-quick-deploy-v2026080308.yaml)。快速清单和集群内清单在未找到 `alert-forwarder-secret` 时，会在数据 PVC 中自动生成并复用随机会话密钥；PVC 使用目标集群默认 StorageClass，NodePort 也由目标集群自动分配。外部集群模式仍必须提前创建包含目标集群 URL、Token 和 CA 的 Secret。

该引导清单只启动 Alert Forwarder，并预先创建后续安装监控组件所需的固定名称最小权限。其余组件在登录控制台后，从“应用商店”按全部、应用分组或单个应用安装；每个应用的 YAML 安装清单都可以独立编辑和校验。

## 日志

- 所有请求使用 JSON 行日志
- 自动生成 `request_id`
- 遗留查询参数只记录参数名，不记录参数值
- webhook 地址和 secret 会在错误日志中脱敏
