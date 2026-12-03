<template>
  <AuthShell :width="460">
    <div v-if="state === 'loading'" class="flex flex-col items-center gap-3.5 py-2 text-center"><LoaderCircle :size="32" class="animate-spin" color="#1D4ED8" /><span class="text-muted">Открываем приглашение…</span></div>

    <template v-else-if="state === 'form' || state === 'done'">
      <div class="flex items-center gap-3 rounded-[14px] bg-soft p-3">
        <OrgMark :org="inv.org" />
        <div class="flex flex-col gap-0.5 min-w-0">
          <span class="font-semibold">{{ inv.org.name }}</span>
          <span class="hint">Приглашает {{ inv.inviter }} · роль «{{ ROLE_LABEL[role] }}»</span>
        </div>
      </div>

      <form v-if="state === 'form'" class="flex flex-col gap-4" novalidate @submit.prevent="submit">
        <div class="flex flex-col gap-1.5">
          <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">{{ inv.accountExists ? 'Присоединиться к организации' : 'Создайте учётную запись' }}</h1>
          <p class="m-0 leading-normal text-muted">{{ inv.accountExists
            ? 'У вас уже есть учётная запись на этом сервере. Регистрироваться заново не нужно: имя, фото и пароль остаются прежними.'
            : 'Учётная запись одна для всех организаций на этом сервере. Имя, фото и пароль потом можно поменять в профиле.' }}</p>
        </div>
        <div class="field">
          <label for="wj-email">Email</label>
          <input id="wj-email" :value="inv.email" class="input lg" disabled />
          <span class="hint flex items-center gap-1.5"><Lock :size="14" />Из приглашения, изменить нельзя. Это ваш логин.</span>
        </div>
        <template v-if="!inv.accountExists">
          <div class="field">
            <label for="wj-name">Ваше имя</label>
            <input id="wj-name" v-model="name" class="input lg" :class="{ invalid: errors.name }" autocomplete="name" :disabled="busy" />
            <span class="hint" :class="{ err: errors.name }">{{ errors.name || 'Его увидят операторы на карте и в списке сотрудников.' }}</span>
          </div>
          <div class="field">
            <label for="wj-pw">Придумайте пароль</label>
            <input id="wj-pw" v-model="password" class="input lg" :class="{ invalid: pwTouched && !pwOk }" type="password" autocomplete="new-password" :aria-invalid="pwTouched && !pwOk" :disabled="busy" @blur="pwTouched = true" />
            <span class="hint" :class="pwOk ? 'ok' : pwTouched ? 'err' : ''">Не короче 8 символов</span>
          </div>
        </template>
        <div v-else-if="inv.memberships.length" class="alert alert-neutral gap-2">
          <span>С этой учётной записью вы уже состоите в:</span>
          <span class="flex justify-between gap-3" v-for="m in inv.memberships" :key="m.name">
            <b class="text-ink font-semibold">{{ m.name }}</b><span>{{ ROLE_LABEL[m.role] }}</span>
          </span>
        </div>
        <div v-if="msg" role="alert" class="alert" :class="'alert-' + msg.tone"><b>{{ msg.title }}</b><span>{{ msg.text }}</span></div>
        <BusyButton :busy="busy" busy-label="Присоединяем…" :disabled="!inv.accountExists && (!pwOk || name.trim().length < 2)">
          {{ inv.accountExists ? 'Присоединиться' : 'Создать и присоединиться' }}
        </BusyButton>
        <div class="flex flex-col gap-2.5 p-3.5 rounded-xl bg-soft-2 border border-line" v-if="!inv.accountExists && role === 'employee'">
          <span class="text-sm text-ink-2 leading-[1.45]">Открыли письмо на телефоне? Зарегистрируйтесь сразу в приложении Geoxer, сервер и приглашение подставятся сами.</span>
          <a :href="appLink" class="btn btn-md">Продолжить в приложении</a>
        </div>
      </form>

      <div v-else class="flex flex-col gap-4">
        <div class="flex flex-col items-center gap-3.5 py-2 text-center p-0 gap-3">
          <div class="flex size-16 items-center justify-center rounded-full bg-ok-soft"><Check :size="30" color="#15803D" stroke-width="2.6" /></div>
          <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Вы в «{{ inv.org.name }}»</h1>
          <p class="m-0 leading-normal text-muted">{{ panel
            ? `Ваша роль «${ROLE_LABEL[role]}». Панель откроется сразу, в меню появится переключатель между вашими организациями.`
            : 'Ваша роль «Сотрудник»: заказы и маршрут будут в мобильном приложении Geoxer.' }}</p>
        </div>
        <template v-if="!panel">
          <ol class="m-0 py-3.5 pr-4 pl-8.5 rounded-xl bg-soft flex flex-col gap-2 leading-[1.45] text-ink-2">
            <li>Установите приложение Geoxer на телефон.</li>
            <li>Нажмите «Открыть в приложении», сервер подставится сам. Или введите адрес вручную: <b class="text-ink font-semibold">{{ inv.server }}</b></li>
            <li>Войдите с email <b class="text-ink font-semibold">{{ inv.email }}</b> и паролем, который только что придумали.</li>
          </ol>
          <div class="flex gap-2.5 flex-wrap">
            <a href="https://apps.apple.com/" target="_blank" rel="noopener" class="btn btn-md flex-[1_1_140px]">App Store</a>
            <a href="https://play.google.com/store" target="_blank" rel="noopener" class="btn btn-md flex-[1_1_140px]">Google Play</a>
          </div>
          <a :href="appLink" class="btn btn-primary btn-lg">Открыть в приложении</a>
          <p class="hint m-0">Если приложение только что установили, откройте эту страницу ещё раз и нажмите кнопку снова.</p>
        </template>
        <RouterLink v-else :to="{ name: 'map', params: { orgId: inv.org.id } }" class="btn btn-primary btn-lg">Открыть панель</RouterLink>
      </div>
    </template>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-warn-soft"><Clock :size="30" color="#C2410C" /></div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">{{ bad.title }}</h1>
      <p class="m-0 leading-normal text-muted">{{ bad.text }}</p>
      <RouterLink to="/login" class="btn btn-lg btn-block">Войти</RouterLink>
    </div>
  </AuthShell>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { useRoute } from 'vue-router';
