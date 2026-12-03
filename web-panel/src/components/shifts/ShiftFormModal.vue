<template>
  <!-- Новая смена или параметры существующей. Время, начало и конец
       подставляются из профиля исполнителя и дальше живут в самой смене. -->
  <ModalDialog :title="editing ? `Параметры смены № ${shift.number}` : 'Новая смена'" :subtitle="subtitle" :width="640" @close="$emit('close')">
    <form id="shift-form" class="modal-body" novalidate @submit.prevent="submit">
      <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
        <label class="field"><span class="field-label">Название <span class="opt">необязательно</span></span><input v-model="name" class="input" :placeholder="editing ? `Смена № ${shift.number}` : 'Смена № …'" maxlength="60" /></label>
        <label class="field"><span class="field-label">Дата</span><input v-model="date" class="input" :class="{ invalid: errors.date }" type="date" :min="today" :disabled="editing && !canMoveDate" :title="editing && !canMoveDate ? 'Дату меняют только у смены без заказов' : ''" /><span v-if="errors.date" class="hint err">{{ errors.date }}</span></label>
      </div>
      <div v-if="!editing" class="field">
        <label for="shift-assignee" class="field-label">Исполнитель</label>
        <GxSelect id="shift-assignee" v-model="userId" :options="assigneeOptions" :invalid="!!errors.userId" @change="applyProfile" />
        <span v-if="errors.userId" class="hint err">{{ errors.userId }}</span>
        <span v-else class="hint">Можно назначить позже. Время, начало и конец подставлены из профиля сотрудника.</span>
      </div>
      <fieldset class="flex flex-col gap-3 rounded-xl border border-line p-3.5">
        <legend class="px-1 font-semibold">Параметры смены <span class="font-normal text-muted">· для расчёта маршрута</span></legend>
        <div class="grid grid-cols-2 gap-2.5">
          <label class="field"><span class="field-label">Время с</span><input v-model="from" class="input" :class="{ invalid: errors.shiftStart }" type="time" /></label>
          <label class="field"><span class="field-label">до</span><input v-model="to" class="input" :class="{ invalid: errors.shiftEnd }" type="time" /></label>
        </div>
        <span v-if="errors.shiftStart || errors.shiftEnd" class="hint err">{{ errors.shiftStart || errors.shiftEnd }}</span>
        <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <div class="field"><label for="shift-start" class="field-label">Начало маршрута</label><GxSelect id="shift-start" v-model="startBaseId" :options="startOptions" :searchable="false" :disabled="started" /></div>
          <div class="field"><label for="shift-end" class="field-label">Конец маршрута</label><GxSelect id="shift-end" v-model="endBaseId" :options="endOptions" :searchable="false" /></div>
        </div>
        <span v-if="started" class="hint">Смена уже идёт: начало маршрута не меняется.</span>
        <span v-if="profileDiff" class="hint" :class="{ 'text-warn-ink': true }">{{ profileDiff }}</span>
      </fieldset>
      <div v-if="errors._" class="alert alert-error" role="alert">{{ errors._ }}</div>
    </form>
    <template #foot>
      <span class="hint max-w-[300px]">{{ editing ? (shift.calculatedAt ? 'После изменения маршрут смены нужно рассчитать заново.' : 'Маршрут рассчитывается кнопкой «Рассчитать маршрут».') : 'Смена создаётся черновиком: сотрудник её не видит, пока вы не отправите её к выполнению.' }}</span>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="shift-form" size="btn-md" :busy="busy">{{ editing ? 'Сохранить' : 'Создать и добавить заказы' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import GxSelect from '../GxSelect.vue';
import { api } from '../../api/index.js';
import { dayMonth, pl } from '../../lib/format.js';

const props = defineProps({
  orgId: String,
  shift: Object, // редактирование параметров
  defaultDate: String,
  today: String,
  employees: { type: Array, default: () => [] },
  bases: { type: Array, default: () => [] },
  defaults: Object,
  withoutShift: { type: Number, default: null }
});
const emit = defineEmits(['close', 'saved']);
const editing = computed(() => !!props.shift);
const started = computed(() => props.shift?.status === 'active');
const canMoveDate = computed(() => props.shift && props.shift.status !== 'active' && !props.shift.stops.length);

const p = props.shift?.params || null;
const name = ref(props.shift?.name || '');
const date = ref(props.shift?.date || props.defaultDate);
const userId = ref(null);
const from = ref(p?.shiftStart || props.defaults?.shiftStart || '08:00');
const to = ref(p?.shiftEnd || props.defaults?.shiftEnd || '17:00');
const startBaseId = ref(p ? p.startBaseId : props.defaults?.startBaseId ?? null);
const endBaseId = ref(p ? p.endBaseId : props.defaults?.endBaseId ?? null);
const busy = ref(false);
const errors = ref({});

const subtitle = computed(() => {
  if (editing.value) return `${props.shift.employee ? props.shift.employee.name + ' · ' : ''}${dayMonth(props.shift.date)}`;
  return `${dayMonth(date.value)}${props.withoutShift != null ? ` · ${props.withoutShift ? pl(props.withoutShift, ['заказ', 'заказа', 'заказов']) + ' на этот день ещё без смены' : 'все заказы на этот день уже в сменах'}` : ''}`;
});

const assigneeOptions = computed(() => [
  { value: null, label: 'Не назначен', sub: 'Назначить позже' },
  ...props.employees.map((e) => ({ value: e.userId, label: e.name, sub: `${e.work.shiftStart}–${e.work.shiftEnd}${e.shift?.state === 'active' ? ' · сейчас на смене' : ''}` }))
]);
const baseOpt = (b) => ({ value: b.id, label: `База ${b.number} · ${b.address}`, sub: b.name });
const startOptions = computed(() => [...props.bases.map(baseOpt), { value: null, label: 'Произвольное', sub: 'Где нажал «Начать смену»' }]);
const endOptions = computed(() => [{ value: null, label: 'Произвольное', sub: 'Маршрут заканчивается на последнем заказе' }, ...props.bases.map(baseOpt)]);

// Профиль выбранного (или уже назначенного) сотрудника — для подсказки «время изменено».
const profileOwner = computed(() => (editing.value ? props.shift.employee && { name: props.shift.employee.name, work: props.shift.profile } : props.employees.find((e) => e.userId === userId.value)));
const profileDiff = computed(() => {
  const o = profileOwner.value;
  if (!o?.work) return '';
  const w = o.work;
  const first = o.name.split(' ')[0];
  const parts = [];
  if (w.shiftStart !== from.value || w.shiftEnd !== to.value) parts.push(`время (в профиле ${w.shiftStart}–${w.shiftEnd})`);
  if ((w.startBaseId || null) !== startBaseId.value || (w.endBaseId || null) !== endBaseId.value) parts.push('начало или конец маршрута');
  return parts.length ? `Для этой смены изменено: ${parts.join(', ')}. Профиль ${first === o.name ? 'сотрудника' : 'сотрудника ' + first} не меняется.` : '';
});

function applyProfile(id) {
  const e = props.employees.find((x) => x.userId === id);
  if (!e) return;
  from.value = e.work.shiftStart;
  to.value = e.work.shiftEnd;
  startBaseId.value = e.work.startBaseId || null;
  endBaseId.value = e.work.endBaseId || null;
}

async function submit() {
  errors.value = {};
  if (!from.value || !to.value) { errors.value.shiftStart = 'Укажите время смены'; return; }
  if (to.value <= from.value) { errors.value.shiftEnd = 'Конец смены должен быть позже начала'; return; }
  const body = { name: name.value, shiftStart: from.value, shiftEnd: to.value, endBaseId: endBaseId.value };
  if (!started.value) body.startBaseId = startBaseId.value;
  busy.value = true;
  try {
    let r;
    if (editing.value) {
      if (canMoveDate.value && date.value !== props.shift.date) body.date = date.value;
      r = await api.shifts.update(props.orgId, props.shift.id, body);
    } else {
      r = await api.shifts.create(props.orgId, { ...body, date: date.value, userId: userId.value });
    }
    emit('saved', r);
  } catch (e) {
    const f = e.details?.field;
    errors.value = f && ['date', 'userId', 'shiftStart', 'shiftEnd'].includes(f) ? { [f]: e.message } : { _: e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message };
  } finally {
    busy.value = false;
  }
}
</script>
