#!/usr/bin/env bash
# 启动时光游戏服
# 用法：bash /data/server/deploy/start.sh
set -euo pipefail

UNIT=shiguang.service
UNIT_SRC=/data/server/deploy/shiguang.service
UNIT_DST=/etc/systemd/system/shiguang.service
HEALTH_URL=http://127.0.0.1:18880/health

log() { printf '[%s] %s\n' "$(date '+%H:%M:%S')" "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

[[ "$(id -u)" -eq 0 ]] || die "请用 root 运行"

[[ -x /data/server/bin/shiguang ]] || chmod 755 /data/server/bin/shiguang
[[ -f /etc/shiguang/storage.json ]] || die "缺少 /etc/shiguang/storage.json，请先运行 setup.sh"
[[ -f /etc/shiguang/admin-token ]] || die "缺少 /etc/shiguang/admin-token，请先运行 setup.sh"

if [[ ! -f "$UNIT_DST" ]]; then
  [[ -f "$UNIT_SRC" ]] || die "缺少 $UNIT_SRC"
  log "安装 systemd 单元"
  # 与 setup 一致：root=/data；public-url 保留单元文件内已有值，可用 PUBLIC_URL 覆盖
  if [[ -n "${PUBLIC_URL:-}" ]]; then
    sed -e "s|-public-url http://[^ ]*|-public-url ${PUBLIC_URL}|" \
        -e "s|-root /data/server/runtime|-root /data|" \
        "$UNIT_SRC" > "$UNIT_DST"
  else
    sed -e "s|-root /data/server/runtime|-root /data|" \
        "$UNIT_SRC" > "$UNIT_DST"
  fi
  systemctl daemon-reload
fi

log "启动 $UNIT"
systemctl enable "$UNIT" >/dev/null 2>&1 || true
install -m 644 /data/server/deploy/shiguang-watchdog.service /data/server/deploy/shiguang-watchdog.timer /etc/systemd/system/
chmod 755 /data/server/deploy/watchdog.sh
systemctl daemon-reload
systemctl enable --now shiguang-watchdog.timer >/dev/null 2>&1 || true
systemctl restart "$UNIT"

for i in $(seq 1 90); do
  if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
    log "启动成功: $(curl -fsS --max-time 2 "$HEALTH_URL")"
    systemctl --no-pager --full status "$UNIT" | head -n 12
    exit 0
  fi
  sleep 1
done

journalctl -u "$UNIT" -n 40 --no-pager || true
die "启动失败，请查看上方日志"
