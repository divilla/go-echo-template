#!/usr/bin/env bash
set -euo pipefail

ensure_apih() {
  if command -v apih >/dev/null 2>&1; then
    return
  fi

  go install github.com/divilla/apihydra/cmd/apih@latest

  local gobin
  gobin="$(go env GOBIN)"
  if [ -z "${gobin}" ]; then
    gobin="$(go env GOPATH)/bin"
  fi
  export PATH="${gobin}:${PATH}"
}

resolve_host_port() {
  local host="${APP_HOST:-}"
  local port="${APP_PORT:-}"

  if [ -f .env ]; then
    if [ -z "${host}" ]; then
      host="$(. ./.env >/dev/null 2>&1; printf '%s' "${APP_HOST:-}")"
    fi
    if [ -z "${port}" ]; then
      port="$(. ./.env >/dev/null 2>&1; printf '%s' "${APP_PORT:-}")"
    fi
  fi

  host="${host:-localhost}"
  port="${port:-8080}"

  case "${host}" in
    0.0.0.0|::|"[::]") host="localhost" ;;
  esac

  SERVER_HOST="${host}"
  SERVER_PORT="${port}"
}

server_pid=""
tmp_bin=""
server_log=""

cleanup() {
  if [ -n "${server_pid}" ] && kill -0 "${server_pid}" 2>/dev/null; then
    kill "${server_pid}" 2>/dev/null || true
    wait "${server_pid}" 2>/dev/null || true
  fi
  if [ -n "${tmp_bin}" ]; then
    rm -f "${tmp_bin}"
  fi
  if [ -n "${server_log}" ]; then
    rm -f "${server_log}"
  fi
}

ensure_server_running() {
  local health_url="http://${SERVER_HOST}:${SERVER_PORT}/healthz"
  local ready_url="http://${SERVER_HOST}:${SERVER_PORT}/readyz"

  if curl -fsS "${health_url}" >/dev/null 2>&1; then
    if ! curl -fsS "${ready_url}" >/dev/null 2>&1; then
      echo "Server is running at http://${SERVER_HOST}:${SERVER_PORT} but /readyz failed (check PostgreSQL)" >&2
      exit 1
    fi
    return
  fi

  tmp_bin="$(mktemp "${TMPDIR:-/tmp}/go-echo-template-server.XXXXXX")"
  server_log="$(mktemp "${TMPDIR:-/tmp}/go-echo-template-server-log.XXXXXX")"

  CGO_ENABLED=0 go build -o "${tmp_bin}" ./cmd/server
  "${tmp_bin}" >"${server_log}" 2>&1 &
  server_pid=$!

  local i
  for ((i = 0; i < 60; i++)); do
    if curl -fsS "${ready_url}" >/dev/null 2>&1; then
      return
    fi
    if ! kill -0 "${server_pid}" 2>/dev/null; then
      echo "Server exited unexpectedly before becoming ready:" >&2
      cat "${server_log}" >&2
      exit 1
    fi
    sleep 0.25
  done

  echo "Timed out waiting for server readiness at ${ready_url}:" >&2
  cat "${server_log}" >&2
  exit 1
}

trap cleanup EXIT INT TERM

ensure_apih
resolve_host_port
ensure_server_running

if [ "$#" -eq 0 ]; then
  set -- int-tests
fi

status=0
apih "$@" || status=$?
exit "${status}"
