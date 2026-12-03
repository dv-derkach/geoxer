<template>
  <header class="page-head">
    <h1 class="page-title">Отслеживание</h1>
    <div class="ml-auto"><DayNav v-model="date" :today="today" /></div>
  </header>

  <div v-if="data && data.items.length" class="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
    <div class="flex flex-col gap-1 rounded-2xl border border-line bg-white px-4 py-3.5"><span class="text-[13px] text-muted">Маршрутов на день</span><span class="font-head text-2xl font-extrabold [&_small]:text-base [&_small]:font-bold [&_small]:text-muted">{{ data.kpis.routes }}</span><span class="text-[13px] text-muted">{{ data.kpis.noOrders ? `у ${pl(data.kpis.noOrders, ['сотрудника', 'сотрудников', 'сотрудников'])} заказов нет` : 'заказы есть у всех' }}</span></div>
    <div class="flex flex-col gap-1 rounded-2xl border border-line bg-white px-4 py-3.5"><span class="text-[13px] text-muted">Заказов выполнено</span><span class="font-head text-2xl font-extrabold [&_small]:text-base [&_small]:font-bold [&_small]:text-muted">{{ data.kpis.done }} <small>из {{ data.kpis.total }}</small></span><span class="text-[13px] text-muted" :style="{ color: data.kpis.failed ? '#B91C1C' : undefined }">{{ data.kpis.failed ? `${data.kpis.failed} не выполнен${data.kpis.failed > 1 ? 'о' : ''}` : 'без отказов' }}</span></div>
    <div class="flex flex-col gap-1 rounded-2xl border border-line bg-white px-4 py-3.5"><span class="text-[13px] text-muted" :style="{ color: data.kpis.lateForecast ? '#9A3412' : undefined }">Прогноз опозданий</span><span class="font-head text-2xl font-extrabold [&_small]:text-base [&_small]:font-bold [&_small]:text-muted" :style="{ color: data.kpis.lateForecast ? '#9A3412' : undefined }">{{ data.kpis.lateForecast }}</span><span class="text-[13px] text-muted">{{ data.kpis.lateEmployees ? `у ${pl(data.kpis.lateEmployees, ['сотрудника', 'сотрудников', 'сотрудников'])}` : 'все успевают' }}</span></div>
    <div class="flex flex-col gap-1 rounded-2xl border border-line bg-white px-4 py-3.5"><span class="text-[13px] text-muted">Пройдено всеми</span><span class="font-head text-2xl font-extrabold [&_small]:text-base [&_small]:font-bold [&_small]:text-muted">{{ km(data.kpis.traveledM) }}</span><span class="text-[13px] text-muted">по фактическому пути</span></div>
  </div>

  <div class="flex flex-wrap gap-2.5 items-center">
    <SearchBox v-model="q" placeholder="Поиск по имени и фамилии" flex="0 1 340px" />
    <div role="group" aria-label="Фильтр по статусу" class="chips">
      <button v-for="f in filters" :key="f.key" type="button" class="chip" :class="{ active: filter === f.key }" :aria-pressed="filter === f.key" @click="filter = f.key">{{ f.label }} · {{ f.n }}</button>
    </div>
  </div>

  <section v-if="!data && !error" class="card p-4.5 flex flex-col gap-3.5" aria-busy="true">
    <div v-for="i in 5" :key="i" class="skel h-5.5"></div>
  </section>
  <section v-else-if="error" class="card empty"><span class="ico"><WifiOff :size="26" /></span><span class="ttl">Не удалось загрузить маршруты</span><span class="txt">{{ error }}</span><button type="button" class="btn" @click="load">Повторить</button></section>

  <section v-else-if="!data.items.length || !data.kpis.routes && !data.items.some((x) => x.startedAt)" class="card empty py-18 px-6">
    <span class="ico w-16 h-16 bg-primary-soft text-primary"><Route :size="28" /></span>
    <span class="ttl text-lg">На {{ dayMonth(date) }} маршрутов {{ isPast ? 'не было' : 'пока нет' }}</span>
    <span class="txt">Маршрут строится сам, как только сотруднику назначены заказы на этот день. Назначить можно вручную или кнопкой «Распределить» в разделе «Заказы».</span>
    <RouterLink :to="{ name: 'orders', params: { orgId }, query: date !== today ? { date } : {} }" class="btn btn-primary btn-md mt-2">Перейти к заказам</RouterLink>
  </section>

  <section v-else :aria-label="`Маршруты сотрудников на ${dayMonth(date)}`" class="card overflow-hidden">
    <div class="table-wrap">
      <table class="table min-w-225">
        <thead><tr>
          <th class="pl-4" scope="col">Сотрудник</th><th scope="col">Сейчас</th><th scope="col">Заказы</th><th scope="col">Начало → конец маршрута</th><th scope="col">Пройдено</th><th scope="col">Опоздания</th><th class="w-11" scope="col"><span class="sr-only">Открыть</span></th>
        </tr></thead>
        <tbody v-if="rows.length">
          <tr v-for="it in rows" :key="it.employee.id" class="clickable" @click="openRoute(it)">
            <td class="pl-4">
              <RouterLink class="flex items-center gap-3 text-[inherit] no-underline" :to="routeLink(it)" @click.stop>
                <UserAvatar :initials="it.employee.initials" :photo="it.employee.photo" :bg="avatarColor(it)" />
                <span class="flex flex-col gap-0.5"><span class="font-semibold">{{ it.employee.name }}</span><span class="hint whitespace-nowrap">{{ TRANSPORT_LABEL[it.transport] }} · {{ it.shiftStart }}–{{ it.shiftEnd }}</span></span>
              </RouterLink>
            </td>
            <td>
              <span class="inline-flex items-center gap-2 font-medium" :style="{ color: TONE_COLOR[nowText(it).tone] }"><span class="w-2 h-2 rounded-full flex-none" :style="{ background: TONE_DOT[nowText(it).tone] }"></span>{{ nowText(it).text }}</span>
            </td>
            <td>
              <span v-if="!it.total" class="text-muted">—</span>
              <span class="flex flex-col gap-1.5 min-w-30" v-else>
                <span class="tabular-nums font-semibold">{{ it.done }} из {{ it.total }}</span>
                <span class="progress"><span :style="{ width: Math.round((it.done / it.total) * 100) + '%', background: it.status === 'finished' ? '#15803D' : '#1D4ED8' }"></span></span>
                <span class="text-warn-ink text-xs font-semibold" v-if="it.deviationM">Отклонение {{ it.deviationM }} м</span>
                <span class="text-danger text-xs font-semibold" v-else-if="it.failed">{{ it.failed }} не выполнен{{ it.failed > 1 ? 'о' : '' }}</span>
              </span>
            </td>
            <td>
              <span class="flex flex-col gap-1">
                <span class="text-ink-2">{{ it.total ? `${it.start.label} → ${it.end.label}` : '—' }}</span>
                <span v-if="it.override" class="pill pill-violet self-start">Изменено на этот день</span>
              </span>
            </td>
            <td class="tabular-nums text-ink-2">{{ it.traveledM ? km(it.traveledM) : '—' }}</td>
            <td :style="{ color: it.lateCount ? '#9A3412' : '#475569', fontWeight: it.lateCount ? 600 : 400 }">{{ it.lateCount ? `${it.lateCount} прогноз` : '—' }}</td>
            <td class="py-3 pr-2 pl-0 text-right"><RouterLink :to="routeLink(it)" :aria-label="`Открыть маршрут: ${it.employee.name}`" class="icon-btn text-muted" @click.stop><ChevronRight :size="18" /></RouterLink></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!rows.length" class="empty">
      <span class="ico"><Search :size="26" /></span>
      <span class="ttl">{{ q ? `Никого не нашли по запросу «${q}»` : 'Никого с таким статусом' }}</span>
      <span class="txt">Ищем по имени и фамилии среди сотрудников, у которых есть смена или маршрут на выбранный день.</span>
      <button type="button" class="btn mt-1.5" @click="q = ''; filter = 'all'">Сбросить поиск</button>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ChevronRight, Route, Search, WifiOff } from 'lucide-vue-next';
