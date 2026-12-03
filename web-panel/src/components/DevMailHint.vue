<template>
  <p v-if="devMailbox" class="note info text-left">
    Учебный сервер не отправляет настоящие письма. Откройте <RouterLink to="/dev/mail" target="_blank">почтовый ящик сервера</RouterLink>, там будет ссылка.
  </p>
</template>

<script setup>
import { computed } from 'vue';
import { useSession } from '../stores/session.js';
const session = useSession();
// Демо-режим сервера без SMTP письма не отправляет, а складывает в ящик.
const devMailbox = computed(() => session.server?.devMailbox === true);
</script>
