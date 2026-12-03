<template>
  <AuthShell>
    <form v-if="!sent" class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Регистрация организации</h1>
        <p class="m-0 leading-normal text-muted">Вы станете владельцем организации на этом сервере. Подойдёт и email, с которым вы уже состоите в другой организации.</p>
      </div>
      <div class="field">
        <label for="wr-org">Полное название организации</label>
        <input id="wr-org" v-model="orgName" class="input lg" :class="{ invalid: nameState === 'taken' }" type="text" autocomplete="organization" :disabled="busy" @input="checkName" />
        <span v-if="nameState === 'taken'" class="hint err">Название уже занято на этом сервере. Добавьте город или вид деятельности, например «{{ orgName.trim() }} Мурманск».</span>
        <span v-else-if="nameState === 'free'" class="hint ok">Название свободно</span>
        <span v-else-if="nameState === 'checking'" class="hint">Проверяем название…</span>
      </div>
      <div class="field">
        <label for="wr-email">Email</label>
        <input id="wr-email" v-model.trim="email" class="input lg" :class="{ invalid: emailErr }" type="email" autocomplete="email" :disabled="busy" />
        <span class="hint" :class="{ err: emailErr }">{{ emailErr || 'Пришлём на него письмо для подтверждения.' }}</span>
      </div>
      <div v-if="msg" role="alert" class="alert" :class="'alert-' + msg.tone"><b>{{ msg.title }}</b><span>{{ msg.text }}</span></div>
      <BusyButton :busy="busy" busy-label="Отправляем письмо…" :disabled="!orgName.trim() || !email || nameState === 'taken'">Продолжить</BusyButton>
      <p class="hint m-0">Название видят приглашённые сотрудники и вы сами при выборе организации. Его можно будет изменить в настройках.</p>
    </form>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-primary-100"><Mail :size="30" color="#1D4ED8" /></div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Проверьте почту</h1>
      <p class="m-0 leading-normal text-muted">Мы отправили письмо на <b class="text-ink font-semibold">{{ email }}</b>. Перейдите по ссылке из письма, чтобы подтвердить создание «{{ orgName.trim() }}». Ссылка действует 24 часа.</p>
      <p class="hint m-0">Пока вы не подтвердите, организация не создана и название не закреплено за вами.</p>
      <button type="button" class="btn btn-md" :disabled="resendLeft > 0 || busy" @click="submit">
        {{ resendLeft > 0 ? `Отправить ещё раз через 0:${String(resendLeft).padStart(2, '0')}` : 'Отправить ещё раз' }}
      </button>
      <a class="font-semibold" href="#" @click.prevent="sent = false">Изменить название или email</a>
      <DevMailHint />
    </div>

    <template v-if="!sent" #after>Уже есть учётная запись? <RouterLink class="font-semibold" to="/login">Войти</RouterLink></template>
  </AuthShell>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue';
import { Mail } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import BusyButton from '../../components/BusyButton.vue';
import DevMailHint from '../../components/DevMailHint.vue';
import { api } from '../../api/index.js';

const orgName = ref('');
const email = ref('');
const busy = ref(false);
const sent = ref(false);
const msg = ref(null);
const emailErr = ref('');
const nameState = ref(null); // checking | free | taken
const resendUntil = ref(0);
const tick = ref(Date.now());
const timer = setInterval(() => (tick.value = Date.now()), 500);
onBeforeUnmount(() => clearInterval(timer));
const resendLeft = computed(() => Math.max(0, Math.ceil((resendUntil.value - tick.value) / 1000)));

let t = null;
let ctrl = null;
function checkName() {
  clearTimeout(t);
  ctrl?.abort();
  const name = orgName.value.trim();
  if (name.length < 2) { nameState.value = null; return; }
  nameState.value = 'checking';
  t = setTimeout(async () => {
    ctrl = new AbortController();
    try {
      const r = await api.registrations.checkName(name, ctrl.signal);
      if (r.name === orgName.value.trim()) nameState.value = r.available ? 'free' : 'taken';
    } catch (e) {
      if (e.name !== 'AbortError') nameState.value = null;
    }
  }, 350);
}

async function submit() {
  busy.value = true;
  msg.value = null;
  emailErr.value = '';
  try {
    const r = await api.registrations.create(orgName.value.trim(), email.value);
    resendUntil.value = Date.now() + r.resendAfterSec * 1000;
    sent.value = true;
  } catch (e) {
    if (e.code === 'name_taken') { nameState.value = 'taken'; sent.value = false; }
    else if (e.field === 'email') emailErr.value = e.message;
    else if (e.isNetwork) msg.value = { tone: 'neutral', title: 'Сервер не отвечает', text: 'Проверьте интернет и нажмите «Продолжить» ещё раз.' };
    else msg.value = { tone: 'error', title: 'Не получилось', text: e.message };
  } finally {
    busy.value = false;
  }
}
</script>
