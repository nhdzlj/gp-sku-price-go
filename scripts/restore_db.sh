#!/bin/bash
set -euo pipefail

if [ $# -lt 1 ]; then
  echo "Usage: $0 <backup_file.sql.gz>"
  exit 1
fi

BACKUP_FILE="$1"
APP_DIR="${APP_DIR:-/opt/gp-sku-price-go}"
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

echo "Restoring $BACKUP_FILE into $MYSQL_DB ..."
gzip -dc "$BACKUP_FILE" | docker compose exec -T -e MYSQL_PWD="$MYSQL_PASSWORD" mysql mysql -u"$MYSQL_USER" "$MYSQL_DB"
echo "Restore complete."
