<template>
  <div class="-mb-1.5 flex flex-wrap items-center gap-3">
    <RouterLink :to="{ name: 'shifts', params: { orgId }, query: d && d.date !== today ? { date: d.date } : {} }" class="inline-flex items-center gap-1.5 font-semibold no-underline"><ArrowLeft :size="18" />Все смены</RouterLink>
  </div>

  <div v-if="error" class="card empty">
    <span class="ico"><CalendarDays :size="26" /></span>
    <span class="ttl">{{ error.status === 404 ? 'Смена не найдена' : 'Не удалось открыть смену' }}</span>
    <span class="txt">{{ error.status === 404 ? 'Возможно, черновик удалили. Вернитесь к списку смен.' : error.message }}</span>
    <div class="flex gap-2"><RouterLink :to="{ name: 'shifts', params: { orgId } }" class="btn">К списку смен</RouterLink><button type="button" class="btn" @click="load">Повторить</button></div>
  </div>
  <div v-else-if="!d" class="text-muted flex items-center gap-2.5"><LoaderCircle :size="20" class="animate-spin" />Загружаем смену…</div>

  <template v-else>
    <header class="page-head">
      <div class="flex flex-col gap-0.5">
        <div class="flex flex-wrap items-center gap-2.5"><h1 class="page-title">{{ shiftNo(d) }}</h1><span :class="SHIFT_STATUS[d.status].cls">{{ SHIFT_STATUS[d.status].label }}</span><span v-if="d.name" class="font-semibold text-ink-2">{{ d.name }}</span></div>
        <span class="text-muted">{{ headSub }}</span>
      </div>
      <div class="ml-auto flex flex-wrap items-center gap-2.5">
        <div v-if="hasTrack || active" role="group" aria-label="Что показать на карте" class="flex h-11 flex-wrap items-center gap-x-[18px] gap-y-1.5 rounded-xl border border-line bg-white px-3">
          <button v-if="active" type="button" role="switch" :aria-checked="showEta" class="inline-flex h-10 items-center gap-2.5 border-0 bg-transparent px-1 font-semibold text-ink [&_.switch]:pointer-events-none" @click="showEta = !showEta"><span class="switch sm" :aria-checked="showEta" aria-hidden="true"></span>Время прибытия</button>
          <button type="button" role="switch" :aria-checked="showPath" class="inline-flex h-10 items-center gap-2.5 border-0 bg-transparent px-1 font-semibold text-ink [&_.switch]:pointer-events-none" @click="showPath = !showPath"><span class="switch sm" :aria-checked="showPath" aria-hidden="true"></span>Путь</button>
        </div>
        <template v-if="perms.dispatch">
          <template v-if="d.status === 'draft'">
            <button type="button" class="btn btn-outline-danger btn-md" @click="confirm = 'delete'">Удалить черновик</button>
            <BusyButton type="button" size="btn-md" :busy="busy === 'send'" :disabled="!d.employee || !openCount" :title="sendHint" @click="send">Отправить к выполнению</BusyButton>
          </template>
          <template v-else-if="d.status === 'ready'">
            <BusyButton type="button" variant="" size="btn-md" :busy="busy === 'return'" @click="returnToDraft">Вернуть в черновик</BusyButton>
            <button type="button" class="btn btn-outline-danger btn-md" @click="confirm = 'cancel'">Отменить смену</button>
          </template>
        </template>
      </div>
    </header>

    <div v-if="banner" role="status" class="banner flex-wrap" :class="'banner-' + banner.tone">
      <span class="flex flex-[1_1_360px] flex-col gap-0.5">
        <span class="font-semibold" :style="{ color: banner.titleColor }">{{ banner.title }}</span>
        <span class="text-[13px]" :style="{ color: banner.textColor }">{{ banner.text }}</span>
      </span>
      <button v-if="banner.ack" type="button" class="btn" @click="ack(banner.ack)">Понятно</button>
      <BusyButton v-if="banner.calc && perms.dispatch" type="button" size="btn-md" :busy="busy === 'calc'" @click="calculate"><RefreshCw :size="16" />{{ active ? 'Рассчитать от текущей точки' : 'Рассчитать маршрут' }}</BusyButton>
      <button v-if="banner.assign && perms.dispatch" type="button" class="btn btn-primary btn-md" @click="showAssign = true">Назначить исполнителя</button>
    </div>
    <div v-if="actionError" class="alert alert-error" role="alert">{{ actionError }}</div>

    <div class="flex flex-wrap items-stretch gap-4">
      <div class="flex min-w-0 flex-[999_1_520px] flex-col gap-3">
        <section aria-label="Карта смены" class="relative h-[640px] overflow-hidden rounded-2xl border border-map-line">
          <MapBox :markers="markers" :lines="lines" :fit-key="fitKey" :max-fit-zoom="15" @marker-click="onMarker">
            <div v-if="legend.length" class="absolute top-3.5 left-3.5 z-[2] flex flex-wrap gap-3.5 rounded-xl bg-white px-3.5 py-2.5 text-[13px] font-medium shadow-chip">
              <span v-for="l in legend" :key="l.label" class="inline-flex items-center gap-2"><svg v-if="l.line" width="28" height="6" aria-hidden="true"><path d="M0 3h28" :stroke="l.line" stroke-width="4" :stroke-dasharray="l.dash" stroke-linecap="round" /></svg><span v-else class="size-2.5 rounded-full" :style="{ background: l.dot }"></span>{{ l.label }}</span>
            </div>
            <div v-if="!d.stops.length" class="map-note left-[50%] bottom-auto top-16 -translate-x-1/2 max-w-[80%] whitespace-normal text-center rounded-xl py-2 px-3.5">В смене пока нет заказов. Добавьте их справа, затем рассчитайте маршрут.</div>
            <div v-else-if="active && !hasTrack" class="map-note left-[50%] bottom-auto top-16 -translate-x-1/2 max-w-[80%] whitespace-normal text-center rounded-xl py-2 px-3.5">Путь появится, когда придут первые точки от телефона.</div>
          </MapBox>
        </section>

        <section v-if="showPath && hasTrack" aria-label="История пути" class="card flex flex-wrap items-center gap-4 px-[18px] py-3.5">
          <button type="button" class="flex size-11 flex-none items-center justify-center rounded-full border-0 bg-primary" :aria-label="playing ? 'Пауза' : 'Воспроизвести путь'" @click="togglePlay"><Pause v-if="playing" :size="20" color="#fff" /><Play class="ml-0.5" v-else :size="20" color="#fff" /></button>
          <div class="flex min-w-0 flex-[1_1_300px] flex-col gap-1.5">
            <div class="relative h-7 cursor-pointer touch-none" @pointerdown="scrubStart">
              <div class="absolute inset-x-0 top-3 h-1 rounded-sm bg-line"></div>
              <div class="absolute top-3 left-0 h-1 rounded-sm bg-track" :style="{ width: pos(cursor) + '%' }"></div>
              <span v-for="s in doneMarks" :key="s.id" class="absolute top-2 -ml-1.5 size-3 rounded-full border-2 border-white" :style="{ left: pos(s.t) + '%', background: s.color }" :title="s.title"></span>
              <span ref="thumb" role="slider" tabindex="0" aria-label="Время на пути" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="Math.round(pos(cursor))" :aria-valuetext="hm(new Date(cursor).toISOString(), offset)" class="absolute top-0.5 -ml-3 size-6 rounded-full border-[3px] border-track bg-white shadow-[0_1px_3px_rgba(15,23,42,.3)]" :style="{ left: pos(cursor) + '%' }" @keydown.left.prevent="nudge(-5)" @keydown.right.prevent="nudge(5)"></span>
            </div>
            <div class="flex justify-between text-xs text-muted tabular-nums"><span v-for="l in scaleLabels" :key="l">{{ l }}</span></div>
          </div>
          <span class="tabular-nums font-bold text-lg">{{ hm(new Date(cursor).toISOString(), offset) }}</span>
          <button v-if="!active || cursor < tlEnd - 60000" type="button" class="h-8 rounded-lg border border-line-2 bg-white px-2.5 font-bold" @click="cycleSpeed">×{{ speed }}</button>
          <span v-if="isLiveCursor" class="inline-flex items-center gap-1.5 rounded-full bg-ok-soft px-2.5 py-1 text-[13px] font-semibold text-ok-ink [&>span]:size-2 [&>span]:rounded-full [&>span]:bg-ok-dot"><span></span>Сейчас</span>
          <button v-else-if="active" type="button" class="btn btn-sm" @click="goLive">К текущему</button>
        </section>
      </div>

      <aside class="card flex min-w-0 flex-[1_1_360px] flex-col gap-3.5 p-[18px]">
        <!-- Исполнитель: информация о смене всегда дополнена информацией о сотруднике -->
        <div class="flex items-center gap-3 rounded-xl border border-line p-3">
          <UserAvatar v-if="d.employee" :initials="d.employee.initials" :photo="d.employee.photo" :size="40" :bg="avatarBg" />
          <span v-else class="flex size-10 flex-none items-center justify-center rounded-full border-2 border-dashed border-line-2 font-bold text-muted">?</span>
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span class="text-xs text-muted">Исполнитель</span>
            <span class="font-semibold" :class="{ 'text-warn-ink': !d.employee }">{{ d.employee ? d.employee.name : 'Не назначен' }}</span>
            <span v-if="d.employee" class="hint truncate text-[13px]">{{ d.employee.email }}</span>
          </span>
          <button v-if="perms.dispatch && editable" type="button" class="btn" @click="showAssign = true">{{ d.employee ? 'Сменить' : 'Назначить' }}</button>
        </div>

        <div class="flex items-baseline justify-between gap-2">
          <h2 class="text-base font-bold">Параметры смены</h2>
          <button v-if="perms.dispatch && editable" type="button" class="btn-link" @click="showParams = true">Изменить</button>
        </div>
        <div class="grid grid-cols-2 gap-2 text-[13px]">
          <div class="col-span-2 flex flex-col gap-0.5 rounded-[10px] bg-soft-2 p-2.5"><span class="text-muted">Время</span><span class="font-semibold">{{ d.shiftStart }}–{{ d.shiftEnd }}</span></div>
          <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft-2 p-2.5"><span class="text-muted">Начало</span><span class="font-semibold">{{ d.endpoints.start.label }}</span></div>
          <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft-2 p-2.5"><span class="text-muted">Конец</span><span class="font-semibold">{{ d.endpoints.end.label }}</span></div>
        </div>
        <span v-if="profileNote" class="hint -mt-1.5 text-xs">{{ profileNote }}</span>

        <div class="grid grid-cols-3 gap-2">
          <template v-if="active || d.status === 'done'">
            <div class="stat"><span>Пройдено</span><b>{{ km(d.stats.traveledM) }}</b></div>
            <div v-if="active && status === 'offline'" class="stat"><span>Нет связи</span><b>{{ d.stats.offlineMin }} мин</b></div>
            <div v-else-if="active" class="stat"><span>Осталось</span><b>{{ km(d.stats.remainingM) }}</b></div>
            <div v-else class="stat"><span>Смена</span><b>{{ duration(d.stats.shiftMin) }}</b></div>
          </template>
          <template v-else>
            <div class="stat" :class="{ dim: stale }"><span>Путь</span><b>{{ d.routeState === 'empty' || d.routeState === 'not_calculated' ? '—' : km(d.stats.planM) }}</b></div>
            <div class="stat" :class="{ dim: stale }"><span>Закончит</span><b>{{ d.stats.planEnd && d.routeState !== 'not_calculated' ? d.stats.planEnd : '—' }}</b></div>
          </template>
          <div class="stat" :class="{ warn: d.stats.lateCount && !stale, ok: !d.stats.lateCount && d.routeState === 'ok' && d.status !== 'done' }"><span>Опоздания</span><b>{{ lateLabel }}</b></div>
        </div>

        <div class="mt-1 flex items-baseline justify-between gap-2">
          <h2 class="text-base font-bold">Заказы · {{ liveStops.length }}</h2>
          <span class="hint" :class="{ 'text-warn-ink': stale }">{{ listHint }}</span>
        </div>
        <p v-if="!d.stops.length" class="hint m-0">Заказов пока нет. Добавьте заказы этого дня без смены или перетащите их в «Распределении».</p>
        <ol v-else class="m-0 flex list-none flex-col p-0">
          <li v-if="startRow" class="stop-row">
            <span class="flex size-7 flex-none items-center justify-center rounded-lg bg-ink"><House :size="16" color="#fff" /></span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="font-semibold">{{ startRow.title }}</span><span class="hint">{{ startRow.sub }}</span></span>
            <span class="tabular-nums text-ink-2">{{ startRow.time }}</span>
          </li>
          <li v-for="s in d.stops" :key="s.orderId" class="stop-row" :class="{ next: s.isNext }" @click="openOrder(s)">
            <span class="flex size-7 flex-none items-center justify-center rounded-full border-2 font-bold" :class="numCls(s)"><Check v-if="s.status === 'done'" :size="15" :stroke-width="3" /><X v-else-if="s.status === 'failed'" :size="15" :stroke-width="3" /><template v-else>{{ s.inRoute ? s.seq : '?' }}</template></span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span class="font-semibold" :class="{ strike: s.status === 'cancelled' }">{{ s.address }}{{ s.addressExtra ? ', ' + s.addressExtra : '' }}</span>
              <span class="hint" :style="{ color: stopColor(s) }">{{ stopSub(s) }}</span>
              <span v-if="isLastStop(s) && d.endpoints.end.kind === 'free' && d.routeState !== 'not_calculated'" class="pill mt-0.5 self-start">Конец маршрута</span>
            </span>
            <span v-if="['done', 'failed'].includes(s.status)" class="tabular-nums text-ink-2">{{ hm(s.completedAt, offset) }}</span>
            <span v-else-if="s.eta && showEta && s.status !== 'cancelled'" class="flex flex-col items-end">
              <span class="tabular-nums font-bold" :style="{ color: s.lateMin > 0 && !stale ? '#9A3412' : stale ? '#64748B' : '#0F172A' }">{{ status === 'offline' ? '~' + s.eta : s.eta }}</span>
              <span class="hint text-xs">прибытие</span>
            </span>
            <button v-if="canRemove(s)" type="button" class="icon-btn size-8" :aria-label="`Убрать заказ № ${s.number} из смены`" title="Убрать из смены" @click.stop="removeOrder(s)"><X :size="16" /></button>
          </li>
          <li v-if="endRow" class="stop-row">
            <span class="flex size-7 flex-none items-center justify-center rounded-lg bg-ink"><House :size="16" color="#fff" /></span>
            <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="font-semibold">{{ endRow.title }}</span><span class="hint">{{ endRow.sub }}</span></span>
            <span v-if="showEta" class="tabular-nums text-ink-2">{{ endRow.time }}</span>
          </li>
        </ol>
        <div v-if="perms.dispatch && editable" class="mt-auto flex flex-col gap-2.5">
          <button type="button" class="btn btn-md" @click="showAdd = true"><Plus :size="18" />Добавить заказы</button>
          <BusyButton v-if="openCount && !banner?.calc" type="button" variant="" size="btn-md" :busy="busy === 'calc'" :disabled="active && status === 'offline'" :title="active && status === 'offline' ? 'Позиция неизвестна, пока нет связи' : ''" @click="calculate"><RefreshCw :size="16" />{{ active ? 'Рассчитать от текущей точки' : 'Рассчитать маршрут' }}</BusyButton>
        </div>
      </aside>
    </div>
  </template>

  <AssignModal v-if="showAssign && d" :org-id="orgId" :shift="d" :today="today" @close="showAssign = false" @done="onAssigned" />
  <AddOrdersModal v-if="showAdd && d" :org-id="orgId" :shift="d" @close="showAdd = false" @done="onAdded" />
  <ShiftFormModal v-if="showParams && d" :org-id="orgId" :shift="d" :today="today" :bases="bases" @close="showParams = false" @saved="onParams" />
  <ModalDialog v-if="confirm" :title="confirm === 'delete' ? `Удалить черновик смены № ${d.number}?` : `Отменить смену № ${d.number}?`" :width="480" @close="confirm = ''">
    <div class="modal-body"><p class="m-0 leading-normal text-ink-2">{{ confirm === 'delete' ? 'Смена исчезнет из списка.' : `${d.employee ? d.employee.name.split(' ')[0] + ' больше не увидит смену в приложении. ' : ''}Смена останется в списке со статусом «Отменена».` }} {{ openCount ? `${pl(openCount, ['заказ вернётся', 'заказа вернутся', 'заказов вернутся'])} в «Без смены».` : '' }} Это действие не отменить.</p></div>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="confirm = ''">Не {{ confirm === 'delete' ? 'удалять' : 'отменять' }}</button>
        <BusyButton type="button" variant="btn-danger" size="btn-md" :busy="busy === confirm" @click="confirm === 'delete' ? removeShift() : cancelShift()">{{ confirm === 'delete' ? 'Удалить черновик' : 'Отменить смену' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ArrowLeft, CalendarDays, Check, House, LoaderCircle, Pause, Play, Plus, RefreshCw, X } from 'lucide-vue-next';
import MapBox from '../../components/MapBox.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import BusyButton from '../../components/BusyButton.vue';
import ModalDialog from '../../components/ModalDialog.vue';
import AssignModal from '../../components/shifts/AssignModal.vue';
import AddOrdersModal from '../../components/shifts/AddOrdersModal.vue';
import ShiftFormModal from '../../components/shifts/ShiftFormModal.vue';
import { api } from '../../api/index.js';
import { useModals } from '../../lib/modals.js';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';
import { dayLabel, duration, hm, km, orderNo, pl, shiftNo, windowShort, SHIFT_STATUS, STATUS_COLOR } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const modals = useModals();
const orgId = computed(() => route.params.orgId);
const shiftId = computed(() => route.params.shiftId);
const perms = computed(() => session.perms);
const today = computed(() => live.today);
const offset = computed(() => live.offsetMin);

const d = ref(null);
const error = ref(null);
const bases = ref([]);
const showEta = ref(true);
const showPath = ref(true);
const showAssign = ref(false);
const showAdd = ref(false);
const showParams = ref(false);
const confirm = ref('');
const busy = ref('');
const actionError = ref('');
const fitKey = ref(0);
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  try {
    const r = await api.shifts.get(orgId.value, shiftId.value, ctrl.signal);
    const first = !d.value || d.value.id !== r.id;
    d.value = r;
    error.value = null;
    if (first) { fitKey.value++; resetCursor(); }
  } catch (e) {
    if (e.name !== 'AbortError') error.value = e;
  }
}
async function loadBases() { try { bases.value = (await api.bases.list(orgId.value)).items; } catch { /* нет баз */ } }
watch(shiftId, () => { d.value = null; actionError.value = ''; load(); }, { immediate: true });
watch(() => live.versions.routes, load);
watch(() => live.versions.bases, loadBases);
loadBases();
// После «Создать и добавить заказы» сразу открываем выбор заказов.
watch(() => [d.value?.id, route.query.add], () => {
  if (d.value && route.query.add) {
    showAdd.value = true;
    const query = { ...route.query };
    delete query.add;
    router.replace({ query });
  }
}, { immediate: true });
const poll = setInterval(() => { if (!document.hidden && d.value && ['active', 'ready'].includes(d.value.status)) load(); }, 5000);
onBeforeUnmount(() => { clearInterval(poll); stopPlay(); });

