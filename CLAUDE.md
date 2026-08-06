# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`alert-forwarder` is an alert forwarding and monitoring-control platform. The primary inbound path is `POST /prometheusalert` (standard Alertmanager webhook JSON), which it normalizes, routes, renders, and delivers to Feishu and Email. A login-protected web console manages alert history, notification templates/receivers, inspection reports, and the full monitoring stack (VictoriaMetrics, vmagent, vmalert, Alertmanager, Grafana, Loki, etc.).

## Current project state

This repo is no longer just a "webhook forwarder". As of **2026-07-27**, the current implementation is:

- alert forwarding + runtime receiver/template management
- SQLite-backed web console
- monitoring control plane (rules, scrape jobs, Alertmanager, install/revision/deploy flow)
- app-store style catalog for both built-in monitoring modules and standard middleware templates
- custom YAML application import with parameter extraction ("paste/upload YAML -> detect frequently changed fields -> render config panel")

The current web console can manage:

- alert templates and namespace-scoped runtime profiles
- Feishu / Email receivers
- inspection reports and alert history
- monitoring stack draft / preview / publish / deploy
- standard middleware catalog: `nacos`, `apollo`, `redis`, `rabbitmq`, `zookeeper`, `zkui`, `storm`, `xxljob`, `vsftpd`, `nginx`

## Recent evolution snapshot

Use this as historical context when deciding whether a document is current or stale:

- `2026-07-20`: initial replacement design for legacy `prometheus-alert-center` / `prometheus-alert`, preserving `/prometheusalert`
- `2026-07-20`: SQLite + web-console design drafted
- `2026-07-23` to `2026-07-24`: runtime settings, web auth, monitoring control plane, config-sync sidecars, app-store, Kubernetes bootstrap landed
- `2026-07-27`: standard middleware catalog, custom YAML parameterization, and Jitu UAT `logging` deployment file alignment completed

## Document priority

When sources disagree, prefer them in this order:

1. current code
2. this `CLAUDE.md`
3. `AGENTS.md`
4. `README.md`
5. `docs/监控系统管理.md`
6. historical design docs under `docs/superpowers/specs/2026-07-20-*`

The `2026-07-20` design docs are useful background, but they are **not** the source of truth anymore. Some constraints in those docs were intentionally surpassed by later implementation.

## Commands

All Go commands require `-mod=vendor` (dependencies are vendored, no network fetch).

```bash
# build / vet
go build -mod=vendor ./...
go vet -mod=vendor ./...

# run all tests
go test -mod=vendor ./...

# run a single package / test
go test -mod=vendor ./internal/apps/forwarding/impl/router/ -v
go test -mod=vendor ./internal/apps/forwarding/impl/renderer/ -run TestFeishu -v

# run locally (needs a session secret for the web console)
export WEB_SESSION_SECRET="dev-session-secret"
go run -mod=vendor ./cmd/alert-forwarder -config ./config/config.example.yaml

# frontend (Vue 3 + Element Plus + Vite, pnpm) — build before docker
cd frontend && pnpm install && pnpm run build

# docker image (multi-arch, embeds frontend/dist)
docker buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION=v... -t alert-forwarder:latest .

# offline/release image (cross-compiled binaries, no public base images)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -ldflags="-s -w -X main.version=v..." -o build/release/amd64/alert-forwarder ./cmd/alert-forwarder
docker buildx build --platform linux/amd64,linux/arm64 -f Dockerfile.release -t alert-forwarder:version --push .
```

`go.mod` targets go 1.22. SQLite is `modernc.org/sqlite` (pure Go), so builds are `CGO_ENABLED=0`.

## Two process modes

`cmd/alert-forwarder/main.go` runs in two modes selected by `-mode`:

- **`server`** (default): the HTTP service — webhook ingestion, web console, monitoring control plane.
- **`config-sync`**: a sidecar that polls Alert Forwarder's bearer-token config-proxy endpoints and reloads a single component's config on disk (`-sync-component` = `vmagent|vmalert|alertmanager|loki`). Used with `-sync-once` for one-shot bootstrap. See `internal/apps/monitoring/impl/service_syncer.go`.

## Two configuration layers

This split is central to the codebase — confusing them causes most bugs:

