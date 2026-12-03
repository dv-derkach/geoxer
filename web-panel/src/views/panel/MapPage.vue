<template>
  <!-- Шапка повторяет сетку страницы: слева над картой заголовок, справа над блоком сотрудников поиск той же ширины -->
  <header class="flex flex-wrap items-center gap-4">
    <div class="flex min-w-0 flex-[999_1_520px] flex-wrap items-center gap-x-4 gap-y-3">
      <h1 class="page-title">Карта</h1>
      <span v-if="live.connected" class="inline-flex items-center gap-2 rounded-full px-3 py-1.5 text-[13px] font-semibold [&.ok]:bg-ok-soft [&.ok]:text-ok-ink [&.warn]:bg-amber-100 [&.warn]:text-amber-ink ok"><span class="size-2 rounded-full bg-ok-dot"></span>Обновляется в реальном времени</span>
      <span v-else-if="reconnecting" class="inline-flex items-center gap-2 rounded-full px-3 py-1.5 text-[13px] font-semibold [&.ok]:bg-ok-soft [&.ok]:text-ok-ink [&.warn]:bg-amber-100 [&.warn]:text-amber-ink warn"><span class="size-3 animate-spin rounded-full border-2 border-amber-ring border-r-transparent"></span>Нет связи с сервером · переподключаемся</span>
    </div>
    <div class="flex min-w-0 flex-[1_1_320px]">
      <SearchBox v-model="q" placeholder="Смена, сотрудник или заказ" label="Поиск смены, сотрудника или заказа" flex="1 1 auto" width="100%" />
    </div>
  </header>

  <div class="flex flex-wrap items-stretch gap-4">
    <section aria-label="Карта идущих смен" class="h-[calc(100vh-120px)] min-h-[520px] min-w-0 flex-[999_1_520px] overflow-hidden rounded-2xl border border-map-line">
      <MapBox ref="mapRef" :markers="markers" :lines="lines" :fit-key="fitKey" :max-fit-zoom="14" @marker-click="onMarker">
        <div v-if="snapshot && !empty" role="group" aria-label="Фильтр по статусу" class="pointer-events-none absolute top-3.5 right-3.5 left-3.5 z-[2] flex flex-wrap gap-2">
          <button
            v-for="c in chips"
            :key="c.key"
            type="button"
            class="map-chip pointer-events-auto border-2 transition-opacity"
            :class="statusFilter.includes(c.key) ? 'border-primary' : statusFilter.length ? 'border-transparent opacity-60 hover:opacity-100' : 'border-transparent'"
            :aria-pressed="statusFilter.includes(c.key)"
            :title="statusFilter.includes(c.key) ? 'Убрать из фильтра' : 'Показать только этот статус (можно выбрать несколько)'"
            @click="toggleStatus(c.key)"
          ><span class="size-2.5 rounded-full" :style="{ background: c.color }"></span>{{ c.label }} · {{ c.n }}</button>
          <button v-if="statusFilter.length" type="button" class="map-chip pointer-events-auto border-2 border-transparent text-primary" @click="statusFilter = []">Все</button>
        </div>
        <span v-if="empty" class="map-chip absolute top-3.5 left-3.5 z-[2] text-ink-2">Сейчас нет идущих смен</span>
        <div v-if="reconnecting" role="status" class="absolute top-16 left-1/2 z-[3] flex -translate-x-1/2 items-center gap-2.5 rounded-xl border border-amber-line bg-amber-soft px-4 py-3 whitespace-nowrap shadow-[0_4px_12px_rgba(15,23,42,.15)]">
          <WifiOff :size="20" color="#B45309" />
          <span class="flex flex-col gap-0.5"><span class="font-semibold text-amber-dark">Позиции на {{ lostLabel }} — могли устареть</span><span class="text-amber-ink text-[13px]">Карта обновится сама, когда связь с сервером вернётся</span></span>
        </div>
        <div v-if="!snapshot" role="status" class="absolute inset-0 z-[3] flex flex-col items-center justify-center gap-3 bg-map/65 font-semibold text-ink-2">
          <span class="size-10 animate-spin rounded-full border-4 border-line-2 border-t-primary"></span>Загружаем идущие смены…
        </div>
      </MapBox>
    </section>

    <aside class="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
      <section v-if="!snapshot" aria-busy="true" aria-label="Загрузка списка" class="card p-[18px] flex flex-col gap-4">
        <div class="skel w-[40%] h-4"></div>
        <div class="flex gap-3 items-center" v-for="i in 3" :key="i">
          <span class="skel w-9 h-9 rounded-full flex-none"></span>
          <span class="flex-1 flex flex-col gap-1.5"><span class="skel w-[70%] h-3"></span><span class="skel bg-soft w-[50%] h-2.5"></span></span>
        </div>
      </section>

      <section v-else-if="selected" :aria-label="shiftTitle(selected)" class="card p-[18px] flex flex-col gap-3.5">
        <div class="flex gap-2.5 items-start">
          <span class="flex-1 min-w-0 flex flex-col gap-0.5">
            <span class="flex flex-wrap items-center gap-2"><span class="font-bold text-[17px]">{{ shiftTitle(selected) }}</span><span :class="SHIFT_STATUS.active.cls">Идёт</span></span>
            <span class="hint">с {{ hm(selected.startedAt, live.offsetMin) }} · смена {{ selected.shiftStart }}–{{ selected.shiftEnd }}</span>
          </span>
          <button type="button" class="icon-btn bg-soft" aria-label="Закрыть карточку" @click="select(null)"><X :size="18" /></button>
        </div>
        <div class="flex items-center gap-3 rounded-xl border border-line p-3">
          <UserAvatar :initials="selected.employee.initials" :photo="selected.employee.photo" :size="40" :bg="STATUS_COLOR[selected.status]" />
          <span class="flex-1 min-w-0 flex flex-col gap-0.5"><span class="text-xs text-muted">Исполнитель</span><span class="font-semibold">{{ selected.employee.name }}</span><span class="hint text-[13px]">{{ selected.employee.email }}</span></span>
        </div>
        <div class="flex items-center gap-2 rounded-xl px-3 py-2.5 font-semibold" :style="{ background: toneBg[sText.tone], color: TONE_COLOR[sText.tone] }"><span class="size-2.5 rounded-full" :style="{ background: TONE_DOT[sText.tone] }"></span>{{ sText.text }}</div>
        <div class="flex flex-col gap-1.5">
          <div class="flex justify-between"><span class="text-muted">Выполнено</span><span class="font-semibold">{{ selected.done }} из {{ selected.total }}</span></div>
          <div class="progress h-2 rounded"><span :style="{ width: pct(selected) + '%', background: '#15803D' }"></span></div>
        </div>
        <div class="grid grid-cols-[repeat(2,_minmax(0,_1fr))] gap-2 text-[13px]">
          <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft-2 p-2.5"><span class="text-muted">Начало</span><span class="font-semibold">{{ selected.start.label }}</span></div>
          <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft-2 p-2.5"><span class="text-muted">Конец</span><span class="font-semibold">{{ selected.end.label }}</span></div>
        </div>
        <template v-if="selected.upcoming.length || selected.end.kind === 'base'">
          <h2 class="mt-1 mb-0 mx-0 text-[15px] font-bold">Дальше по маршруту</h2>
          <ol class="m-0 flex list-none flex-col p-0 [&>li]:flex [&>li]:items-center [&>li]:gap-2.5 [&>li]:border-b [&>li]:border-soft [&>li]:py-1 [&>li:last-child]:border-b-0">
            <li v-for="(u, i) in selected.upcoming.slice(0, 5)" :key="u.orderId">
              <button type="button" class="-mx-2 flex min-w-0 flex-1 items-center gap-2.5 rounded-lg border-0 bg-transparent px-2 py-1 text-left text-ink hover:bg-soft" :title="`Открыть заказ № ${String(u.number).padStart(2, '0')}`" @click="modals.open('order', u.orderId)">
              <span class="flex size-[26px] flex-none items-center justify-center rounded-full border-2 border-primary text-[13px] font-bold text-primary [&.cur]:bg-primary [&.cur]:text-white [&.late]:border-warn [&.late]:text-warn" :class="{ cur: i === 0, late: i > 0 && u.lateMin > 0 }">{{ u.seq }}</span>
              <span class="flex-1 min-w-0 flex flex-col">
                <span class="font-semibold">{{ u.address }}</span>
                <span :style="{ color: u.lateMin > 0 ? '#9A3412' : '#475569', fontSize: '12px' }">{{ windowShort(u) }}<template v-if="u.lateMin > 0"> · опоздание ~{{ u.lateMin }} мин</template></span>
              </span>
              <span class="tabular-nums font-semibold" :style="{ color: u.lateMin > 0 ? '#9A3412' : undefined }">{{ u.eta }}</span>
              </button>
            </li>
            <li v-if="selected.upcoming.length > 5" class="text-[13px] text-muted">ещё {{ pl(selected.upcoming.length - 5, ['заказ', 'заказа', 'заказов']) }}</li>
            <!-- База — конец смены -->
            <li v-if="selected.end.kind === 'base'">
              <button type="button" class="-mx-2 flex min-w-0 flex-1 items-center gap-2.5 rounded-lg border-0 bg-transparent px-2 py-1 text-left text-ink hover:bg-soft" title="Открыть базу" @click="selected.end.baseId && modals.open('base', selected.end.baseId)">
              <span class="flex size-[26px] flex-none items-center justify-center rounded-lg bg-ink"><House :size="14" color="#fff" /></span>
              <span class="flex-1 min-w-0 flex flex-col">
                <span class="font-semibold">{{ selected.end.label }} · конец смены</span>
                <span class="text-xs text-muted">{{ selected.end.address }}</span>
              </span>
              <span v-if="selected.endEta" class="tabular-nums font-semibold">{{ selected.endEta }}</span>
              </button>
            </li>
          </ol>
        </template>
        <div class="flex gap-2.5 flex-wrap">
          <RouterLink :to="{ name: 'shift', params: { orgId, shiftId: selected.shiftId } }" class="btn btn-primary btn-md flex-[1_1_140px]">Открыть смену</RouterLink>
          <button v-if="perms.dispatch && selected.status !== 'offline' && selected.upcoming.length" type="button" class="btn btn-md flex-[1_1_160px]" @click="modals.open('recalc', selected.shiftId)"><RefreshCw :size="16" />Рассчитать маршрут</button>
        </div>
      </section>

      <template v-else-if="empty">
        <section class="card flex flex-col items-center gap-2.5 px-[22px] py-7 text-center">
          <span class="flex size-14 items-center justify-center rounded-full bg-soft"><Users :size="26" color="#475569" /></span>
          <h2 class="text-[17px] font-bold">Сейчас нет идущих смен</h2>
          <p class="text-muted m-0 leading-normal">На карте только смены в статусе «Идёт»: смена появится здесь, когда исполнитель нажмёт «Начать смену» в приложении.<template v-if="snapshot.readyToday"> Сегодня {{ pl(snapshot.readyToday, ['смена ждёт', 'смены ждут', 'смен ждут']) }} начала, первая с {{ snapshot.nextStart }}.</template></p>
          <RouterLink :to="{ name: 'shifts', params: { orgId } }" class="btn btn-primary btn-md mt-1.5">Смены на сегодня</RouterLink>
        </section>
      </template>

      <template v-else-if="q && !filtered.length">
        <section class="card flex flex-col items-center gap-2.5 px-[22px] py-7 text-center">
          <span class="flex size-14 items-center justify-center rounded-full bg-soft"><Search :size="26" color="#475569" /></span>
          <h2 class="text-[17px] font-bold">Никого не нашли</h2>
          <p class="text-muted m-0 leading-normal">По запросу «{{ q }}» нет идущих смен. Ищем по номеру смены, исполнителю и заказам в ней.</p>
          <button type="button" class="btn btn-md mt-1.5" @click="q = ''">Сбросить поиск</button>
        </section>
      </template>

      <template v-else>
        <section class="card p-[18px] flex flex-col gap-1">
          <div class="flex items-baseline justify-between mb-2">
            <h2 class="text-base font-bold">Идут смены</h2>
            <span class="text-muted">{{ onShift.length }} из {{ snapshot.shiftsToday }} на сегодня</span>
          </div>
          <button v-for="it in filtered" :key="it.shiftId" type="button" class="-mx-1.5 flex items-center gap-3 rounded-[10px] border-0 bg-transparent px-1.5 py-2.5 text-inherit hover:bg-soft-2" @click="select(it.shiftId)">
            <UserAvatar :initials="it.employee.initials" :photo="it.employee.photo" :bg="STATUS_COLOR[it.status]" />
            <span class="flex flex-col gap-0.5 flex-1 min-w-0 text-left">
              <span class="font-semibold">{{ shiftTitle(it) }} <span class="font-normal text-ink-2">· {{ it.employee.name }}</span></span>
              <span class="text-[13px]" :style="{ color: liveText(it, now).tone === 'warn' ? '#9A3412' : '#475569' }">{{ liveText(it, now).text }}</span>
            </span>
            <span class="tabular-nums font-semibold text-ink-2">{{ it.done }}/{{ it.total }}</span>
          </button>
          <p v-if="!filtered.length" class="text-muted my-1 mx-0">Ни одна смена не подходит под фильтр.</p>
        </section>

        <section v-if="issues.length" class="card p-[18px] flex flex-col gap-3">
          <h2 class="text-base font-bold">Отклонения</h2>
          <button v-for="x in issues" :key="x.key" type="button" class="flex gap-2.5 rounded-xl border-0 p-3 text-inherit hover:brightness-[.98]" :style="{ background: x.bg }" @click="select(x.shiftId)">
            <component class="flex-none mt-0.5" :is="x.icon" :size="18" :color="x.color" />
            <span class="flex flex-col gap-0.5 text-left"><span class="font-semibold">{{ x.title }}</span><span class="text-muted text-[13px]">{{ x.text }}</span></span>
          </button>
        </section>
      </template>
    </aside>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { House, WifiOff, X, Users, Search, Clock, Navigation, TriangleAlert, RefreshCw } from 'lucide-vue-next';