// Для идущей смены статус и позицию берём из живого потока.
const liveItem = computed(() => (d.value?.status === 'active' ? live.items.find((x) => x.shiftId === d.value.id) : null));
const status = computed(() => liveItem.value?.status || d.value?.live);
const active = computed(() => d.value?.status === 'active');
const editable = computed(() => ['draft', 'ready', 'active'].includes(d.value?.status));
const stale = computed(() => d.value?.routeState === 'stale');
const hasTrack = computed(() => (d.value?.track?.length || 0) > 1);
const liveStops = computed(() => d.value.stops.filter((s) => s.status !== 'cancelled'));
const openCount = computed(() => d.value?.stops.filter((s) => ['assigned', 'enroute'].includes(s.status)).length || 0);
const avatarBg = computed(() => (active.value ? STATUS_COLOR[status.value] || '#1D4ED8' : d.value.status === 'done' ? '#15803D' : '#94A3B8'));
const firstName = computed(() => d.value?.employee?.name.split(' ')[0] || '');

const headSub = computed(() => {
  const x = d.value;
  const base = `${dayLabel(x.date, today.value)} · ${x.shiftStart}–${x.shiftEnd}`;
  if (x.status === 'active') return `${base} · идёт с ${hm(x.startedAt, offset.value)}`;
  if (x.status === 'done') return `${base} · ${x.live === 'autoclosed' ? 'закрыта автоматически' : 'завершена'} в ${hm(x.endedAt, offset.value)}`;
  if (x.status === 'ready') return `${base} · отправлена в ${hm(x.sentAt, offset.value)}`;
  if (x.status === 'cancelled') return `${base} · отменена в ${hm(x.cancelledAt, offset.value)}`;
  return `${base}${x.createdBy ? ` · ${createdWord(x.createdBy)} ${x.createdBy} в ${hm(x.createdAt, offset.value)}` : ''}`;
});
// «создала Анна Смирнова» / «создал Сергей Кузнецов» — по окончанию фамилии (упрощённо).
const createdWord = (name) => (/(ова|ева|ина|ая)$/.test(name.split(' ')[1] || '') ? 'создала' : 'создал');
const sendHint = computed(() => (!d.value.employee ? 'Сначала назначьте исполнителя' : !openCount.value ? 'Добавьте в смену хотя бы один заказ' : ''));

