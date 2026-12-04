#!/usr/bin/env bash
# Бэкап базы Geoxer: services/postgres/backups/geoxer-ГГГГММДД-ЧЧММСС.dump (pg_dump, формат custom).
#   ./services/postgres/backup.sh             — из папки репозитория (сервис postgres из compose.yaml)
#   KEEP=14 ./services/postgres/backup.sh     — сколько последних бэкапов хранить (по умолчанию 14)
# Для расписания — cron:  0 3 * * *  cd /opt/geoxer && ./services/postgres/backup.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
KEEP="${KEEP:-14}"
mkdir -p services/postgres/backups
file="services/postgres/backups/geoxer-$(date +%Y%m%d-%H%M%S).dump"
docker compose exec -T postgres pg_dump -U geoxer -d geoxer -Fc > "$file.part"
mv "$file.part" "$file"
ls -lh "$file"
ls -1t services/postgres/backups/geoxer-*.dump | tail -n +$((KEEP + 1)) | xargs -r rm -f