import MapBox from '../../components/MapBox.vue';
import SearchBox from '../../components/SearchBox.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import { useLive } from '../../stores/live.js';
import { useSession } from '../../stores/session.js';
import { api } from '../../api/index.js';
import { useModals } from '../../lib/modals.js';
import { liveText, STATUS_COLOR, TONE_COLOR, TONE_DOT, SHIFT_STATUS, shiftTitle, windowShort, hm, pl, orderNo } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const live = useLive();
const modals = useModals();
const session = useSession();
const orgId = computed(() => route.params.orgId);
const perms = computed(() => session.perms);
const q = ref('');
const mapRef = ref(null);
const bases = ref([]);
const detail = ref(null);
const tick = ref(Date.now());
const timer = setInterval(() => (tick.value = Date.now()), 1000);
onBeforeUnmount(() => clearInterval(timer));

const snapshot = computed(() => live.snapshot);
const now = computed(() => (tick.value, live.now()));
const ACTIVE = ['moving', 'at_stop', 'late', 'offline', 'idle'];
const onShift = computed(() => live.items.filter((x) => ACTIVE.includes(x.status) && x.startedAt && !x.endedAt));
const empty = computed(() => !!snapshot.value && onShift.value.length === 0);
const reconnecting = computed(() => !live.connected && live.everConnected);
const lostLabel = computed(() => (snapshot.value ? hm(snapshot.value.serverTime, live.offsetMin) : ''));

