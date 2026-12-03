<template>
  <ModalDialog title="Распределить заказы" :subtitle="`На ${dayMonth(date)} · маршруты построятся автоматически`" :width="760" @close="$emit('close')">
    <div v-if="!c" class="modal-body text-muted flex-row items-center"><LoaderCircle :size="18" class="animate-spin" />Считаем заказы…</div>
    <form v-else id="dist-form" class="modal-body flex-row flex-wrap gap-5" @submit.prevent="submit">
      <fieldset class="flex min-w-0 flex-[1_1_280px] flex-col gap-2">
        <legend class="mb-2 p-0 font-bold">Какие заказы</legend>
        <label class="radio-card" :class="{ checked: scope === 'unassigned' }">
          <input v-model="scope" type="radio" value="unassigned" /><span class="radio-dot"></span>
          <span class="flex flex-col gap-0.5"><span class="font-semibold">Только без исполнителя</span><span class="hint">{{ pl(c.unassigned, ['заказ', 'заказа', 'заказов']) }}</span></span>
        </label>
        <label class="radio-card" :class="{ checked: scope === 'all' }">
          <input v-model="scope" type="radio" value="all" /><span class="radio-dot"></span>
          <span class="flex flex-col gap-0.5"><span class="font-semibold">Все, кроме закреплённых и начатых</span><span class="hint">{{ pl(c.movable, ['заказ', 'заказа', 'заказов']) }} · можно перекинуть между сотрудниками</span></span>
        </label>
        <p class="hint mt-1 mb-0 mx-0">Не трогаем: закреплённые вручную, «В пути», выполненные, не выполненные и отменённые. Учитываем рабочее время, окна доставки, начало и конец маршрута каждого сотрудника.</p>
      </fieldset>
      <fieldset class="flex min-w-0 flex-[1_1_280px] flex-col gap-2 gap-0">
        <legend class="mb-2 p-0 font-bold">Кому <span class="font-normal text-muted">· со сменой на {{ dayMonth(date) }}</span></legend>
        <p v-if="!c.employees.length" class="hint">На этот день нет сотрудников, которым можно назначить заказы.</p>
        <label v-for="e in c.employees" :key="e.id" class="flex cursor-pointer items-center gap-2.5 border-b border-soft py-2">
          <input v-model="picked" type="checkbox" :value="e.id" class="sr-only" />
          <span class="flex size-5 flex-none items-center justify-center rounded-[5px] border-2 border-quiet [&.on]:border-primary [&.on]:bg-primary" :class="{ on: picked.includes(e.id) }"><Check v-if="picked.includes(e.id)" :size="14" color="#fff" stroke-width="3" /></span>
          <UserAvatar :initials="e.initials" :photo="e.photo" :size="28" :bg="STATUS_COLOR[e.status]" />
          <span class="flex-1 flex flex-col">
            <span class="font-semibold">{{ e.name }}</span>
            <span class="text-xs" :style="{ color: e.recommended ? '#475569' : '#9A3412' }">{{ e.shiftStart }}–{{ e.shiftEnd }} · {{ note(e) }}</span>
          </span>
        </label>
      </fieldset>
    </form>
    <p class="note mt-0 mb-4 mx-6">Сотрудники, чей маршрут изменится, получат уведомление «Маршрут обновлён». Результат можно отменить сразу после распределения.</p>
    <div v-if="error" class="alert alert-error mt-0 mb-4 mx-6" role="alert">{{ error }}</div>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="dist-form" size="btn-md" :busy="busy" :disabled="!c || !count || !picked.length"><Shuffle :size="18" />Распределить {{ count ? pl(count, ['заказ', 'заказа', 'заказов']) : '' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { Check, LoaderCircle, Shuffle } from 'lucide-vue-next';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import UserAvatar from '../UserAvatar.vue';
import { api } from '../../api/index.js';
import { dayMonth, pl, STATUS_COLOR } from '../../lib/format.js';

const props = defineProps({ orgId: String, date: String });
const emit = defineEmits(['close', 'done']);
const c = ref(null);
const scope = ref('unassigned');
const picked = ref([]);
const busy = ref(false);
const error = ref('');
const count = computed(() => (c.value ? (scope.value === 'all' ? c.value.movable : c.value.unassigned) : 0));

function note(e) {
  if (e.status === 'offline') return `нет связи ${e.offlineMin} мин`;
  if (e.status === 'late') return `${pl(e.orders, ['заказ', 'заказа', 'заказов'])}, отстаёт`;
  if (e.status === 'not_started' && !e.orders) return 'смена не начата';
  if (e.status === 'not_started') return `${pl(e.orders, ['заказ', 'заказа', 'заказов'])} · смена не начата`;
  if (!e.orders) return 'заказов нет';
  return pl(e.orders, ['заказ', 'заказа', 'заказов']);
}

onMounted(async () => {
  try {
    c.value = await api.orders.candidates(props.orgId, props.date);
    picked.value = c.value.employees.filter((e) => e.recommended).map((e) => e.id);
    if (!c.value.unassigned && c.value.movable) scope.value = 'all';
  } catch (e) {
    error.value = e.message;
  }
});

async function submit() {
  busy.value = true;
  error.value = '';
  try {
    const r = await api.orders.distribute(props.orgId, { date: props.date, scope: scope.value, employeeIds: picked.value });
    emit('done', r);
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
