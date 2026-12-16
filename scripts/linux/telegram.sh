#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/_lib.sh"

RUN_DIR="$(run_dir)"
mkdir -p "$RUN_DIR"
BIN="$RUN_DIR/telegram"
PID_FILE="$RUN_DIR/telegram.pid"

if [ -f "$PID_FILE" ]; then
  old_pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [ -n "$old_pid" ] && ps -p "$old_pid" -o args= 2>/dev/null | grep -qF "$BIN"; then
    echo "Telegram Engine is already running (pid $old_pid)"
    exit 1
  fi
  rm -f "$PID_FILE"
fi

echo "Building Doratou Telegram Engine..."
go build -o "$BIN" ./cmd/telegram

echo "Starting Doratou Telegram Engine... Press Ctrl+C to stop."
"$BIN" &
pid=$!
echo "$pid" > "$PID_FILE"

cleanup() {
  rm -f "$PID_FILE"
}

shutdown_child() {
  if kill -0 "$pid" 2>/dev/null; then
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
}

trap cleanup EXIT
trap 'shutdown_child; exit 0' SIGINT SIGTERM

wait "$pid"