const ql = computed(() => q.value.trim().toLowerCase().replace(/^№\s*/, ''));
function matches(it) {
  if (!ql.value) return true;
  if (it.employee.name.toLowerCase().includes(ql.value) || String(it.number) === ql.value || (it.name || '').toLowerCase().includes(ql.value)) return true;
  return it.upcoming.some((u) => u.address.toLowerCase().includes(ql.value) || String(u.number) === ql.value.replace(/^0+/, ''));
}
// Фильтр по статусам: чипы над картой, можно выбрать один или несколько.
const STATUS_GROUPS = { moving: ['moving', 'idle'], at: ['at_stop'], late: ['late'], off: ['offline'] };
const statusFilter = ref([]);
const toggleStatus = (k) => { statusFilter.value = statusFilter.value.includes(k) ? statusFilter.value.filter((x) => x !== k) : [...statusFilter.value, k]; };
const passStatus = (it) => !statusFilter.value.length || statusFilter.value.some((k) => STATUS_GROUPS[k].includes(it.status));
const filtered = computed(() => onShift.value.filter((it) => matches(it) && passStatus(it)));

const selectedId = computed(() => route.query.shift || null);
const selected = computed(() => onShift.value.find((x) => x.shiftId === selectedId.value) || null);
const sText = computed(() => (selected.value ? liveText(selected.value, now.value) : { text: '', tone: 'muted' }));
const toneBg = { blue: '#EFF6FF', ok: '#F0FDF4', warn: '#FFF7ED', gray: '#F1F5F9', muted: '#F1F5F9' };
const pct = (it) => (it.total ? Math.round((it.done / it.total) * 100) : 0);

