<template>
  <ModalDialog title="Начало и конец маршрута" :subtitle="`${name} · только на ${dayMonth(date)}`" :width="560" @close="$emit('close')">
    <form id="ep-form" class="modal-body gap-4" @submit.prevent="save">
      <fieldset class="flex flex-col gap-2">
        <legend class="mb-2 p-0 font-bold">Начало</legend>
        <p v-if="started" class="hint mt-0 mb-1 mx-0">Смена уже идёт: начало зафиксировано там, где сотрудник нажал «Начать смену».</p>
        <label v-for="opt in startOpts" :key="opt.value" class="radio-card" :class="{ checked: start === opt.value }" :style="{ opacity: started && start !== opt.value ? 0.55 : 1 }">
          <input v-model="start" type="radio" name="ep-start" :value="opt.value" :disabled="started" />
          <span class="radio-dot"></span>
          <span class="flex flex-col gap-0.5"><span class="font-semibold">{{ opt.label }}</span><span v-if="opt.sub" class="hint">{{ opt.sub }}</span></span>
        </label>
      </fieldset>
      <fieldset class="flex flex-col gap-2">
        <legend class="mb-2 p-0 font-bold">Конец</legend>
        <label v-for="opt in endOpts" :key="opt.value" class="radio-card" :class="{ checked: end === opt.value }">
          <input v-model="end" type="radio" name="ep-end" :value="opt.value" />
          <span class="radio-dot"></span>
          <span class="flex flex-col gap-0.5"><span class="font-semibold">{{ opt.label }}</span><span v-if="opt.sub" class="hint">{{ opt.sub }}</span></span>
        </label>
      </fieldset>
      <p class="note">Настройки сотрудника не меняются. С {{ dayMonth(addDays(date, 1)) }} снова будет «{{ defaults.start.label }} → {{ defaults.end.label }}». Маршрут на этот день перестроится сразу{{ started ? '' : ', и сотрудник увидит его при начале смены' }}.</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </form>
    <template #foot>
      <button type="button" class="btn-link" :disabled="busy" @click="reset">Вернуть как в настройках</button>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="ep-form" size="btn-md" :busy="busy">Сохранить и перестроить</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';
import { addDays, dayMonth } from '../../lib/format.js';

const props = defineProps({ orgId: String, userId: String, date: String, name: String, endpoints: Object, bases: Array, started: Boolean });
const emit = defineEmits(['close', 'done']);
const defaults = computed(() => ({ start: props.endpoints.defaultStart, end: props.endpoints.defaultEnd }));
const val = (e) => (e.kind === 'base' ? e.baseId : 'free');
const start = ref(val(props.endpoints.start));
const end = ref(val(props.endpoints.end));
const busy = ref(false);
const error = ref('');

const note = (v, which) => (val(defaults.value[which]) === v ? 'как в настройках сотрудника' : '');
const startOpts = computed(() => [
  ...props.bases.map((b) => ({ value: b.id, label: `База ${b.number}`, sub: [b.address, note(b.id, 'start')].filter(Boolean).join(' · ') })),
  { value: 'free', label: 'Произвольное', sub: ['Где сотрудник нажмёт «Начать смену»', note('free', 'start')].filter(Boolean).join(' · ') }
]);
const endOpts = computed(() => [
  { value: 'free', label: 'Произвольное', sub: ['На последнем заказе, возвращаться не нужно', note('free', 'end')].filter(Boolean).join(' · ') },
  ...props.bases.map((b) => ({ value: b.id, label: `База ${b.number}`, sub: [b.address, note(b.id, 'end')].filter(Boolean).join(' · ') }))
]);

async function save() {
  busy.value = true;
  error.value = '';
  try {
    const body = { end: end.value };
    if (!props.started) body.start = start.value;
    await api.routes.setEndpoints(props.orgId, props.userId, props.date, body);
    emit('done');
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
async function reset() {
  busy.value = true;
  try {
    await api.routes.setEndpoints(props.orgId, props.userId, props.date, { reset: true });
    emit('done');
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>
