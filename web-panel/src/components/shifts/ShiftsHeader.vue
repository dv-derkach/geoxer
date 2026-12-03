<template>
  <header class="page-head">
    <div class="flex flex-col gap-0.5">
      <h1 class="page-title">Смены</h1>
      <span class="text-muted">{{ sub }}</span>
    </div>
    <div role="tablist" aria-label="Вид" class="seg">
      <RouterLink :to="{ name: 'shifts', params: { orgId }, query }" role="tab" :aria-selected="view === 'list'" class="inline-flex h-8 items-center rounded-lg px-3.5 font-semibold no-underline" :class="view === 'list' ? 'bg-white text-ink shadow-seg' : 'text-ink-2'">Список</RouterLink>
      <RouterLink :to="{ name: 'shifts-board', params: { orgId }, query }" role="tab" :aria-selected="view === 'board'" class="inline-flex h-8 items-center rounded-lg px-3.5 font-semibold no-underline" :class="view === 'board' ? 'bg-white text-ink shadow-seg' : 'text-ink-2'">Распределение</RouterLink>
    </div>
    <div class="ml-auto flex flex-wrap items-center gap-2.5">
      <DayNav :model-value="date" :today="today" @update:model-value="(v) => $emit('update:date', v)" />
      <button v-if="canCreate" type="button" class="btn btn-primary" :disabled="past" :title="past ? 'Смену на прошедший день создать нельзя' : ''" @click="modals.open('newShift', '1', date !== today ? { shiftDate: date } : {})"><Plus :size="18" />Новая смена</button>
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { Plus } from 'lucide-vue-next';
import DayNav from '../DayNav.vue';
import { useModals } from '../../lib/modals.js';

const props = defineProps({ view: String, date: String, today: String, sub: String, canCreate: Boolean });
defineEmits(['update:date']);
const route = useRoute();
const modals = useModals();
const orgId = computed(() => route.params.orgId);
const query = computed(() => (props.date && props.date !== props.today ? { date: props.date } : {}));
const past = computed(() => !!props.today && props.date < props.today);
</script>
