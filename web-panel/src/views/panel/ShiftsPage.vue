<template>
  <ShiftsHeader v-model:date="date" view="list" :today="today" :sub="headSub" :can-create="perms.dispatch" />

  <div v-if="data && data.items.length && !onlyCancelled" class="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
    <div class="kpi"><span class="text-[13px] text-muted">Смен на день</span><span class="kpi-v">{{ data.kpis.shifts }}</span><span class="text-[13px] text-muted">{{ draftReady }}</span></div>
    <div class="kpi"><span class="text-[13px] text-muted">Идут сейчас</span><span class="kpi-v">{{ data.kpis.active }}</span><span class="text-[13px] text-muted">{{ data.kpis.done ? pl(data.kpis.done, ['завершена', 'завершены', 'завершено']) : 'завершённых нет' }}</span></div>
    <div class="kpi"><span class="text-[13px] text-muted">Заказов выполнено</span><span class="kpi-v">{{ data.kpis.ordersDone }} <small>из {{ data.kpis.ordersTotal }}</small></span><span class="text-[13px]" :class="data.kpis.withoutShift ? 'text-warn-ink' : 'text-muted'">{{ data.kpis.withoutShift ? pl(data.kpis.withoutShift, ['заказ', 'заказа', 'заказов']) + ' без смены' : 'все заказы в сменах' }}</span></div>
    <div class="kpi" :class="{ warn: data.kpis.lateForecast }"><span class="text-[13px]">Прогноз опозданий</span><span class="kpi-v">{{ data.kpis.lateForecast }}</span><span class="text-[13px] text-muted">{{ data.kpis.lateShifts ? `в ${pl(data.kpis.lateShifts, ['смене', 'сменах', 'сменах'])}` : 'все успевают' }}</span></div>
  </div>

  <div v-if="data && data.items.length" class="flex flex-wrap items-center gap-2.5">
    <SearchBox v-model="q" placeholder="Сотрудник или номер смены" label="Поиск смены" flex="0 1 340px" />
    <div role="group" aria-label="Фильтр по статусу" class="flex flex-wrap gap-2">
      <button v-for="f in filters" :key="f.key" type="button" class="chip" :class="{ active: filter === f.key }" :aria-pressed="filter === f.key" @click="filter = f.key">{{ f.label }} · {{ f.n }}</button>
    </div>
  </div>

  <section v-if="!data && !error" class="card flex flex-col gap-3.5 p-4.5" aria-busy="true">
    <div v-for="i in 5" :key="i" class="skel h-5.5"></div>
  </section>
  <section v-else-if="error" class="card empty"><span class="ico"><WifiOff :size="26" /></span><span class="ttl">Не удалось загрузить смены</span><span class="txt">{{ error }}</span><button type="button" class="btn" @click="load">Повторить</button></section>

  <section v-else-if="!data.items.length" class="card empty px-6 py-14">
    <span class="ico size-14 bg-primary-soft text-primary"><CalendarDays :size="26" /></span>
    <span class="ttl">На {{ dayMonth(date) }} смен {{ past ? 'не было' : 'нет' }}</span>
    <span class="txt">{{ past ? 'В этот день смен не создавали.' : data.kpis.withoutShift ? `На этот день уже есть ${pl(data.kpis.withoutShift, ['заказ', 'заказа', 'заказов'])} без смены. Создайте смену, добавьте в неё заказы и назначьте исполнителя, а потом отправьте смену к выполнению.` : 'Создайте смену, добавьте в неё заказы и назначьте исполнителя, а потом отправьте смену к выполнению.' }}</span>
    <div v-if="!past && perms.dispatch" class="mt-1.5 flex flex-wrap justify-center gap-2.5">
      <button type="button" class="btn btn-primary btn-md" @click="modals.open('newShift', '1', date !== today ? { shiftDate: date } : {})"><Plus :size="18" />Новая смена</button>
      <RouterLink :to="{ name: 'shifts-board', params: { orgId }, query: date !== today ? { date } : {} }" class="btn btn-md">Распределение</RouterLink>
    </div>
  </section>

  <section v-else :aria-label="`Смены на ${dayMonth(date)}`" class="card overflow-hidden">
    <div class="table-wrap">
      <table class="table min-w-240">
        <thead><tr>
          <th class="pl-4" scope="col">Смена и исполнитель</th><th scope="col">Статус</th><th scope="col">Время</th><th scope="col">Сейчас</th><th scope="col">Заказы</th><th scope="col">Начало → конец</th><th class="w-11" scope="col"><span class="sr-only">Открыть</span></th>
        </tr></thead>
        <tbody v-if="rows.length">
          <tr v-for="it in rows" :key="it.id" class="clickable" @click="open(it)">
            <td class="pl-4">
              <RouterLink class="flex items-center gap-3 text-[inherit] no-underline" :to="link(it)" @click.stop>
                <UserAvatar v-if="it.employee" :initials="it.employee.initials" :photo="it.employee.photo" :bg="avatarColor(it)" />
                <span v-else class="flex size-9 flex-none items-center justify-center rounded-full border-2 border-dashed border-line-2 font-bold text-muted">?</span>
                <span class="flex flex-col gap-0.5"><span class="font-bold">{{ shiftNo(it) }}</span><span class="text-[13px] font-semibold" :class="it.employee ? 'text-ink' : 'text-warn-ink'">{{ it.employee ? it.employee.name : 'Не назначен' }}</span></span>
              </RouterLink>
            </td>
            <td><span :class="SHIFT_STATUS[it.status].cls">{{ SHIFT_STATUS[it.status].label }}</span></td>
            <td class="whitespace-nowrap text-ink-2"><template v-if="it.name">{{ it.name }} · </template>{{ it.shiftStart }}–{{ it.shiftEnd }}</td>
            <td>
              <span class="flex flex-col gap-1">
                <span class="inline-flex items-center gap-2 font-medium" :style="{ color: TONE_COLOR[nowText(it).tone] }"><span class="size-2 flex-none rounded-full" :style="{ background: TONE_DOT[nowText(it).tone] }"></span>{{ nowText(it).text }}</span>
                <span v-if="flag(it)" class="text-xs font-semibold text-warn-ink">{{ flag(it) }}</span>
              </span>
            </td>
            <td>
              <span v-if="!it.total" class="text-muted">0</span>
              <span v-else class="flex min-w-28 flex-col gap-1.5">
                <span class="font-semibold tabular-nums">{{ it.done }} из {{ it.total }}</span>
                <span class="progress"><span :style="{ width: Math.round((it.done / it.total) * 100) + '%', background: it.status === 'done' ? '#15803D' : '#1D4ED8' }"></span></span>
              </span>
            </td>
            <td class="text-ink-2">{{ it.total || it.status !== 'draft' ? `${it.start.label} → ${it.end.label}` : '—' }}</td>
            <td class="py-3 pr-2 pl-0 text-right"><RouterLink :to="link(it)" :aria-label="`Открыть смену № ${it.number}`" class="icon-btn text-muted" @click.stop><ChevronRight :size="18" /></RouterLink></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!rows.length" class="empty">
      <span class="ico"><Search :size="26" /></span>
      <span class="ttl">Смен не нашли</span>
      <span class="txt">{{ q ? `По запросу «${q}» на ${dayMonth(date)} нет смен. ` : '' }}Ищем по имени исполнителя, номеру и названию смены.</span>
      <button type="button" class="btn mt-1.5" @click="q = ''; filter = 'all'">Сбросить поиск</button>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { CalendarDays, ChevronRight, Plus, Search, WifiOff } from 'lucide-vue-next';
