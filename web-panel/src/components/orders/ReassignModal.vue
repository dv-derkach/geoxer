<template>
  <ModalDialog :title="order.assignee ? `Переназначить заказ ${orderNo(order.number)}` : `Назначить заказ ${orderNo(order.number)}`" :subtitle="order.address" :width="520" @close="$emit('close')">
    <form id="reassign-form" class="modal-body" @submit.prevent="submit">
      <fieldset class="border-0 m-0 p-0 flex flex-col gap-2">
        <legend class="sr-only">Исполнитель</legend>
        <label v-for="e in options" :key="e.userId" class="radio-card" :class="{ checked: pick === e.userId }">
          <input v-model="pick" type="radio" name="assignee" :value="e.userId" />
          <span class="radio-dot"></span>
          <UserAvatar :initials="e.initials" :photo="e.photo" :size="28" />
          <span class="flex flex-col gap-0.5 flex-1">
            <span class="font-semibold">{{ e.name }}{{ e.userId === order.assignee?.id ? ' · сейчас' : '' }}</span>
            <span class="hint text-xs">{{ TRANSPORT_LABEL[e.work.transport] }} · {{ e.work.shiftStart }}–{{ e.work.shiftEnd }}</span>
          </span>
        </label>
        <label v-if="order.assignee" class="radio-card" :class="{ checked: pick === '' }">
          <input v-model="pick" type="radio" name="assignee" value="" />
          <span class="radio-dot"></span>
          <span class="font-semibold">Снять с исполнителя</span>
        </label>
      </fieldset>
      <p class="note">Заказ закрепится за выбранным сотрудником, его маршрут перестроится, сотрудник получит уведомление «Маршрут обновлён».</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="reassign-form" size="btn-md" :busy="busy" :disabled="pick === (order.assignee?.id || null)">Сохранить</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import UserAvatar from '../UserAvatar.vue';
import { api } from '../../api/index.js';
import { orderNo, TRANSPORT_LABEL } from '../../lib/format.js';

const props = defineProps({ orgId: String, order: Object, employees: Array });
const emit = defineEmits(['close', 'done']);
const pick = ref(props.order.assignee?.id || null);
const busy = ref(false);
const error = ref('');
const options = computed(() => props.employees);

async function submit() {
  busy.value = true;
  error.value = '';
  try {
    const o = await api.orders.update(props.orgId, props.order.id, { assigneeId: pick.value || null, pinned: true });
    emit('done', o);
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
