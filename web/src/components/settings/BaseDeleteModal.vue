<template>
  <ModalDialog :title="`Удалить базу ${base.number}?`" :subtitle="`${base.name} · ${base.address}`" :width="560" @close="$emit('close')">
    <form id="base-del" class="modal-body pt-2 gap-3" @submit.prevent="submit">
      <template v-if="base.usedBy.length">
        <p class="m-0 text-ink-2 leading-normal">База указана у {{ pl(base.usedBy.length, ['сотрудника', 'сотрудников', 'сотрудников']) }}: {{ usage }}. Что поставить им вместо неё?</p>
        <fieldset class="border-0 m-0 p-0 flex flex-col gap-2">
          <legend class="sr-only">Замена базы</legend>
          <label v-for="b in others" :key="b.id" class="radio-card" :class="{ checked: repl === b.id }"><input v-model="repl" type="radio" name="repl" :value="b.id" /><span class="radio-dot"></span><span class="font-semibold">База {{ b.number }} · {{ b.name }}</span></label>
          <label class="radio-card" :class="{ checked: repl === 'free' }"><input v-model="repl" type="radio" name="repl" value="free" /><span class="radio-dot"></span><span class="font-semibold">Начало и конец — «Произвольное»</span></label>
        </fieldset>
        <p class="hint m-0">Сегодняшние маршруты перестроятся, сотрудники получат уведомление. Пройденный путь и прошлые заказы не меняются.</p>
      </template>
      <p class="m-0 text-ink-2 leading-normal" v-else>База не указана ни у одного сотрудника. Пройденный путь и прошлые заказы не меняются.</p>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="base-del" variant="btn-danger" size="btn-md" :busy="busy">Удалить базу</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';
import { pl } from '../../lib/format.js';

const props = defineProps({ orgId: String, base: Object, bases: Array });
const emit = defineEmits(['close', 'done']);
const others = computed(() => props.bases.filter((b) => b.id !== props.base.id));
const repl = ref(others.value[0]?.id || 'free');
const busy = ref(false);
const error = ref('');
const usage = computed(() => props.base.usedBy.map((u) => `${u.name} — ${u.start && u.end ? 'начало и конец' : u.start ? 'начало' : 'конец'}`).join(', '));

async function submit() {
  busy.value = true;
  error.value = '';
  try {
    await api.bases.remove(props.orgId, props.base.id, props.base.usedBy.length ? repl.value : undefined);
    emit('done');
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>
