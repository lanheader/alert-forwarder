# Project Instructions

`alert-forwarder` 是一个告警转发与监控控制平台：保留 `POST /prometheusalert` 主链路，提供登录保护的 Web 控制台，管理告警历史、接收器、模板、巡检报告，以及 VictoriaMetrics / Alertmanager / Loki 等监控栈。

## 当前状态

- 当前实现已经不只是“告警转发器”，而是“告警转发 + 运行时配置 + 监控控制平面 + 应用目录”一体化服务。
- Web 控制台当前可管理：
  - 告警模板与命名空间级配置
  - 接收器（飞书 / 邮件）
  - 巡检报告与告警历史
  - 监控栈（采集任务、告警规则、Alertmanager、应用商店）
  - 标准中间件目录与自定义 YAML 应用
- 2026-07-27 已补齐标准应用目录：`nacos`、`apollo`、`redis`、`rabbitmq`、`zookeeper`、`zkui`、`storm`、`xxljob`、`vsftpd`、`nginx`，并支持“上传 YAML -> 自动识别常改字段 -> 生成配置面板”。

## 历史演进

- `2026-07-20`：替换旧 `prometheus-alert-center` / `prometheus-alert` 的初版设计，核心目标是保留 `/prometheusalert` 入站兼容。
- `2026-07-20`：引入 Web 控制台与 SQLite 持久化设计。
- `2026-07-23` ~ `2026-07-24`：监控控制平面、运行时接收器、动态配置同步、应用商店、Kubernetes 引导清单逐步落地。
- `2026-07-27`：标准中间件目录、自定义应用参数化、线上 `logging` 集群清单对齐完成。

## 文档优先级

- 最高优先级：代码当前实现。
- 其次：`CLAUDE.md`、`README.md`、`docs/监控系统管理.md`。
- 历史背景文档：
  - `docs/superpowers/specs/2026-07-20-alert-forwarder-design.md`
  - `docs/superpowers/specs/2026-07-20-alert-forwarder-web-console-design.md`
- 注意：上述两个 `2026-07-20` 设计文档是“历史设计输入”，不是当前行为真相。它们里关于“接收器 / 路由是否允许 Web 修改”等约束，部分已经被后续实现超越。

## 技术栈

- 后端：Go 1.22
- 依赖管理：`vendor/`，所有 Go 命令都必须带 `-mod=vendor`
- 存储：SQLite（`modernc.org/sqlite`，纯 Go，`CGO_ENABLED=0`）
- 模板：`pongo2`，使用 Jinja2 风格语法
- 前端：Vue 3 + Vue Router + Element Plus + Vite + pnpm
- 运行时：nginx + Go 进程同容器
- Kubernetes 发布：原始 YAML + Server-Side Apply，不引入 Helm

## 必备命令

- 构建 / 测试：
  - `go build -mod=vendor ./...`
  - `go test -mod=vendor ./...`
  - `go test -mod=vendor ./internal/apps/monitoring ./internal/apps/console`
- 本地运行：
  - `export WEB_SESSION_SECRET=dev-session-secret`
  - `go run -mod=vendor ./cmd/alert-forwarder -config ./config/config.example.yaml`
- 前端：
  - `cd frontend && pnpm build`
- Docker / 发布：
  - 构建前必须先生成 `frontend/dist`
  - `Dockerfile.release` 适合复用现有运行时底座覆盖二进制与前端资源

## 多 App 目录

- `cmd/alert-forwarder`：主入口，支持 `server` 和 `config-sync`
- 每个 App 参考 `service-cmdb/apps`：根包维护领域模型与 Service 接口，`api/` 放 HTTP Controller，`impl/` 放具体实现和 DAO。
- `internal/apps/forwarding`：Webhook 与告警模型；`api/` 为入口，`impl/` 包含转发、路由、通知和消息渲染。
- `internal/apps/console`：控制台 Service 与历史查询契约；`api/` 只提供 JSON API，`impl/` 提供历史仓储。
- `internal/apps/monitoring`：监控配置、应用目录和清单领域规则；`api/` 提供管理接口，`impl/` 负责数据库、Kubernetes 和同步。
- `internal/apps/inspection`：巡检模型与报告输出；`api/` 负责导出，`impl/` 负责数据采集。
- App 根包不得依赖自身 `api`/`impl`；`api` 不得依赖自身 `impl`；具体实现统一由 `cmd/alert-forwarder` 组装。
- Kubernetes 清单类型映射与解析以 `internal/apps/monitoring/resource_manifest.go` 为唯一实现，`impl` 只负责 API 操作。
- 后端 App 的生产 Go 文件以 1300 行为上限；超过时按职责在同一 App/package 内拆分，不要新增空壳层级。
- `internal/config`：启动配置加载与校验
- `internal/runtimecfg`：运行时配置快照、持久化与热生效
- `internal/storage`：跨 App 共用的 SQLite 基础仓储
- `internal/httpjson`：跨 App 共用的 JSON 请求解码、响应和错误结构；禁止各 API 重复实现。
- `frontend/src/apps`：按 console、monitoring、inspection 划分的 SPA View
- Vue 是唯一 Web View；禁止恢复 `templates/web` 或 Go 服务端页面渲染。
- `frontend/src/components`：跨 App 共享组件
- `k8s`：通用引导清单
- `docker`、`nginx`：容器启动与反向代理

