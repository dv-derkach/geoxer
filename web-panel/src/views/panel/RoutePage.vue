<template>
  <!-- Верхняя строка видна всегда, даже пока маршрут грузится или его нет: выбор дня не прыгает -->
  <div class="-mb-1.5 flex flex-wrap items-center gap-3">
    <RouterLink :to="{ name: 'tracking', params: { orgId }, query: date !== today ? { date } : {} }" class="inline-flex items-center gap-1.5 font-semibold no-underline"><ArrowLeft :size="18" />Все маршруты</RouterLink>
    <div class="ml-auto"><DayNav v-model="date" :today="today" /></div>
  </div>

  <div v-if="error" class="card empty">
    <span class="ico"><Route :size="26" /></span>
    <span class="ttl">{{ error.code === 'no_route' ? `На ${dayMonth(date)} маршрута нет` : 'Не удалось открыть маршрут' }}</span>
    <span class="flex min-w-0 flex-1 flex-col gap-0.5">{{ error.code === 'no_route' ? 'В этот день у сотрудника не было смены и заказов.' : error.message }}</span>
    <div class="flex gap-2"><button type="button" class="btn" @click="date = today">Сегодня</button><button type="button" class="btn" @click="load">Повторить</button></div>
  </div>
  <div v-else-if="!d" class="text-muted flex items-center gap-2.5"><LoaderCircle :size="20" class="animate-spin" />Загружаем маршрут…</div>

  <template v-else>
    <header class="page-head">
      <UserAvatar :initials="d.employee.initials" :photo="d.employee.photo" :size="44" :bg="avatarBg" />
      <div class="flex flex-col gap-0.5">
        <h1 class="page-title">{{ d.employee.name }}</h1>
        <span class="text-muted">{{ headSub }}</span>
      </div>
      <div class="ml-auto flex flex-wrap gap-2.5 items-center">
        <div v-if="hasTrack || active" role="group" aria-label="Что показать на карте" class="flex h-11 flex-wrap items-center gap-x-[18px] gap-y-1.5 rounded-xl border border-line bg-white px-3">
          <button type="button" role="switch" :aria-checked="showEta" class="inline-flex h-10 items-center gap-2.5 border-0 bg-transparent px-1 font-semibold text-ink [&_.switch]:pointer-events-none" @click="showEta = !showEta"><span class="switch sm" :aria-checked="showEta" aria-hidden="true"></span>Время прибытия</button>
          <button type="button" role="switch" :aria-checked="showPath" class="inline-flex h-10 items-center gap-2.5 border-0 bg-transparent px-1 font-semibold text-ink [&_.switch]:pointer-events-none" @click="showPath = !showPath"><span class="switch sm" :aria-checked="showPath" aria-hidden="true"></span>Путь</button>
        </div>
      </div>
    </header>

    <div v-if="banner" role="status" class="banner" :class="'banner-' + banner.tone">
      <span class="flex-[1_1_360px] flex flex-col gap-0.5">
        <span class="font-semibold" :style="{ color: banner.titleColor }">{{ banner.title }}</span>
        <span class="text-[13px]" :style="{ color: banner.textColor }">{{ banner.text }}</span>
      </span>
      <button v-if="banner.ack" type="button" class="btn" @click="ack(banner.ack)">Понятно</button>
      <RouterLink v-if="banner.ordersLink && perms.dispatch" :to="{ name: 'orders', params: { orgId }, query: { view: 'board', ...(date !== today ? { date } : {}) } }" class="btn">Назначить заказы</RouterLink>
    </div>

    <div class="flex flex-wrap items-stretch gap-4">
      <div class="flex-[999_1_520px] min-w-0 flex flex-col gap-3">
        <section aria-label="Карта маршрута" class="relative h-[640px] overflow-hidden rounded-2xl border border-map-line">
          <MapBox :markers="markers" :lines="lines" :fit-key="fitKey" :max-fit-zoom="15" @marker-click="onMarker">
            <div class="absolute top-3.5 left-3.5 z-[2] flex flex-wrap gap-3.5 rounded-xl bg-white px-3.5 py-2.5 text-[13px] font-medium shadow-chip">
              <span class="inline-flex items-center gap-2"><svg width="28" height="6" aria-hidden="true"><path d="M0 3h28" stroke="#60A5FA" stroke-width="4" stroke-dasharray="7 5" /></svg>Плановый маршрут</span>
              <span v-if="showPath && hasTrack" class="inline-flex items-center gap-2"><svg width="28" height="6" aria-hidden="true"><path d="M0 3h28" stroke="#1E3A8A" stroke-width="4" /></svg>Фактический путь</span>
              <span v-if="showPath && d.deviations.length" class="inline-flex items-center gap-2"><svg width="28" height="6" aria-hidden="true"><path d="M0 3h28" stroke="#C2410C" stroke-width="4" /></svg>Отклонение</span>
              <span v-if="showPath && d.gaps.length" class="inline-flex items-center gap-2"><svg width="28" height="6" aria-hidden="true"><path d="M0 3h28" stroke="#94A3B8" stroke-width="4" stroke-dasharray="3 5" stroke-linecap="round" /></svg>Нет данных</span>
            </div>
            <div v-if="!hasTrack && !past" class="map-note left-[50%] bottom-auto top-16 -translate-x-1/2 max-w-[80%] whitespace-normal text-center rounded-xl py-2 px-3.5">
              Путь появится, когда сотрудник нажмёт «Начать смену» в приложении. До этого на карте только план.
            </div>
          </MapBox>
        </section>

        <section v-if="showPath && hasTrack" aria-label="История пути" class="card flex flex-wrap items-center gap-4 px-[18px] py-3.5">
          <button type="button" class="flex size-11 flex-none items-center justify-center rounded-full border-0 bg-primary" :aria-label="playing ? 'Пауза' : 'Воспроизвести путь'" @click="togglePlay"><Pause v-if="playing" :size="20" color="#fff" /><Play class="ml-0.5" v-else :size="20" color="#fff" /></button>
          <div class="flex-[1_1_300px] min-w-0 flex flex-col gap-1.5">
            <div class="relative h-7 cursor-pointer touch-none" @pointerdown="scrubStart">
              <div class="absolute inset-x-0 top-3 h-1 rounded-sm bg-line"></div>
              <div class="absolute top-3 left-0 h-1 rounded-sm bg-track" :style="{ width: pos(cursor) + '%' }"></div>
              <span v-for="s in doneMarks" :key="s.id" class="absolute top-2 -ml-1.5 size-3 rounded-full border-2 border-white" :style="{ left: pos(s.t) + '%', background: s.color }" :title="s.title"></span>
              <span ref="thumb" role="slider" tabindex="0" aria-label="Время на пути" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="Math.round(pos(cursor))" :aria-valuetext="hm(new Date(cursor).toISOString(), offset)" class="absolute top-0.5 -ml-3 size-6 rounded-full border-[3px] border-track bg-white shadow-[0_1px_3px_rgba(15,23,42,.3)]" :style="{ left: pos(cursor) + '%' }" @keydown.left.prevent="nudge(-5)" @keydown.right.prevent="nudge(5)"></span>
            </div>
            <div class="flex justify-between text-xs text-muted tabular-nums"><span v-for="l in scaleLabels" :key="l">{{ l }}</span></div>
          </div>
          <span class="tabular-nums font-bold text-lg">{{ hm(new Date(cursor).toISOString(), offset) }}</span>
          <button v-if="past || cursor < tlEnd - 60000" type="button" class="h-8 rounded-lg border border-line-2 bg-white px-2.5 font-bold" @click="cycleSpeed">×{{ speed }}</button>
          <span v-if="isLiveCursor" class="inline-flex items-center gap-1.5 rounded-full bg-ok-soft px-2.5 py-1 text-[13px] font-semibold text-ok-ink [&>span]:size-2 [&>span]:rounded-full [&>span]:bg-ok-dot"><span></span>Сейчас</span>
          <button v-else-if="active" type="button" class="btn btn-sm" @click="goLive">К текущему</button>
        </section>
      </div>

      <aside class="card flex min-w-0 flex-[1_1_340px] flex-col gap-3.5 p-[18px]">
        <div class="flex flex-col gap-1.5 rounded-xl border border-line bg-soft-2 p-3">
          <span class="flex justify-between gap-2"><span class="text-muted">Начало</span><span class="font-semibold">{{ d.endpoints.start.label }}</span></span>
          <span class="flex justify-between gap-2"><span class="text-muted">Конец</span><span class="font-semibold">{{ d.endpoints.end.label }}</span></span>
          <span v-if="d.override" class="pill pill-violet self-start">Только на {{ dayMonth(date) }} · обычно {{ d.endpoints.defaultStart.label }} → {{ d.endpoints.defaultEnd.label }}</span>
        </div>
        <div class="grid grid-cols-3 gap-2">
          <template v-if="active || past || d.status === 'finished' || d.status === 'autoclosed'">
            <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>Пройдено</span><b>{{ km(d.stats.traveledM) }}</b></div>
            <div v-if="active && d.status === 'offline'" class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>Нет связи</span><b>{{ d.stats.offlineMin }} мин</b></div>
            <div v-else-if="active" class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>Осталось</span><b>{{ km(d.stats.remainingM) }}</b></div>
            <div v-else class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>Смена</span><b>{{ duration(d.stats.shiftMin) }}</b></div>
          </template>
          <template v-else>
            <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>План</span><b>{{ d.total ? km(d.stats.planM) : '—' }}</b></div>
            <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink"><span>{{ d.total ? 'В пути' : 'Заказов' }}</span><b>{{ d.total ? '~' + d.stats.planMin + ' мин' : '0' }}</b></div>
          </template>
          <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft p-2.5 [&_b]:text-[17px] [&_span]:text-xs [&_span]:text-muted [&.warn]:bg-warn-soft [&.warn_b]:text-warn-ink [&.warn_span]:text-warn-ink" :class="{ warn: d.stats.lateCount }"><span>Опоздания</span><b>{{ d.stats.lateCount ? `${d.stats.lateCount} · ~${d.stats.lateMaxMin} мин` : (d.total ? 'Нет' : '—') }}</b></div>
        </div>
        <div class="flex items-baseline justify-between gap-2 mt-1">
          <h2 class="text-base font-bold">Точки маршрута</h2>
          <span class="hint">{{ d.total ? (active || past || d.status === 'finished' ? `${d.done} из ${d.total} выполнено` : pl(d.total, ['заказ', 'заказа', 'заказов'])) : '' }}</span>
        </div>
        <p v-if="!d.stops.length" class="hint m-0">Пока пусто. Если смену начнут без заказов, здесь будет только путь.</p>
        <ol v-else class="m-0 flex list-none flex-col p-0">
          <li v-if="startRow" class="flex cursor-pointer gap-3 border-b border-soft py-2.5 last:border-b-0 [&.next]:-mx-2.5 [&.next]:rounded-[10px] [&.next]:border-b-0 [&.next]:bg-primary-soft [&.next]:p-2.5">
            <span class="flex size-7 flex-none items-center justify-center rounded-lg bg-ink"><House :size="16" color="#fff" /></span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="font-semibold">{{ startRow.title }}</span><span class="hint">{{ startRow.sub }}</span></span>
            <span class="tabular-nums text-ink-2">{{ startRow.time }}</span>
          </li>
          <li v-for="s in d.stops" :key="s.orderId" class="flex cursor-pointer gap-3 border-b border-soft py-2.5 last:border-b-0 [&.next]:-mx-2.5 [&.next]:rounded-[10px] [&.next]:border-b-0 [&.next]:bg-primary-soft [&.next]:p-2.5" :class="{ next: s.isNext }" @click="openOrder(s)">
            <span class="flex size-7 flex-none items-center justify-center rounded-full border-2 border-primary bg-white font-bold text-primary [&.done]:border-ok [&.done]:bg-ok [&.done]:text-white [&.failed]:border-danger [&.failed]:bg-danger [&.failed]:text-white [&.next]:bg-primary [&.next]:text-white [&.late]:border-warn [&.late]:text-warn" :class="numCls(s)">{{ s.seq }}</span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span class="font-semibold" :class="{ strike: s.status === 'cancelled' }">{{ s.address }}{{ s.addressExtra ? ', ' + s.addressExtra : '' }}</span>
              <span class="hint" :style="{ color: stopColor(s) }">{{ stopSub(s) }}</span>
              <span v-if="isLastStop(s) && d.endpoints.end.kind === 'free'" class="pill self-start mt-0.5">Конец маршрута</span>
            </span>
            <span v-if="['done', 'failed'].includes(s.status)" class="tabular-nums text-ink-2">{{ hm(s.completedAt, offset) }}</span>
            <span class="flex flex-col items-end" v-else-if="showEta">
              <span class="tabular-nums font-bold" :style="{ color: s.lateMin > 0 ? '#9A3412' : '#0F172A' }">{{ etaOf(s) }}</span>
              <span class="hint text-xs">{{ d.status === 'offline' ? 'по плану' : active ? 'прибытие' : 'план' }}</span>
            </span>
          </li>
          <li v-if="endRow" class="flex cursor-pointer gap-3 border-b border-soft py-2.5 last:border-b-0 [&.next]:-mx-2.5 [&.next]:rounded-[10px] [&.next]:border-b-0 [&.next]:bg-primary-soft [&.next]:p-2.5">
            <span class="flex size-7 flex-none items-center justify-center rounded-lg bg-ink"><House :size="16" color="#fff" /></span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="font-semibold">{{ endRow.title }}</span><span class="hint">{{ endRow.sub }}</span></span>
            <span v-if="showEta" class="tabular-nums text-ink-2">{{ endRow.time }}</span>
          </li>
        </ol>
        <div v-if="perms.dispatch && !past && d.status !== 'finished' && d.status !== 'autoclosed'" class="mt-auto flex flex-wrap gap-2.5">
          <button v-if="active && remainingCount" type="button" class="btn btn-primary btn-md flex-[1_1_200px]" :disabled="d.status === 'offline'" :title="d.status === 'offline' ? 'Позиция неизвестна, пока нет связи' : ''" @click="modals.open('rebuild', userId, date !== today ? { rebuildDate: date } : {})">Перестроить от текущей точки</button>
          <button type="button" class="btn btn-md flex-[1_1_140px]" @click="showEndpoints = true">Начало и конец</button>
          <RouterLink :to="{ name: 'orders', params: { orgId }, query: { view: 'board', ...(date !== today ? { date } : {}) } }" class="btn btn-md flex-[1_1_100%]">Изменить заказы</RouterLink>
        </div>
      </aside>
    </div>
  </template>

  <EndpointsModal v-if="showEndpoints && d" :org-id="orgId" :user-id="userId" :date="date" :name="d.employee.name" :endpoints="d.endpoints" :bases="bases" :started="active" @close="showEndpoints = false" @done="showEndpoints = false; load()" />
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ArrowLeft, House, LoaderCircle, Pause, Play, Route } from 'lucide-vue-next';
import MapBox from '../../components/MapBox.vue';
import DayNav from '../../components/DayNav.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import EndpointsModal from '../../components/route/EndpointsModal.vue';
import { api } from '../../api/index.js';
import { useModals } from '../../lib/modals.js';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';
import { dayLabel, dayMonth, duration, hm, km, pl, windowLabel, windowShort, STATUS_COLOR, TRANSPORT_LABEL, localDate } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const modals = useModals();
const orgId = computed(() => route.params.orgId);
const userId = computed(() => route.params.userId);
const perms = computed(() => session.perms);
const today = computed(() => live.today);
const offset = computed(() => live.offsetMin);
const date = computed({
  get: () => route.query.date || today.value || new Date().toISOString().slice(0, 10),
  set: (v) => { const query = { ...route.query, date: v }; if (v === today.value) delete query.date; router.replace({ query }); }
});
const past = computed(() => !!today.value && date.value < today.value);

