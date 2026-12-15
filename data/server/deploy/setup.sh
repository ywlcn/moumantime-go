#!/usr/bin/env bash
# 时光兼容服一键初始化（不改 Nginx，站点请自行配置）
# 用法：bash /data/server/deploy/setup.sh
# 强制重新导入库：FORCE_IMPORT=1 bash /data/server/deploy/setup.sh
set -euo pipefail

MYSQL_ROOT_PASS="${MYSQL_ROOT_PASS:-123456}"
MYSQL_APP_USER="${MYSQL_APP_USER:-shiguang}"
MYSQL_APP_PASS="${MYSQL_APP_PASS:-123456}"
MYSQL_DB="${MYSQL_DB:-shiguang}"
MYSQL_ADDR="${MYSQL_ADDR:-127.0.0.1:3306}"
REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
REDIS_PASS="${REDIS_PASS:-}"
SQL_DIR="${SQL_DIR:-/data/sql}"
PUBLIC_HOST="${PUBLIC_HOST:-1.14.241.32}"
PUBLIC_PORT="${PUBLIC_PORT:-81}"
PUBLIC_URL="${PUBLIC_URL:-http://${PUBLIC_HOST}:${PUBLIC_PORT}}"
FORCE_IMPORT="${FORCE_IMPORT:-0}"

ROOT_DIR=/data
SERVER_DIR=/data/server
WEB_DIR=/data/web
FRONTEND_LINK=/data/frontend
ETC_DIR=/etc/shiguang
STATE_DIR=/var/lib/shiguang-admin
UNIT_SRC="$SERVER_DIR/deploy/shiguang.service"
UNIT_DST=/etc/systemd/system/shiguang.service
BIN="$SERVER_DIR/bin/shiguang"
CRED_FILE=/root/shiguang-setup-credentials.txt

