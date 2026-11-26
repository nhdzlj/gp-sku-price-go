#!/bin/bash
set -euo pipefail

APP_DIR="${APP_DIR:-/opt/gp-sku-price-go}"
BACKUP_DIR="$APP_DIR/backups"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
TS="$(date +%Y%m%d_%H%M%S)"

mkdir -p "$BACKUP_DIR"
cd "$APP_DIR"

if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

MYSQL_DB="${MYSQL_DB:-gp_sku_price}"
MYSQL_USER="${MYSQL_USER:-root}"
MYSQL_PASSWORD="${MYSQL_PASSWORD:-change_me_mysql_123}"

DB_OUT="$BACKUP_DIR/${MYSQL_DB}_${TS}.sql.gz"
CFG_OUT="$BACKUP_DIR/config_${TS}.tar.gz"
REDIS_OUT="$BACKUP_DIR/redis_${TS}.rdb.gz"

echo "[$(date '+%F %T')] Starting MySQL backup -> $DB_OUT"
docker compose exec -T -e MYSQL_PWD="$MYSQL_PASSWORD" mysql mysqldump \
  --single-transaction \
  --routines \
  --triggers \
  --no-tablespaces \
  -u"$MYSQL_USER" \
  "$MYSQL_DB" | gzip -c > "$DB_OUT"

if docker compose ps --services --filter "status=running" | grep -q "^redis$"; then
  if docker compose exec -T redis redis-cli SAVE >/dev/null 2>&1; then
    TMP_RDB="$BACKUP_DIR/.redis_${TS}.rdb"
    if docker compose cp redis:/data/dump.rdb "$TMP_RDB" >/dev/null 2>&1; then
      gzip -c "$TMP_RDB" > "$REDIS_OUT"
      rm -f "$TMP_RDB"
    fi
  fi
fi

CFG_FILES=()
[ -f accounts.json ] && CFG_FILES+=(accounts.json)
[ -f .env ] && CFG_FILES+=(.env)
if [ ${#CFG_FILES[@]} -gt 0 ]; then
  tar -czf "$CFG_OUT" "${CFG_FILES[@]}"
fi

find "$BACKUP_DIR" -type f \( -name "*.sql.gz" -o -name "config_*.tar.gz" -o -name "redis_*.rdb.gz" \) -mtime +"$RETENTION_DAYS" -delete
echo "[$(date '+%F %T')] Local backup done: $(ls -lh "$DB_OUT" | awk '{print $5}')"