const d = ref(null);
const error = ref(null);
const bases = ref([]);
const showEta = ref(true);
const showPath = ref(true);

const showEndpoints = ref(false);
const fitKey = ref(0);
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  try {
    const r = await api.routes.get(orgId.value, userId.value, date.value, ctrl.signal);
    const first = !d.value || d.value.employee.id !== r.employee.id || d.value.date !== r.date;
    d.value = r;
    error.value = null;
    if (first) { fitKey.value++; resetCursor(); }
  } catch (e) {
    if (e.name !== 'AbortError') error.value = e;
  }
}
async function loadBases() { try { bases.value = (await api.bases.list(orgId.value)).items; } catch { /* нет баз */ } }
watch(() => [userId.value, date.value], () => { d.value = null; load(); }, { immediate: true });
watch(() => live.versions.routes, load);
loadBases();
const poll = setInterval(() => { if (!document.hidden && !past.value && d.value && d.value.status !== 'finished') load(); }, 5000);
onBeforeUnmount(() => { clearInterval(poll); stopPlay(); });


// Для сегодняшнего дня статус берём из живого потока.
const liveItem = computed(() => (date.value === today.value ? live.items.find((x) => x.employee.id === userId.value) : null));
const status = computed(() => liveItem.value?.status || d.value?.status);
const ACTIVE = ['moving', 'at_stop', 'late', 'offline', 'idle'];
const active = computed(() => ACTIVE.includes(status.value) && !past.value);
const hasTrack = computed(() => (d.value?.track?.length || 0) > 1);
const remainingCount = computed(() => d.value?.stops.filter((s) => ['assigned', 'enroute'].includes(s.status)).length || 0);
const avatarBg = computed(() => STATUS_COLOR[status.value] || '#1D4ED8');