const banner = computed(() => {
  const x = d.value;
  if (!x) return null;
  if (x.status === 'cancelled') return { tone: 'neutral', title: 'Смена отменена', text: 'Заказы вернулись в «Без смены». Отменённую смену нельзя изменить.', titleColor: '#0F172A', textColor: '#475569' };
  if (x.status === 'done') {
    return { tone: 'neutral', title: 'Смена завершена', text: `${x.live === 'autoclosed' ? 'Смену закрыл сервер: сотрудник не нажал «Завершить смену».' : `Смена закрыта в ${hm(x.endedAt, offset.value)}.`} Заказы, до которых не дошли, получили статус «Не выполнен». Путь можно проиграть с любого места ползунком внизу.`, titleColor: '#0F172A', textColor: '#475569' };
  }
  if (active.value && status.value === 'offline') {
    return { tone: 'neutral', title: `Нет связи с телефоном исполнителя ${pl(x.stats.offlineMin ?? 0, ['минуту', 'минуты', 'минут'])}`,
      text: `Последняя точка в ${hm(x.lastSeenAt, offset.value)}. Приложение копит точки и отметки по заказам и пришлёт их позже. Рассчитать маршрут от текущей точки нельзя, пока позиция неизвестна.`, titleColor: '#0F172A', textColor: '#475569' };
  }
  if (stale.value) {
    return { tone: 'warn', calc: true, title: 'Маршрут устарел',
      text: `${x.staleReason || 'Состав или параметры смены поменялись'} после расчёта в ${hm(x.calculatedAt, offset.value)}. ${active.value ? `Рассчитайте маршрут от текущей точки: ${firstName.value} получит уведомление.` : x.status === 'ready' ? 'Рассчитайте маршрут заново: исполнитель получит уведомление.' : 'Рассчитайте маршрут заново, иначе он будет рассчитан при отправке к выполнению.'}`,
      titleColor: '#7C2D12', textColor: '#9A3412' };
  }
  if (x.routeState === 'not_calculated' && x.status !== 'active') {
    return { tone: 'warn', calc: true, title: 'Маршрут не рассчитан', text: 'Порядок заказов задаёт расчёт маршрута. Рассчитайте его сейчас или он будет рассчитан при отправке к выполнению.', titleColor: '#7C2D12', textColor: '#9A3412' };
  }
  if (active.value) {
    const dev = [...x.deviations].reverse().find((v) => !v.acknowledged && (!v.to || Date.parse(v.to) > live.now() - 60 * 60000));
    if (dev) {
      const lateNext = x.stops.find((s) => s.lateMin > 0 && ['assigned', 'enroute'].includes(s.status));
      return { tone: 'warn', ack: dev.id, title: `Отклонение от маршрута: ${dev.maxM} м, ${hm(dev.from, offset.value)}–${dev.to ? hm(dev.to, offset.value) : 'сейчас'}`,
        text: `${dev.to ? 'Сейчас снова на маршруте.' : 'Исполнитель сейчас вне плановой линии.'}${lateNext ? ` К заказу №${lateNext.seq} ожидается опоздание ~${lateNext.lateMin} мин.` : ''}`, titleColor: '#7C2D12', textColor: '#9A3412' };
    }
    return null;
  }
  if (!x.employee) return { tone: 'neutral', assign: true, title: 'Исполнитель не назначен', text: 'Без исполнителя смену нельзя отправить к выполнению.', titleColor: '#0F172A', textColor: '#475569' };
  if (x.status === 'ready') return { tone: 'info', title: `Смена видна ${dativeFirst(x.employee.name)} в приложении`, text: 'Смена начнётся, когда исполнитель нажмёт «Начать смену». Об изменениях состава заказов и исполнителя придёт уведомление.', titleColor: '#1E3A8A', textColor: '#1E40AF' };
  if (x.status === 'draft' && x.routeState === 'ok') return { tone: 'info', title: 'Черновик: исполнитель смену пока не видит', text: `Проверьте маршрут и нажмите «Отправить к выполнению» — смена появится у ${genitiveFirst(x.employee.name)} в приложении.`, titleColor: '#1E3A8A', textColor: '#1E40AF' };
  return null;
});
// «Сергею», «Марии» — дательный падеж имени (упрощённо).
function dativeFirst(name) {
  const f = name.split(' ')[0];
  if (/ия$/.test(f)) return f.replace(/я$/, 'и');
  if (/[ая]$/.test(f)) return f.replace(/[ая]$/, 'е');
  if (/й$/.test(f)) return f.replace(/й$/, 'ю');
  if (/ь$/.test(f)) return f.replace(/ь$/, 'ю');
  return f + 'у';
}
function genitiveFirst(name) {
  const f = name.split(' ')[0];
  if (/ия$/.test(f)) return f.replace(/я$/, 'и');
  if (/[ая]$/.test(f)) return f.replace(/а$/, 'ы').replace(/я$/, 'и');
  if (/й$/.test(f)) return f.replace(/й$/, 'я');
  if (/ь$/.test(f)) return f.replace(/ь$/, 'я');
  return f + 'а';
}