function select(id) {
  const query = { ...route.query };
  if (id) query.shift = id; else delete query.shift;
  router.replace({ query });
}

const chips = computed(() => {
  const c = (st) => onShift.value.filter((x) => (Array.isArray(st) ? st.includes(x.status) : x.status === st)).length;
  return [
    { key: 'moving', label: 'В пути', n: c(['moving', 'idle']), color: '#1D4ED8' },
    { key: 'at', label: 'На точке', n: c('at_stop'), color: '#15803D' },
    { key: 'late', label: 'Отстаёт', n: c('late'), color: '#C2410C' },
    { key: 'off', label: `Нет связи > ${session.org?.alerts?.offlineMin ?? 10} мин`, n: c('offline'), color: '#64748B' }
  ];
});

const issues = computed(() => {
  const out = [];
  const minsAgo = (iso) => Math.max(0, Math.round((now.value - Date.parse(iso)) / 60000));
  for (const it of onShift.value) {
    const name = it.employee.name;
    const lateOrd = it.upcoming.find((u) => u.lateMin > 0);
    if (it.status === 'late' || lateOrd) {
      out.push({ key: 'late-' + it.shiftId, shiftId: it.shiftId, icon: Clock, color: '#C2410C', bg: '#FFF7ED',
        title: it.status === 'late' ? `${name} отстаёт` : `${name} опаздывает к окну`,
        text: lateOrd ? `Прогноз: заказ ${orderNo(lateOrd.number)} опоздает на ${lateOrd.lateMin} мин (${windowShort(lateOrd)})` : `Отстаёт от плана на ${it.behindMin} мин` });
    }
    if (it.deviationM) {
      const a = live.alerts.find((x) => x.kind === 'deviation' && x.shiftId === it.shiftId);
      out.push({ key: 'dev-' + it.shiftId, shiftId: it.shiftId, icon: Navigation, color: '#1D4ED8', bg: '#EFF6FF',
        title: `${name} ушёл с маршрута`, text: `${it.deviationM} м от плановой линии${a ? ` · ${minsAgo(a.at)} мин назад` : ''}` });
    }
    if (it.status === 'offline') {
      out.push({ key: 'off-' + it.shiftId, shiftId: it.shiftId, icon: TriangleAlert, color: '#475569', bg: '#F1F5F9',
        title: `${name} не на связи`, text: `Последняя точка в ${hm(it.lastSeenAt, it.serverOffsetMin)}. Данные дойдут, когда появится сеть` });
    }
  }
  return out;
});