import ShiftsHeader from '../../components/shifts/ShiftsHeader.vue';
import SearchBox from '../../components/SearchBox.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import { api } from '../../api/index.js';
import { useLive } from '../../stores/live.js';
import { useSession } from '../../stores/session.js';
import { useModals } from '../../lib/modals.js';
import { dayMonth, hm, liveText, pl, shiftNo, SHIFT_STATUS, STATUS_COLOR, TONE_COLOR, TONE_DOT } from '../../lib/format.js';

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
const past = computed(() => !!today.value && date.value < today.value);
const q = ref('');
const filter = ref('all');
const data = ref(null);
const error = ref('');
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  try {
    data.value = await api.shifts.list(orgId.value, { date: date.value }, ctrl.signal);
    error.value = '';
  } catch (e) {
    if (e.name !== 'AbortError') error.value = e.isNetwork ? 'Нет связи с сервером.' : e.message;
  }
}
watch(() => [date.value, orgId.value], () => { data.value = null; load(); });
watch(today, (t) => { if (t && !data.value) load(); }, { immediate: true });
watch(() => live.versions.routes, load);
const poll = setInterval(() => { if (!document.hidden && date.value === today.value) load(); }, 10000);
onBeforeUnmount(() => clearInterval(poll));

const headSub = computed(() => {
  if (!data.value) return ' ';
  const k = data.value.kpis;
  return `${k.shifts ? pl(k.shifts, ['смена', 'смены', 'смен']) : 'Смен нет'} · ${k.withoutShift ? pl(k.withoutShift, ['заказ', 'заказа', 'заказов']) + ' без смены' : 'все заказы в сменах'}`;
});
const draftReady = computed(() => {
  const k = data.value.kpis;
  const parts = [];
  if (k.draft) parts.push(pl(k.draft, ['черновик', 'черновика', 'черновиков']));
  if (k.ready) parts.push(`${k.ready} к выполнению`);
  return parts.join(', ') || 'черновиков нет';
});
const onlyCancelled = computed(() => data.value.items.every((x) => x.status === 'cancelled'));

