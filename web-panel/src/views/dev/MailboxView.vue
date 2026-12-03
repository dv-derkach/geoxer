<template>
  <div class="flex min-h-screen flex-col items-center gap-4 bg-line px-4 py-6">
    <header class="flex w-full max-w-[760px] flex-wrap items-center gap-3">
      <GxLogo />
      <span class="text-muted">Почтовый ящик учебного сервера — письма, которые отправил бы настоящий сервер</span>
      <button type="button" class="btn btn-sm ml-auto" @click="load"><RefreshCw :size="16" />Обновить</button>
    </header>
    <p v-if="error" class="alert alert-neutral max-w-150">{{ error }}</p>
    <p v-else-if="!items.length" class="text-muted">Писем пока нет.</p>
    <div class="flex w-full max-w-[760px] flex-col gap-4">
      <article v-for="m in items" :key="m.id" class="overflow-hidden rounded-xl border border-line-2 bg-white">
        <div class="flex flex-col gap-1 border-b border-line px-[18px] py-3 text-sm text-ink-2">
          <span><b>Кому:</b> {{ m.to }}</span>
          <span><b>Тема:</b> {{ m.subject }}</span>
          <span class="text-muted">{{ new Date(m.createdAt).toLocaleString('ru-RU', { timeZone: 'Asia/Yekaterinburg' }) }} по Оренбургу (виртуальное время)</span>
        </div>
        <div class="flex flex-col gap-3.5 px-[18px] py-[22px] leading-[1.55] [&_h2]:font-head [&_h2]:text-[22px] [&_h2]:font-extrabold">
          <h2>{{ title(m) }}</h2>
          <p class="m-0">{{ lead(m) }}</p>
          <RouterLink :to="m.link" class="btn btn-primary btn-md self-start">{{ button(m) }}</RouterLink>
          <code class="text-muted text-xs break-all">{{ origin + m.link }}</code>
        </div>
      </article>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue';
import { RefreshCw } from 'lucide-vue-next';
import GxLogo from '../../components/GxLogo.vue';
import { api } from '../../api/index.js';
import { ROLE_LABEL } from '../../lib/format.js';

const items = ref([]);
const error = ref('');
const origin = location.origin;

async function load() {
  error.value = '';
  try {
    items.value = (await api.dev.mailbox()).items;
  } catch (e) {
    error.value = e.status === 404 ? 'Этот сервер отправляет письма на настоящую почту.' : e.message;
  }
}
onMounted(load);

const title = (m) => ({
  invite: `Вас пригласили в «${m.data?.orgName}»`,
  invite_existing: `Вас пригласили в «${m.data?.orgName}»`,
  register: 'Подтвердите регистрацию и создание организации',
  register_existing: 'Подтвердите создание организации',
  reset: 'Сброс пароля'
}[m.kind] || m.subject);
const lead = (m) => ({
  invite: `${m.data?.inviter} приглашает вас в организацию «${m.data?.orgName}» в Geoxer, роль «${ROLE_LABEL[m.data?.role]}». По ссылке вы укажете имя и придумаете пароль, email из этого письма станет логином.`,
  invite_existing: `${m.data?.inviter} приглашает вас в организацию «${m.data?.orgName}». Учётная запись на этом сервере у вас уже есть, регистрироваться заново не нужно.`,
  register: 'С вашего email запросили регистрацию в Geoxer и создание новой организации. После перехода по ссылке вы укажете имя и придумаете пароль. Ссылка действует 24 часа.',
  register_existing: 'С вашего email запросили создание новой организации в Geoxer. Учётная запись у вас уже есть, новая организация добавится к ней.',
  reset: m.data?.by ? `${m.data.by} отправил(а) вам ссылку для сброса пароля. Она действует 1 час.` : 'Вы запросили сброс пароля. Ссылка действует 1 час.'
}[m.kind] || '');
const button = (m) => ({ invite: 'Принять приглашение', invite_existing: 'Присоединиться', register: 'Подтвердить и продолжить', register_existing: 'Подтвердить создание', reset: 'Задать новый пароль' }[m.kind] || 'Открыть');
</script>
