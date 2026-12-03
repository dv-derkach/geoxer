<template>
  <AuthShell>
    <div v-if="state === 'loading'" class="flex flex-col items-center gap-3.5 py-2 text-center"><LoaderCircle :size="32" class="animate-spin" color="#1D4ED8" /><span class="text-muted">Проверяем ссылку…</span></div>

    <form v-else-if="state === 'form'" class="flex flex-col gap-[18px]" novalidate @submit.prevent="submit">
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Новый пароль</h1>
        <p class="m-0 leading-normal text-muted">Учётная запись <b class="text-ink font-semibold">{{ info.email }}</b> на сервере {{ info.server }}. Пароль один для всех ваших организаций.</p>
      </div>
      <div class="field">
        <label for="rs-pw">Пароль</label>
        <input id="rs-pw" v-model="pw1" class="input lg" :class="{ invalid: touched1 && !ok1 }" type="password" autocomplete="new-password" :aria-invalid="touched1 && !ok1" @blur="touched1 = true" />
        <span class="hint text-sm" :class="ok1 ? 'ok' : touched1 ? 'err' : ''">Не короче 8 символов</span>
      </div>
      <div class="field">
        <label for="rs-pw2">Повторите пароль</label>
        <input id="rs-pw2" v-model="pw2" class="input lg" :class="{ invalid: mismatch }" type="password" autocomplete="new-password" :aria-invalid="mismatch" @blur="touched2 = true" />
        <span v-if="mismatch" class="hint err text-sm">Пароли не совпадают.</span>
      </div>
      <div v-if="saveErr" role="alert" class="alert alert-neutral"><b>Не удалось сохранить</b><span>Нет связи с сервером. Проверьте интернет и нажмите ещё раз, ссылка ещё действует.</span></div>
      <BusyButton :busy="busy" busy-label="Сохраняем…" :disabled="!ok1 || pw1 !== pw2">Сохранить пароль</BusyButton>
      <p class="hint m-0">После смены пароля учётная запись выйдет из системы на всех устройствах.</p>
    </form>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full" :style="{ background: result.ok ? '#DCFCE7' : '#FFEDD5' }">
        <Check v-if="result.ok" :size="30" color="#15803D" stroke-width="2.6" />
        <TriangleAlert v-else :size="30" color="#C2410C" />
      </div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">{{ result.title }}</h1>
      <p class="m-0 leading-normal text-muted">{{ result.text }}</p>
      <RouterLink v-if="result.ok" to="/login" class="btn btn-primary btn-lg btn-block">Войти</RouterLink>
    </div>
  </AuthShell>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { useRoute } from 'vue-router';
import { Check, LoaderCircle, TriangleAlert } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import BusyButton from '../../components/BusyButton.vue';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';

const route = useRoute();
const session = useSession();
const state = ref('loading');
const info = ref(null);
const result = ref(null);
const pw1 = ref('');
const pw2 = ref('');
const touched1 = ref(false);
const touched2 = ref(false);
const busy = ref(false);
const saveErr = ref(false);
const ok1 = computed(() => pw1.value.length >= 8);
const mismatch = computed(() => touched2.value && pw2.value && pw1.value !== pw2.value);

const RESULTS = {
  link_expired: { title: 'Ссылка устарела', text: 'Ссылка действует 1 час. Запросите сброс ещё раз в приложении или в веб-панели, либо попросите администратора организации прислать новую ссылку.' },
  link_used: { title: 'Ссылка уже использована', text: 'По этой ссылке пароль уже сменили. Если это были не вы, срочно сообщите администратору организации.' },
  link_invalid: { title: 'Ссылка не работает', text: 'Похоже, ссылку скопировали не полностью или её отменили: например, администратор отправил новую. Откройте последнее письмо.' },
  done: { ok: true, title: 'Пароль изменён', text: 'Теперь войдите с новым паролем в приложении Geoxer или в веб-панели компании. Эту страницу можно закрыть.' }
};

function showErr(e) {
  result.value = RESULTS[e.code] || { title: 'Ссылка не работает', text: e.message };
  state.value = 'result';
}

onMounted(async () => {
  try {
    info.value = await api.auth.checkReset(route.params.token);
    state.value = 'form';
  } catch (e) {
    showErr(e);
  }
});

async function submit() {
  touched1.value = touched2.value = true;
  if (!ok1.value || pw1.value !== pw2.value) return;
  busy.value = true;
  saveErr.value = false;
  try {
    await api.auth.confirmReset(route.params.token, pw1.value);
    session.reset();
    result.value = RESULTS.done;
    state.value = 'result';
  } catch (e) {
    if (e.isNetwork) saveErr.value = true;
    else showErr(e);
  } finally {
    busy.value = false;
  }
}
</script>
