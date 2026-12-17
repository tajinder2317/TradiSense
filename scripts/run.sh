#!/usr/bin/env bash

set -Eeuo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
ENGINE_DIR="$ROOT_DIR/engine"
FRONTEND_DIR="$ROOT_DIR/frontend"
ENGINE_PORT=${TRADISENSE_HTTP_PORT:-8000}
FRONTEND_PORT=${TRADISENSE_FRONTEND_PORT:-3000}
LOG_DIR=${TMPDIR:-/tmp}/tradisense
ENGINE_LOG="$LOG_DIR/engine.log"
FRONTEND_LOG="$LOG_DIR/frontend.log"
ENGINE_PID=""
FRONTEND_PID=""

mkdir -p "$LOG_DIR"

stop_port() {
  local port="$1"
  local label="$2"
  if command -v fuser >/dev/null 2>&1; then
    if fuser -n tcp "$port" >/dev/null 2>&1; then
      echo "Stopping stale $label process on port $port..."
      fuser -k -n tcp "$port" >/dev/null 2>&1 || true
      sleep 0.2
    fi
  fi
}

stop_port "$ENGINE_PORT" "Go engine"
stop_port "$FRONTEND_PORT" "Next.js dashboard"

cleanup() {
  trap - EXIT INT TERM
  echo
  echo "Stopping TradiSense..."

  if [[ -n "$FRONTEND_PID" ]] && kill -0 "$FRONTEND_PID" 2>/dev/null; then
    kill -TERM -- "-$FRONTEND_PID" 2>/dev/null || kill -TERM "$FRONTEND_PID" 2>/dev/null || true
  fi

  if [[ -n "$ENGINE_PID" ]] && kill -0 "$ENGINE_PID" 2>/dev/null; then
    kill -TERM -- "-$ENGINE_PID" 2>/dev/null || kill -TERM "$ENGINE_PID" 2>/dev/null || true
  fi

  wait "$FRONTEND_PID" 2>/dev/null || true
  wait "$ENGINE_PID" 2>/dev/null || true
  echo "Stopped."
}

trap cleanup EXIT INT TERM

if [[ ! -d "$FRONTEND_DIR/node_modules" ]]; then
  echo "Installing frontend dependencies..."
  (cd "$FRONTEND_DIR" && npm ci)
fi

if [[ ! -f "$ROOT_DIR/.venv/bin/python" ]]; then
  echo "Python virtual environment not found; tests are optional."
fi

echo "Starting Go engine on http://127.0.0.1:$ENGINE_PORT"
setsid env TRADISENSE_HTTP_ADDR="127.0.0.1:$ENGINE_PORT" \
  bash -c 'cd "$1" && exec go run ./cmd/tradisense' _ "$ENGINE_DIR" \
  >"$ENGINE_LOG" 2>&1 &
ENGINE_PID=$!

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:$ENGINE_PORT/api/health" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "$ENGINE_PID" 2>/dev/null; then
    echo "Go engine stopped unexpectedly. Log: $ENGINE_LOG"
    cat "$ENGINE_LOG"
    exit 1
  fi
  sleep 0.2
done

if ! curl -fsS "http://127.0.0.1:$ENGINE_PORT/api/health" >/dev/null 2>&1; then
  echo "Go engine did not start on port $ENGINE_PORT. Log: $ENGINE_LOG"
  cat "$ENGINE_LOG"
  exit 1
fi

echo "Starting Next.js dashboard on http://127.0.0.1:$FRONTEND_PORT"
setsid env TRADISENSE_API_URL="http://127.0.0.1:$ENGINE_PORT" \
  bash -c 'cd "$1" && exec npm run dev -- --hostname 127.0.0.1 --port "$2"' _ "$FRONTEND_DIR" "$FRONTEND_PORT" \
  >"$FRONTEND_LOG" 2>&1 &
FRONTEND_PID=$!

for _ in $(seq 1 60); do
  if curl -fsS "http://127.0.0.1:$FRONTEND_PORT" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "$FRONTEND_PID" 2>/dev/null; then
    echo "Next.js stopped unexpectedly. Log: $FRONTEND_LOG"
    cat "$FRONTEND_LOG"
    exit 1
  fi
  sleep 0.25
done

if ! curl -fsS "http://127.0.0.1:$FRONTEND_PORT" >/dev/null 2>&1; then
  echo "Next.js did not start on port $FRONTEND_PORT. Log: $FRONTEND_LOG"
  cat "$FRONTEND_LOG"
  exit 1
fi

echo
echo "TradiSense is running"
echo "Dashboard:  http://127.0.0.1:$FRONTEND_PORT"
echo "API:        http://127.0.0.1:$ENGINE_PORT"
echo "Engine log: $ENGINE_LOG"
echo "Frontend log: $FRONTEND_LOG"
echo "Press Ctrl+C to stop both services."

wait "$FRONTEND_PID"
