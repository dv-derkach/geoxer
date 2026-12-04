<template>
  <div class="mapbox relative overflow-hidden bg-map" :style="{ height }">
    <div ref="el" class="size-full"></div>
    <div v-if="zoomControls" class="map-zoom">
      <button type="button" aria-label="Приблизить" @click="map?.zoomIn()">+</button>
      <button type="button" aria-label="Отдалить" @click="map?.zoomOut()">−</button>
    </div>
    <slot />
  </div>
</template>

<script setup>
// Обёртка над MapLibre GL с растровыми тайлами OpenStreetMap.
// Маркеры и линии передаются данными, компонент сам синхронизирует их с картой.
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { Map as MlMap, Marker, Popup, LngLatBounds, setWorkerUrl } from 'maplibre-gl';
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url';
import { useSession } from '../stores/session.js';
import { mapStyle } from '../lib/mapStyle.js';

setWorkerUrl(workerUrl);

const props = defineProps({
  markers: { type: Array, default: () => [] },
  lines: { type: Array, default: () => [] },
  fitKey: { type: [String, Number], default: null },
  center: { type: Object, default: null }, // по умолчанию — город организации
  zoom: { type: Number, default: 12 },
  height: { type: String, default: '100%' },
  zoomControls: { type: Boolean, default: true },
  maxFitZoom: { type: Number, default: 15 },
  padding: { type: Number, default: 60 }
});
const emit = defineEmits(['marker-click', 'marker-drag', 'map-click', 'ready']);

const session = useSession();
// Пустая карта открывается на городе организации (настройка «Город»).
const startCenter = () => props.center || session.org?.center || { lat: 55.756, lng: 37.617 };
const el = ref(null);
const map = shallowRef(null);
let loaded = false;
const markerObjs = new Map();
const lineIds = new Set();

let unmounted = false;

onMounted(async () => {
  const style = await mapStyle();
  if (unmounted || !el.value) return;
  const m = new MlMap({
    container: el.value,
    style,
    center: [startCenter().lng, startCenter().lat],
    zoom: props.zoom,
    attributionControl: { compact: false },
    dragRotate: false,
    pitchWithRotate: false,
    touchPitch: false
  });
  m.touchZoomRotate.disableRotation();
  map.value = m;
  m.on('load', () => {
    loaded = true;
    syncLines();
    syncMarkers();
    fit(true);
    emit('ready', m);
  });
  m.on('click', (e) => emit('map-click', { lat: e.lngLat.lat, lng: e.lngLat.lng }));
  syncMarkers();
});

onBeforeUnmount(() => {
  unmounted = true;
  hideTip();
  for (const { marker } of markerObjs.values()) marker.remove();
  markerObjs.clear();
  map.value?.remove();
});

// ---------- Маркеры ----------
// Всплывающая подсказка у маркера: m.tooltip = { title, lines: [] }.
let popup = null;
let popupFor = null;
function tipContent(m) {
  const box = document.createElement('div');
  box.className = 'flex min-w-[200px] max-w-[260px] flex-col gap-0.5 font-sans text-[13px] leading-[1.4] text-ink';
  const t = document.createElement('b');
  t.className = 'text-sm font-semibold';
  t.textContent = m.tooltip.title;
  box.appendChild(t);
  for (const line of m.tooltip.lines || []) {
    const s = document.createElement('span');
    s.className = 'text-muted';
    s.textContent = line;
    box.appendChild(s);
  }
  if (m.tooltip.status) {
    const st = document.createElement('span');
    st.className = 'mt-1 flex items-center gap-1.5 font-semibold';
    st.style.color = m.tooltip.status.color || '';
    const dot = document.createElement('span');
    dot.className = 'size-2 flex-none rounded-full';
    dot.style.background = m.tooltip.status.dot || m.tooltip.status.color || '#475569';
    st.append(dot, document.createTextNode(m.tooltip.status.text));
    box.appendChild(st);
  }
  if (m.tooltip.progress && m.tooltip.progress.total) {
    const { done, total, color } = m.tooltip.progress;
    const row = document.createElement('span');
    row.className = 'mt-1.5 flex items-center gap-2';
    const bar = document.createElement('span');
    bar.className = 'block h-1.5 flex-1 overflow-hidden rounded-[3px] bg-line';
    const fill = document.createElement('span');
    fill.className = 'block h-full';
    fill.style.width = Math.round((done / total) * 100) + '%';
    fill.style.background = color || '#15803D';
    bar.appendChild(fill);
    const num = document.createElement('span');
    num.className = 'text-xs font-semibold text-ink-2 tabular-nums';
    num.textContent = `${done} из ${total}`;
    row.append(bar, num);
    box.appendChild(row);
  }
  if (m.tooltip.hint) {
    const h = document.createElement('span');
    h.className = 'mt-1 text-xs font-semibold text-primary';
    h.textContent = m.tooltip.hint;
    box.appendChild(h);
  }
  return box;
}
function showTip(m) {
  if (!m.tooltip || !map.value) return;
  hideTip();
  const box = tipContent(m);
  popupFor = m.id;
  popup = new Popup({ closeButton: false, closeOnClick: false, offset: 22, className: 'gx-tip', maxWidth: '280px' })
    .setLngLat([m.lng, m.lat])
    .setDOMContent(box)
    .addTo(map.value);
}
function hideTip() {
  popup?.remove();
  popup = null;
  popupFor = null;
}

