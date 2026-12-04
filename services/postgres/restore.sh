#!/usr/bin/env bash
# Восстановление базы Geoxer из бэкапа: ./services/postgres/restore.sh services/postgres/backups/geoxer-….dump
# ВНИМАНИЕ: текущие данные базы заменяются. Сервер API на время останавливается.
set -euo pipefail
cd "$(dirname "$0")/../.."
file="${1:?Укажите файл бэкапа: ./services/postgres/restore.sh services/postgres/backups/….dump}"
[[ -s "$file" ]] || { echo "Нет файла $file" >&2; exit 1; }
read -r -p "Заменить базу geoxer данными из $file? [y/N] " ok
[[ "$ok" == "y" || "$ok" == "Y" ]] || exit 1
docker compose stop api-server
docker compose exec -T postgres pg_restore -U geoxer -d geoxer --clean --if-exists --no-owner < "$file"
docker compose start api-server
echo "Готово"