import DayNav from '../../components/DayNav.vue';
import SearchBox from '../../components/SearchBox.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import { api } from '../../api/index.js';
import { useLive } from '../../stores/live.js';
import { dayMonth, km, liveText, pl, STATUS_COLOR, TONE_COLOR, TONE_DOT, TRANSPORT_LABEL } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const live = useLive();
const orgId = computed(() => route.params.orgId);
const today = computed(() => live.today);
const date = computed({
  get: () => route.query.date || today.value || new Date().toISOString().slice(0, 10),
  set: (v) => { const query = { ...route.query, date: v }; if (v === today.value) delete query.date; router.replace({ query }); }
});
const isPast = computed(() => !!today.value && date.value < today.value);
const q = ref('');
const filter = ref('all');
const data = ref(null);
const error = ref('');
let ctrl = null;

async function load() {
  ctrl?.abort();
  ctrl = new AbortController();
  try {
    data.value = await api.routes.list(orgId.value, date.value, ctrl.signal);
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

// Для сегодняшнего дня статус и позиции берём из живого потока.
const liveById = computed(() => new Map(live.items.map((x) => [x.employee.id, x])));
const merged = computed(() => (data.value?.items || []).map((it) => {
  const l = date.value === today.value ? liveById.value.get(it.employee.id) : null;
  return l ? { ...it, ...l, traveledM: it.traveledM, lateCount: it.lateCount, failed: it.failed } : it;
}));
const ON = ['moving', 'at_stop', 'late', 'offline', 'idle'];
const groups = {
  all: () => true,
  on: (x) => ON.includes(x.status),
  notstarted: (x) => x.status === 'not_started',
  finished: (x) => x.status === 'finished' || x.status === 'autoclosed',
  noorders: (x) => x.status === 'no_orders'
};
const filters = computed(() => [
  { key: 'all', label: 'Все' }, { key: 'on', label: 'На смене' }, { key: 'notstarted', label: 'Не начали' }, { key: 'finished', label: 'Завершили' }, { key: 'noorders', label: 'Без заказов' }
].map((f) => ({ ...f, n: merged.value.filter(groups[f.key]).length })).filter((f) => f.key === 'all' || f.n || filter.value === f.key));
const rows = computed(() => merged.value.filter(groups[filter.value]).filter((x) => !q.value || x.employee.name.toLowerCase().includes(q.value.trim().toLowerCase())));

const nowMs = computed(() => live.now());
const tick = ref(0);
const t = setInterval(() => tick.value++, 1000);
onBeforeUnmount(() => clearInterval(t));
function nowText(it) {
  tick.value;
  if (isPast.value) {
    if (it.status === 'autoclosed') return { text: 'Смена закрыта автоматически', tone: 'warn' };
    if (it.status === 'finished') return liveText(it, nowMs.value);
    if (!it.total) return { text: 'Нет заказов на день', tone: 'muted' };
    return { text: 'Смена не начиналась', tone: 'muted' };
  }
  return liveText(it, live.now());
}
const avatarColor = (it) => (ON.includes(it.status) ? STATUS_COLOR[it.status] : it.status === 'finished' ? '#15803D' : '#94A3B8');
const routeLink = (it) => ({ name: 'route', params: { orgId: orgId.value, userId: it.employee.id }, query: date.value !== today.value ? { date: date.value } : {} });
const openRoute = (it) => router.push(routeLink(it));
</script>
