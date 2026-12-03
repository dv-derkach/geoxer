<template>
  <label
    class="flex h-10 min-w-[220px] items-center gap-2 rounded-[10px] border bg-white text-muted focus-within:border-2 focus-within:border-primary focus-within:px-[11px]"
    :class="modelValue ? 'border-2 border-primary px-[11px]' : 'border-line-2 px-3'"
    :style="{ flex, width }"
  >
    <Search :size="18" aria-hidden="true" />
    <span class="sr-only">{{ label || placeholder }}</span>
    <input
      type="search"
      class="min-w-0 flex-1 border-0 bg-transparent text-ink outline-none [&::-webkit-search-cancel-button]:hidden"
      :placeholder="placeholder"
      :value="modelValue"
      @input="$emit('update:modelValue', $event.target.value)"
    />
    <button v-if="modelValue" type="button" class="flex rounded-md border-0 bg-transparent p-0.5 text-muted hover:bg-soft" aria-label="Очистить поиск" @click="$emit('update:modelValue', '')"><X :size="16" /></button>
  </label>
</template>

<script setup>
import { Search, X } from 'lucide-vue-next';
defineProps({ modelValue: String, placeholder: String, label: String, flex: { type: String, default: '0 1 360px' }, width: String });
defineEmits(['update:modelValue']);
</script>