const headSub = computed(() => {
  const x = d.value;
  const base = `${TRANSPORT_LABEL[x.transport]} · смена ${x.shiftStart}–${x.shiftEnd}`;
  if (ACTIVE.includes(x.status)) return `${base} · идёт с ${hm(x.startedAt, offset.value)}`;
  if (x.status === 'finished') return `${base} · завершена в ${hm(x.endedAt, offset.value)}`;
  if (x.status === 'autoclosed') return `${base} · закрыта автоматически в ${hm(x.endedAt, offset.value)}`;
  return `${base} · не начата`;
});

const banner = computed(() => {
  const x = d.value;
  if (!x) return null;
  if (past.value || x.status === 'finished' || x.status === 'autoclosed') {
    if (!x.startedAt) return { tone: 'neutral', title: 'Прошедший день: только просмотр', text: 'Смену в этот день не начинали.', titleColor: '#0F172A', textColor: '#475569' };
    return { tone: 'neutral', title: past.value ? 'Прошедший день: только просмотр' : 'Смена завершена',
      text: `${x.autoClosed || x.status === 'autoclosed' ? 'Смену закрыл сервер: сотрудник не нажал «Завершить смену».' : `Смена закрыта в ${hm(x.endedAt, offset.value)}.`} Маршрут уже не меняется, путь можно проиграть с любого места ползунком внизу.`,
      titleColor: '#0F172A', textColor: '#475569' };
  }
  if (x.status === 'offline') {
    return { tone: 'neutral', title: `Нет связи с телефоном сотрудника ${x.stats.offlineMin} ${pl(x.stats.offlineMin, ['минуту', 'минуты', 'минут']).split(' ').pop()}`,
      text: `Последняя точка в ${hm(x.lastSeenAt, offset.value)}. Если сотрудник без интернета, приложение копит точки и отметки по заказам и пришлёт их позже — путь дорисуется. Перестроить от текущей точки нельзя, пока позиция неизвестна.`, titleColor: '#0F172A', textColor: '#475569' };
  }
  const dev = [...x.deviations].reverse().find((v) => !v.acknowledged && (!v.to || Date.parse(v.to) > live.now() - 60 * 60000));
  if (dev && ACTIVE.includes(x.status)) {
    const lateNext = x.stops.find((s) => s.lateMin > 0 && ['assigned', 'enroute'].includes(s.status));
    return { tone: 'warn', ack: dev.id, title: `Отклонение от маршрута: ${dev.maxM} м, ${hm(dev.from, offset.value)}–${dev.to ? hm(dev.to, offset.value) : 'сейчас'}`,
      text: `${dev.to ? 'Сейчас снова на маршруте.' : 'Сотрудник сейчас вне плановой линии.'}${lateNext ? ` К заказу №${lateNext.seq} ожидается опоздание ~${lateNext.lateMin} мин.` : ''}`, titleColor: '#7C2D12', textColor: '#9A3412' };
  }
  if (x.status === 'not_started') {
    return { tone: 'info', title: 'Смена ещё не начата', text: `Начало по графику в ${x.shiftStart}. Время на точках — план, время прибытия появится после «Начать смену». Сотрудник увидит этот маршрут в приложении.`, titleColor: '#1E3A8A', textColor: '#1E40AF' };
  }
  if (x.status === 'no_orders') {
    return { tone: 'neutral', ordersLink: true, title: `На ${dayMonth(date.value)} заказов нет`, text: `Маршрут построится сам, когда сотруднику назначат заказы на этот день.`, titleColor: '#0F172A', textColor: '#475569' };
  }
  return null;
});

