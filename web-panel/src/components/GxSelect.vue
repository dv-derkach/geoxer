<template>
  <div ref="root" class="relative" @keydown.esc.stop="close(true)">
    <button
      :id="id"
      ref="trigger"
      type="button"
      class="select flex items-center gap-2 text-left disabled:cursor-not-allowed disabled:border-line disabled:bg-soft-2 disabled:text-ink-2"
      :class="{ invalid, 'border-2 border-primary px-[9px]': open && !invalid }"
      :disabled="disabled"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-controls="listId"
      :aria-invalid="invalid || undefined"
      @click="toggle"
      @keydown.down.prevent="openAndMove(1)"
      @keydown.up.prevent="openAndMove(-1)"
    >
      <span class="min-w-0 flex-1 truncate" :class="{ 'text-quiet': !current }">{{ current ? current.label : placeholder }}</span>
      <ChevronDown :size="18" class="flex-none text-muted transition-transform" :class="{ 'rotate-180': open }" aria-hidden="true" />
    </button>

    <div v-if="open" class="absolute inset-x-0 top-[calc(100%+4px)] z-30 flex min-w-[220px] flex-col gap-1 rounded-xl border border-line bg-white p-1.5 shadow-pop">
      <label v-if="searchable" class="flex h-9 items-center gap-2 rounded-lg bg-soft px-2.5 text-muted">
        <Search :size="16" aria-hidden="true" />
        <span class="sr-only">Поиск</span>
        <input
          ref="search"
          v-model="q"
          class="min-w-0 flex-1 border-0 bg-transparent text-sm text-ink outline-none"
          placeholder="Поиск"
          role="combobox"
          aria-autocomplete="list"
          :aria-controls="listId"
          :aria-activedescendant="filtered[active] ? optId(active) : undefined"
          @keydown.down.prevent="move(1)"
          @keydown.up.prevent="move(-1)"
          @keydown.enter.prevent="pick(filtered[active])"
          @keydown.tab="close()"
        />
      </label>
      <ul :id="listId" ref="list" role="listbox" class="m-0 max-h-64 list-none overflow-y-auto p-0" tabindex="-1" @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)" @keydown.enter.prevent="pick(filtered[active])">
        <li
          v-for="(o, i) in filtered"
          :id="optId(i)"
          :key="String(o.value)"
          role="option"
          :aria-selected="o.value === modelValue"
          class="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2"
          :class="i === active ? 'bg-primary-soft' : ''"
          @mousemove="active = i"
          @mousedown.prevent="pick(o)"
        >
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate" :class="o.value === modelValue ? 'font-semibold' : ''">{{ o.label }}</span>
            <span v-if="o.sub" class="truncate text-xs text-muted">{{ o.sub }}</span>
          </span>
          <Check v-if="o.value === modelValue" :size="16" class="flex-none text-primary" aria-hidden="true" />
        </li>
        <li v-if="!filtered.length" class="px-2.5 py-2 text-[13px] text-muted">Ничего не нашлось</li>
      </ul>
    </div>
  </div>
</template>

<script setup>
// Выпадающий список с поиском — замена нативного <select> по дизайну панели.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { Check, ChevronDown, Search } from 'lucide-vue-next';

const props = defineProps({
  modelValue: { type: [String, Number, Boolean, null], default: null },
  options: { type: Array, default: () => [] }, // [{ value, label, sub? }]
  placeholder: { type: String, default: 'Выберите' },
  disabled: Boolean,
  invalid: Boolean,
  searchable: { type: Boolean, default: true },
  id: String
});
const emit = defineEmits(['update:modelValue', 'change']);

const uid = Math.random().toString(36).slice(2, 8);
const listId = 'gxs-' + uid;
const optId = (i) => `gxs-${uid}-${i}`;
const root = ref(null);
const trigger = ref(null);
const search = ref(null);
const list = ref(null);
const open = ref(false);
const q = ref('');
const active = ref(0);

const current = computed(() => props.options.find((o) => o.value === props.modelValue) || null);
const filtered = computed(() => {
  const s = q.value.trim().toLowerCase();
  if (!s) return props.options;
  // Сначала варианты, которые начинаются с введённого текста, затем остальные совпадения.
  const hit = props.options.filter((o) => `${o.label} ${o.sub || ''}`.toLowerCase().includes(s));
  return hit.filter((o) => o.label.toLowerCase().startsWith(s)).concat(hit.filter((o) => !o.label.toLowerCase().startsWith(s)));
});
watch(q, () => {
  active.value = 0;
  if (list.value) list.value.scrollTop = 0;
});

async function show() {
  if (props.disabled) return;
  open.value = true;
  q.value = '';
  active.value = Math.max(0, props.options.findIndex((o) => o.value === props.modelValue));
  await nextTick();
  (props.searchable ? search.value : list.value)?.focus();
  scrollToActive();
}
function close(refocus = false) {
  if (!open.value) return;
  open.value = false;
  if (refocus) trigger.value?.focus();
}
function toggle() { open.value ? close() : show(); }
function openAndMove(d) { if (!open.value) show(); else move(d); }
function move(d) {
  const n = filtered.value.length;
  if (!n) return;
  active.value = (active.value + d + n) % n;
  scrollToActive();
}
function scrollToActive() {
  nextTick(() => document.getElementById(optId(active.value))?.scrollIntoView({ block: 'nearest' }));
}
function pick(o) {
  if (!o) return;
  emit('update:modelValue', o.value);
  emit('change', o.value);
  close(true);
}
function onDoc(e) { if (open.value && !root.value?.contains(e.target)) close(); }
onMounted(() => document.addEventListener('mousedown', onDoc));
onBeforeUnmount(() => document.removeEventListener('mousedown', onDoc));
</script>
