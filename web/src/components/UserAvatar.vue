<template>
  <span class="avatar" :class="{ 'border-2 border-dashed border-line-2': dashed }" :style="style" :aria-hidden="!label || undefined" :aria-label="label || undefined">
    <img v-if="photo" :src="photo" alt="" />
    <template v-else>{{ initials }}</template>
  </span>
</template>

<script setup>
import { computed } from 'vue';
const props = defineProps({
  initials: String,
  photo: String,
  size: { type: Number, default: 36 },
  bg: { type: String, default: '#1D4ED8' },
  fg: { type: String, default: '#FFFFFF' },
  dashed: Boolean,
  label: String
});
const style = computed(() => ({
  width: props.size + 'px',
  height: props.size + 'px',
  fontSize: Math.max(11, Math.round(props.size * 0.36)) + 'px',
  background: props.dashed ? 'transparent' : props.bg,
  color: props.dashed ? '#475569' : props.fg
}));
</script>
