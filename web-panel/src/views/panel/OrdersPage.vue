<template>
  <!-- В виде списка страница не прокручивается: прокручивается таблица, шапка таблицы закреплена -->
  <div class="flex flex-col gap-4 lg:h-[calc(100vh-52px)]">
  <header class="page-head">
    <div class="flex flex-col gap-0.5">
      <h1 class="page-title">Заказы</h1>
      <span class="text-muted">{{ subtitle }}</span>
    </div>
    <div class="ml-auto flex flex-wrap gap-2.5 items-center">
      <DayNav v-model="date" :today="today" />
      <template v-if="perms.dispatch">
        <button type="button" class="btn btn-primary" :disabled="isPast" @click="openCreate()"><Plus :size="18" />Новый заказ</button>
      </template>
    </div>
  </header>

  <div v-if="isPast" class="banner banner-neutral"><Info :size="18" color="#475569" />Прошедший день: заказы только для просмотра.</div>

  <div class="flex flex-wrap gap-2.5 items-center">
    <SearchBox v-model="q" placeholder="Адрес или номер заказа" label="Поиск заказа" />
    <label v-if="q" class="checkbox"><input v-model="allDays" type="checkbox" />За все дни</label>
    <RouterLink v-if="perms.dispatch && counts.created && !isPast" :to="{ name: 'shifts-board', params: { orgId }, query: date !== today ? { date } : {} }" class="btn ml-auto">Распределить по сменам</RouterLink>
  </div>
  <div role="group" aria-label="Фильтр по статусу" class="chips -mt-1">
    <button v-for="f in FILTERS" :key="f.key" type="button" class="chip" :class="{ active: isOn(f.key) }" :aria-pressed="isOn(f.key)" @click="toggleStatus(f.key)">
      {{ f.label }} · {{ counts[f.key] ?? 0 }}
    </button>
  </div>

  <section v-if="loading && !data" class="card p-4.5 flex flex-col gap-3.5" aria-busy="true">
    <div v-for="i in 6" :key="i" class="skel h-4.5" :style="{ width: 60 + (i % 3) * 12 + '%' }"></div>
  </section>

  <section v-else-if="error" class="card empty">
    <span class="ico"><WifiOff :size="26" /></span>
    <span class="ttl">Не удалось загрузить заказы</span>
    <span class="txt">{{ error }}</span>
    <button type="button" class="btn" @click="load">Повторить</button>
  </section>

  <section v-else-if="!counts.all && !q" class="card empty py-18 px-6">
    <span class="ico bg-primary-soft text-primary w-16 h-16"><ClipboardList :size="28" /></span>
    <span class="ttl text-lg">{{ date === today ? 'Заказов пока нет' : `На ${dayMonth(date)} заказов нет` }}</span>
    <span class="txt">Создайте заказ, и он появится здесь. Потом добавьте его в смену: смене назначают исполнителя и рассчитывают маршрут.</span>
    <button v-if="perms.dispatch && !isPast" type="button" class="btn btn-primary btn-md mt-2" @click="openCreate()"><Plus :size="18" />Новый заказ</button>
  </section>

  <section v-else-if="!visible.length" class="card empty">
    <span class="ico"><Search :size="26" /></span>
    <span class="ttl">{{ q ? `Нет заказов по запросу «${q}»` : 'Нет заказов с таким статусом' }}</span>
    <span class="txt">{{ q ? (allDays ? 'Ищем по адресу и номеру среди заказов за все дни.' : `Ищем по адресу и номеру среди заказов на ${dayMonth(date)}. Заказ может быть на другой день.`) : 'Выберите другой фильтр.' }}</span>
    <div class="flex gap-2 flex-wrap justify-center mt-1.5">
      <button type="button" class="btn" @click="q = ''; status = 'all'">Сбросить поиск</button>
      <button v-if="q && !allDays" type="button" class="btn btn-primary" @click="allDays = true">Искать за все дни</button>
    </div>
  </section>

  <!-- Список -->
  <section v-else :aria-label="`Заказы на ${dayMonth(date)}`" class="card flex min-h-0 flex-col overflow-hidden lg:flex-1">
    <div class="min-h-0 flex-1 overflow-auto">
      <table class="table min-w-215 [&_th]:sticky [&_th]:top-0 [&_th]:z-[2] [&_th]:shadow-[inset_0_-1px_0_var(--color-line)]">
        <thead><tr>
          <th scope="col">№</th><th v-if="allDays && q" scope="col">День</th><th scope="col">Адрес</th><th scope="col">Окно доставки</th><th scope="col">Смена</th><th scope="col">Статус</th><th scope="col">Время</th>
        </tr></thead>
        <tbody>
          <tr v-for="o in shown" :key="o.id" class="clickable" @click="openOrder(o)">
            <td class="tabular-nums text-muted whitespace-nowrap">{{ orderNo(o.number) }}</td>
            <td v-if="allDays && q" class="text-muted">{{ shortDate(o.date) }}</td>
            <td>
              <a href="#" class="block font-semibold text-ink no-underline" :class="{ strike: o.status === 'cancelled' }" @click.prevent>{{ o.address }}{{ o.addressExtra ? ', ' + o.addressExtra : '' }}</a>
              <span v-if="o.point" class="hint block text-xs">{{ o.lat.toFixed(4) }}, {{ o.lng.toFixed(4) }}</span>
            </td>
            <td class="whitespace-nowrap"><span class="inline-flex items-center gap-1.5 text-ink-2"><Clock v-if="o.windowFrom" :size="15" />{{ windowLabel(o) }}</span></td>
            <td>
              <span class="inline-flex items-center gap-1.5 text-warn-ink font-semibold whitespace-nowrap" v-if="o.status === 'created'"><span class="w-2 h-2 rounded-full bg-warn-dot"></span>Без смены</span>
              <span v-else-if="!o.shift || o.status === 'cancelled'" class="text-muted">—</span>
              <span class="flex flex-col" v-else>
                <RouterLink :to="{ name: 'shift', params: { orgId, shiftId: o.shift.id } }" class="font-semibold whitespace-nowrap" @click.stop>{{ shiftNo(o.shift) }}</RouterLink>
                <span class="hint text-xs">{{ o.shift.employee ? o.shift.employee.name : 'Исполнитель не назначен' }} · {{ o.inRoute && o.seq ? `${o.seq}-й в маршруте` : 'не в маршруте' }}</span>
              </span>
            </td>
            <td><span :class="ORDER_STATUS[o.status].cls">{{ ORDER_STATUS[o.status].label }}</span></td>
            <td><OrderTime :o="o" :offset="offset" /></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="flex flex-wrap items-center gap-2.5 py-3 px-4 border-t border-t-line text-muted">
      <span>Показано {{ shown.length }} из {{ visible.length }}</span>
      <button v-if="shown.length < visible.length" type="button" class="btn btn-sm ml-auto" @click="limit += 50">Показать ещё</button>
    </div>
  </section>

  </div>
