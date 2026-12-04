#!/usr/bin/env bash
# Данные Geoxer из выгрузки OpenStreetMap для маршрутов, карты и поиска адресов:
#   1. выгрузка OSM региона          → data/region.osm.pbf
#   2. граф дорог для маршрутов      → data/graph.bin           (osm-build-graph)
#   3. векторные тайлы карты         → data/map/region.pmtiles  (Planetiler)
#   4. шрифты подписей карты         → data/map/fonts/
#   5. индекс геокодера Photon       → том photon               (services/photon/build-index.sh)
#
# Администратор запускает скрипт вручную перед первым запуском Geoxer
# и при смене региона или обновлении выгрузки OSM.
set -euo pipefail

usage() {
  cat <<'EOF'
Использование: ./deploy/prepare-region-data.sh [--force]

Собирает граф дорог, тайлы PMTiles и индекс Photon из выгрузки OpenStreetMap.
Скачивает шрифты подписей карты.

Администратор запускает скрипт вручную перед первым запуском Geoxer.
При смене региона или обновлении данных передайте --force, чтобы повторить все шаги.
REGION_URL задаёт адрес выгрузки. По умолчанию используется Оренбургская область.
При повторном запуске без --force скрипт использует уже подготовленные данные.
EOF
}

if (( $# > 1 )); then
  usage >&2
  exit 2
fi

FORCE=0
case "${1:-}" in
  "") ;;
  --force) FORCE=1 ;;
  -h|--help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

cd "$(dirname "$0")/.."

REGION_URL="${REGION_URL:-https://download.openstreetmap.fr/extracts/russia/volga_federal_district/orenburg_oblast-latest.osm.pbf}"
PLANETILER_IMAGE="${PLANETILER_IMAGE:-ghcr.io/onthegomap/planetiler:0.11.1}"
FONTS_URL="${FONTS_URL:-https://github.com/openmaptiles/fonts/releases/download/v2.0/v2.0.zip}"

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
need() { [[ $FORCE == 1 || ! -s "$1" ]]; }

if ! docker info >/dev/null 2>&1; then
  echo "Docker не отвечает. На macOS запустите OrbStack: open -a OrbStack" >&2
  exit 1
fi
mkdir -p data/map data/sources

step "1/5 Выгрузка OSM"
if need data/region.osm.pbf; then
  curl -fL --retry 3 -o data/region.osm.pbf.part "$REGION_URL"
  mv data/region.osm.pbf.part data/region.osm.pbf
fi
ls -lh data/region.osm.pbf

step "2/5 Граф дорог"
if need data/graph.bin; then
  docker compose run --build --rm --no-deps osm-build-graph -in /data/region.osm.pbf -out /data/graph.bin
fi

step "3/5 Тайлы карты (Planetiler, схема OpenMapTiles)"
if need data/map/region.pmtiles; then
  docker run --rm -v "$PWD/data":/data "$PLANETILER_IMAGE" \
    --osm-path=/data/region.osm.pbf --output=/data/map/region.pmtiles \
    --download --download-dir=/data/sources --force --maxzoom=14
fi

step "4/5 Шрифты подписей"
if [[ $FORCE == 1 || ! -d "data/map/fonts/Noto Sans Regular" ]]; then
  tmp="$(mktemp -d)"
  curl -fL --retry 3 -o "$tmp/fonts.zip" "$FONTS_URL"
  rm -rf data/map/fonts && mkdir -p data/map/fonts
  (cd "$tmp" && unzip -q fonts.zip "Noto Sans Regular/*" "Noto Sans Bold/*")
  mv "$tmp/Noto Sans Regular" "$tmp/Noto Sans Bold" data/map/fonts/
  rm -rf "$tmp"
fi

step "5/5 Индекс геокодера Photon"
if [[ $FORCE == 1 ]]; then ./services/photon/build-index.sh --force; else ./services/photon/build-index.sh; fi

step "Готово"
echo "Запуск:  docker compose up -d --build"
echo "Панель:  http://localhost:${GEOXER_PORT:-8000}"
echo "API:     http://localhost:${GEOXER_API_PORT:-8080}/api/server   карта: /map/style.json"
