<template>
  <div class="field relative">
    <label :for="id">{{ label }}</label>
    <div class="relative">
      <input
        :id="id"
        v-model="text"
        class="input"
        :class="{ warn: notFound, invalid: !!error }"
        autocomplete="off"
        role="combobox"
        aria-autocomplete="list"
        :aria-expanded="open && items.length > 0"
        :aria-controls="id + '-list'"
        :aria-invalid="notFound || !!error"
        @input="onInput"
        @keydown.down.prevent="move(1)"
        @keydown.up.prevent="move(-1)"
        @keydown.enter.prevent="choose(items[active])"
        @keydown.esc="open = false"
        @blur="onBlur"
      />
      <ul v-if="open && items.length" :id="id + '-list'" role="listbox" class="listbox absolute inset-x-0 top-[calc(100%+4px)] z-10">
        <li v-for="(it, i) in items" :key="it.label" role="option" :aria-selected="i === active" @mousedown.prevent="choose(it)">
          <span class="t">{{ it.label }}</span><span class="s">{{ it.district }}</span>
        </li>
      </ul>
    </div>
    <span v-if="notFound" class="hint flex gap-2 rounded-[10px] bg-warn-soft px-3 py-2.5 text-warn-ink">
      <span><b class="whitespace-nowrap">Адрес не найден.</b> Похоже, дома нет в карте района. Поставьте точку на карте вручную — {{ notFoundTail }}</span>
    </span>
    <span v-else-if="error" class="hint err">{{ error }}</span>
    <span v-else-if="hint" class="hint">{{ hint }}</span>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { api } from '../api/index.js';

const props = defineProps({
  modelValue: { type: String, default: '' },
  label: { type: String, default: 'Адрес' },
  hint: String,
  error: String,
  notFoundTail: { type: String, default: 'сотрудник поедет по ней, а адрес останется подписью.' }
});
const emit = defineEmits(['update:modelValue', 'pick', 'notfound']);
const id = 'addr-' + Math.random().toString(36).slice(2, 7);
const text = ref(props.modelValue);
const items = ref([]);
const open = ref(false);
const active = ref(0);
const notFound = ref(false);
watch(() => props.modelValue, (v) => { if (v !== text.value) text.value = v; });

let t = null;
let ctrl = null;
function onInput() {
  emit('update:modelValue', text.value);
  emit('pick', null);
  notFound.value = false;
  clearTimeout(t);
  ctrl?.abort();
  if (text.value.trim().length < 3) { items.value = []; return; }
  t = setTimeout(async () => {
    ctrl = new AbortController();
    try {
      const r = await api.geocode.search(text.value, ctrl.signal);
      items.value = r.items;
      active.value = 0;
      open.value = true;
      notFound.value = r.items.length === 0 && /\d/.test(text.value);
      emit('notfound', notFound.value);
    } catch (e) {
      if (e.name !== 'AbortError') items.value = [];
    }
  }, 280);
}
function move(d) {
  if (!items.value.length) return;
  open.value = true;
  active.value = (active.value + d + items.value.length) % items.value.length;
}
function choose(it) {
  if (!it) return;
  text.value = it.short;
  emit('update:modelValue', it.short);
  emit('pick', it);
  open.value = false;
  notFound.value = false;
  emit('notfound', false);
}
function onBlur() {
  setTimeout(() => (open.value = false), 120);
}
</script>
