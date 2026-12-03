<template>
  <ModalDialog :title="editing ? `Заказ ${orderNo(order.number)}` : 'Новый заказ'" :subtitle="subtitle" :width="880" @close="$emit('close')">
    <form id="ord-form" class="modal-body flex-row flex-wrap gap-5" novalidate @submit.prevent="submit">
      <div class="flex min-w-0 flex-[1_1_320px] flex-col gap-3.5">
        <div role="tablist" aria-label="Как указать место" class="seg fill">
          <button type="button" role="tab" :aria-selected="mode === 'text'" @click="mode = 'text'">Адрес текстом</button>
          <button type="button" role="tab" :aria-selected="mode === 'point'" @click="mode = 'point'">Точка на карте</button>
        </div>
        <AddressField v-model="address" :error="errors.address" :hint="mode === 'point' ? 'Подпись к точке: адрес или ориентир. Саму точку поставьте на карте.' : null" @pick="onPick" @notfound="(v) => (notFound = v)" />
        <label class="field"><span class="field-label">Квартира, подъезд, офис <span class="opt">необязательно</span></span><input v-model="extra" class="input" /></label>
        <fieldset class="flex flex-col gap-2">
          <legend class="field-label mb-1.5">Окно доставки <span class="opt">необязательно</span></legend>
          <div class="grid grid-cols-2 gap-2.5">
            <label class="field text-muted">с<input v-model="wFrom" class="input" :class="{ invalid: errors.windowFrom }" type="time" /></label>
            <label class="field text-muted">до<input v-model="wTo" class="input" :class="{ invalid: errors.windowTo }" type="time" :disabled="exact" /></label>
          </div>
          <span v-if="errors.windowFrom || errors.windowTo" class="hint err">{{ errors.windowFrom || errors.windowTo }}</span>
          <label class="checkbox"><input v-model="exact" type="checkbox" />Точное время (с = до)</label>
        </fieldset>
        <label v-if="!editing" class="field"><span class="field-label">Дата</span><input v-model="date" class="input" type="date" /></label>
      </div>
      <div class="flex min-w-0 flex-[1_1_320px] flex-col gap-3.5">
        <div class="relative h-60 overflow-hidden rounded-xl border border-line">
          <MapBox :markers="pinMarkers" :fit-key="fitKey" :zoom-controls="false" :max-fit-zoom="16" :center="pin || undefined" :zoom="pin ? 15 : 12" @marker-drag="onDrag" @map-click="onMapClick">
            <span class="map-note">{{ pinNote }}</span>
          </MapBox>
        </div>
        <div class="grid grid-cols-[1fr_1.4fr] gap-2.5">
          <label class="field"><span class="field-label">На точке, мин</span><input v-model.number="serviceMin" class="input" :class="{ invalid: errors.serviceMin }" type="number" min="0" max="240" /></label>
          <div class="field"><label for="ord-shift" class="field-label">Смена</label>
            <GxSelect id="ord-shift" v-model="shiftId" :options="shiftOptions" :disabled="editing && order.status === 'enroute'" />
          </div>
        </div>
        <label class="field"><span class="field-label">Комментарий для сотрудника</span><textarea v-model="comment" class="textarea" rows="2"></textarea></label>
      </div>
    </form>
    <p class="note mx-4 mb-4 sm:mx-6">«Без смены» — заказ подождёт, пока его не добавят в смену. В список попадают смены на ту же дату. Заказ встанет в конец смены, маршрут нужно будет рассчитать заново.</p>
    <div v-if="errors._" class="alert alert-error mx-4 mb-4 sm:mx-6" role="alert">{{ errors._ }}</div>
    <template #foot>
      <label v-if="!editing" class="checkbox"><input v-model="more" type="checkbox" />Создать и добавить ещё</label>
      <span v-if="createdNote" class="hint ok">{{ createdNote }}</span>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="ord-form" size="btn-md" :busy="busy">{{ editing ? 'Сохранить' : 'Создать заказ' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import MapBox from '../MapBox.vue';
import AddressField from '../AddressField.vue';
import BusyButton from '../BusyButton.vue';
import GxSelect from '../GxSelect.vue';
import { api } from '../../api/index.js';
import { dayMonth, orderNo, shiftTitle, SHIFT_STATUS } from '../../lib/format.js';

const props = defineProps({
  orgId: String,
  order: Object, // редактирование
  repeatOf: Object, // повторный заказ
  defaultDate: String,
  defaultService: { type: Number, default: 5 },
  defaultShift: String
});
const emit = defineEmits(['close', 'saved']);
const editing = computed(() => !!props.order);
const src = props.order || props.repeatOf || null;

const mode = ref(src?.point ? 'point' : 'text');
const address = ref(src ? (src.point ? '' : src.address) : '');
const extra = ref(src?.addressExtra || '');
const pin = ref(src ? { lat: src.lat, lng: src.lng } : null);
const picked = ref(!!src);
const notFound = ref(false);
const wFrom = ref(src?.windowFrom || '');
const wTo = ref(src?.windowTo || '');
const exact = ref(!!src?.exact);
const date = ref(props.repeatOf ? props.defaultDate : props.order?.date || props.defaultDate);
const serviceMin = ref(src?.serviceMin ?? props.defaultService);
const shiftId = ref(props.order?.shift?.id || props.defaultShift || '');
const comment = ref(src?.comment || '');
const more = ref(false);
// Смены на выбранную дату: заказ можно прикрепить только к смене того же дня.
const shifts = ref([]);
watch(() => (editing.value ? props.order.date : date.value), async (d) => {
  if (!d) return;
  try { shifts.value = (await api.shifts.list(props.orgId, { date: d })).items.filter((x) => ['draft', 'ready', 'active'].includes(x.status) || x.id === shiftId.value); }
  catch { shifts.value = []; }
  if (shiftId.value && !shifts.value.some((x) => x.id === shiftId.value)) shiftId.value = '';
}, { immediate: true });
const shiftOptions = computed(() => [
  { value: '', label: 'Без смены', sub: 'Добавить в смену позже' },
  ...shifts.value.map((x) => ({ value: x.id, label: shiftTitle(x), sub: `${x.employee ? x.employee.name : 'Исполнитель не назначен'} · ${x.shiftStart}–${x.shiftEnd} · ${SHIFT_STATUS[x.status].label}` }))
]);
const busy = ref(false);
const errors = ref({});
const createdNote = ref('');
const fitKey = ref(0);

watch(exact, (v) => { if (v) wTo.value = wFrom.value; });
watch(wFrom, (v) => { if (exact.value) wTo.value = v; });
watch(notFound, (v) => { if (v) mode.value = 'point'; });

const subtitle = computed(() => editing.value ? `На ${dayMonth(props.order.date)}` : props.repeatOf ? `Повтор заказа ${orderNo(props.repeatOf.number)}` : `На ${dayMonth(date.value)}`);
const pinMarkers = computed(() => (pin.value ? [{ id: 'pin', kind: 'pin', lat: pin.value.lat, lng: pin.value.lng, draggable: true, color: '#1D4ED8' }] : []));
const pinNote = computed(() => {
  if (!pin.value) return mode.value === 'point' ? 'Нажмите на карту, чтобы поставить точку' : 'Выберите адрес из подсказок';
  if (mode.value === 'point') return `Точка поставлена · ${pin.value.lat.toFixed(4)}, ${pin.value.lng.toFixed(4)}`;
  return 'Перетащите метку, чтобы уточнить место';
});

function onPick(it) {
  if (!it) { picked.value = false; return; }
  pin.value = { lat: it.lat, lng: it.lng };
  picked.value = true;
  errors.value = { ...errors.value, address: null };
  fitKey.value++;
}
function onDrag(_, ll) {
  pin.value = ll;
  picked.value = true;
}
function onMapClick(ll) {
  if (mode.value !== 'point' && pin.value) return;
  pin.value = ll;
  picked.value = true;
  errors.value = { ...errors.value, address: null };
}

function reset() {
  address.value = extra.value = comment.value = wFrom.value = wTo.value = '';
  exact.value = false;
  pin.value = null;
  picked.value = false;
  serviceMin.value = props.defaultService;
  mode.value = 'text';
}

async function submit() {
  errors.value = {};
  if (!pin.value || (mode.value === 'text' && !picked.value)) {
    errors.value = { address: mode.value === 'point' ? 'Поставьте точку на карте' : 'Выберите адрес из подсказок или поставьте точку на карте' };
    return;
  }
  const body = {
    address: mode.value === 'point' ? (address.value.trim() || 'Точка на карте') : address.value.trim(),
    point: mode.value === 'point',
    addressExtra: extra.value.trim() || null,
    lat: pin.value.lat, lng: pin.value.lng,
    windowFrom: wFrom.value || null, windowTo: (exact.value ? wFrom.value : wTo.value) || null, exact: exact.value,
    serviceMin: serviceMin.value,
    comment: comment.value.trim() || null
  };
  busy.value = true;
  try {
    let saved;
    if (editing.value) {
      const prev = props.order.shift?.id || '';
      if (shiftId.value !== prev) body.shiftId = shiftId.value || null;
      saved = await api.orders.update(props.orgId, props.order.id, body);
    } else {
      saved = await api.orders.create(props.orgId, { ...body, date: date.value, shiftId: shiftId.value || null, repeatOf: props.repeatOf?.id });
    }
    emit('saved', saved);
    if (!editing.value && more.value) {
      createdNote.value = `Заказ ${orderNo(saved.number)} создан`;
      reset();
    } else emit('close');
  } catch (e) {
    if (e.code === 'validation' && e.field) errors.value = { [e.field]: e.message };
    else errors.value = { _: e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message };
  } finally {
    busy.value = false;
  }
}
</script>