log() { printf '[%s] %s\n' "$(date '+%H:%M:%S')" "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

need_root() {
  [[ "$(id -u)" -eq 0 ]] || die "请用 root 运行：bash $0"
}

mysql_root() {
  mysql -uroot -p"$MYSQL_ROOT_PASS" --protocol=TCP -h127.0.0.1 "$@"
}

detect_public_host() {
  if [[ -n "${PUBLIC_HOST_SET:-}" ]]; then
    return
  fi
  local ip
  ip="$(curl -4 -fsS --max-time 3 https://ifconfig.me 2>/dev/null || true)"
  if [[ -z "$ip" ]]; then
    ip="$(curl -4 -fsS --max-time 3 https://ip.sb 2>/dev/null || true)"
  fi
  if [[ "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    PUBLIC_HOST="$ip"
    PUBLIC_URL="http://${PUBLIC_HOST}:${PUBLIC_PORT}"
  fi
}

ensure_user() {
  if ! id shiguang >/dev/null 2>&1; then
    log "创建系统用户 shiguang"
    useradd --system --home-dir /data/server --shell /sbin/nologin shiguang
  fi
}

ensure_paths() {
  log "对齐前端目录与二进制权限"
  [[ -d "$WEB_DIR/web" ]] || die "缺少客户端目录 $WEB_DIR/web"
  [[ -d "$WEB_DIR/cdn" ]] || die "缺少 CDN 目录 $WEB_DIR/cdn"
  [[ -f "$BIN" ]] || die "缺少二进制 $BIN"
  ln -sfn "$WEB_DIR" "$FRONTEND_LINK"
  # 后台直接放在站点 root（/data/web/web/ht、/data/web/web/gm）即可，无需再软链外层目录
  if [[ -f "$WEB_DIR/web/ht/gm/static/js/defaults-zh_CN.js" ]]; then
    mkdir -p "$WEB_DIR/web/ht/gm/static/js/i18n"
    ln -sfn ../defaults-zh_CN.js "$WEB_DIR/web/ht/gm/static/js/i18n/defaults-zh_CN.js"
  fi
  chmod 755 "$BIN"
  mkdir -p "$SERVER_DIR/runtime/frontend" "$SERVER_DIR/runtime/server"
  mkdir -p "$ETC_DIR" "$STATE_DIR"
  chmod 700 "$ETC_DIR" "$STATE_DIR"
  chown -R shiguang:shiguang "$SERVER_DIR/runtime" "$STATE_DIR"
}

ensure_mysql() {
  log "检查 MySQL"
  mysql_root -e "SELECT 1" >/dev/null || die "无法用 root/$MYSQL_ROOT_PASS 连接 MySQL，请设置 MYSQL_ROOT_PASS"
  /etc/init.d/mysqld status >/dev/null 2>&1 || true
}

import_sql() {
  local dump count
  dump="$(ls -1 "$SQL_DIR"/shiguang*.sql 2>/dev/null | head -n1)"
  [[ -z "$dump" ]] && dump="$(find "$SQL_DIR" -maxdepth 1 -type f -name '*.sql' | sort | head -n1)"
  [[ -n "$dump" ]] || die "未在 $SQL_DIR 找到 .sql 文件"

  log "准备数据库 $MYSQL_DB （导入源: $dump）"
  mysql_root <<SQL
CREATE DATABASE IF NOT EXISTS \`$MYSQL_DB\` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;
CREATE USER IF NOT EXISTS '$MYSQL_APP_USER'@'127.0.0.1' IDENTIFIED BY '$MYSQL_APP_PASS';
CREATE USER IF NOT EXISTS '$MYSQL_APP_USER'@'localhost' IDENTIFIED BY '$MYSQL_APP_PASS';
ALTER USER '$MYSQL_APP_USER'@'127.0.0.1' IDENTIFIED BY '$MYSQL_APP_PASS';
ALTER USER '$MYSQL_APP_USER'@'localhost' IDENTIFIED BY '$MYSQL_APP_PASS';
GRANT SELECT, INSERT, UPDATE, DELETE ON \`$MYSQL_DB\`.* TO '$MYSQL_APP_USER'@'127.0.0.1';
GRANT SELECT, INSERT, UPDATE, DELETE ON \`$MYSQL_DB\`.* TO '$MYSQL_APP_USER'@'localhost';
FLUSH PRIVILEGES;
SQL

  count="$(mysql_root -N -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$MYSQL_DB'")"
  if [[ "$count" != "0" && "$FORCE_IMPORT" != "1" ]]; then
    log "库 $MYSQL_DB 已有 ${count} 张表，跳过导入（强制：FORCE_IMPORT=1）"
    return
  fi

  if [[ "$FORCE_IMPORT" == "1" ]]; then
    log "FORCE_IMPORT=1，重建数据库"
    mysql_root -e "DROP DATABASE IF EXISTS \`$MYSQL_DB\`; CREATE DATABASE \`$MYSQL_DB\` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;"
    mysql_root <<SQL
GRANT SELECT, INSERT, UPDATE, DELETE ON \`$MYSQL_DB\`.* TO '$MYSQL_APP_USER'@'127.0.0.1';
GRANT SELECT, INSERT, UPDATE, DELETE ON \`$MYSQL_DB\`.* TO '$MYSQL_APP_USER'@'localhost';
FLUSH PRIVILEGES;
SQL
  fi

  log "导入 SQL（约 60MB，可能需要一两分钟）..."
  mysql_root --default-character-set=utf8mb4 "$MYSQL_DB" < "$dump"
  log "SQL 导入完成"
}

write_storage_config() {
  log "写入 $ETC_DIR/storage.json"
  umask 077
  cat > "$ETC_DIR/storage.json" <<JSON
{
  "mysql_user": "$MYSQL_APP_USER",
  "mysql_password": "$MYSQL_APP_PASS",
  "mysql_address": "$MYSQL_ADDR",
  "mysql_database": "$MYSQL_DB",
  "redis_address": "$REDIS_ADDR",
  "redis_password": "$REDIS_PASS"
}
JSON
  chmod 600 "$ETC_DIR/storage.json"
  chown root:root "$ETC_DIR/storage.json"
  grant_service_read
}

write_admin_token() {
  local token
  if [[ -f "$ETC_DIR/admin-token" && -s "$ETC_DIR/admin-token" ]]; then
    log "保留已有 admin-token"
    token="$(tr -d '\n' < "$ETC_DIR/admin-token")"
  else
    token="$(openssl rand -hex 32)"
    printf '%s' "$token" > "$ETC_DIR/admin-token"
    chmod 600 "$ETC_DIR/admin-token"
    chown root:root "$ETC_DIR/admin-token"
    log "已生成 admin-token"
  fi

  if [[ ! -f "$ETC_DIR/admin.json" ]]; then
    local hash
    hash="$(php -r 'echo password_hash("Admin@ChangeMe", PASSWORD_DEFAULT);')"
    cat > "$ETC_DIR/admin.json" <<JSON
{
  "username": "operator",
  "passwordHash": "$hash",
  "apiUrl": "http://127.0.0.1:18890",
  "apiToken": "$token",
  "stateDir": "$STATE_DIR"
}
JSON
    chmod 600 "$ETC_DIR/admin.json"
    chown root:root "$ETC_DIR/admin.json"
    log "已生成运营后台配置（默认密码 Admin@ChangeMe，请尽快修改）"
  else
    log "保留已有 admin.json"
  fi
  grant_service_read
}

# systemd 219 没有 LoadCredential，shiguang（以及 PHP 的 www）必须能直接读密钥文件。
grant_service_read() {
  [[ -d "$ETC_DIR" ]] || return 0
  if ! command -v setfacl >/dev/null 2>&1; then
    log "未找到 setfacl，改用组权限"
    chgrp shiguang "$ETC_DIR"
    chmod 750 "$ETC_DIR"
    for f in "$ETC_DIR/storage.json" "$ETC_DIR/admin-token"; do
      [[ -f "$f" ]] || continue
      chgrp shiguang "$f"
      chmod 640 "$f"
    done
    return 0
  fi
  setfacl -m u:shiguang:rx "$ETC_DIR"
  [[ -f "$ETC_DIR/storage.json" ]] && setfacl -m u:shiguang:r "$ETC_DIR/storage.json"
  if [[ -f "$ETC_DIR/admin-token" ]]; then
    setfacl -m u:shiguang:r "$ETC_DIR/admin-token"
    if id www >/dev/null 2>&1; then
      setfacl -m u:www:rx "$ETC_DIR"
      setfacl -m u:www:r "$ETC_DIR/admin-token"
    fi
  fi
}

install_unit() {
  log "安装 systemd 单元（不启动；public-url=$PUBLIC_URL, root=/data）"
  [[ -f "$UNIT_SRC" ]] || die "缺少 $UNIT_SRC"
  # -root 必须指向同时包含 server/ 与 frontend/ 的目录
  sed \
    -e "s|-public-url http://[^ ]*|-public-url ${PUBLIC_URL}|" \
    -e "s|-root /data/server/runtime|-root /data|" \
    "$UNIT_SRC" > "$UNIT_DST"
  systemctl daemon-reload
}

ensure_redis() {
  log "检查 Redis"
  redis-cli -h 127.0.0.1 -p 6379 ping | grep -q PONG || die "Redis 未响应"
  if ! redis-cli CONFIG GET appendonly | awk 'NR==2{exit $0!="yes"}'; then
    log "开启 Redis AOF"
    redis-cli CONFIG SET appendonly yes >/dev/null || true
  fi
}

write_creds() {
  umask 077
  cat > "$CRED_FILE" <<EOF
# 由 setup.sh 生成，请妥善保管后删除本文件
public_url=$PUBLIC_URL
mysql_database=$MYSQL_DB
mysql_user=$MYSQL_APP_USER
mysql_password=$MYSQL_APP_PASS
mysql_address=$MYSQL_ADDR
redis_address=$REDIS_ADDR
storage_config=$ETC_DIR/storage.json
admin_token_file=$ETC_DIR/admin-token
admin_config=$ETC_DIR/admin.json
admin_default_user=operator
admin_default_password=Admin@ChangeMe
EOF
  chmod 600 "$CRED_FILE"
}

main() {
  need_root
  detect_public_host
  log "开始配置，入口将为 $PUBLIC_URL"
  ensure_user
  ensure_paths
  ensure_mysql
  ensure_redis
  import_sql
  write_storage_config
  write_admin_token
  install_unit
  write_creds

  cat <<EOF

========== 配置完成（未启动游戏） ==========
凭据摘要: $CRED_FILE
systemd:  已安装，未启动

启动/停止:
  bash /data/server/deploy/start.sh
  bash /data/server/deploy/stop.sh

Nginx 请自行配置。public-url 当前为: $PUBLIC_URL
==============================
EOF
}

main "$@"
