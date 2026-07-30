# Alert Forwarder 多 App MVC 架构

## 目标

项目使用模块化单体架构。所有能力仍在同一个进程和镜像内运行，但代码按业务 App 隔离，避免控制台、告警转发、监控控制面和巡检报告相互侵入。

本次重构不改变 HTTP 路径、JSON 字段、SQLite 表、运行时配置键、Kubernetes 资源名称和前端路由。

## App 划分

```text
internal/apps/
├── forwarding/
│   ├── controller/   # POST /prometheusalert、状态与配置代理入口
│   ├── model/        # AlertmanagerWebhook、Notification、DeliveryResult
│   ├── service/      # 告警过滤、配置匹配、投递编排、历史清理
│   ├── view/         # 飞书卡片、邮件 HTML、模板校验
│   ├── normalize/    # Webhook 到 Notification 的领域转换
│   ├── router/       # 接收器选择
│   └── notifier/     # 飞书与邮件基础设施适配器
├── console/
│   ├── controller_*  # 登录、页面、JSON API、监控与接收器控制器
│   ├── model_*       # 表单 DTO 与 ViewModel
│   ├── repository_*  # 控制台使用的数据访问适配器
│   └── view_*        # 模板、静态资源和报告 Presenter
├── monitoring/
│   ├── model*        # 监控配置、应用、规则、发布版本
│   ├── service*      # 配置编排、应用参数化、同步、探针和校验
│   ├── repository_*  # SQLite、Kubernetes、VictoriaMetrics 访问
│   └── view_*        # YAML、Stack 和组件清单生成
└── inspection/
    ├── model.go      # 巡检报告领域模型
    ├── service*      # Kubernetes、VictoriaMetrics、Loki 数据采集
    └── view_*        # Markdown 报告渲染
```

前端 View 同样按 App 划分：

```text
frontend/src/apps/
├── console/views/
├── monitoring/views/
└── inspection/views/
```

共享组件保留在 `frontend/src/components`，共享 API 客户端保留在 `frontend/src/api`。

## 依赖方向

```text
Controller -> Service -> Model
                    -> Repository
                    -> View
```

- Controller 只负责协议解析、鉴权、参数校验和响应状态码。
- Service 负责业务流程，不得依赖 HTTP Controller。
- Model 不依赖 Controller、View 或具体基础设施。
- Repository 封装 SQLite、Kubernetes、VictoriaMetrics 和 Loki 访问。
- View 负责飞书、邮件、YAML、Markdown 和页面展示模型。
- `internal/config`、`runtimecfg`、`storage`、`logging`、`metrics`、`webauth` 是跨 App 公共基础层。

## 跨 App 协作

- forwarding Service 可以调用 inspection 的公开 Service 生成巡检报告。
- console Controller 通过接口调用 forwarding Service、monitoring Service 和 inspection Model。
- monitoring 与 inspection 不允许依赖 console。
- App 之间优先传递公开 Model，不传递 `http.Request`、页面表单或数据库行对象。

## 新增功能放置规则

- 新增告警接收或投递能力：放到 `apps/forwarding`。
- 新增控制台页面或 API：Controller 放到 `apps/console/controller_*`，DTO 放到 `model_*`。
- 新增中间件模板、监控组件、规则或发布逻辑：放到 `apps/monitoring` 对应层文件。
- 新增巡检指标或报告章节：采集放到 `apps/inspection/service_*`，展示放到 `view_*`。
- 只有两个以上 App 都需要的稳定能力，才允许提升到 `internal` 公共层。

## 验证命令

```bash
go test -mod=vendor ./...
go build -mod=vendor ./...
pnpm --dir frontend build
```
