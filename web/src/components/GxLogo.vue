<template>
  <span class="inline-flex items-center gap-2.5">
    <span class="flex flex-none items-center justify-center bg-brand" :style="{ width: size + 'px', height: size + 'px', borderRadius: Math.round(size * 0.29) + 'px' }">
      <svg :width="size * 0.59" :height="size * 0.59" viewBox="0 0 24 24" fill="none" stroke="#FFFFFF" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="6" cy="18" r="2.5" /><circle cx="18" cy="6" r="2.5" /><path d="M8.5 18H15a3 3 0 0 0 0-6H9a3 3 0 0 1 0-6h6.5" /></svg>
    </span>
    <span class="font-head font-extrabold" :class="light ? 'text-white' : 'text-ink'" :style="{ fontSize: size * 0.59 + 'px' }">Geoxer</span>
  </span>
</template>

<script setup>
defineProps({ size: { type: Number, default: 34 }, light: Boolean });
</script>
