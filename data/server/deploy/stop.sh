#!/usr/bin/env bash
# 停止时光游戏服
# 用法：bash /data/server/deploy/stop.sh
set -euo pipefail

UNIT=shiguang.service

log() { printf '[%s] %s\n' "$(date '+%H:%M:%S')" "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

[[ "$(id -u)" -eq 0 ]] || die "请用 root 运行"

if ! systemctl cat "$UNIT" >/dev/null 2>&1; then
  log "未安装 $UNIT，无需停止"
  exit 0
fi

log "停止 $UNIT"
systemctl stop "$UNIT"

# 可选：STOP_DISABLE=1 时取消开机自启
if [[ "${STOP_DISABLE:-0}" == "1" ]]; then
  systemctl disable "$UNIT" >/dev/null 2>&1 || true
  log "已取消开机自启"
fi

if systemctl is-active --quiet "$UNIT"; then
  die "停止失败，$UNIT 仍在运行"
fi

log "已停止"
systemctl --no-pager --full status "$UNIT" | head -n 8 || true