1. **Startup config** (`internal/config`): YAML loaded via `-config`, with `${VAR}` env expansion (`expandEnvPlaceholders`). Strict decode (`KnownFields(true)`) + `Validate()`. Covers server listen, SQLite path, web admin, providers, inspection data sources. **Receivers are no longer configured here** — they live in runtime config.
2. **Runtime config** (`internal/runtimecfg`): persisted in the SQLite `runtime_settings` table as one JSON row per key (`store.go`). Holds receivers, per-namespace alert profiles, message templates, colors, retention days, inspection overrides. Saved from the web console and **applied immediately** — the in-memory snapshot (`Manager.Current()`) is refreshed on save with no restart. `UpdateRuntimeSettings` re-syncs `expire_at` on existing rows when `retention_days` changes.

`service.Service` merges the two at use time (e.g. `mergeConfigWithRuntimeSettings` for inspection).

## Request flow (`POST /prometheusalert`)

`api.handlePrometheusAlert` → `impl.Service.Handle` (`internal/apps/forwarding/impl/service.go`):

1. Filter alerts by namespace exclusion rules (`AlertFilters`).
2. `normalize.BuildNotification` produces a `model.Notification`.
3. Resolve the alert config: match a `RuntimeProfile` by namespace, else fall back to the default profile.
4. Select receivers from the profile's `ReceiverIDs`, falling back to enabled default receivers.
5. Per receiver: render (Feishu card or Email HTML+subject) → send → record delivery attempt.
6. Persist `alert_events` + `delivery_attempts` (best-effort; storage failures are logged, never block delivery).

If a profile is disabled, the event is still persisted but not delivered. If all selected deliveries fail, `Handle` returns `errAllSelectedDeliveriesFailed`.

## Rendering and templates

`internal/apps/forwarding/impl/renderer` renders Feishu cards and Email HTML. Message templates use **Jinja2 syntax** via `pongo2/v6` (`github.com/flosch/pongo2/v6`, vendored):

- `{{ webhook.commonLabels.app }}`, `{% for alert in webhook.alerts %}…{% endfor %}`, `{% if … %}`, index access `webhook.alerts.0.labels.instance`, bracket access for dotted keys `webhook.commonLabels["app.kubernetes.io/name"]`.
- Legacy `${...}` / `${for}` syntax is **rejected** at render and validation time (`usesLegacyTemplateSyntax`). When editing templates, keep this rejection in place.
- `renderer.ValidateRuntimeTemplateSyntax` runs before any runtime-settings save.

The Vue SPA is the only Web View. `templates/embed.go` now embeds only the email template.

## Web console and auth

- `internal/webauth`: bcrypt password check + signed cookie sessions (`SessionManager` keyed off `web.session_secret`).
- `internal/apps/console/api` registers `/api/web/*` JSON endpoints. State-changing endpoints require a CSRF token in addition to the session cookie.
- `internal/httpjson` is the shared JSON decode/response/error layer. Do not duplicate these helpers inside an app API package.
- Vue 3 (`frontend/`) owns login and all console pages; `vite build` outputs to `frontend/dist`, served by nginx under `/ui/`.

## Monitoring control plane (`internal/apps/monitoring`)

The most complex subsystem. `Controller` manages monitoring-stack configuration stored in SQLite (`monitoring_configs`, `monitoring_revisions`, `monitoring_deployments`):

- Draft → preview → publish flow. Publishing renders an **immutable revision** (`Render`), supports Kubernetes dry-run, records deployments, and allows rollback.
- Published configs are served to sidecars/components via bearer-token endpoints registered in `internal/apps/forwarding/api/server.go`: `/api/config/v1/vmagent/scrape.yml`, `/api/config/v1/vmalert/rules.yml`, `/api/config/v1/bundle/{component}`, `/api/config/v1/http-sd/`.
- `validate.go` validates generated YAML before publish; `defaults.go` holds component defaults; `templates/` holds generation templates.
- The app store now has **two layers**:
  - built-in monitoring modules controlled by `Stack.Modules`
  - standard/custom applications controlled by `Stack.Applications`
