<template>
  <ModalDialog :title="o ? `Заказ ${orderNo(o.number)}` : 'Заказ'" :subtitle="o ? `Создан ${dateTimeLabel(o.createdAt, offset)}` : ''" :width="820" @close="$emit('close')">
    <template v-if="o" #badge><span :class="ORDER_STATUS[o.status].cls">{{ ORDER_STATUS[o.status].label }}</span></template>
    <div v-if="!o" class="modal-body text-muted flex-row items-center"><LoaderCircle :size="18" class="animate-spin" />Загружаем заказ…</div>
    <div v-else class="modal-body flex-row flex-wrap gap-5">
      <div class="flex-[1_1_340px] min-w-0 flex flex-col gap-3">
        <div v-if="o.status === 'failed'" class="flex flex-col gap-2.5 rounded-xl border border-danger-line bg-danger-soft p-3.5">
          <span class="font-bold text-danger-ink">Не выполнен: {{ o.failReason }}</span>
          <span class="text-danger-dark" v-if="o.failComment">«{{ o.failComment }}»</span>
          <div class="flex gap-2.5 items-center" v-if="o.failPhoto">
            <a :href="o.failPhoto" target="_blank" rel="noopener"><img class="w-18 h-13.5 object-cover rounded-lg block" :src="o.failPhoto" alt="Фото от сотрудника" /></a>
            <span class="hint">Фото от сотрудника · {{ hm(o.completedAt, offset) }}<br /><a :href="o.failPhoto" target="_blank" rel="noopener">Открыть</a></span>
          </div>
          <span class="text-danger-dark text-[13px]">{{ o.shift ? `${shiftNo(o.shift)}${o.shift.employee ? ' · ' + o.shift.employee.name : ''}` : '' }} · отмечено в {{ hm(o.completedAt, offset) }}</span>
        </div>
        <div v-if="o.status === 'cancelled'" class="alert alert-neutral">
          <b>Отменён {{ o.cancelledAt ? 'в ' + hm(o.cancelledAt, offset) : '' }}</b>
          <span>{{ o.cancelledBy }}{{ o.cancelReason ? ' · ' + o.cancelReason : '' }}</span>
        </div>
        <div v-if="o.status !== 'failed'" class="relative h-[180px] overflow-hidden rounded-xl border border-line">
          <MapBox :markers="[{ id: 'o', kind: 'pin', lat: o.lat, lng: o.lng, color: '#1D4ED8' }]" :zoom-controls="false" :center="{ lat: o.lat, lng: o.lng }" :zoom="15" :fit-key="o.id">
            <span class="map-note">{{ o.address }}</span>
          </MapBox>
        </div>
        <div>
          <div class="kv-row"><span>Адрес</span><span>{{ o.address }}{{ o.addressExtra ? ', ' + o.addressExtra : '' }}</span></div>
          <div v-if="o.point" class="kv-row"><span>Координаты</span><span class="tabular-nums">{{ o.lat.toFixed(4) }}, {{ o.lng.toFixed(4) }}</span></div>
          <div class="kv-row"><span>Окно доставки</span><span>{{ windowLabel(o) }}</span></div>
          <div class="kv-row"><span>На точке</span><span>{{ o.serviceMin }} мин</span></div>
          <div v-if="o.comment" class="kv-row"><span>{{ o.status === 'failed' ? 'Комментарий для сотрудника' : 'Комментарий' }}</span><span>{{ o.comment }}</span></div>
        </div>
        <div v-if="o.shift && ['assigned', 'enroute', 'done', 'failed'].includes(o.status)" class="flex flex-col gap-2.5 rounded-xl border border-line bg-soft-2 p-3">
          <div class="flex items-center gap-2.5">
            <UserAvatar v-if="o.shift.employee" :initials="o.shift.employee.initials" :photo="o.shift.employee.photo" :size="32" />
            <span v-else class="flex size-8 flex-none items-center justify-center rounded-full border-2 border-dashed border-line-2 font-bold text-muted">?</span>
            <span class="flex flex-1 flex-col">
              <span class="font-semibold"><RouterLink :to="{ name: 'shift', params: { orgId, shiftId: o.shift.id } }">{{ shiftTitle(o.shift) }}</RouterLink> <span :class="SHIFT_STATUS[o.shift.status].cls" class="ml-1 align-middle">{{ SHIFT_STATUS[o.shift.status].label }}</span></span>
              <span class="hint">{{ o.shift.employee ? o.shift.employee.name : 'Исполнитель не назначен' }} · {{ o.inRoute && o.seq ? `${o.seq}-й в маршруте` : 'ещё не в маршруте' }}</span>
            </span>
            <span class="flex flex-col items-end" v-if="o.eta && o.inRoute"><span class="font-bold" :style="{ color: o.lateMin > 0 ? '#9A3412' : undefined }">{{ o.eta }}</span><span class="hint text-xs">прибытие</span></span>
          </div>
          <span class="text-warn-ink text-[13px]" v-if="o.lateMin > 0">Прогноз: опоздание ~{{ o.lateMin }} мин к {{ windowShort(o).replace('окно', 'окну') }}</span>
        </div>
        <div v-else-if="o.status === 'created'" class="flex flex-col gap-2.5 rounded-xl border border-line bg-soft-2 p-3 flex-row items-center">
          <span class="w-2.5 h-2.5 rounded-full bg-warn-dot"></span>
          <span class="flex-1 text-warn-ink font-semibold">Без смены</span>
          <span class="hint">Добавьте в смену: кнопкой «Сменить смену» или в «Смены» → «Распределение»</span>
        </div>
        <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
      </div>
      <div class="flex-[1_1_240px] min-w-0 flex flex-col gap-3">
        <h3 class="text-[15px] font-bold">История</h3>
        <ol class="m-0 list-none p-0 [&>li]:relative [&>li]:flex [&>li]:gap-3 [&>li]:pb-3">
          <li v-for="(h, i) in o.history" :key="i">
            <span v-if="i < o.history.length - 1 || futureStep" class="absolute top-4 -bottom-1.5 left-[5px] w-0.5 bg-line"></span>
            <span class="mt-1 size-3 flex-none rounded-full" :style="{ background: DOT[h.kind] || '#94A3B8' }"></span>
            <span class="flex-1 flex flex-col gap-0.5"><span class="font-semibold">{{ h.title }}</span><span class="hint">{{ h.subtitle }}</span></span>
            <span class="tabular-nums text-ink-2">{{ hm(h.at, offset) }}</span>
          </li>
          <li v-if="futureStep">
            <span class="mt-1 size-3 flex-none rounded-full bg-line"></span>
            <span class="flex-1 flex flex-col gap-0.5"><span class="font-semibold">{{ futureStep.title }}</span><span class="hint">{{ futureStep.text }}</span></span>
            <span class="tabular-nums text-ink-2">{{ futureStep.time }}</span>
          </li>
        </ol>
        <p v-if="['failed', 'done', 'cancelled'].includes(o.status)" class="note">Заказ закрыт. Чтобы доставить ещё раз, создайте повторный: адрес, окно и комментарий скопируются, дату выберете сами.</p>
      </div>
    </div>
    <template v-if="o" #foot>
      <template v-if="canEdit && ['created', 'assigned', 'enroute'].includes(o.status)">
        <button type="button" class="btn-link danger" @click="$emit('cancel', o)">Отменить заказ</button>
        <span class="right">
          <button type="button" class="btn btn-md" @click="$emit('reassign', o)">{{ o.shift ? 'Сменить смену' : 'Добавить в смену' }}</button>
          <button type="button" class="btn btn-primary btn-md" @click="$emit('edit', o)">Изменить</button>
        </span>
      </template>
      <span v-else class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Закрыть</button>
        <button v-if="canEdit && ['failed', 'cancelled', 'done'].includes(o.status)" type="button" class="btn btn-primary btn-md" @click="$emit('repeat', o)">Создать повторный заказ</button>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import { LoaderCircle } from 'lucide-vue-next';
