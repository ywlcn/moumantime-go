#!/usr/bin/env bash
# 时光游戏服看门狗：进程不在或健康检查连续失败时拉起。
# systemctl stop 之后保持停止，不会被这里重新启动。
set -u

UNIT=shiguang.service
HEALTH_URL=http://127.0.0.1:18880/health
STATE_DIR=/var/lib/shiguang-admin
FAIL_FILE=$STATE_DIR/watchdog-fails
STAMP_FILE=$STATE_DIR/watchdog-last-restart
MAX_FAILS=3
GRACE_US=90000000
COOLDOWN=60

log() { logger -t shiguang-watchdog -- "$*"; }
prop() { systemctl show -p "$1" "$UNIT" 2>/dev/null | sed -n "s/^$1=//p"; }

[[ "$(id -u)" -eq 0 ]] || exit 0
systemctl cat "$UNIT" >/dev/null 2>&1 || exit 0
systemctl is-enabled --quiet "$UNIT" || exit 0
mkdir -p "$STATE_DIR"

recent_restart() {
  [[ -f "$STAMP_FILE" ]] || return 1
  local now last
  now=$(date +%s)
  last=$(cat "$STAMP_FILE" 2>/dev/null || echo 0)
  (( now - last < COOLDOWN ))
}

within_grace() {
  local enter now
  enter=$(prop ActiveEnterTimestampMonotonic)
  [[ "$enter" =~ ^[0-9]+$ ]] || return 1
  (( enter > 0 )) || return 1
  now=$(awk '{printf "%d", $1 * 1000000}' /proc/uptime)
  (( now - enter < GRACE_US ))
}

pull_up() {
  local why=$1
  if recent_restart; then
    log "$why，距离上次拉起不足 ${COOLDOWN}s，跳过"
    return 0
  fi
  date +%s > "$STAMP_FILE"
  rm -f "$FAIL_FILE"
  log "$why，正在拉起"
  systemctl reset-failed "$UNIT" >/dev/null 2>&1 || true
  systemctl start "$UNIT"
}

state=$(systemctl is-active "$UNIT" 2>/dev/null || true)
case "$state" in
  activating|deactivating|reloading)
    exit 0
    ;;
  failed)
    pull_up "服务状态为 failed"
    exit 0
    ;;
  inactive)
    result=$(prop Result)
    [[ -n "$result" ]] || result=success
    if [[ "$result" != "success" ]]; then
      pull_up "进程已退出（$result）"
    fi
    exit 0
    ;;
  active)
    ;;
  *)
    exit 0
    ;;
esac

if within_grace; then
  rm -f "$FAIL_FILE"
  exit 0
fi

if curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null 2>&1; then
  rm -f "$FAIL_FILE"
  exit 0
fi

fails=0
[[ -f "$FAIL_FILE" ]] && fails=$(cat "$FAIL_FILE" 2>/dev/null || echo 0)
[[ "$fails" =~ ^[0-9]+$ ]] || fails=0
fails=$((fails + 1))
echo "$fails" > "$FAIL_FILE"
if (( fails >= MAX_FAILS )); then
  pull_up "健康检查连续失败 ${fails} 次"
else
  log "健康检查失败 ${fails}/${MAX_FAILS}"
fi