- `ApplicationSpec` + `ApplicationParameter` support a parameterized application catalog and imported YAML manifests.
- `application_editor.go` is the parameter extraction path for user-imported YAML.
- `resource_manifest.go` in the monitoring root package is the single source of truth for Kubernetes resource mapping and YAML parsing; `impl` only performs Kubernetes API operations.
- Install/update requests must target an explicit module/application selection. Legacy requests without selection may infer only newly-enabled items from persisted state and must never fall back to applying the whole stack.
- Existing Deployment, StatefulSet, and DaemonSet updates preserve live immutable selectors; StatefulSets also preserve service and volume-template identity before server-side apply.
- Java microservice scraping uses Kubernetes pod discovery. `ScrapeJob.AppPattern` is the project-specific `app` label regex and `ScrapeJob.PortNumber` is the metrics port; defaults are `^jt-.*` and `8080`. Generated targets receive `workload_type=microservice` and `category=microservice` so middleware and microservice alerts stay isolated.

## Inspection reports (`internal/apps/inspection`)

`Collector` queries VictoriaMetrics (the config field is still named `prometheus` for compatibility), Loki, and Kubernetes to produce inspection reports used by `/ui/report`. Data-source settings come from runtime config overlaid on startup config.

## Storage (`internal/storage`)

- `OpenSQLite` opens via `modernc.org/sqlite` with `MaxOpenConns(1)`, WAL + `synchronous=NORMAL` for file DBs, `foreign_keys=ON`, `busy_timeout=5000ms`. `:memory:` paths skip WAL.
- `migrate.go` owns schema; `alerts_repo.go` and `test_messages_repo.go` are the repos. Tests use `:memory:` SQLite.
- Retention: new rows get `expire_at = created_at + retention_days`. A background loop in `main.go` runs cleanup once at startup then hourly (`CleanupExpiredHistory`).

## Gotchas

- **Always pass `-mod=vendor`.** Commands without it will fail in offline/CI environments.
- The Docker runtime is **two processes** behind one container: nginx (serves the Vue SPA + proxies) and the Go backend on `127.0.0.1:8081` (`docker/start.sh`, `ALERT_FORWARDER_INTERNAL_LISTEN`). The `-listen` flag overrides the configured listen address.
- `config.Load` rejects unknown YAML keys (`KnownFields(true)`). Adding a config field requires updating both the struct and any validation.
- Secrets (Feishu webhook URLs, secrets, SMTP creds) live in runtime config / receivers, **not** `config.yaml`. `internal/redact` scrubs them from logs and error messages — route delivery errors through `sanitizeDeliveryError`.
- Kubernetes access always uses the URL/token/CA stored in base settings. Historical `Inspect.Kubernetes.ConnectionMode=in_cluster` values are migration inputs only and must normalize to `configured`. Monitoring deploys/probes, namespace discovery, and inspection must all use `internal/kubeaccess`; reading the Pod ServiceAccount or silently falling back to the current cluster is forbidden.
- Default web credentials (`admin` / `change-me`) are demo-only; production must set `web.admin_password_hash` (bcrypt), `web.session_secret`, `storage.sqlite_path`.
- The frontend build artifact `frontend/dist` is part of the container/runtime contract. After frontend changes, rebuild it before Docker packaging.
- The project now maintains both `AGENTS.md` and `CLAUDE.md`. When making large architectural or deployment-flow changes, update **both** files.
- Production Go files under `internal/apps` have a 1300-line architecture-test budget. Split by responsibility inside the same app/package instead of adding empty layers. See `docs/代码分布与深层优化.md` for the current hotspots and boundaries.

## Deployment environment conventions

- Local / intra-network image registry commonly used on this machine: `docker-inter.e6gpshk.com:8443`
- Production deployment manifests use: `docker.e6gpshk.com:8443`
- These two hostnames may point at the same backend registry, but **manifest files should still keep the environment-appropriate hostname**.
- For live Kubernetes updates, do not assume local YAML is authoritative. First inspect the live cluster, then align local files, then `kubectl apply --dry-run=server`, then actual apply.

## Jitu UAT logging notes

For the Jitu UAT `logging` environment:

- authoritative local deployment source: `project/极兔项目/uat/deploy/alert-forwarder-bootstrap.yaml`
- legacy compatibility file only: `project/极兔项目/uat/deploy/prometheusAlert.yaml`
- live resource names are already unified to:
  - `Deployment/alert-forwarder`
  - `Service/alert-forwarder`
  - `ServiceAccount/alert-forwarder-inspector`

When updating that environment, prefer exporting the live `Deployment / Service / SA / RBAC / PVC / ConfigMap` first, then align local files to live state before release.
