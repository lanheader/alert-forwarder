#!/bin/sh
set -eu

BACKEND_LISTEN="${ALERT_FORWARDER_INTERNAL_LISTEN:-127.0.0.1:8081}"
BACKEND_CONFIG="${ALERT_FORWARDER_CONFIG:-/app/config.yaml}"

mkdir -p /data/nginx/logs
mkdir -p /data/nginx/tmp/client /data/nginx/tmp/proxy /data/nginx/tmp/fastcgi /data/nginx/tmp/uwsgi /data/nginx/tmp/scgi

/app/alert-forwarder -config "${BACKEND_CONFIG}" -listen "${BACKEND_LISTEN}" &
BACKEND_PID=$!

shutdown() {
  kill -TERM "${BACKEND_PID}" 2>/dev/null || true
}

trap shutdown INT TERM

nginx -g 'daemon off;' &
NGINX_PID=$!

while true; do
  if ! kill -0 "${BACKEND_PID}" 2>/dev/null; then
    wait "${BACKEND_PID}" || true
    kill -TERM "${NGINX_PID}" 2>/dev/null || true
    wait "${NGINX_PID}" || true
    exit 1
  fi

  if ! kill -0 "${NGINX_PID}" 2>/dev/null; then
    wait "${NGINX_PID}" || true
    kill -TERM "${BACKEND_PID}" 2>/dev/null || true
    wait "${BACKEND_PID}" || true
    exit 1
  fi

  sleep 1
done
