<template>
  <!-- Ширина постоянная: подпись дня не сдвигает соседей при смене даты -->
  <div ref="root" class="relative inline-flex items-center gap-1.5" @keydown.esc="close">
    <button type="button" class="btn btn-icon" aria-label="Предыдущий день" @click="pick(addDays(modelValue, -1))"><ChevronLeft :size="18" /></button>
    <button
      ref="trigger"
      type="button"
      class="btn w-[248px] justify-center"
      :class="{ 'border-primary': open }"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click="open ? close() : show()"
    >
      <Calendar :size="16" />{{ dayLabel(modelValue, today) }}
    </button>
    <button type="button" class="btn btn-icon" aria-label="Следующий день" @click="pick(addDays(modelValue, 1))"><ChevronRight :size="18" /></button>

    <div
      v-if="open"
      ref="pop"
      role="dialog"
      aria-label="Выбор дня"
      class="animate-pop-in absolute top-[calc(100%+6px)] right-0 z-30 flex w-[312px] flex-col gap-3 rounded-2xl border border-line bg-white p-3.5 shadow-pop"
    >
      <!-- Быстрый выбор -->
      <div v-if="today" class="grid grid-cols-3 gap-1.5">
        <button
          v-for="q in quick"
          :key="q.label"
          type="button"
          class="h-9 rounded-lg border text-[13px] font-semibold"
          :class="q.date === modelValue ? 'border-primary bg-primary text-white' : 'border-line bg-white text-ink hover:bg-soft'"
          @click="pick(q.date)"
        >
          {{ q.label }}
        </button>
      </div>

      <!-- Месяц -->
      <div class="flex items-center gap-1">
        <button type="button" class="icon-btn size-8" aria-label="Предыдущий месяц" @click="shiftMonth(-1)"><ChevronLeft :size="18" /></button>
        <span class="flex-1 text-center font-bold" aria-live="polite">{{ MONTHS[view.m] }} {{ view.y }}</span>
        <button type="button" class="icon-btn size-8" aria-label="Следующий месяц" @click="shiftMonth(1)"><ChevronRight :size="18" /></button>
      </div>

      <div class="grid grid-cols-7 gap-0.5 text-center" role="grid" :aria-label="`${MONTHS[view.m]} ${view.y}`" @keydown="onKey">
        <span v-for="w in WD" :key="w" class="pb-1 text-xs font-semibold text-muted" :class="{ 'text-danger/70': w === 'Сб' || w === 'Вс' }" role="columnheader">{{ w }}</span>
        <button
          v-for="c in cells"
          :key="c.date"
          type="button"
          role="gridcell"
          :data-date="c.date"
          :tabindex="c.date === focusDate ? 0 : -1"
          :aria-selected="c.date === modelValue"
          :aria-current="c.date === today ? 'date' : undefined"
          :aria-label="dayLabel(c.date, today)"
          class="relative flex h-9 items-center justify-center rounded-lg border-0 text-sm tabular-nums"
          :class="[
            c.date === modelValue ? 'bg-primary font-bold text-white' : c.inMonth ? 'bg-transparent text-ink hover:bg-primary-soft' : 'bg-transparent text-quiet hover:bg-soft',
            c.date === today && c.date !== modelValue ? 'font-bold text-primary ring-1 ring-primary ring-inset' : ''
          ]"
          @click="pick(c.date)"
        >
          {{ c.day }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
// Выбор дня: стрелки ±1 день и собственный календарь с быстрым выбором «Вчера / Сегодня / Завтра».
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { Calendar, ChevronLeft, ChevronRight } from 'lucide-vue-next';
import { addDays, dayLabel, parseDate } from '../lib/format.js';

const props = defineProps({ modelValue: { type: String, required: true }, today: String });
const emit = defineEmits(['update:modelValue']);

const MONTHS = ['Январь', 'Февраль', 'Март', 'Апрель', 'Май', 'Июнь', 'Июль', 'Август', 'Сентябрь', 'Октябрь', 'Ноябрь', 'Декабрь'];
const WD = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
const iso = (y, m, d) => new Date(Date.UTC(y, m, d)).toISOString().slice(0, 10);

const open = ref(false);
const root = ref(null);
const trigger = ref(null);
const pop = ref(null);
const view = ref({ y: 2000, m: 0 });
const focusDate = ref(props.modelValue);

const quick = computed(() => [
  { label: 'Вчера', date: addDays(props.today, -1) },
  { label: 'Сегодня', date: props.today },
  { label: 'Завтра', date: addDays(props.today, 1) }
]);

// Сетка 6×7, неделя с понедельника.
const cells = computed(() => {
  const { y, m } = view.value;
  const lead = (new Date(Date.UTC(y, m, 1)).getUTCDay() + 6) % 7;
  return Array.from({ length: 42 }, (_, i) => {
    const date = iso(y, m, 1 - lead + i);
    const x = parseDate(date);
    return { date, day: x.getUTCDate(), inMonth: x.getUTCMonth() === m };
  });
});

function setView(d) {
  const x = parseDate(d);
  view.value = { y: x.getUTCFullYear(), m: x.getUTCMonth() };
}
function show() {
  setView(props.modelValue);
  focusDate.value = props.modelValue;
  open.value = true;
  nextTick(() => pop.value?.querySelector(`[data-date="${focusDate.value}"]`)?.focus());
}
function close() {
  if (!open.value) return;
  open.value = false;
  trigger.value?.focus();
}
function pick(d) {
  if (!d) return;
  emit('update:modelValue', d);
  open.value = false;
}
function shiftMonth(n) {
  const { y, m } = view.value;
  const x = new Date(Date.UTC(y, m + n, 1));
  view.value = { y: x.getUTCFullYear(), m: x.getUTCMonth() };
}

// Клавиатура: стрелки по дням и неделям, PageUp/PageDown по месяцам.
function onKey(e) {
  const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[e.key];
  let next = null;
  if (step) next = addDays(focusDate.value, step);
  else if (e.key === 'PageUp' || e.key === 'PageDown') {
    const x = parseDate(focusDate.value);
    next = iso(x.getUTCFullYear(), x.getUTCMonth() + (e.key === 'PageUp' ? -1 : 1), x.getUTCDate());
  } else return;
  e.preventDefault();
  focusDate.value = next;
  setView(next);
  nextTick(() => pop.value?.querySelector(`[data-date="${next}"]`)?.focus());
}

function onDoc(e) {
  if (open.value && !root.value?.contains(e.target)) open.value = false;
}
onMounted(() => document.addEventListener('mousedown', onDoc));
onBeforeUnmount(() => document.removeEventListener('mousedown', onDoc));
</script>