const profileNote = computed(() => {
  const x = d.value;
  const p = x.profile;
  if (!p || !x.employee) return '';
  const diff = [];
  if (p.shiftStart !== x.shiftStart || p.shiftEnd !== x.shiftEnd) diff.push(`время ${p.shiftStart}–${p.shiftEnd}`);
  if ((p.startBaseId || null) !== x.params.startBaseId || (p.endBaseId || null) !== x.params.endBaseId) diff.push('другие начало или конец');
  return diff.length ? `Параметры изменены для этой смены, в профиле ${genitiveFirst(x.employee.name)}: ${diff.join(', ')}.` : '';
});
const lateLabel = computed(() => {
  const x = d.value;
  if (!liveStops.value.length || x.routeState === 'not_calculated') return '—';
  if (stale.value && !active.value) return '?';
  if (x.stats.lateCount) return `${x.stats.lateCount} · ~${x.stats.lateMaxMin} мин`;
  return 'нет';
});
const listHint = computed(() => {
  const x = d.value;
  if (stale.value && !active.value) return 'Цифры — по прошлому расчёту';
  if (active.value || x.status === 'done') return `${x.done} из ${x.total} выполнено`;
  if (x.calculatedAt && x.routeState === 'ok') return `Маршрут рассчитан в ${hm(x.calculatedAt, offset.value)}`;
  return '';
});

