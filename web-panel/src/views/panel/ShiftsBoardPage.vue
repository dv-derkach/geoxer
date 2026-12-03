<template>
  <ShiftsHeader v-model:date="date" view="board" :today="today" :sub="headSub" :can-create="perms.dispatch" />

  <div class="flex flex-wrap items-center gap-3 rounded-xl border border-line bg-white px-4 py-3">
    <span class="flex-[1_1_420px] text-ink-2">{{ isPast ? 'Прошедший день: распределение только для просмотра.' : 'Перетащите заказ в смену, чтобы прикрепить его, или в «Без смены», чтобы открепить. Порядок внутри смены задаёт расчёт маршрута, вручную его не меняют. Выполненные заказы не переносятся.' }}</span>
    <label class="checkbox"><input v-model="hideDone" type="checkbox" />Скрыть завершённые смены</label>
  </div>

  <section v-if="!shifts && !error" class="card flex flex-col gap-3.5 p-4.5" aria-busy="true"><div v-for="i in 4" :key="i" class="skel h-5"></div></section>
  <section v-else-if="error" class="card empty"><span class="ico"><WifiOff :size="26" /></span><span class="ttl">Не удалось загрузить смены</span><span class="txt">{{ error }}</span><button type="button" class="btn" @click="load">Повторить</button></section>

  <div v-else class="board -mx-4 flex items-start gap-3 overflow-x-auto px-4 pb-3 lg:-mx-6 lg:px-6">
    <section
      v-for="col in columns"
      :key="col.id"
      :aria-label="col.id ? shiftTitle(col.shift) : 'Без смены'"
      class="board-col relative flex max-h-[calc(100vh-232px)] min-h-40 flex-[0_0_292px] flex-col overflow-hidden rounded-2xl border bg-board transition-colors"
      :class="[col.id ? 'border-line' : 'border-warn-dot/40 bg-warn-soft', { '!border-primary !bg-primary-soft': dragOver === col.id && canDrop(col) }]"
      @dragover.prevent="onDragOver(col)"
      @dragleave="onDragLeave(col, $event)"
      @drop.prevent="onDrop(col)"
    >
      <span class="absolute inset-x-0 top-0 h-1" :style="{ background: col.id ? STATUS_BAR[col.shift.status] : '#F97316' }" aria-hidden="true"></span>
      <header v-if="!col.id" class="flex min-h-[92px] flex-col gap-1 border-b border-warn-dot/20 px-3.5 pt-3.5 pb-2.5">
        <span class="flex items-center justify-between gap-2"><span class="text-[15px] font-bold">Без смены</span><span class="board-count">{{ col.orders.length }}</span></span>
        <span class="hint text-xs">Заказы на {{ dayMonth(date) }}, ещё не прикреплённые к смене</span>
      </header>
      <header v-else class="flex min-h-[92px] flex-col gap-1.5 border-b border-line bg-white px-3.5 pt-3.5 pb-2.5">
        <div class="flex items-center gap-2.5">
          <UserAvatar v-if="col.shift.employee" :initials="col.shift.employee.initials" :photo="col.shift.employee.photo" :size="32" :bg="avatarColor(col.shift)" />
          <span v-else class="flex size-8 flex-none items-center justify-center rounded-full border-2 border-dashed border-line-2 text-xs font-bold text-muted">?</span>
          <span class="flex min-w-0 flex-1 flex-col">
            <RouterLink :to="{ name: 'shift', params: { orgId, shiftId: col.id } }" class="truncate text-[15px] font-bold text-ink no-underline hover:text-primary">{{ shiftNo(col.shift) }}<template v-if="col.shift.name"> · {{ col.shift.name }}</template></RouterLink>
            <span class="truncate text-[13px]" :class="col.shift.employee ? 'text-ink-2' : 'font-semibold text-warn-ink'">{{ col.shift.employee ? col.shift.employee.name : 'Исполнитель не назначен' }}</span>
          </span>
          <span class="board-count">{{ col.orders.length }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <span :class="SHIFT_STATUS[col.shift.status].cls">{{ SHIFT_STATUS[col.shift.status].label }}</span>
          <span class="text-xs tabular-nums text-muted">{{ col.shift.shiftStart }}–{{ col.shift.shiftEnd }}</span>
          <span v-if="col.shift.routeState === 'stale' && col.shift.status !== 'done'" class="pill pill-orange">Маршрут устарел</span>
          <span v-else-if="col.shift.routeState === 'not_calculated'" class="pill pill-orange">Не рассчитан</span>
        </div>
      </header>
      <div class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-2.5">

      <template v-for="o in col.orders" :key="o.id">
        <div v-if="closed(o)" class="flex items-center gap-2 rounded-[10px] bg-soft-2 px-2.5 py-2 text-[13px] text-muted">
          <CircleCheck v-if="o.status === 'done'" :size="18" class="flex-none text-ok" />
          <CircleX v-else :size="18" class="flex-none text-danger" />
          <span class="min-w-0 flex-1 truncate">{{ orderNo(o.number) }} · {{ o.address }}</span>
          <span>{{ o.status === 'done' ? 'выполнен' : 'не выполнен' }}</span>
        </div>
        <article
          v-else
          class="flex gap-2 rounded-[10px] border border-line bg-white p-2.5 hover:border-line-2 [&.ghost]:border-dashed [&.ghost]:opacity-35"
          :class="{ ghost: dragId === o.id, 'cursor-grab': draggable(o), 'cursor-pointer': !draggable(o) }"
          :draggable="draggable(o)"
          tabindex="0"
          :aria-label="`Заказ ${orderNo(o.number)}`"
          @dragstart="onDragStart(o, $event)"
          @dragend="dragId = null; dragOver = null"
          @click="modals.open('order', o.id)"
          @keydown.enter="modals.open('order', o.id)"
        >
          <GripVertical v-if="draggable(o)" :size="14" class="mt-1 flex-none text-quiet" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5 text-[13px]">
            <span class="flex items-baseline gap-1.5"><span class="tabular-nums text-muted">{{ orderNo(o.number) }}</span><span class="text-sm font-semibold text-ink">{{ o.address }}{{ o.addressExtra ? ', ' + o.addressExtra : '' }}</span></span>
            <span v-if="o.windowFrom" class="inline-flex items-center gap-1" :class="o.lateMin > 0 ? 'text-warn-ink' : 'text-ink-2'"><Clock :size="13" />{{ windowLabel(o).replace('Точно в ', '') }}{{ o.lateMin > 0 ? ` · опоздание ~${o.lateMin} мин` : '' }}</span>
            <span v-else class="text-muted">Без окна</span>
            <span v-if="!col.id && o.comment" class="text-muted">{{ o.comment }}</span>
            <span v-if="col.id" :class="seqCls(o)">{{ seqText(o) }}</span>
          </span>
        </article>
      </template>

      <div v-if="dragOver === col.id && canDrop(col)" class="rounded-[10px] border-2 border-dashed border-primary bg-primary-soft px-3 py-3 text-center font-semibold text-primary-ink">
        {{ col.id ? `Отпустите, чтобы добавить в смену № ${col.shift.number}` : 'Отпустите, чтобы открепить от смены' }}
      </div>
      <div v-else-if="!col.orders.length" class="rounded-[10px] border-2 border-dashed border-line-2 px-3 py-4 text-center text-[13px] text-muted">
        {{ col.id ? (col.shift.employee ? 'Перетащите сюда заказы.' : 'Перетащите сюда заказы. Без исполнителя смену нельзя отправить к выполнению.') : 'Все заказы в сменах' }}
      </div>
      </div>
    </section>

    <button v-if="perms.dispatch && !isPast" type="button" class="flex min-h-40 flex-[0_0_200px] flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed border-line-2 bg-transparent font-semibold text-primary hover:bg-white" @click="modals.open('newShift', '1', date !== today ? { shiftDate: date } : {})">
      <Plus :size="20" />Новая смена
    </button>
  </div>

  <div v-if="moved" role="status" class="fixed bottom-5 left-1/2 z-[70] flex w-[min(760px,calc(100vw-32px))] -translate-x-1/2 flex-wrap items-center gap-3 rounded-xl bg-ink px-4 py-3 text-white shadow-pop lg:left-[calc(50%+130px)]">
    <span class="flex-[1_1_360px]"><b>{{ moved.title }}</b> {{ moved.text }}</span>
    <RouterLink v-if="moved.shiftId" :to="{ name: 'shift', params: { orgId, shiftId: moved.shiftId } }" class="font-semibold text-primary-200 underline hover:text-white">Открыть смену</RouterLink>
    <BusyButton type="button" variant="" size="btn-sm" class="border-white/40 bg-transparent text-white hover:bg-white/10" :busy="undoBusy" @click="undo">Отменить</BusyButton>
    <button type="button" class="icon-btn text-white hover:bg-white/10" aria-label="Скрыть" @click="moved = null"><X :size="18" /></button>
  </div>
  <div v-if="boardError" class="alert alert-error" role="alert">{{ boardError }}</div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { CircleCheck, CircleX, Clock, GripVertical, Plus, WifiOff, X } from 'lucide-vue-next';
import ShiftsHeader from '../../components/shifts/ShiftsHeader.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import BusyButton from '../../components/BusyButton.vue';
import { api } from '../../api/index.js';
import { useLive } from '../../stores/live.js';
import { useSession } from '../../stores/session.js';
import { useModals } from '../../lib/modals.js';
import { dayMonth, orderNo, pl, shiftNo, shiftTitle, SHIFT_STATUS, STATUS_COLOR, windowLabel } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const live = useLive();
const session = useSession();
const modals = useModals();
const perms = computed(() => session.perms);
const orgId = computed(() => route.params.orgId);
const today = computed(() => live.today);
const date = computed({
  get: () => route.query.date || today.value || new Date().toISOString().slice(0, 10),
  set: (v) => { const query = { ...route.query, date: v }; if (v === today.value) delete query.date; router.replace({ query }); }
});
const isPast = computed(() => !!today.value && date.value < today.value);
const hideDone = ref(false);
const shifts = ref(null);
const orders = ref([]);
const kpis = ref(null);
const error = ref('');
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  try {
    const [s, o] = await Promise.all([
      api.shifts.list(orgId.value, { date: date.value }, ctrl.signal),
      api.orders.list(orgId.value, { date: date.value }, ctrl.signal)
    ]);
    shifts.value = s.items;
    kpis.value = s.kpis;
    orders.value = o.items;
    error.value = '';
  } catch (e) {
    if (e.name !== 'AbortError') error.value = e.isNetwork ? 'Нет связи с сервером.' : e.message;
  }
}
watch(() => [date.value, orgId.value], () => { shifts.value = null; moved.value = null; load(); });
watch(today, (t) => { if (t && !shifts.value) load(); }, { immediate: true });
watch(() => [live.versions.routes, live.versions.orders], () => { if (!dragId.value) load(); });
const poll = setInterval(() => { if (!document.hidden && !dragId.value && date.value === today.value) load(); }, 15000);
onBeforeUnmount(() => clearInterval(poll));