// Корневой элемент маркера позиционирует MapLibre (свои классы и transform в style),
// поэтому его стили не трогаем: внешний вид рисуем во вложенном элементе.
function buildEl(m) {
  const d = document.createElement('div');
  d.appendChild(document.createElement('div'));
  d.addEventListener('click', (e) => {
    e.stopPropagation();
    hideTip();
    emit('marker-click', m.id);
  });
  d.addEventListener('mouseenter', () => showTip(markerObjs.get(m.id)?.m || m));
  d.addEventListener('mouseleave', hideTip);
  paint(d, m);
  return d;
}

function paint(d, m) {
  const v = d.firstElementChild;
  v.className = '';
  v.removeAttribute('style');
  v.textContent = '';
  d.title = m.tooltip ? '' : m.title || '';
  if (m.title) d.setAttribute('aria-label', m.title);
  switch (m.kind) {
    case 'employee':
      v.className = 'mk-emp' + (m.selected ? ' sel' : '') + (m.dim ? ' dim' : '');
      v.style.background = m.color || '#1D4ED8';
      v.textContent = m.label || '';
      d.setAttribute('role', 'button');
      d.tabIndex = 0;
      break;
    case 'base':
      v.className = 'mk-base';
      v.textContent = m.label || '';
      break;
    case 'stop':
      v.className = 'mk-stop' + (m.state ? ' ' + m.state : '');
      v.textContent = m.label || '';
      break;
    case 'pin':
      v.className = 'mk-pin';
      v.innerHTML = `<svg width="30" height="40" viewBox="0 0 30 40" aria-hidden="true"><path d="M15 39s13-13.2 13-23.5C28 7.5 22.2 2 15 2S2 7.5 2 15.5C2 25.8 15 39 15 39Z" fill="${m.color || '#1D4ED8'}" stroke="#fff" stroke-width="2.5"/><circle cx="15" cy="15.5" r="5" fill="#fff"/></svg>`;
      break;
    case 'pos':
      v.className = 'mk-pos' + (m.gray ? ' gray' : '');
      break;
    case 'start':
      v.className = 'mk-start';
      break;
    case 'order':
      v.className = 'mk-order' + (m.state ? ' ' + m.state : '');
      break;
    default:
      v.className = 'mk-stop';
  }
  d.style.zIndex = m.zIndex != null ? String(m.zIndex) : '';
  d.style.cursor = m.clickable ? 'pointer' : '';
}

function sig(m) {
  return [m.kind, m.label, m.color, m.selected, m.dim, m.state, m.title, m.gray, m.zIndex].join('|');
}