// Для идущих смен «Сейчас» берём из живого потока.
const liveById = computed(() => new Map(live.items.map((x) => [x.shiftId, x])));
const merged = computed(() => (data.value?.items || []).map((it) => {
  const l = liveById.value.get(it.id);
  return l ? { ...it, live: l.status, position: l.position, next: l.next, behindMin: l.behindMin, atStopSince: l.atStopSince, lastSeenAt: l.lastSeenAt, done: l.done, total: l.total, deviationM: l.deviationM } : it;
}));
const filters = computed(() => [
  { key: 'all', label: 'Все' }, { key: 'draft', label: 'Черновик' }, { key: 'ready', label: 'К выполнению' }, { key: 'active', label: 'Идёт' }, { key: 'done', label: 'Завершена' }, { key: 'cancelled', label: 'Отменена' }
].map((f) => ({ ...f, n: f.key === 'all' ? merged.value.length : merged.value.filter((x) => x.status === f.key).length })).filter((f) => f.key === 'all' || f.n || filter.value === f.key));
const rows = computed(() => {
  const s = q.value.trim().toLowerCase().replace(/^№\s*/, '');
  return merged.value
    .filter((x) => filter.value === 'all' || x.status === filter.value)
    .filter((x) => !s || String(x.number) === s || (x.name || '').toLowerCase().includes(s) || (x.employee?.name || '').toLowerCase().includes(s));
});

const tick = ref(0);
const t = setInterval(() => tick.value++, 1000);
onBeforeUnmount(() => clearInterval(t));
function nowText(it) {
  tick.value;
  if (it.status === 'active') return liveText({ ...it, status: it.live }, live.now());
  if (it.status === 'done') return it.autoClosed || it.live === 'autoclosed' ? { text: `Закрыта автоматически в ${hm(it.endedAt, live.offsetMin)}`, tone: 'warn' } : { text: `Завершена в ${hm(it.endedAt, live.offsetMin)}`, tone: 'muted' };
  if (it.status === 'cancelled') return { text: 'Отменена', tone: 'muted' };
  if (!it.total) return { text: 'Нет заказов', tone: 'muted' };
  if (it.routeState === 'stale') return { text: 'Маршрут устарел', tone: 'warn' };
  if (it.routeState === 'not_calculated') return { text: 'Маршрут не рассчитан', tone: 'warn' };
  if (it.status === 'ready') return { text: `Ждёт начала в ${it.shiftStart}`, tone: 'muted' };
  if (!it.employee) return { text: 'Нужен исполнитель', tone: 'warn' };
  return { text: 'Маршрут рассчитан', tone: 'muted' };
}
function flag(it) {
  if (it.deviationM && it.status === 'active') return `Отклонение ${it.deviationM} м`;
  if (it.lateCount) return pl(it.lateCount, ['прогноз опоздания', 'прогноза опоздания', 'прогнозов опоздания']);
  if (it.failed) return `${it.failed} не выполнен${it.failed > 1 ? 'о' : ''}`;
  if (it.status === 'draft' && it.total && !it.employee) return 'Исполнитель не назначен';
  return '';
}
const avatarColor = (it) => (it.status === 'active' ? STATUS_COLOR[it.live] : it.status === 'done' ? '#15803D' : '#94A3B8');
const link = (it) => ({ name: 'shift', params: { orgId: orgId.value, shiftId: it.id } });
const open = (it) => router.push(link(it));
</script>