const headSub = computed(() => {
  if (!kpis.value) return ' ';
  const k = kpis.value;
  return `${k.shifts ? pl(k.shifts, ['смена', 'смены', 'смен']) : 'Смен нет'} · ${k.withoutShift ? pl(k.withoutShift, ['заказ', 'заказа', 'заказов']) + ' без смены' : 'все заказы в сменах'}`;
});

// Сначала смены, которые ещё собирают (черновики и «к выполнению»), потом идущие и завершённые.
const RANK = { draft: 0, ready: 1, active: 2, done: 3 };
const STATUS_BAR = { draft: '#94A3B8', ready: '#2563EB', active: '#16A34A', done: '#CBD5E1', cancelled: '#FCA5A5' };
const columns = computed(() => {
  const list = [{ id: '', orders: orders.value.filter((o) => o.status === 'created') }];
  const visible = (shifts.value || []).filter((x) => x.status !== 'cancelled' && !(hideDone.value && x.status === 'done'));
  visible.sort((a, b) => RANK[a.status] - RANK[b.status] || a.number - b.number);
  for (const sh of visible) {
    const own = orders.value.filter((o) => o.shift?.id === sh.id && o.status !== 'cancelled');
    own.sort((a, b) => closed(b) - closed(a) || (a.inRoute ? a.seq ?? 99 : 999) - (b.inRoute ? b.seq ?? 99 : 999) || a.number - b.number);
    list.push({ id: sh.id, shift: sh, orders: own });
  }
  return list;
});
const closed = (o) => o.status === 'done' || o.status === 'failed';
const avatarColor = (sh) => (sh.status === 'active' ? STATUS_COLOR[live.items.find((x) => x.shiftId === sh.id)?.status] || '#1D4ED8' : sh.status === 'done' ? '#15803D' : '#94A3B8');
function seqText(o) {
  if (!o.inRoute) return 'Новый · вне маршрута';
  if (o.status === 'enroute') return `${o.seq}-й · в пути`;
  return `${o.seq}-й в маршруте`;
}
const seqCls = (o) => (!o.inRoute ? 'font-semibold text-warn-ink' : o.status === 'enroute' ? 'font-semibold text-primary' : 'text-muted');

