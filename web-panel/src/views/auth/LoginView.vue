<template>
  <AuthShell>
    <form v-if="mode === 'login'" class="flex flex-col gap-[18px]" novalidate @submit.prevent="submit">
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Вход в Geoxer</h1>
        <p class="m-0 leading-normal text-muted">Одна учётная запись для всех ваших организаций на этом сервере. Организацию выберете после входа.</p>
      </div>
      <div v-if="route.query.expired" class="alert alert-neutral" role="status"><b>Сессия завершена</b><span>Войдите заново, чтобы продолжить.</span></div>
      <div class="field">
        <label for="wl-email">Email</label>
        <input id="wl-email" v-model.trim="email" class="input lg" :class="{ invalid: bad }" type="email" autocomplete="username" placeholder="name@company.ru" :disabled="busy" />
      </div>
      <div class="field">
        <span class="flex justify-between items-baseline">
          <label for="wl-pw">Пароль</label>
          <a class="font-semibold text-sm" href="#" @click.prevent="toForgot">Забыли пароль?</a>
        </span>
        <input id="wl-pw" ref="pwEl" v-model="password" class="input lg" :class="{ invalid: bad }" type="password" autocomplete="current-password" :aria-invalid="bad" :disabled="busy" />
      </div>
      <div v-if="msg" role="alert" class="alert" :class="'alert-' + msg.tone">
        <b>{{ msg.title }}</b><span>{{ msg.text }}</span>
      </div>
      <BusyButton :busy="busy" busy-label="Входим…" :disabled="lockLeft > 0 || !email || !password">
        {{ lockLeft > 0 ? `Войти через ${clock(lockLeft)}` : 'Войти' }}
      </BusyButton>
      <label class="checkbox"><input v-model="remember" type="checkbox" /> Запомнить меня в этом браузере</label>
    </form>

    <form v-else-if="mode === 'forgot'" class="flex flex-col gap-[18px]" novalidate @submit.prevent="sendReset">
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Сброс пароля</h1>
        <p class="m-0 leading-normal text-muted">Пришлём на почту ссылку. Она действует 1 час и открывает страницу, где можно задать новый пароль.</p>
      </div>
      <div class="field">
        <label for="wl-remail">Email</label>
        <input id="wl-remail" v-model.trim="email" class="input lg" :class="{ invalid: resetErr }" type="email" autocomplete="username" />
        <span v-if="resetErr" class="hint err">{{ resetErr }}</span>
      </div>
      <BusyButton :busy="busy" busy-label="Отправляем…" :disabled="!email">Отправить ссылку</BusyButton>
      <a class="self-center font-semibold" href="#" @click.prevent="mode = 'login'">Вернуться ко входу</a>
    </form>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-primary-100"><Mail :size="30" color="#1D4ED8" /></div>
      <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Проверьте почту</h1>
      <p class="m-0 leading-normal text-muted">Если учётная запись <b class="text-ink font-semibold">{{ email }}</b> есть на этом сервере, на неё придёт письмо со ссылкой. Новый пароль подойдёт для всех ваших организаций. Ссылка действует 1 час.</p>
      <button type="button" class="btn btn-md" :disabled="resendLeft > 0 || busy" @click="sendReset">
        {{ resendLeft > 0 ? `Отправить ещё раз через ${clock(resendLeft)}` : 'Отправить ещё раз' }}
      </button>
      <a class="font-semibold" href="#" @click.prevent="mode = 'login'">Вернуться ко входу</a>
      <DevMailHint />
    </div>

    <template v-if="mode === 'login'" #after>
      Нет учётной записи? Её создают по приглашению из организации.<br />
      Своя организация? <RouterLink class="font-semibold" to="/register">Зарегистрировать</RouterLink>
    </template>
  </AuthShell>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Mail } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import BusyButton from '../../components/BusyButton.vue';
import DevMailHint from '../../components/DevMailHint.vue';
import { useSession } from '../../stores/session.js';
import { homeFor } from '../../router.js';
import { api } from '../../api/index.js';
import { plural } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();

const mode = ref('login');
const email = ref('');
const password = ref('');
const remember = ref(true);
const busy = ref(false);
const msg = ref(route.query.unreachable ? { tone: 'neutral', title: 'Сервер не отвечает', text: 'Проверьте интернет и нажмите «Войти» ещё раз.' } : null);
const bad = ref(false);
const lockUntil = ref(0);
const resendUntil = ref(0);
const resetErr = ref('');
const pwEl = ref(null);
const tick = ref(Date.now());
const timer = setInterval(() => (tick.value = Date.now()), 500);
onBeforeUnmount(() => clearInterval(timer));

const lockLeft = computed(() => Math.max(0, Math.ceil((lockUntil.value - tick.value) / 1000)));
const resendLeft = computed(() => Math.max(0, Math.ceil((resendUntil.value - tick.value) / 1000)));
const clock = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

async function submit() {
  if (busy.value || lockLeft.value) return;
  busy.value = true;
  msg.value = null;
  bad.value = false;
  try {
    await session.login(email.value, password.value, remember.value);
    const next = route.query.next;
    router.replace(next && next.startsWith('/') && !next.startsWith('//') ? next : homeFor(session));
  } catch (e) {
    if (e.code === 'invalid_credentials') {
      bad.value = true;
      const left = e.details.attemptsLeft;
      msg.value = { tone: 'error', title: 'Неверный email или пароль', text: `Проверьте раскладку и Caps Lock.${left <= 3 ? ` ${left === 1 ? 'Осталась' : 'Осталось'} ${left} ${plural(left, ['попытка', 'попытки', 'попыток'])} до временной блокировки.` : ''}` };
      password.value = '';
      await nextTick();
      pwEl.value?.focus();
    } else if (e.code === 'locked') {
      lockUntil.value = Date.now() + e.details.retryAfterSec * 1000;
      password.value = '';
      msg.value = { tone: 'warn', title: 'Слишком много попыток', text: `Вход временно заблокирован на ${Math.ceil(e.details.retryAfterSec / 60)} мин. Если забыли пароль, сбросьте его по ссылке.` };
    } else if (e.isNetwork) {
      msg.value = { tone: 'neutral', title: 'Сервер не отвечает', text: 'Проверьте интернет и нажмите «Войти» ещё раз.' };
    } else {
      msg.value = { tone: 'error', title: 'Не удалось войти', text: e.message };
    }
  } finally {
    busy.value = false;
  }
}

function toForgot() {
  mode.value = 'forgot';
  resetErr.value = '';
}

async function sendReset() {
  busy.value = true;
  resetErr.value = '';
  try {
    const r = await api.auth.requestReset(email.value);
    resendUntil.value = Date.now() + r.resendAfterSec * 1000;
    mode.value = 'sent';
  } catch (e) {
    resetErr.value = e.isNetwork ? 'Сервер не отвечает. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
