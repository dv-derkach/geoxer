<template>
  <ModalDialog :title="`Добавить заказы в смену № ${shift.number}`" :subtitle="`${shift.employee ? shift.employee.name + ' · ' : ''}${dayMonth(shift.date)}, ${shift.shiftStart}–${shift.shiftEnd}`" :width="580" @close="$emit('close')">
    <div class="modal-body">
      <SearchBox v-model="q" placeholder="Адрес или номер заказа" label="Поиск заказа" width="100%" flex="none" />
      <div v-if="!items" class="text-muted flex items-center gap-2"><LoaderCircle :size="18" class="animate-spin" />Загружаем заказы…</div>
      <p v-else-if="!items.length" class="note">На {{ dayMonth(shift.date) }} заказов без смены нет. Новый заказ можно создать в разделе «Заказы» и сразу выбрать эту смену.</p>
      <div v-else class="flex max-h-[360px] flex-col gap-2 overflow-y-auto">
        <label v-for="o in shown" :key="o.id" class="radio-card items-start" :class="{ checked: picked.has(o.id) }">
          <input type="checkbox" class="pointer-events-auto static m-0 mt-0.5 size-[18px] accent-primary opacity-100" :checked="picked.has(o.id)" @change="toggle(o.id)" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span class="font-semibold">{{ orderNo(o.number) }} · {{ o.address }}{{ o.addressExtra ? ', ' + o.addressExtra : '' }}</span>
            <span class="hint">{{ sub(o) }}</span>
          </span>
        </label>
        <p v-if="!shown.length" class="hint">По запросу «{{ q }}» ничего не нашли.</p>
      </div>
      <p class="note">Показаны заказы на {{ dayMonth(shift.date) }} без смены. Чтобы забрать заказ из другой смены, используйте «Распределение».</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </div>
    <template #foot>
      <span class="text-muted">Выбрано {{ picked.size }}</span>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton type="button" size="btn-md" :busy="busy" :disabled="!picked.size" @click="submit">{{ picked.size ? `Добавить ${pl(picked.size, ['заказ', 'заказа', 'заказов'])}` : 'Добавить' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { LoaderCircle } from 'lucide-vue-next';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import SearchBox from '../SearchBox.vue';
import { api } from '../../api/index.js';
import { dayMonth, orderNo, pl, windowLabel } from '../../lib/format.js';

const props = defineProps({ orgId: String, shift: Object });
const emit = defineEmits(['close', 'done']);
const items = ref(null);
const q = ref('');
const picked = ref(new Set());
const busy = ref(false);
const error = ref('');

onMounted(async () => {
  try { items.value = (await api.orders.list(props.orgId, { date: props.shift.date, shift: 'none', status: 'created' })).items; }
  catch (e) { error.value = e.message; items.value = []; }
});
const shown = computed(() => {
  const s = q.value.trim().toLowerCase().replace(/^№\s*/, '');
  if (!s) return items.value;
  return items.value.filter((o) => `${o.address} ${o.addressExtra || ''}`.toLowerCase().includes(s) || String(o.number) === s.replace(/^0+/, ''));
});
const sub = (o) => [o.windowFrom ? (o.exact ? `Окно точно ${o.windowFrom}` : `Окно ${windowLabel(o)}`) : 'Без окна', o.point ? `${o.lat.toFixed(4)}, ${o.lng.toFixed(4)}` : null, o.comment].filter(Boolean).join(' · ');
function toggle(id) {
  const s = new Set(picked.value);
  s.has(id) ? s.delete(id) : s.add(id);
  picked.value = s;
}
async function submit() {
  busy.value = true;
  error.value = '';
  try {
    const r = await api.shifts.addOrders(props.orgId, props.shift.id, [...picked.value]);
    emit('done', { shift: r, count: picked.value.size });
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