</template>

<script setup>
import { computed, defineComponent, h, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Plus, Clock, Search, ClipboardList, WifiOff, Info } from 'lucide-vue-next';
import DayNav from '../../components/DayNav.vue';
import SearchBox from '../../components/SearchBox.vue';
import { useModals } from '../../lib/modals.js';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';
import { ORDER_STATUS, dayMonth, hm, orderNo, pl, shiftNo, shortDate, windowLabel } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const modals = useModals();
const live = useLive();
const orgId = computed(() => route.params.orgId);
const perms = computed(() => session.perms);
const offset = computed(() => live.offsetMin);
const today = computed(() => live.today);

// Состояние в адресной строке, чтобы ссылкой можно было поделиться.
const qp = (k, d) => computed({
  get: () => route.query[k] ?? d,
  set: (v) => {
    const query = { ...route.query, [k]: v };
    if (v === d || v === '' || v == null) delete query[k];
    router.replace({ query });
  }
});
const date = computed({
  get: () => route.query.date || today.value || new Date().toISOString().slice(0, 10),
  set: (v) => { const query = { ...route.query, date: v }; if (v === today.value) delete query.date; router.replace({ query }); }
});
const status = qp('status', 'all');
const q = qp('q', '');
const allDaysQ = qp('all', '');
const allDays = computed({ get: () => allDaysQ.value === '1', set: (v) => (allDaysQ.value = v ? '1' : '') });

const isPast = computed(() => !!today.value && date.value < today.value);