async function ack(devId) {
  try { await api.routes.ackDeviation(orgId.value, userId.value, date.value, devId); load(); } catch { /* не критично */ }
}

// ---------- Точки маршрута ----------
const startRow = computed(() => {
  const x = d.value;
  const s = x.endpoints.start;
  if (x.startPoint) return s.kind === 'base'
    ? { title: `${s.label} · начало маршрута`, sub: `${s.address} · выехал в ${hm(x.startPoint.at, offset.value)}`, time: hm(x.startPoint.at, offset.value) }
    : { title: 'Начало · произвольное', sub: `Где нажал «Начать смену», ${hm(x.startPoint.at, offset.value)}`, time: hm(x.startPoint.at, offset.value) };
  if (s.kind === 'base') return { title: `${s.label} · начало маршрута`, sub: `${s.address}${x.override ? ' · изменено на этот день' : ''}`, time: x.shiftStart };
  return null;
});
const endRow = computed(() => {
  const e = d.value.endpoints.end;
  if (e.kind !== 'base') return null;
  return { title: `${e.label} · конец маршрута`, sub: e.address, time: d.value.status === 'finished' ? hm(d.value.endedAt, offset.value) : '' };
});
const isLastStop = (s) => { const live = d.value.stops.filter((x) => x.status !== 'cancelled'); return live[live.length - 1]?.orderId === s.orderId; };
const numCls = (s) => (s.status === 'done' ? 'done' : s.status === 'failed' ? 'failed' : s.isNext ? 'next' : s.lateMin > 0 ? 'late' : '');
function stopSub(s) {
  const w = windowShort(s).replace(/^о/, 'О').replace(/^б/, 'Б').replace(/^т/, 'Т');
  if (s.status === 'done') return `Выполнен в ${hm(s.completedAt, offset.value)} · ${windowShort(s)}`;
  if (s.status === 'failed') return `Не выполнен: ${s.failReason}`;
  if (s.atStop) return `На точке · ${windowShort(s)}`;
  if (s.isNext) return `Следующий · ${windowShort(s)}`;
  if (s.lateMin > 0) return `${w} · опоздание ~${s.lateMin} мин`;
  if (d.value.status === 'offline' && s.eta) return `${w} · время прибытия пересчитаем, когда связь вернётся`;
  return w;
}
const stopColor = (s) => (s.status === 'done' ? '#166534' : s.status === 'failed' ? '#991B1B' : s.isNext ? '#1E40AF' : s.lateMin > 0 ? '#9A3412' : '#475569');
const etaOf = (s) => (d.value.status === 'offline' ? '~' + (s.eta || s.plannedArrival) : (s.eta || s.plannedArrival || '—'));
function openOrder(s) { modals.open('order', s.orderId); }

