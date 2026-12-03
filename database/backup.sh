#!/usr/bin/env bash
# Бэкап базы Geoxer: database/backups/geoxer-ГГГГММДД-ЧЧММСС.dump (pg_dump, формат custom).
#   ./database/backup.sh             — из папки репозитория (сервис db из compose.yaml)
#   KEEP=14 ./database/backup.sh     — сколько последних бэкапов хранить (по умолчанию 14)
# Для расписания — cron:  0 3 * * *  cd /opt/geoxer && ./database/backup.sh
set -euo pipefail
cd "$(dirname "$0")/.."
KEEP="${KEEP:-14}"
mkdir -p database/backups
file="database/backups/geoxer-$(date +%Y%m%d-%H%M%S).dump"
docker compose exec -T db pg_dump -U geoxer -d geoxer -Fc > "$file.part"
mv "$file.part" "$file"
ls -lh "$file"
ls -1t database/backups/geoxer-*.dump | tail -n +$((KEEP + 1)) | xargs -r rm -f
