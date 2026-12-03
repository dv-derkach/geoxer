<template>
  <ModalDialog title="Рассчитать маршрут от текущей точки?" :subtitle="sub" :width="600" @close="$emit('close')">
    <div v-if="!r && !error" class="modal-body text-muted flex-row items-center"><LoaderCircle :size="18" class="animate-spin" />Считаем маршрут…</div>
    <div v-else-if="r" class="modal-body">
      <div class="grid grid-cols-[repeat(2,_minmax(0,_1fr))] gap-2">
        <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft px-3 py-2.5"><span class="hint text-xs">Осталось пути</span><span class="font-bold">{{ km(r.remainingBeforeM) }} → {{ km(r.remainingAfterM) }}</span></div>
        <div class="flex flex-col gap-0.5 rounded-[10px] bg-soft px-3 py-2.5" :style="{ background: r.lateAfter < r.lateBefore ? '#F0FDF4' : r.lateAfter > r.lateBefore ? '#FFF7ED' : undefined }">
          <span class="hint text-xs" :style="{ color: r.lateAfter < r.lateBefore ? '#166534' : undefined }">Опоздания</span>
          <span class="font-bold" :style="{ color: r.lateAfter < r.lateBefore ? '#166534' : undefined }">{{ r.lateBefore || 'нет' }} → {{ r.lateAfter || 'нет' }}</span>
        </div>
      </div>
      <div class="table-wrap">
        <table class="table text-sm">
          <thead><tr><th class="bg-transparent">№</th><th class="bg-transparent">Заказ</th><th class="bg-transparent">Было</th><th class="bg-transparent">Станет</th></tr></thead>
          <tbody>
            <tr v-for="x in r.rows" :key="x.orderId">
              <td class="font-bold text-primary">{{ x.seqAfter }}<span v-if="x.isNew" class="hint font-normal text-xs"> (новый)</span><span v-else-if="x.seqBefore !== x.seqAfter" class="hint font-normal text-xs"> (был {{ x.seqBefore }})</span></td>
              <td><span class="flex flex-col gap-0.5"><span class="font-semibold">{{ x.address }}</span><span class="hint">{{ windowLabel(x).replace(/^Без окна$/, 'Без окна') }}{{ x.lateBeforeMin && !x.lateAfterMin ? ' · теперь без опоздания' : x.lateAfterMin ? ` · опоздание ~${x.lateAfterMin} мин` : '' }}</span></span></td>
              <td class="tabular-nums text-faint" :class="{ 'line-through': x.etaBefore && x.etaBefore !== x.etaAfter }">{{ x.etaBefore || '—' }}</td>
              <td class="tabular-nums font-bold" :style="{ color: x.lateBeforeMin && !x.lateAfterMin ? '#166534' : x.lateAfterMin ? '#9A3412' : '#0F172A' }">{{ x.etaAfter }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="note">Выполненные заказы не трогаем. Конец маршрута остаётся «{{ endLabel }}». {{ firstName }} получит уведомление «Маршрут обновлён». Порядок задаёт только расчёт, вручную его не меняют.</p>
    </div>
    <div v-if="error" class="modal-body"><div class="alert alert-error" role="alert">{{ error }}</div></div>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton type="button" size="btn-md" :busy="busy" :disabled="!r" @click="apply">Рассчитать</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { LoaderCircle } from 'lucide-vue-next';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';
import { hm, km, pl, windowLabel } from '../../lib/format.js';

const props = defineProps({ orgId: String, shiftId: String, number: Number, name: String, endLabel: String, offset: Number, remaining: Number });
const emit = defineEmits(['close', 'done']);
const r = ref(null);
const error = ref('');
const busy = ref(false);
const firstName = computed(() => props.name?.split(' ')[0]);
const sub = computed(() => `Смена № ${props.number} · ${props.name}${r.value?.positionAt ? ` · позиция на ${hm(r.value.positionAt, props.offset)}` : ''} · ${pl(props.remaining, ['оставшийся заказ', 'оставшихся заказа', 'оставшихся заказов'])}`);

onMounted(async () => {
  try { r.value = await api.shifts.calculate(props.orgId, props.shiftId, true); }
  catch (e) { error.value = e.code === 'position_unknown' ? 'Позиция сотрудника неизвестна: нет связи с телефоном. Рассчитать маршрут можно, когда связь вернётся.' : e.message; }
});

async function apply() {
  busy.value = true;
  error.value = '';
  try {
    await api.shifts.calculate(props.orgId, props.shiftId, false);
    emit('done');
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>
