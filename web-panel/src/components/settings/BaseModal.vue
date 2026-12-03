<template>
  <ModalDialog :title="base ? `База ${base.number}` : 'Новая база'" :subtitle="readonly ? base.name : base ? 'Изменение адреса перестроит сегодняшние маршруты' : `Будет «База ${nextNumber}»`" :width="760" @close="$emit('close')">
    <form id="base-form" class="modal-body flex-row flex-wrap gap-5" novalidate @submit.prevent="submit">
      <div v-if="readonly" class="flex min-w-0 flex-[1_1_280px] flex-col gap-3">
        <div class="kv-row"><span>Название</span><span>{{ base.name }}</span></div>
        <div class="kv-row"><span>Адрес</span><span>{{ base.address }}</span></div>
        <UsageList :base="base" />
      </div>
      <div v-else class="flex-[1_1_280px] min-w-0 flex flex-col gap-3.5">
        <label class="field"><span class="field-label">Название</span><input v-model="name" class="input" :class="{ invalid: errors.name }" />
          <span class="hint" :class="{ err: errors.name }">{{ errors.name || `Сотрудники увидят «База ${base?.number ?? nextNumber}${name.trim() ? ' · ' + name.trim() : ''}».` }}</span>
        </label>
        <AddressField v-model="address" :error="errors.address" hint="Или поставьте точку на карте, если адреса нет." not-found-tail="сотрудники будут начинать и заканчивать маршрут в ней." @pick="onPick" />
        <UsageList v-if="base" :base="base" />
      </div>
      <div class="flex-[1_1_280px] min-w-0 relative h-70 rounded-xl overflow-hidden border border-line">
        <MapBox :markers="pin ? [{ id: 'pin', kind: 'pin', lat: pin.lat, lng: pin.lng, draggable: !readonly, color: '#0F172A' }] : []" :fit-key="fitKey" :zoom-controls="false" :center="pin || undefined" :zoom="pin ? 15 : 12" @marker-drag="(_, ll) => (pin = ll)" @map-click="(ll) => { if (!readonly) { pin = ll; errors = {}; } }">
          <span v-if="!readonly" class="map-note">{{ pin ? 'Перетащите метку, чтобы уточнить вход' : 'Выберите адрес или нажмите на карту' }}</span>
        </MapBox>
      </div>
    </form>
    <div v-if="errors._" class="alert alert-error mt-0 mb-4 mx-6" role="alert">{{ errors._ }}</div>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">{{ readonly ? 'Закрыть' : 'Отмена' }}</button>
        <BusyButton v-if="!readonly" form="base-form" size="btn-md" :busy="busy">{{ base ? 'Сохранить' : 'Добавить базу' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { defineComponent, h, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import MapBox from '../MapBox.vue';
import AddressField from '../AddressField.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';

const props = defineProps({ orgId: String, base: Object, nextNumber: Number, readonly: Boolean });

// Кто из сотрудников начинает или заканчивает маршрут на этой базе.
const UsageList = defineComponent({
  props: { base: Object },
  setup(p) {
    return () => {
      const used = p.base.usedBy || [];
      return h('div', { class: 'flex flex-col gap-1.5' }, [
        h('span', { class: 'field-label' }, used.length ? 'Указана у сотрудников' : 'Не указана у сотрудников'),
        ...used.map((u) => h('span', { class: 'flex justify-between gap-3 text-sm' }, [
          h('span', u.name),
          h('span', { class: 'text-muted' }, u.start && u.end ? 'начало и конец' : u.start ? 'начало' : 'конец')
        ]))
      ]);
    };
  }
});
const emit = defineEmits(['close', 'saved']);
const name = ref(props.base?.name || '');
const address = ref(props.base?.address || '');
const pin = ref(props.base ? { lat: props.base.lat, lng: props.base.lng } : null);
const busy = ref(false);
const errors = ref({});
const fitKey = ref(0);

function onPick(it) {
  if (!it) return;
  pin.value = { lat: it.lat, lng: it.lng };
  errors.value = {};
  fitKey.value++;
}

async function submit() {
  errors.value = {};
  if (!pin.value) { errors.value = { address: 'Выберите адрес из подсказок или поставьте точку на карте' }; return; }
  busy.value = true;
  try {
    const body = { name: name.value.trim(), address: address.value.trim(), lat: pin.value.lat, lng: pin.value.lng };
    const b = props.base ? await api.bases.update(props.orgId, props.base.id, body) : await api.bases.create(props.orgId, body);
    emit('saved', b);
  } catch (e) {
    errors.value = e.field ? { [e.field]: e.message } : { _: e.message };
  } finally {
    busy.value = false;
  }
}
</script>