// ---------- Карта ----------
const cursorPoint = computed(() => {
  if (!hasTrack.value || isLiveCursor.value) return null;
  const t = d.value.track;
  const c = cursor.value;
  let i = t.findIndex((p) => p[0] >= c);
  if (i <= 0) i = i === 0 ? 0 : t.length - 1;
  const a = t[Math.max(0, i - 1)], b = t[i];
  if (!a || !b || b[0] === a[0]) return { lat: b[1], lng: b[2] };
  const k = Math.min(1, Math.max(0, (c - a[0]) / (b[0] - a[0])));
  return { lat: a[1] + (b[1] - a[1]) * k, lng: a[2] + (b[2] - a[2]) * k };
});

const markers = computed(() => {
  const x = d.value;
  if (!x) return [];
  const list = [];
  // Только базы, которые входят в этот маршрут (начало или конец).
  for (const b of bases.value.filter((y) => [x.endpoints.start.baseId, x.endpoints.end.baseId].includes(y.id))) list.push({ id: 'b-' + b.id, kind: 'base', lat: b.lat, lng: b.lng, label: String(b.number), title: `База ${b.number} · ${b.name}`, fit: [x.endpoints.start.baseId, x.endpoints.end.baseId].includes(b.id) });
  if (x.startPoint && x.endpoints.start.kind === 'free') list.push({ id: 'start', kind: 'start', lat: x.startPoint.lat, lng: x.startPoint.lng, title: 'Начало смены' });
  for (const s of x.stops) {
    if (s.status === 'cancelled') continue;
    list.push({ id: 's-' + s.orderId, kind: 'stop', lat: s.lat, lng: s.lng, label: String(s.seq), state: numCls(s), title: `${s.seq}. ${s.address}${showEta.value && s.eta ? ' · прибытие ' + s.eta : ''}` });
  }
  const p = liveItem.value?.position || x.position;
  if (cursorPoint.value) list.push({ id: 'cursor', kind: 'pos', lat: cursorPoint.value.lat, lng: cursorPoint.value.lng, zIndex: 6, fit: false });
  else if (active.value && p) list.push({ id: 'me', kind: 'employee', lat: p.lat, lng: p.lng, label: x.employee.initials, color: STATUS_COLOR[status.value], title: x.employee.name, zIndex: 6, dim: status.value === 'offline' });
  return list;
});