// ---------- Перетаскивание ----------
const dragId = ref(null);
const dragOver = ref(null);
const boardError = ref('');
const moved = ref(null);
const undoBusy = ref(false);
const dragging = computed(() => orders.value.find((o) => o.id === dragId.value));
const draggable = (o) => perms.value.dispatch && !isPast.value && (o.status === 'created' || o.status === 'assigned');
const canDrop = (col) => !!dragging.value && (dragging.value.shift?.id || '') !== col.id && (!col.id || ['draft', 'ready', 'active'].includes(col.shift.status));
function onDragStart(o, e) {
  if (!draggable(o)) { e.preventDefault(); return; }
  dragId.value = o.id;
  e.dataTransfer.effectAllowed = 'move';
  e.dataTransfer.setData('text/plain', o.id);
}
function onDragOver(col) { if (dragId.value) dragOver.value = col.id; }
function onDragLeave(col, e) { if (!e.currentTarget.contains(e.relatedTarget) && dragOver.value === col.id) dragOver.value = null; }
async function onDrop(col) {
  const o = dragging.value;
  const ok = canDrop(col);
  dragOver.value = null;
  dragId.value = null;
  if (!o || !ok) return;
  boardError.value = '';
  const from = o.shift?.id || null;
  try {
    await api.orders.update(orgId.value, o.id, { shiftId: col.id || null });
    const sh = col.shift;
    moved.value = col.id
      ? { title: `Заказ ${orderNo(o.number)} добавлен в смену № ${sh.number}.`, text: sh.calculatedAt ? 'Маршрут смены устарел, его нужно рассчитать заново.' : 'Рассчитайте маршрут смены, когда состав будет готов.', shiftId: sh.id, orderId: o.id, from }
      : { title: `Заказ ${orderNo(o.number)} откреплён от смены.`, text: 'Он ждёт в «Без смены».', shiftId: null, orderId: o.id, from };
    await load();
  } catch (e) {
    boardError.value = e.message;
  }
}
async function undo() {
  undoBusy.value = true;
  try {
    await api.orders.update(orgId.value, moved.value.orderId, { shiftId: moved.value.from });
    moved.value = null;
    await load();
  } catch (e) {
    boardError.value = e.message;
  } finally {
    undoBusy.value = false;
  }
}
</script>
