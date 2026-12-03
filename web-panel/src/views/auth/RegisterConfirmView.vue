<template>
  <AuthShell>
    <div v-if="state === 'loading'" class="flex flex-col items-center gap-3.5 py-2 text-center"><LoaderCircle :size="32" class="animate-spin" color="#1D4ED8" /><span class="text-muted">Проверяем ссылку…</span></div>

    <form v-else-if="state === 'form'" class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <div class="flex items-center gap-3 rounded-[14px] bg-soft p-3">
        <OrgMark :org="{ initials: initialsOf(info.orgName), color: { bg: '#DBEAFE', fg: '#1E40AF' } }" />
        <div class="flex flex-col gap-0.5 min-w-0">
          <span class="font-semibold">{{ info.orgName }}</span>
          <span class="hint">Новая организация · вы владелец</span>
        </div>
      </div>
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">{{ info.accountExists ? 'Подтвердите создание организации' : 'Завершите регистрацию' }}</h1>
        <p class="m-0 leading-normal text-muted">{{ info.accountExists
          ? 'У вас уже есть учётная запись на этом сервере. Новая организация добавится к ней: имя, фото и пароль остаются прежними, переключаться между организациями можно в меню.'
          : 'Этот email новый для сервера. Укажите имя и придумайте пароль: создадим вашу учётную запись и организацию одновременно. Email будет логином.' }}</p>
      </div>
      <div class="field">
        <label for="wr-cemail">Email</label>
        <input id="wr-cemail" :value="info.email" class="input lg" disabled />
        <span class="hint ok flex items-center gap-1.5"><Check :size="14" stroke-width="2.6" />Подтверждён</span>
      </div>
      <template v-if="!info.accountExists">
        <div class="field">
          <label for="wr-name">Ваше имя</label>
          <input id="wr-name" v-model="name" class="input lg" :class="{ invalid: errors.name }" autocomplete="name" :disabled="busy" />
          <span v-if="errors.name" class="hint err">{{ errors.name }}</span>
        </div>
        <div class="field">
          <label for="wr-pw">Придумайте пароль</label>
          <input id="wr-pw" v-model="password" class="input lg" :class="{ invalid: pwTouched && !pwOk }" type="password" autocomplete="new-password" :disabled="busy" @blur="pwTouched = true" />
          <span class="hint" :class="pwOk ? 'ok' : pwTouched ? 'err' : ''">Не короче 8 символов</span>
        </div>
      </template>
      <div v-else class="alert alert-neutral gap-2">
        <span>С этим email вы уже состоите в:</span>
        <span class="flex justify-between gap-3" v-for="m in info.memberships" :key="m.name">
          <b class="text-ink font-semibold">{{ m.name }}</b><span>{{ ROLE_LABEL[m.role] }}</span>
        </span>
      </div>
      <div v-if="msg" role="alert" class="alert" :class="'alert-' + msg.tone"><b>{{ msg.title }}</b><span>{{ msg.text }}</span></div>
      <BusyButton :busy="busy" busy-label="Создаём организацию…" :disabled="!info.accountExists && (!pwOk || name.trim().length < 2)">Создать организацию</BusyButton>
    </form>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-warn-soft"><Clock :size="30" color="#C2410C" /></div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">{{ bad.title }}</h1>
      <p class="m-0 leading-normal text-muted">{{ bad.text }}</p>
      <RouterLink to="/register" class="btn btn-primary btn-lg btn-block">Зарегистрировать заново</RouterLink>
    </div>
  </AuthShell>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Check, Clock, LoaderCircle } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import BusyButton from '../../components/BusyButton.vue';
import OrgMark from '../../components/OrgMark.vue';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';
import { ROLE_LABEL } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const state = ref('loading');
const info = ref(null);
const bad = ref(null);
const name = ref('');
const password = ref('');
const pwTouched = ref(false);
const busy = ref(false);
const msg = ref(null);
const errors = ref({});
const pwOk = computed(() => password.value.length >= 8);
const initialsOf = (n) => n.split(/\s+/).slice(0, 2).map((w) => w[0]).join('').toUpperCase();

const BAD = {
  link_expired: { title: 'Ссылка устарела', text: 'Ссылка из письма действует 24 часа. Организация не создана, отправьте заявку ещё раз.' },
  link_used: { title: 'Ссылка уже использована', text: 'Организация по этой ссылке уже создана. Войдите, чтобы открыть её.' },
  link_invalid: { title: 'Ссылка не работает', text: 'Похоже, ссылку скопировали не полностью. Откройте последнее письмо или отправьте заявку ещё раз.' },
  name_taken: { title: 'Название уже занято', text: 'Пока вы подтверждали, это название занял кто-то другой. Отправьте заявку с другим названием.' }
};

onMounted(async () => {
  try {
    info.value = await api.registrations.get(route.params.token);
    state.value = 'form';
  } catch (e) {
    bad.value = BAD[e.code] || { title: 'Не удалось открыть ссылку', text: e.message };
    state.value = 'bad';
  }
});

async function submit() {
  pwTouched.value = true;
  busy.value = true;
  msg.value = null;
  errors.value = {};
  try {
    const r = await api.registrations.confirm(route.params.token, info.value.accountExists ? {} : { name: name.value.trim(), password: password.value });
    await session.load(true);
    router.replace({ name: 'map', params: { orgId: r.org.id } });
  } catch (e) {
    if (BAD[e.code]) { bad.value = BAD[e.code]; state.value = 'bad'; }
    else if (e.field) errors.value = { [e.field]: e.message };
    else msg.value = e.isNetwork ? { tone: 'neutral', title: 'Сервер не отвечает', text: 'Проверьте интернет и нажмите ещё раз.' } : { tone: 'error', title: 'Не получилось', text: e.message };
  } finally {
    busy.value = false;
  }
}
</script>