依赖方向必须保持：`Controller -> Service -> Model/Repository/View`。App 之间通过接口或公开 Model 协作，禁止 Service 反向引用 HTTP Controller。

## 架构重点

- 进程模式有两个：
  - `server`：主服务
  - `config-sync`：给 vmagent / vmalert / alertmanager / loki 做配置同步的 sidecar
- 配置分两层：
  - 启动配置：`config.yaml`
  - 运行时配置：SQLite `runtime_settings`
- 主请求流：
  - `POST /prometheusalert`
  - `normalize.BuildNotification`
  - 命中命名空间级 Runtime Profile
  - 选择接收器
  - 渲染飞书 / 邮件
  - 记录 `alert_events` 与 `delivery_attempts`
- 监控控制平面：
  - 保存完整监控配置
  - 生成 `vmagent / vmalert / loki / alertmanager / stack yaml`
  - 保存 revision
  - 支持 dry-run / install / rollback / uninstall
  - Java 微服务默认通过 Kubernetes Pod 发现采集；`ScrapeJob.AppPattern` 配置项目应用前缀正则，`ScrapeJob.PortNumber` 配置指标端口。默认值为 `^jt-.*` 和 `8080`，生成指标时固定补充 `workload_type=microservice`、`category=microservice`，避免与中间件混淆。
- 应用目录：
  - 监控内置组件仍走固定模块开关
  - 标准中间件与自定义应用走 `Stack.Applications`
  - 支持自定义 YAML、参数面板和自动识别常改字段
  - 安装/更新必须携带明确的模块或应用 selection；旧客户端缺失 selection 时，只允许根据数据库状态推断本次新启用项，禁止退化为应用整个监控栈。
  - 更新已有 Deployment、StatefulSet、DaemonSet 时，先读取线上资源并保留 selector 等不可变字段，避免旧项目标签与标准模板不同导致 422。

## 编码与修改约束

- 所有 Go 命令都带 `-mod=vendor`。
- 新增启动配置字段时，同时更新：
  - `internal/config/config.go`
  - 配置校验
  - `config/config.example.yaml`
  - 相关测试
- 新增运行时配置字段时，同时更新：
  - `internal/runtimecfg`
  - SQLite 存储键
  - Web API / 页面绑定
- Kubernetes 连接来源由基础设置 `Inspect.Kubernetes.ConnectionMode` 统一控制：`in_cluster` 使用 Alert Forwarder 当前 Pod 的 ServiceAccount，`configured` 使用基础设置 URL/Token/CA。应用部署、监控预检/探测、命名空间列表和巡检禁止自行回退到其他连接。
- 消息模板只允许 Jinja2 风格；不要恢复旧 `${...}` 语法。
- 涉及告警渲染或投递错误时，注意走 `redact` / `sanitizeDeliveryError` 思路，避免凭据泄漏。
- Docker 镜像依赖 `frontend/dist`；改前端后别忘了重新构建静态资源。
- 当前代码分布、已拆分热点和下一阶段边界见 `docs/代码分布与深层优化.md`。

## 测试与风格

- Go 测试命名遵循 `*_test.go`。
- 当前前端没有完整自动化测试套件，变更后至少保证 `pnpm build` 通过。
- Git 提交风格接近 Conventional Commits：常见前缀有 `feat:`, `fix:`, `docs:`, `fix(web):`。

## 发布与环境约定

- 本地 / 内网常用仓库：`docker-inter.e6gpshk.com:8443`
- 线上清单使用仓库：`docker.e6gpshk.com:8443`
- 两个域名可能指向同一后端仓库，但发布时仍要按目标环境清单使用正确域名。
- 线上 `logging` 集群发布时，不要想当然覆盖 `SA / RBAC / PVC / ConfigMap`：
  - 先用 `kubectl get ... -o yaml` 读取线上真实资源
  - 本地清单向线上对齐
  - 再做 `kubectl apply --dry-run=server`
  - 最后 `kubectl apply` + `kubectl rollout status`

## 极兔 UAT 特别说明

- `project/极兔项目/uat/deploy/alert-forwarder-bootstrap.yaml` 现在是对齐线上后的发布源文件。
- `project/极兔项目/uat/deploy/prometheusAlert.yaml` 是历史兼容文件，保留旧命名语义，不应再作为权限与部署真相来源。
- 当前线上实际资源名已统一为：
  - `Deployment/alert-forwarder`
  - `Service/alert-forwarder`
  - `ServiceAccount/alert-forwarder-inspector`

## 修改前建议

- 涉及 Web 控制台、运行时配置、监控控制面时，先读：
  - `CLAUDE.md`
  - `README.md`
  - `docs/监控系统管理.md`
- 涉及线上发布清单时，先核对当前集群真实资源，再改本地文件。
