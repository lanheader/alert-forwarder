# Alert Forwarder 多 App 架构

## 设计基准

项目采用模块化单体，并参考 `service-cmdb/apps` 的组织方式。每个业务 App 只保留三个清晰边界：

```text
app/
├── *.go        # 领域模型、请求对象、Service 接口和领域规则
├── api/        # HTTP Controller，仅依赖 App 根包接口
└── impl/       # Service、DAO、外部客户端和内部实现
```

这不是按技术名无限拆目录的传统 MVC。App 根包就是稳定契约，`api` 和 `impl` 分别位于契约两侧。

## 当前目录

```text
internal/apps/
├── forwarding/
│   ├── api/        # Webhook、健康检查、配置代理入口
│   ├── impl/       # 转发编排及 normalize/router/notifier/renderer
│   └── *.go        # Alertmanager、Notification、DeliveryResult
├── console/
│   ├── api/        # 会话、设置、历史、接收器等 JSON API
│   ├── impl/       # 历史记录 SQLite Repository
│   └── *.go        # Console Service 与历史查询契约
├── monitoring/
│   ├── api/        # 应用商店、规则、采集、发布和集群操作 API
│   ├── impl/       # Controller、SQLite、Kubernetes、MetricsQL、同步器
│   ├── templates/  # 初始化告警规则和监控栈模板
│   └── *.go        # 配置模型、应用目录、清单生成和校验规则
└── inspection/
    ├── api/        # 巡检报告导出 Controller
    ├── impl/       # Kubernetes、VictoriaMetrics、Loki 采集实现
    └── *.go        # 巡检模型、Service 接口和 Markdown 输出
```

前端页面统一由 Vue 负责：

```text
frontend/src/apps/
├── console/views/
├── monitoring/views/
└── inspection/views/
```

Go 后端不再维护 `templates/web`、`view_*` 或 `/ui/*` 服务端页面。Nginx 提供 `frontend/dist`，Go 只提供 `/api/*`、Webhook、健康检查和配置代理。

## 依赖方向

```text
api  -> App 根包 <- impl
              ^
              |
             main 负责组装
```

- App 根包不能导入自身 `api` 或 `impl`。
- `api` 不能导入自身 `impl`，只通过根包 Service 接口工作。
- `impl` 不能导入自身 `api`。
- `cmd/alert-forwarder/main.go` 创建具体实现并完成依赖注入。
- 跨 App 调用优先依赖目标 App 根包接口；HTTP Controller 不下沉到 Service。

以上规则由 `internal/apps/architecture_test.go` 自动检查。

## 功能放置

- 新增 HTTP 接口：放入对应 App 的 `api/`。
- 新增业务模型、接口或纯领域规则：放入 App 根包。
- 新增数据库、Kubernetes、第三方服务或业务实现：放入 App 的 `impl/`。
- 新增 Vue 页面：放入 `frontend/src/apps/<app>/views/`。
- 只有多个 App 稳定共用的能力，才提升到 `internal/config`、`runtimecfg`、`storage` 等公共包。

## 验证命令

```bash
go test -mod=vendor ./...
go build -mod=vendor ./...
pnpm --dir frontend build
```