const lines = computed(() => {
  const x = d.value;
  if (!x) return [];
  const out = [];
  let plan = (active.value ? x.plan : x.planFull).slice();
  const p = liveItem.value?.position;
  if (active.value && p && plan.length) plan[0] = [p.lat, p.lng];
  if (!showPath.value || !hasTrack.value || active.value) out.push({ id: 'plan', coords: plan, color: '#60A5FA', width: 5, dash: [2.4, 1.7], casing: true, opacity: active.value || !hasTrack.value ? 1 : 0.6 });
  else out.push({ id: 'plan', coords: x.planFull, color: '#60A5FA', width: 5, dash: [2.4, 1.7], casing: true, opacity: 0.55 });
  if (showPath.value && hasTrack.value) {
    // Разрезаем путь на куски там, где не было данных.
    const segs = [];
    let cur = [];
    const tr = x.track;
    for (let i = 0; i < tr.length; i++) {
      if (i && tr[i][0] - tr[i - 1][0] > 5 * 60000) {
        segs.push(cur);
        out.push({ id: 'gap' + i, coords: [[tr[i - 1][1], tr[i - 1][2]], [tr[i][1], tr[i][2]]], color: '#94A3B8', width: 4, dash: [0.6, 1.6] });
        cur = [];
      }
      cur.push([tr[i][1], tr[i][2]]);
    }
    segs.push(cur);
    segs.forEach((s, i) => out.push({ id: 'track' + i, coords: s, color: '#1E3A8A', width: 5 }));
    x.deviations.forEach((v) => { if (v.path.length > 1) out.push({ id: 'dev-' + v.id, coords: v.path, color: '#C2410C', width: 5 }); });
    if (x.status === 'offline' && x.position) {
      const next = x.stops.find((s) => s.isNext);
      if (next) out.push({ id: 'nodata', coords: [[x.position.lat, x.position.lng], [next.lat, next.lng]], color: '#94A3B8', width: 4, dash: [0.6, 1.6], fit: false });
    }
  }
  return out;
});
function onMarker(id) {
  if (id.startsWith('s-')) openOrder({ orderId: id.slice(2) });
}