async function ack(devId) {
  try { await api.shifts.ackDeviation(orgId.value, d.value.id, devId); load(); } catch { /* не критично */ }
}

// ---------- Действия ----------
async function run(key, fn, toast) {
  busy.value = key;
  actionError.value = '';
  try {
    const r = await fn();
    if (r && r.id === d.value?.id) d.value = r; else await load();
    if (toast) live.pushToast({ kind: 'ok', ...(typeof toast === 'function' ? toast(r) : toast) });
    return r;
  } catch (e) {
    actionError.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
    return null;
  } finally {
    busy.value = '';
  }
}
function calculate() {
  if (active.value) { modals.open('recalc', d.value.id); return; }
  run('calc', async () => { await api.shifts.calculate(orgId.value, d.value.id, false); return null; },
    { title: 'Маршрут рассчитан', text: d.value.status === 'ready' ? `${d.value.employee?.name || 'Исполнитель'} получит уведомление «Маршрут обновлён»` : 'Порядок заказов задан расчётом' });
}
const send = () => run('send', () => api.shifts.send(orgId.value, d.value.id), (r) => ({ title: `Смена № ${r.number} отправлена к выполнению`, text: `${r.autoCalculated ? 'Маршрут рассчитан заново. ' : ''}${r.employee.name} видит смену в приложении` }));
const returnToDraft = () => run('return', () => api.shifts.returnToDraft(orgId.value, d.value.id), { title: 'Смена возвращена в черновик', text: 'Исполнитель больше не видит её в приложении' });
async function cancelShift() {
  const r = await run('cancel', () => api.shifts.cancel(orgId.value, d.value.id), { title: `Смена № ${d.value.number} отменена`, text: 'Заказы вернулись в «Без смены»' });
  confirm.value = '';
  return r;
}
async function removeShift() {
  busy.value = 'delete';
  try {
    await api.shifts.remove(orgId.value, d.value.id);
    live.pushToast({ kind: 'ok', title: `Черновик смены № ${d.value.number} удалён` });
    router.replace({ name: 'shifts', params: { orgId: orgId.value }, query: d.value.date !== today.value ? { date: d.value.date } : {} });
  } catch (e) {
    actionError.value = e.message;
    confirm.value = '';
  } finally {
    busy.value = '';
  }
}
const canRemove = (s) => perms.value.dispatch && editable.value && ['assigned', 'enroute'].includes(s.status) && !s.atStop;
function removeOrder(s) {
  run('remove-' + s.orderId, () => api.shifts.removeOrder(orgId.value, d.value.id, s.orderId), { title: `Заказ ${orderNo(s.number)} убран из смены`, text: 'Он ждёт в «Без смены»' });
}
function onAssigned(r) {
  showAssign.value = false;
  d.value = r;
  live.pushToast({ kind: 'ok', title: r.employee ? `Исполнитель: ${r.employee.name}` : 'Исполнитель снят', text: r.employee && r.status !== 'draft' ? 'Сотрудник получит уведомление' : '' });
}
function onAdded({ shift, count }) {
  showAdd.value = false;
  d.value = shift;
  live.pushToast({ kind: 'ok', title: `${pl(count, ['заказ добавлен', 'заказа добавлено', 'заказов добавлено'])} в смену № ${shift.number}`, text: shift.calculatedAt ? 'Маршрут устарел: рассчитайте его заново' : 'Рассчитайте маршрут, когда состав будет готов' });
}
function onParams(r) {
  showParams.value = false;
  d.value = r;
  live.pushToast({ kind: 'ok', title: 'Параметры смены сохранены', text: r.routeState === 'stale' ? 'Маршрут устарел: рассчитайте его заново' : '' });
}

