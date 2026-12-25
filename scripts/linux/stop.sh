#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/_lib.sh"

RUN_DIR="$(run_dir)"
PID_FILE="$RUN_DIR/app.pid"

if [ -f "$PID_FILE" ]; then
  pid="$(cat "$PID_FILE")"
  # Only kill the PID if it really is our binary (works on Linux and macOS).
  if ps -p "$pid" -o args= 2>/dev/null | grep -qF "$RUN_DIR/app"; then
    kill "$pid"
    echo "Stopped application (pid $pid)"
  else
    echo "Application is not running"
  fi
  rm -f "$PID_FILE"
else
  echo "Application is not running"
fi

# Stop worker processes if running
for w in email sms; do
  w_pid_file="$RUN_DIR/worker-$w.pid"
  if [ -f "$w_pid_file" ]; then
    w_pid="$(cat "$w_pid_file")"
    if kill -0 "$w_pid" 2>/dev/null; then
      kill "$w_pid" 2>/dev/null
      echo "Stopped worker $w (pid $w_pid)"
    fi
    rm -f "$w_pid_file"
  fi
done

# Stop Telegram Engine process if running
tg_pid_file="$RUN_DIR/telegram.pid"
if [ -f "$tg_pid_file" ]; then
  tg_pid="$(cat "$tg_pid_file" 2>/dev/null || true)"
  if [ -n "$tg_pid" ] && ps -p "$tg_pid" -o args= 2>/dev/null | grep -qF "$RUN_DIR/telegram"; then
    kill "$tg_pid" 2>/dev/null
    echo "Stopped telegram engine (pid $tg_pid)"
  fi
  rm -f "$tg_pid_file"
fi
