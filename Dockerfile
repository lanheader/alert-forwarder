FROM --platform=$BUILDPLATFORM mirror.gcr.io/library/golang:1.22-alpine AS backend-build

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev

WORKDIR /src

COPY cmd/ ./cmd/
COPY config/ ./config/
COPY internal/ ./internal/
COPY templates/ ./templates/
COPY vendor/ ./vendor/
COPY go.mod go.sum ./

RUN CGO_ENABLED=0 GOOS="${TARGETOS:-$(go env GOOS)}" GOARCH="${TARGETARCH:-$(go env GOARCH)}" go build -mod=vendor -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/alert-forwarder ./cmd/alert-forwarder

FROM docker-inter.e6gpshk.com:8443/e6yun-common/vmagent:v1.144.0 AS vmagent-tools

FROM docker-inter.e6gpshk.com:8443/e6yun-common/vmalert:v1.144.0 AS vmalert-tools

FROM docker-inter.e6gpshk.com:8443/e6yun-common/alertmanager:v0.31.0 AS alertmanager-tools

FROM mirror.gcr.io/library/alpine:3.20

RUN apk add --no-cache ca-certificates nginx \
  && adduser -D -u 10001 alertforwarder \
  && mkdir -p /app /data/nginx/tmp/client /data/nginx/tmp/proxy /data/nginx/tmp/fastcgi /data/nginx/tmp/uwsgi /data/nginx/tmp/scgi /data/nginx/logs /usr/share/nginx/html/ui /var/lib/nginx \
  && rm -rf /var/lib/nginx/logs \
  && ln -s /data/nginx/logs /var/lib/nginx/logs \
  && chown -R alertforwarder:alertforwarder /app /data /usr/share/nginx/html /tmp /var/lib/nginx /var/log/nginx /etc/nginx

WORKDIR /app

COPY --from=backend-build /out/alert-forwarder /app/alert-forwarder
COPY --from=vmagent-tools /vmagent-prod /usr/local/bin/vmagent
COPY --from=vmalert-tools /vmalert-prod /usr/local/bin/vmalert
COPY --from=alertmanager-tools /bin/amtool /usr/local/bin/amtool
COPY frontend/dist /usr/share/nginx/html/ui
COPY config/config.example.yaml /app/config.yaml
COPY nginx/nginx.conf /etc/nginx/nginx.conf
COPY docker/start.sh /app/start.sh

RUN chmod +x /app/start.sh

VOLUME ["/data"]

EXPOSE 8080

ENV ALERT_FORWARDER_CONFIG=/app/config.yaml
ENV ALERT_FORWARDER_INTERNAL_LISTEN=127.0.0.1:8081

USER alertforwarder

ENTRYPOINT ["/app/start.sh"]