import { Check, Clock, LoaderCircle, Lock } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import BusyButton from '../../components/BusyButton.vue';
import OrgMark from '../../components/OrgMark.vue';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';
import { ROLE_LABEL } from '../../lib/format.js';

const route = useRoute();
const session = useSession();
const state = ref('loading');
const inv = ref(null);
const bad = ref(null);
const name = ref('');
const password = ref('');
const pwTouched = ref(false);
const busy = ref(false);
const msg = ref(null);
const errors = ref({});
const role = ref('employee');
const panel = ref(false);
const pwOk = computed(() => password.value.length >= 8);
// Ссылка задаёт приложению только сервер и организацию — логин и пароль сотрудник вводит сам.
// Диплинк в мобильное приложение: адрес сервера и (пока приглашение не принято)
// его токен — приложение откроет регистрацию с заблокированным email.
const appLink = computed(() => {
  if (!inv.value) return '#';
  const server = encodeURIComponent(inv.value.serverUrl || inv.value.server);
  return state.value === 'done' ? `geoxer://connect?server=${server}` : `geoxer://join?server=${server}&token=${encodeURIComponent(route.params.token)}`;
});

const BAD = {
  invite_expired: { title: 'Приглашение устарело', text: 'Приглашение действует 7 дней. Попросите того, кто вас пригласил, отправить его ещё раз.' },
  invite_revoked: { title: 'Приглашение больше не действует', text: 'Его уже приняли или отозвали. Если вы уже присоединились к организации, просто войдите.' },
  invite_invalid: { title: 'Приглашение не найдено', text: 'Похоже, ссылку скопировали не полностью. Откройте письмо ещё раз.' }
};

onMounted(async () => {
  try {
    inv.value = await api.invitations.get(route.params.token);
    role.value = inv.value.role;
    state.value = 'form';
  } catch (e) {
    bad.value = BAD[e.code] || { title: 'Не удалось открыть приглашение', text: e.message };
    state.value = 'bad';
  }
});

async function submit() {
  pwTouched.value = true;
  busy.value = true;
  msg.value = null;
  errors.value = {};
  try {
    const r = await api.invitations.accept(route.params.token, inv.value.accountExists ? {} : { name: name.value.trim(), password: password.value });
    panel.value = r.panelAccess;
    if (r.panelAccess) await session.load(true);
    state.value = 'done';
  } catch (e) {
    if (BAD[e.code]) { bad.value = BAD[e.code]; state.value = 'bad'; }
    else if (e.field) errors.value = { [e.field]: e.message };
    else msg.value = e.isNetwork ? { tone: 'neutral', title: 'Сервер не отвечает', text: 'Проверьте интернет и нажмите ещё раз.' } : { tone: 'error', title: 'Не получилось', text: e.message };
  } finally {
    busy.value = false;
  }
}
</script>
