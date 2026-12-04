// Стиль карты. Сервер Geoxer отдаёт свою карту: /map/style.json, векторные
// тайлы PMTiles (/map/region.pmtiles) и шрифты подписей — без внешних
// тайловых серверов (nginx панели и Vite проксируют /map на сервер). Если стиля нет (тайлы на сервере не собраны),
// карта берёт растровые тайлы OSM (или VITE_TILES_URL).
import { addProtocol } from 'maplibre-gl';
import { Protocol } from 'pmtiles';

const TILES = import.meta.env.VITE_TILES_URL || 'https://tile.openstreetmap.org/{z}/{x}/{y}.png';

export const RASTER_STYLE = {
  version: 8,
  sources: {
    osm: { type: 'raster', tiles: [TILES], tileSize: 256, maxzoom: 19, attribution: '© участники OpenStreetMap' }
  },
  layers: [
    { id: 'bg', type: 'background', paint: { 'background-color': '#E3E7EC' } },
    { id: 'osm', type: 'raster', source: 'osm', paint: { 'raster-saturation': -0.45, 'raster-contrast': -0.05 } }
  ]
};

let pending = null;

const abs = (url) => new URL(url, window.location.origin).href;

async function load() {
  try {
    const r = await fetch('/map/style.json', { headers: { Accept: 'application/json' } });
    if (!r.ok || !String(r.headers.get('content-type') || '').includes('json')) return RASTER_STYLE;
    const style = await r.json();
    addProtocol('pmtiles', new Protocol().tile);
    // Относительные адреса в стиле → полные (так их понимает MapLibre).
    for (const src of Object.values(style.sources || {})) {
      if (typeof src.url === 'string' && src.url.startsWith('pmtiles:///')) src.url = 'pmtiles://' + abs(src.url.slice('pmtiles://'.length));
    }
    if (style.glyphs?.startsWith('/')) style.glyphs = window.location.origin + style.glyphs;
    return style;
  } catch {
    return RASTER_STYLE;
  }
}

export function mapStyle() {
  if (!pending) pending = load();
  return pending;
}