// ---------- Карта ----------
const markers = computed(() => {
  const list = [];
  // Базы показываем только те, что стоят началом или концом смены у выделенного сотрудника.
  const sel = selected.value;
  const roles = new Map();
  if (sel?.start?.kind === 'base' && sel.start.baseId) roles.set(sel.start.baseId, ['начало']);
  if (sel?.end?.kind === 'base' && sel.end.baseId) roles.set(sel.end.baseId, [...(roles.get(sel.end.baseId) || []), 'конец']);
  for (const b of bases.value.filter((x) => roles.has(x.id))) {
    const role = roles.get(b.id).join(' и ') + ' смены';
    list.push({
      id: 'b-' + b.id, kind: 'base', lat: b.lat, lng: b.lng, label: String(b.number), title: `База ${b.number} · ${b.name}`, clickable: true,
      tooltip: {
        hint: perms.value.settings ? 'Нажмите, чтобы открыть настройки' : 'Нажмите, чтобы открыть',
        title: `База ${b.number} · ${b.name}`,
        lines: [b.address, role[0].toUpperCase() + role.slice(1) + (sel.end.baseId === b.id && sel.endEta ? ` · прибытие ${sel.endEta}` : '')]
      }
    });
  }
  if (sel && detail.value?.id === sel.shiftId) {
    for (const s of detail.value.stops.filter((x) => ['assigned', 'enroute'].includes(x.status))) {
      list.push({
        id: 's-' + s.orderId, kind: 'stop', lat: s.lat, lng: s.lng, label: String(s.seq), state: s.isNext ? 'next' : s.lateMin > 0 ? 'late' : '', title: s.address, clickable: true,
        tooltip: stopTip(s)
      });
    }
  }
  // На карте только сотрудники на смене: смена начата и не завершена, позиция известна.
  for (const it of onShift.value) {
    if (!it.position) continue;
    if (!passStatus(it) && selectedId.value !== it.shiftId) continue;
    // При выделенной смене остальные метки приглушены, как при поиске.
    const dim = (q.value && !matches(it)) || reconnecting.value || (!!selectedId.value && selectedId.value !== it.shiftId);
    list.push({
      id: 'e-' + it.shiftId, kind: 'employee', lat: it.position.lat, lng: it.position.lng, label: it.employee.initials,
      color: STATUS_COLOR[it.status], selected: selectedId.value === it.shiftId, dim, title: `${shiftTitle(it)} · ${it.employee.name}: ${liveText(it, now.value).text}`, zIndex: 5,
      clickable: true,
      // У выделенной смены подсказки нет: всё видно в карточке справа.
      tooltip: selectedId.value === it.shiftId ? null : shiftTip(it)
    });
  }
  return list;
});
const lines = computed(() => {
  if (!selected.value || detail.value?.id !== selected.value.shiftId) return [];
  const d = detail.value;
  const pos = selected.value.position;
  const plan = d.plan.slice();
  if (pos && plan.length) plan[0] = [pos.lat, pos.lng];
  return [
    { id: 'track', coords: d.track.map(([, lat, lng]) => [lat, lng]), color: '#1E3A8A', width: 4, opacity: 0.8, fit: false },
    { id: 'plan', coords: plan, color: '#60A5FA', width: 5, dash: [2.2, 1.6], casing: true }
  ];
});
const fitKey = ref(0);