function syncMarkers() {
  if (!map.value) return;
  const seen = new Set();
  for (const m of props.markers) {
    if (m.lat == null || m.lng == null) continue;
    seen.add(m.id);
    let o = markerObjs.get(m.id);
    if (!o) {
      const element = buildEl(m);
      const marker = new Marker({ element, draggable: !!m.draggable, anchor: m.kind === 'pin' ? 'bottom' : 'center' })
        .setLngLat([m.lng, m.lat])
        .addTo(map.value);
      if (m.draggable) {
        marker.on('dragend', () => {
          const ll = marker.getLngLat();
          emit('marker-drag', m.id, { lat: ll.lat, lng: ll.lng });
        });
      }
      o = { marker, el: element, sig: sig(m), m };
      markerObjs.set(m.id, o);
    } else {
      const s = sig(m);
      if (s !== o.sig) { paint(o.el, m); o.sig = s; }
      o.m = m;
      if (popupFor === m.id) {
        if (!m.tooltip) hideTip();
        else popup?.setLngLat([m.lng, m.lat]).setDOMContent(tipContent(m));
      }
      const cur = o.marker.getLngLat();
      if (Math.abs(cur.lat - m.lat) > 1e-7 || Math.abs(cur.lng - m.lng) > 1e-7) o.marker.setLngLat([m.lng, m.lat]);
    }
  }
  for (const [id, o] of markerObjs) {
    if (!seen.has(id)) { o.marker.remove(); markerObjs.delete(id); }
  }
}

// ---------- Линии ----------
function geo(coords) {
  return { type: 'Feature', properties: {}, geometry: { type: 'LineString', coordinates: coords.map(([lat, lng]) => [lng, lat]) } };
}

function syncLines() {
  const m = map.value;
  if (!m || !loaded) return;
  const seen = new Set();
  for (const l of props.lines) {
    if (!l.coords || l.coords.length < 2) continue;
    const id = 'ln-' + l.id;
    seen.add(id);
    const data = geo(l.coords);
    if (m.getSource(id)) m.getSource(id).setData(data);
    else {
      m.addSource(id, { type: 'geojson', data });
      if (l.casing) m.addLayer({ id: id + '-case', type: 'line', source: id, layout: { 'line-join': 'round', 'line-cap': 'round' }, paint: { 'line-color': '#FFFFFF', 'line-width': (l.width || 4) + 6, 'line-opacity': l.opacity ?? 1 } });
      m.addLayer({ id, type: 'line', source: id, layout: { 'line-join': 'round', 'line-cap': l.dash ? 'butt' : 'round' }, paint: { 'line-color': l.color || '#1D4ED8', 'line-width': l.width || 4, 'line-opacity': l.opacity ?? 1 } });
    }
    m.setPaintProperty(id, 'line-color', l.color || '#1D4ED8');
    m.setPaintProperty(id, 'line-width', l.width || 4);
    m.setPaintProperty(id, 'line-opacity', l.opacity ?? 1);
    if (l.dash) m.setPaintProperty(id, 'line-dasharray', l.dash);
    lineIds.add(id);
  }
  for (const id of [...lineIds]) {
    if (seen.has(id)) continue;
    if (m.getLayer(id)) m.removeLayer(id);
    if (m.getLayer(id + '-case')) m.removeLayer(id + '-case');
    if (m.getSource(id)) m.removeSource(id);
    lineIds.delete(id);
  }
}

// ---------- Подгонка вида ----------
function fit(instant = false) {
  const m = map.value;
  if (!m) return;
  const b = new LngLatBounds();
  let n = 0;
  for (const mk of props.markers) if (mk.lat != null && mk.fit !== false) { b.extend([mk.lng, mk.lat]); n++; }
  for (const l of props.lines) if (l.fit !== false) for (const [lat, lng] of l.coords || []) { b.extend([lng, lat]); n++; }
  if (!n) return;
  const w = el.value?.clientWidth || 600;
  const h = el.value?.clientHeight || 400;
  const pad = Math.min(props.padding, w / 4, h / 4);
  if (n === 1) m.jumpTo({ center: b.getCenter(), zoom: Math.min(props.maxFitZoom, 15) });
  else m.fitBounds(b, { padding: { top: pad + 48, bottom: pad, left: pad, right: pad }, maxZoom: props.maxFitZoom, duration: instant ? 0 : 400 });
}

watch(() => props.markers, syncMarkers, { deep: true });
watch(() => props.lines, syncLines, { deep: true });
watch(() => props.fitKey, () => fit(false));

defineExpose({
  map,
  fit,
  flyTo: (lat, lng, zoom) => map.value?.flyTo({ center: [lng, lat], zoom: zoom ?? map.value.getZoom(), duration: 500 })
});
</script>
