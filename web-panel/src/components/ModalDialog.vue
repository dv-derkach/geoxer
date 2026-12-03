<template>
  <Teleport to="body">
    <div class="backdrop" @mousedown.self="closeOnBackdrop && $emit('close')">
      <section
        ref="box"
        class="modal"
        role="dialog"
        aria-modal="true"
        :aria-labelledby="titleId"
        :style="{ maxWidth: width + 'px' }"
        tabindex="-1"
        @keydown.esc.stop="$emit('close')"
      >
        <header v-if="title || $slots.head" class="modal-head">
          <slot name="lead" />
          <div class="flex min-w-0 flex-1 flex-col gap-1">
            <div class="flex flex-wrap items-center gap-2.5">
              <h2 :id="titleId">{{ title }}</h2>
              <slot name="badge" />
            </div>
            <span v-if="subtitle" class="text-muted">{{ subtitle }}</span>
            <slot name="head" />
          </div>
          <button type="button" class="icon-btn square" aria-label="Закрыть" @click="$emit('close')"><X :size="20" /></button>
        </header>
        <slot />
        <footer v-if="$slots.foot" class="modal-foot"><slot name="foot" /></footer>
      </section>
    </div>
  </Teleport>
</template>

<script setup>
import { onMounted, onBeforeUnmount, ref } from 'vue';
import { X } from 'lucide-vue-next';

defineProps({
  title: String,
  subtitle: String,
  width: { type: Number, default: 560 },
  closeOnBackdrop: { type: Boolean, default: true }
});
defineEmits(['close']);
const titleId = 'dlg-' + Math.random().toString(36).slice(2, 8);
const box = ref(null);
let prevFocus = null;
onMounted(() => {
  prevFocus = document.activeElement;
  document.body.style.overflow = 'hidden';
  const first = box.value?.querySelector('input:not([type=hidden]):not([disabled]), select, textarea');
  (first || box.value)?.focus();
});
onBeforeUnmount(() => {
  document.body.style.overflow = '';
  prevFocus?.focus?.();
});
</script>