// ---------- Точки маршрута ----------
const startRow = computed(() => {
  const x = d.value;
  const s = x.endpoints.start;
  if (x.startPoint) return s.kind === 'base'
    ? { title: `${s.label} · начало маршрута`, sub: `${s.address} · выехал в ${hm(x.startPoint.at, offset.value)}`, time: hm(x.startPoint.at, offset.value) }
    : { title: 'Начало · произвольное', sub: `Где нажал «Начать смену», ${hm(x.startPoint.at, offset.value)}`, time: hm(x.startPoint.at, offset.value) };
  if (s.kind === 'base') return { title: `${s.label} · начало маршрута`, sub: s.address, time: x.shiftStart };
  return null;
});
const endRow = computed(() => {
  const e = d.value.endpoints.end;
  if (e.kind !== 'base') return null;
  return { title: `${e.label} · конец маршрута`, sub: e.address, time: d.value.status === 'done' ? hm(d.value.endedAt, offset.value) : d.value.endEta || '' };
});
const isLastStop = (s) => { const r = liveStops.value.filter((x) => x.inRoute); return r[r.length - 1]?.orderId === s.orderId; };
function numCls(s) {
  if (s.status === 'done') return 'border-ok bg-ok text-white';
  if (s.status === 'failed') return 'border-danger bg-danger text-white';
  if (s.status === 'cancelled') return 'border-line-2 bg-white text-quiet';
  if (!s.inRoute) return 'border-dashed border-warn-dot bg-white text-warn-ink';
  if (s.isNext) return 'border-primary bg-primary text-white';
  if (stale.value && !active.value) return 'border-quiet bg-white text-faint';
  if (s.lateMin > 0) return 'border-warn bg-white text-warn';
  return 'border-primary bg-white text-primary';
}
function stopSub(s) {
  const w = windowShort(s).replace(/^о/, 'О').replace(/^б/, 'Б').replace(/^т/, 'Т');
  if (s.status === 'cancelled') return 'Отменён';
  if (s.status === 'done') return `Выполнен в ${hm(s.completedAt, offset.value)} · ${windowShort(s)}`;
  if (s.status === 'failed') return `Не выполнен: ${s.failReason}`;
  if (!s.inRoute) return `${w} · ещё не в маршруте`;
  if (s.atStop) return `На точке · ${windowShort(s)}`;
  if (s.isNext) return `Следующий · ${windowShort(s)}`;
  if (s.lateMin > 0 && !stale.value) return `${w} · опоздание ~${s.lateMin} мин`;
  return w;
}
const stopColor = (s) => (s.status === 'done' ? '#166534' : s.status === 'failed' ? '#991B1B' : !s.inRoute && s.status !== 'cancelled' ? '#9A3412' : s.isNext ? '#1E40AF' : s.lateMin > 0 && !stale.value ? '#9A3412' : '#475569');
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