const FILTERS = [
  { key: 'all', label: 'Все' },
  { key: 'created', label: 'Без смены' },
  { key: 'assigned', label: 'В смене' },
  { key: 'enroute', label: 'В пути' },
  { key: 'done', label: 'Выполнены' },
  { key: 'failed', label: 'Не выполнены' },
  { key: 'cancelled', label: 'Отменены' }
];

const data = ref(null);
const loading = ref(false);
const error = ref('');
const limit = ref(50);
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  loading.value = true;
  try {
    data.value = await api.orders.list(orgId.value, { date: date.value, q: q.value || undefined, allDays: allDays.value && q.value ? 'true' : undefined }, ctrl.signal);
    error.value = '';
  } catch (e) {
    if (e.name !== 'AbortError') error.value = e.isNetwork ? 'Нет связи с сервером.' : e.message;
  } finally {
    loading.value = false;
  }
}
let qTimer = null;
watch(() => [date.value, allDays.value, orgId.value], () => { limit.value = 50; load(); });
watch(q, () => { clearTimeout(qTimer); qTimer = setTimeout(load, 250); });
watch(() => live.versions.orders, load);
onMounted(() => { if (today.value || route.query.date) load(); });
watch(today, (t, old) => { if (t && !old && !data.value) load(); });
const poll = setInterval(() => { if (!document.hidden) load(); }, 30000);
onBeforeUnmount(() => { clearInterval(poll); clearTimeout(qTimer); });

const counts = computed(() => data.value?.counts || {});
const items = computed(() => data.value?.items || []);
// Фильтр по статусу: «Все» или любой набор статусов (в адресе ?status=created,assigned).
const statusSet = computed(() => new Set(status.value === 'all' ? [] : String(status.value).split(',').filter(Boolean)));
const isOn = (key) => (key === 'all' ? !statusSet.value.size : statusSet.value.has(key));
function toggleStatus(key) {
  if (key === 'all') { status.value = 'all'; return; }
  const next = new Set(statusSet.value);
  next.has(key) ? next.delete(key) : next.add(key);
  // Ничего не выбрано или выбраны все статусы — это то же самое, что «Все».
  status.value = !next.size || next.size === FILTERS.length - 1 ? 'all' : FILTERS.filter((f) => next.has(f.key)).map((f) => f.key).join(',');
}
const visible = computed(() => (!statusSet.value.size ? items.value : items.value.filter((o) => statusSet.value.has(o.status))));
const shown = computed(() => visible.value.slice(0, limit.value));
const subtitle = computed(() => {
  if (!data.value) return ' ';
  const n = counts.value.all || 0;
  const u = counts.value.created || 0;
  if (!n) return 'Заказов нет';
  return `${pl(n, ['заказ', 'заказа', 'заказов'])} · ${u ? `${u} без смены` : 'все в сменах'}`;
});
const open = (o) => ['created', 'assigned', 'enroute'].includes(o.status);

// Время в списке: прибытие, факт выполнения, причина.
const OrderTime = defineComponent({
  props: { o: Object, offset: Number },
  setup(p) {
    return () => {
      const o = p.o;
      const line = (text, color, sub) => h('span', { class: 'flex flex-col gap-0.5' }, [
        h('span', { class: 'font-semibold whitespace-nowrap tabular-nums', style: { color } }, text),
        sub ? h('span', { class: 'text-xs', style: { color } }, sub) : null
      ]);
      if (o.status === 'done') return line(hm(o.completedAt, p.offset), '#166534');
      if (o.status === 'failed') return line(hm(o.completedAt, p.offset), '#991B1B', o.failReason);
      if (o.status === 'cancelled') return line('—', '#475569', o.cancelledAt ? `отменил ${o.cancelledBy || 'оператор'} в ${hm(o.cancelledAt, p.offset)}` : null);
      if (o.eta) return o.lateMin > 0 ? line(`Прибытие ${o.eta}`, '#9A3412', `опоздание ~${o.lateMin} мин`) : line(`Прибытие ${o.eta}`, '#0F172A');
      return line('—', '#475569');
    };
  }
});

// ---------- Действия ----------
function openOrder(o) { modals.open('order', o.id); }
function closeOrder() { modals.close(); }
function openCreate() { modals.open('order', 'new', { orderDate: date.value }); }
function onSaved(o) {
  if (o.date !== date.value) date.value = o.date;
  else load();
}
</script>