// Краткая информация о смене при наведении: смена, исполнитель, статус, прогресс.
function shiftTip(it) {
  const st = liveText(it, now.value);
  return {
    title: `${shiftTitle(it)} · ${it.employee.name}`,
    lines: [`${it.shiftStart}–${it.shiftEnd} · ${it.start.label} → ${it.end.label}`],
    status: { text: st.text, color: TONE_COLOR[st.tone], dot: TONE_DOT[st.tone] },
    progress: { done: it.done, total: it.total, color: '#15803D' },
    hint: 'Нажмите, чтобы открыть подробности смены'
  };
}

function stopTip(s) {
  const late = s.lateMin > 0;
  return {
    title: `Заказ № ${String(s.number).padStart(2, '0')} · точка ${s.seq}`,
    lines: [s.address + (s.addressExtra ? `, ${s.addressExtra}` : ''), s.exact ? `Точно к ${s.windowFrom}` : `Окно ${s.windowFrom}–${s.windowTo}`],
    status: s.eta
      ? { text: (s.isNext ? 'Следующая · ' : '') + `прибытие ${s.eta}` + (late ? ` · опоздание ${s.lateMin} мин` : ''), color: late ? '#B91C1C' : '#1D4ED8', dot: late ? '#DC2626' : '#2563EB' }
      : null,
    hint: 'Нажмите, чтобы открыть карточку заказа'
  };
}

function onMarker(id) {
  if (id.startsWith('e-')) select(id.slice(2));
  if (id.startsWith('b-')) modals.open('base', id.slice(2));
  if (id.startsWith('s-')) modals.open('order', id.slice(2));
}

async function loadBases() {
  try { bases.value = (await api.bases.list(orgId.value)).items; } catch { bases.value = []; }
}
async function loadDetail() {
  if (!selectedId.value) { detail.value = null; return; }
  try { detail.value = await api.shifts.get(orgId.value, selectedId.value); } catch { detail.value = null; }
}
loadBases();
watch(() => live.versions.bases, loadBases);
watch(selectedId, async (id) => {
  await loadDetail();
  if (id) fitKey.value++;
}, { immediate: true });
watch(() => live.versions.routes, loadDetail);
const detailTimer = setInterval(() => { if (selectedId.value) loadDetail(); }, 15000);
onBeforeUnmount(() => clearInterval(detailTimer));
let fittedOnce = false;
watch(() => live.items.length, (n) => { if (n && !fittedOnce) { fittedOnce = true; fitKey.value++; } }, { immediate: true });
watch(bases, () => { if (empty.value) fitKey.value++; });
</script>
