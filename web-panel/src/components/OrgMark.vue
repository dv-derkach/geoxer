<template>
  <span class="org-mark" :style="{ width: size + 'px', height: size + 'px', borderRadius: radius + 'px', background: org.color?.bg, color: org.color?.fg, fontSize: font + 'px', opacity: dim ? 0.6 : 1 }">
    <img v-if="org.logo" :src="org.logo" alt="" />
    <template v-else>{{ org.initials }}</template>
  </span>
</template>

<script setup>
import { computed } from 'vue';
const props = defineProps({ org: { type: Object, required: true }, size: { type: Number, default: 44 }, dim: Boolean });
const radius = computed(() => Math.round(props.size * 0.27));
const font = computed(() => Math.round(props.size * 0.36));
</script>