const stopState = (s) => (s.status === 'done' ? 'done' : s.status === 'failed' ? 'failed' : !s.inRoute ? 'new' : s.isNext ? 'next' : stale.value && !active.value ? 'stale' : s.lateMin > 0 ? 'late' : '');
const markers = computed(() => {
  const x = d.value;
  if (!x) return [];
  const list = [];
  const ids = [x.endpoints.start.baseId, x.endpoints.end.baseId];
  for (const b of bases.value.filter((y) => ids.includes(y.id))) list.push({ id: 'b-' + b.id, kind: 'base', lat: b.lat, lng: b.lng, label: String(b.number), title: `База ${b.number} · ${b.name}` });
  if (x.startPoint && x.endpoints.start.kind === 'free') list.push({ id: 'start', kind: 'start', lat: x.startPoint.lat, lng: x.startPoint.lng, title: 'Начало смены' });
  for (const s of x.stops) {
    if (s.status === 'cancelled') continue;
    list.push({ id: 's-' + s.orderId, kind: 'stop', lat: s.lat, lng: s.lng, label: s.inRoute ? String(s.seq) : '?', state: stopState(s), title: `${s.inRoute ? s.seq + '. ' : 'Новый, вне маршрута · '}${s.address}${showEta.value && s.eta ? ' · прибытие ' + s.eta : ''}` });
  }
  const p = liveItem.value?.position || x.position;
  if (cursorPoint.value) list.push({ id: 'cursor', kind: 'pos', lat: cursorPoint.value.lat, lng: cursorPoint.value.lng, zIndex: 6, fit: false });
  else if (active.value && p && x.employee) list.push({ id: 'me', kind: 'employee', lat: p.lat, lng: p.lng, label: x.employee.initials, color: STATUS_COLOR[status.value], title: x.employee.name, zIndex: 6, dim: status.value === 'offline' });
  return list;
});

