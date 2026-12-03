<template>
  <ModalDialog :title="`Исполнитель смены № ${shift.number}`" :subtitle="`${dayMonth(shift.date)}, ${shift.shiftStart}–${shift.shiftEnd} · показаны сотрудники организации`" :width="580" @close="$emit('close')">
    <form id="assign-form" class="modal-body" @submit.prevent="submit">
      <div v-if="!items" class="text-muted flex items-center gap-2"><LoaderCircle :size="18" class="animate-spin" />Загружаем сотрудников…</div>
      <fieldset v-else class="m-0 flex flex-col gap-2 border-0 p-0">
        <legend class="sr-only">Исполнитель</legend>
        <label v-for="e in items" :key="e.userId" class="radio-card" :class="{ checked: pick === e.userId, 'cursor-not-allowed opacity-60': !!e.conflict }">
          <input v-model="pick" type="radio" name="assignee" :value="e.userId" :disabled="!!e.conflict" />
          <span class="radio-dot"></span>
          <UserAvatar :initials="e.initials" :photo="e.photo" :size="32" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span class="font-semibold">{{ e.name }}{{ e.userId === shift.employee?.id ? ' · сейчас' : '' }}</span>
            <span class="hint text-xs" :class="{ 'text-warn-ink': e.conflict }">{{ note(e) }}</span>
          </span>
        </label>
      </fieldset>
      <label v-if="items" class="checkbox"><input v-model="applyProfile" type="checkbox" :disabled="!pick" />Подставить время, начало и конец из профиля сотрудника</label>
      <p v-if="shift.status === 'ready' || shift.status === 'active'" class="note">Смена уже {{ shift.status === 'active' ? 'идёт' : 'отправлена к выполнению' }}: новый исполнитель получит уведомление, у прежнего смена пропадёт из приложения.</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton v-if="shift.employee && shift.status !== 'active'" type="button" variant="" size="btn-md" :busy="busy === 'clear'" @click="save(null)">Снять исполнителя</BusyButton>
        <BusyButton form="assign-form" size="btn-md" :busy="busy === 'set'" :disabled="!pick || (pick === shift.employee?.id && !applyProfile)">Назначить</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { onMounted, ref } from 'vue';
import { LoaderCircle } from 'lucide-vue-next';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import UserAvatar from '../UserAvatar.vue';
import { api } from '../../api/index.js';
import { dayMonth } from '../../lib/format.js';

const props = defineProps({ orgId: String, shift: Object, today: String });
const emit = defineEmits(['close', 'done']);
const items = ref(null);
const pick = ref(props.shift.employee?.id || null);
const applyProfile = ref(!props.shift.employee && props.shift.status !== 'active');
const busy = ref('');
const error = ref('');

onMounted(async () => {
  try { items.value = (await api.shifts.assignees(props.orgId, props.shift.id)).items; }
  catch (e) { error.value = e.message; items.value = []; }
});

const dayWord = () => (props.shift.date === props.today ? 'сегодня' : `на ${dayMonth(props.shift.date)}`);
function note(e) {
  if (e.conflict) return `Занят: смена № ${e.conflict.number}, ${e.conflict.from}–${e.conflict.to} пересекается по времени`;
  if (e.shifts.length) return e.shifts.map((s, i) => `${i ? "с" : "С"}мена № ${s.number} ${dayWord()} ${s.from}–${s.to}`).join(', ') + ', не пересекается';
  return `Рабочее время ${e.work.shiftStart}–${e.work.shiftEnd} · других смен ${dayWord()} нет`;
}

const submit = () => save(pick.value);
async function save(userId) {
  busy.value = userId ? 'set' : 'clear';
  error.value = '';
  try {
    const r = await api.shifts.setAssignee(props.orgId, props.shift.id, userId, !!userId && applyProfile.value);
    emit('done', r);
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = '';
  }
}
</script>
