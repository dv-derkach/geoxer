<template>
  <AuthShell>
    <div class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-soft"><MapPin :size="30" color="#475569" /></div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Страница не найдена</h1>
      <p class="m-0 leading-normal text-muted">Проверьте адрес или вернитесь на главную.</p>
      <RouterLink to="/" class="btn btn-primary btn-lg btn-block">На главную</RouterLink>
    </div>
  </AuthShell>
</template>

<script setup>
import { MapPin } from 'lucide-vue-next';
import AuthShell from '../components/AuthShell.vue';
</script>
