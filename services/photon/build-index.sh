#!/usr/bin/env bash
# Индекс геокодера Photon из выгрузки OSM (data/region.osm.pbf):
# временный Nominatim импортирует выгрузку, Photon строит из него индекс
# (языки ru,en) в том photon, Nominatim и его том удаляются.
# Долго: для области — 10–30 минут. Индекс уже есть — шаг пропускается.
#   ./services/photon/build-index.sh [--force]      (из папки репозитория; вызывает и deploy/prepare-region-data.sh)
set -euo pipefail
cd "$(dirname "$0")/../.."
NOMINATIM_PASSWORD="${NOMINATIM_PASSWORD:-nominatim}"
FORCE=0
[[ "${1:-}" == "--force" ]] && FORCE=1
[[ -s data/region.osm.pbf ]] || { echo "Нет data/region.osm.pbf — сначала ./deploy/prepare-region-data.sh" >&2; exit 1; }

docker compose build photon
has_index=$(docker compose run --rm --no-deps --entrypoint sh photon -c 'test -d /photon/photon_data && echo yes || echo no' | tail -1)
if [[ $FORCE == 0 && "$has_index" == "yes" ]]; then
  echo "Индекс Photon уже есть (том geoxer_photon). Перестроить: $0 --force"
  exit 0
fi

export NOMINATIM_PASSWORD
docker compose --profile init rm -sf nominatim >/dev/null 2>&1 || true
docker volume rm -f geoxer_nominatim >/dev/null 2>&1 || true
docker compose --profile init up -d nominatim
echo "Nominatim импортирует выгрузку (для области — 10–30 минут)…"
until docker compose --profile init exec -T nominatim curl -fs http://localhost:8080/status 2>/dev/null | grep -q OK; do
  if ! docker compose --profile init ps --status running nominatim | grep -q nominatim; then
    echo "Nominatim остановился с ошибкой:" >&2
    docker compose --profile init logs --tail 50 nominatim >&2
    exit 1
  fi
  sleep 20
done
docker compose --profile init exec -T nominatim sh -c \
  "su postgres -c \"psql -d nominatim -c 'CREATE INDEX IF NOT EXISTS placex_country_code ON placex (country_code)'\""
docker compose stop photon >/dev/null 2>&1 || true
docker compose --profile init run --rm --no-deps photon import \
  -host nominatim -port 5432 -database nominatim -user nominatim -password "$NOMINATIM_PASSWORD" \
  -languages ru,en -data-dir /photon
docker compose --profile init rm -sf nominatim
docker volume rm -f geoxer_nominatim >/dev/null 2>&1 || true
echo "Индекс Photon готов. Запуск: docker compose up -d photon"