// ---------- Шкала времени и проигрывание ----------
const tlStart = computed(() => {
  const x = d.value;
  const shift = Date.parse(`${x.date}T${x.shiftStart}:00Z`) - offset.value * 60000;
  return Math.min(shift, x.track[0]?.[0] ?? shift);
});
const tlEnd = computed(() => {
  const x = d.value;
  const shift = Date.parse(`${x.date}T${x.shiftEnd}:00Z`) - offset.value * 60000;
  const last = x.track.at(-1)?.[0] ?? shift;
  if (active.value) return Math.max(Math.min(shift, Math.max(last, live.now())), last);
  return Math.max(last, x.endedAt ? Date.parse(x.endedAt) : last);
});
const cursor = ref(0);
const following = ref(true);
const isLiveCursor = computed(() => active.value && following.value);
function resetCursor() {
  following.value = !past.value && !!d.value && ACTIVE.includes(d.value.status);
  cursor.value = following.value ? (d.value?.track.at(-1)?.[0] ?? 0) : (d.value?.track.at(-1)?.[0] ?? 0);
  if (past.value || !following.value) cursor.value = d.value?.track?.[Math.floor((d.value.track.length - 1) * 0.5)]?.[0] ?? 0;
}
watch(() => d.value?.track.at(-1)?.[0], (t) => { if (following.value && t) cursor.value = t; });
const pos = (t) => { const a = tlStart.value, b = tlEnd.value; return b > a ? Math.min(100, Math.max(0, ((t - a) / (b - a)) * 100)) : 0; };
const scaleLabels = computed(() => {
  const a = tlStart.value, b = tlEnd.value;
  const n = 5;
  return Array.from({ length: n + 1 }, (_, i) => hm(new Date(a + ((b - a) * i) / n).toISOString(), offset.value));
});
const doneMarks = computed(() => d.value.stops.filter((s) => s.completedAt).map((s) => ({ id: s.orderId, t: Date.parse(s.completedAt), color: s.status === 'failed' ? '#B91C1C' : '#15803D', title: `${s.seq}. ${s.address}` })));
const thumb = ref(null);
function scrubStart(e) {
  const bar = e.currentTarget;
  const move = (ev) => {
    const r = bar.getBoundingClientRect();
    const k = Math.min(1, Math.max(0, (ev.clientX - r.left) / r.width));
    cursor.value = tlStart.value + k * (tlEnd.value - tlStart.value);
    following.value = active.value && k >= 0.995;
  };
  move(e);
  stopPlay();
  const up = () => { window.removeEventListener('pointermove', move); window.removeEventListener('pointerup', up); };
  window.addEventListener('pointermove', move);
  window.addEventListener('pointerup', up);
  thumb.value?.focus();
}
function nudge(min) {
  cursor.value = Math.min(tlEnd.value, Math.max(tlStart.value, cursor.value + min * 60000));
  following.value = active.value && cursor.value >= tlEnd.value - 30000;
}
const speed = ref(8);
const playing = ref(false);
let raf = 0;
let lastTs = 0;
function frame(ts) {
  const dt = lastTs ? ts - lastTs : 0;
  lastTs = ts;
  // ×N — N минут пути за секунду
  cursor.value += (dt / 1000) * speed.value * 60000;
  const end = d.value.track.at(-1)?.[0] ?? tlEnd.value;
  if (cursor.value >= end) { cursor.value = end; following.value = active.value; stopPlay(); return; }
  raf = requestAnimationFrame(frame);
}
function togglePlay() {
  if (playing.value) { stopPlay(); return; }
  following.value = false;
  const end = d.value.track.at(-1)?.[0] ?? tlEnd.value;
  if (cursor.value >= end - 60000) cursor.value = d.value.track[0][0];
  playing.value = true;
  lastTs = 0;
  raf = requestAnimationFrame(frame);
}
function stopPlay() { playing.value = false; cancelAnimationFrame(raf); }
function cycleSpeed() { speed.value = speed.value === 8 ? 32 : speed.value === 32 ? 2 : 8; }
function goLive() { stopPlay(); following.value = true; cursor.value = d.value.track.at(-1)?.[0] ?? cursor.value; }
</script>
