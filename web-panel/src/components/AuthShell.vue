<template>
  <div class="flex min-h-screen flex-col items-center gap-10 bg-bg px-4 pt-6 pb-12 text-[15px]">
    <header class="flex w-full max-w-[1120px] items-center gap-2.5">
      <RouterLink to="/" class="text-ink no-underline" aria-label="Geoxer — на главную"><GxLogo /></RouterLink>
      <span class="ml-auto text-sm text-muted">{{ host }}</span>
    </header>
    <main class="card mt-6 flex w-full flex-col gap-[18px] rounded-[20px] px-[18px] py-6 shadow-card sm:p-8" :style="{ maxWidth: width + 'px' }">
      <slot />
    </main>
    <div v-if="$slots.after" class="text-center leading-normal text-muted"><slot name="after" /></div>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue';
import GxLogo from './GxLogo.vue';
import { useSession } from '../stores/session.js';

defineProps({ width: { type: Number, default: 440 } });
const session = useSession();
onMounted(() => session.loadServer());
const host = computed(() => session.server?.host || location.host);
</script>