const lines = computed(() => {
  const x = d.value;
  if (!x) return [];
  const out = [];
  const planColor = stale.value && !active.value ? '#94A3B8' : '#60A5FA';
  let plan = (active.value ? x.plan : x.planFull).slice();
  const p = liveItem.value?.position;
  if (active.value && p && plan.length) plan[0] = [p.lat, p.lng];
  if (!showPath.value || !hasTrack.value || active.value) out.push({ id: 'plan', coords: plan, color: planColor, width: 5, dash: [2.4, 1.7], casing: true, opacity: active.value || !hasTrack.value ? 1 : 0.6 });
  else out.push({ id: 'plan', coords: x.planFull, color: planColor, width: 5, dash: [2.4, 1.7], casing: true, opacity: 0.55 });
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
    if (status.value === 'offline' && x.position) {
      const next = x.stops.find((s) => s.isNext);
      if (next) out.push({ id: 'nodata', coords: [[x.position.lat, x.position.lng], [next.lat, next.lng]], color: '#94A3B8', width: 4, dash: [0.6, 1.6], fit: false });
    }
  }
  return out;
});
const legend = computed(() => {
  const x = d.value;
  const out = [];
  if (!x.stops.length) return out;
  if (x.planFull.length > 1 || x.plan.length > 1) out.push({ label: stale.value && !active.value ? 'Маршрут до изменений' : 'Плановый маршрут', line: stale.value && !active.value ? '#94A3B8' : '#60A5FA', dash: '7 5' });
  if (showPath.value && hasTrack.value) out.push({ label: 'Фактический путь', line: '#1E3A8A' });
  if (showPath.value && hasTrack.value && x.deviations.length) out.push({ label: 'Отклонение', line: '#C2410C' });
  if (showPath.value && x.gaps.length) out.push({ label: 'Нет данных', line: '#94A3B8', dash: '3 5' });
  if (x.stops.some((s) => !s.inRoute && ['assigned', 'enroute'].includes(s.status))) out.push({ label: 'Ещё не в маршруте', dot: '#F97316' });
  return out;
});
function onMarker(id) {
  if (id.startsWith('s-')) openOrder({ orderId: id.slice(2) });
  if (id.startsWith('b-')) modals.open('base', id.slice(2));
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
  following.value = !!d.value && d.value.status === 'active';
  cursor.value = following.value ? (d.value?.track.at(-1)?.[0] ?? 0) : (d.value?.track.at(-1)?.[0] ?? 0);
  if (!following.value) cursor.value = d.value?.track?.[Math.floor((d.value.track.length - 1) * 0.5)]?.[0] ?? 0;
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
