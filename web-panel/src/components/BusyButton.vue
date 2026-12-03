<template>
  <button :type="type" class="btn" :class="[variant, size, { busy }]" :disabled="busy || disabled" :aria-disabled="disabled || undefined">
    <LoaderCircle v-if="busy" :size="18" class="animate-spin" aria-hidden="true" />
    <slot v-if="!busy || !busyLabel" /><template v-else>{{ busyLabel }}</template>
  </button>
</template>

<script setup>
import { LoaderCircle } from 'lucide-vue-next';
defineProps({
  busy: Boolean,
  disabled: Boolean,
  busyLabel: String,
  type: { type: String, default: 'submit' },
  variant: { type: String, default: 'btn-primary' },
  size: { type: String, default: 'btn-lg' }
});
</script>