import ModalDialog from '../ModalDialog.vue';
import MapBox from '../MapBox.vue';
import UserAvatar from '../UserAvatar.vue';
import { api } from '../../api/index.js';
import { ORDER_STATUS, SHIFT_STATUS, orderNo, shiftNo, shiftTitle, dateTimeLabel, hm, windowLabel, windowShort } from '../../lib/format.js';

const props = defineProps({ orgId: String, orderId: String, canEdit: Boolean, offset: { type: Number, default: 180 }, version: Number });
const emit = defineEmits(['close', 'edit', 'cancel', 'reassign', 'repeat', 'changed']);
const o = ref(null);
const error = ref('');
const DOT = { created: '#94A3B8', assigned: '#1D4ED8', info: '#94A3B8', done: '#15803D', fail: '#B91C1C', cancel: '#64748B' };

async function load() {
  try { o.value = await api.orders.get(props.orgId, props.orderId); }
  catch (e) { error.value = e.message; }
}
watch(() => [props.orderId, props.version], load, { immediate: true });

const futureStep = computed(() => {
  const x = o.value;
  if (!x) return null;
  if (x.status === 'assigned') return x.shift?.status === 'active'
    ? { title: 'В пути', text: `Когда ${x.shift.employee?.name.split(' ')[0] || 'исполнитель'} доберётся до предыдущей точки`, time: '—' }
    : { title: 'В пути', text: x.shift?.status === 'ready' ? 'Когда начнётся смена' : 'Когда смену отправят к выполнению и она начнётся', time: '—' };
  if (x.status === 'enroute') return { title: 'Выполнен', text: `Ожидаемое прибытие ${x.eta || '—'}`, time: '—' };
  if (x.status === 'created') return { title: 'Добавлен в смену', text: 'Оператор добавит заказ в смену на этот день', time: '—' };
  return null;
});

</script>
