<template>
  <ModalDialog :title="`Отменить заказ ${orderNo(order.number)}?`" :subtitle="order.address + (order.shift ? ` · смена № ${order.shift.number}` : '')" :width="520" @close="$emit('close')">
    <form id="cancel-form" class="modal-body pt-2 gap-3" @submit.prevent="submit">
      <p class="m-0 text-ink-2 leading-normal">
        <template v-if="order.shift && seen">Заказ уберём из маршрута смены № {{ order.shift.number }}, остальные точки останутся в прежнем порядке. {{ firstName || 'Исполнитель' }} получит уведомление, а в приложении заказ останется только для просмотра с пометкой «Отменён».</template>
        <template v-else-if="order.shift">Заказ уберём из смены № {{ order.shift.number }}. Смена ещё черновик, исполнитель её не видит.</template>
        <template v-else>Заказ ещё не в смене. После отмены он останется в списке с пометкой «Отменён».</template>
      </p>
      <label class="field"><span class="field-label">Причина <span class="opt">необязательно{{ seen ? ', увидит сотрудник' : '' }}</span></span><input v-model="reason" class="input" maxlength="200" /></label>
      <p class="hint m-0">Отмену нельзя вернуть. Если нужен заказ на другой день, создайте повторный.</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Не отменять</button>
        <BusyButton form="cancel-form" variant="btn-danger" size="btn-md" :busy="busy">Отменить заказ</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';
import { orderNo } from '../../lib/format.js';

const props = defineProps({ orgId: String, order: Object });
const emit = defineEmits(['close', 'done']);
const reason = ref('');
const busy = ref(false);
const error = ref('');
const firstName = computed(() => props.order.shift?.employee?.name.split(' ')[0] || '');
// Сотрудник видит смену, когда она «К выполнению» или «Идёт».
const seen = computed(() => ['ready', 'active'].includes(props.order.shift?.status));

async function submit() {
  busy.value = true;
  error.value = '';
  try {
    const o = await api.orders.cancel(props.orgId, props.order.id, reason.value.trim() || null);
    emit('done', o);
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
