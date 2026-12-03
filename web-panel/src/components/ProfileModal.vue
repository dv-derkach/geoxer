<template>
  <ModalDialog :title="mode === 'pass' ? 'Смена пароля' : 'Настройки профиля'" :width="520" @close="$emit('close')">
    <template v-if="mode === 'pass'" #lead>
      <button type="button" class="icon-btn -ml-2.5 size-10" aria-label="Назад к профилю" @click="mode = 'view'"><ArrowLeft :size="20" /></button>
    </template>

    <form v-if="mode === 'view'" id="prof-form" class="modal-body gap-[18px] pt-1" @submit.prevent="save">
      <div class="flex items-center gap-[18px]">
        <UserAvatar :initials="initials" :photo="photo" :size="88" />
        <div class="flex flex-col gap-2">
          <div class="flex flex-wrap gap-2">
            <label class="btn"><Upload :size="16" />{{ photo ? 'Заменить фото' : 'Загрузить фото' }}<input type="file" accept="image/png,image/jpeg" class="sr-only" @change="pick" /></label>
            <button v-if="photo" type="button" class="btn border-0 bg-danger-soft text-danger hover:bg-danger-100 hover:text-danger" @click="photo = null; photoChanged = true">Удалить</button>
          </div>
          <span class="hint" :class="{ ok: photoChanged && photo, err: photoErr }">{{ photoErr || (photoChanged && photo ? 'Фото загружено. Нажмите «Сохранить».' : 'JPG или PNG до 5 МБ. Без фото видны инициалы.') }}</span>
        </div>
      </div>
      <div class="field">
        <label for="prof-name">Имя и фамилия</label>
        <input id="prof-name" v-model="name" class="input" :class="{ invalid: nameErr }" autocomplete="name" />
        <span v-if="nameErr" class="hint err">{{ nameErr }}</span>
      </div>
      <div class="field">
        <span class="field-label">Email для входа</span>
        <span class="flex h-11 items-center rounded-[10px] bg-soft px-3 text-[15px] text-ink-2">{{ session.user.email }}</span>
      </div>
      <div class="flex items-center gap-3 border-t border-line pt-4">
        <span class="flex flex-1 flex-col gap-0.5"><span class="font-semibold">Пароль</span><span class="hint">Изменён {{ changedLabel }}</span></span>
        <button type="button" class="btn" @click="mode = 'pass'">Сменить пароль</button>
      </div>
      <p class="hint m-0">Имя, фото и пароль общие для всех ваших организаций на этом сервере. Имя и фото видят коллеги в панели. Email изменить нельзя.</p>
      <div v-if="saved" class="alert alert-ok" role="status">Профиль сохранён</div>
      <div v-if="err" class="alert alert-error" role="alert">{{ err }}</div>
    </form>

    <form v-else id="prof-form" class="modal-body gap-4 pt-1" @submit.prevent="changePass">
      <div class="field">
        <label for="prof-cur">Текущий пароль</label>
        <input id="prof-cur" v-model="cur" class="input" :class="{ invalid: curErr }" type="password" autocomplete="current-password" :aria-invalid="!!curErr" />
        <span v-if="curErr" class="hint err">{{ curErr }}</span>
        <a href="#" class="self-start text-[13px] font-medium" @click.prevent="forgot">{{ resetSent ? 'Ссылка отправлена на почту' : 'Не помню пароль' }}</a>
      </div>
      <div class="field">
        <label for="prof-new">Новый пароль</label>
        <input id="prof-new" v-model="nw" class="input" :class="{ invalid: nwTouched && nw.length < 8 }" type="password" autocomplete="new-password" @blur="nwTouched = true" />
        <span class="hint" :class="{ ok: nw.length >= 8, err: nwTouched && nw.length < 8 }">Не короче 8 символов.</span>
      </div>
      <div class="field">
        <label for="prof-rep">Повторите новый пароль</label>
        <input id="prof-rep" v-model="rep" class="input" :class="{ invalid: rep && rep !== nw }" type="password" autocomplete="new-password" />
        <span v-if="rep && rep !== nw" class="hint err">Пароли не совпадают.</span>
      </div>
      <p class="note info">После смены пароля вход на других устройствах, в том числе в приложении, завершится.</p>
      <div v-if="passOk" class="alert alert-ok" role="status">Пароль изменён</div>
      <div v-if="err" class="alert alert-error" role="alert">{{ err }}</div>
    </form>

    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">{{ (mode === 'view' && saved && !dirty) || passOk ? 'Закрыть' : 'Отмена' }}</button>
        <BusyButton form="prof-form" size="btn-md" :busy="busy" :disabled="mode === 'view' ? !dirty : (!cur || nw.length < 8 || nw !== rep)">
          {{ mode === 'pass' ? 'Сменить пароль' : 'Сохранить' }}
        </BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, ref } from 'vue';
import { ArrowLeft, Upload } from 'lucide-vue-next';
import ModalDialog from './ModalDialog.vue';
import UserAvatar from './UserAvatar.vue';
import BusyButton from './BusyButton.vue';
import { useSession } from '../stores/session.js';
import { api } from '../api/index.js';
import { dateTimeLabel, fileToDataUrl } from '../lib/format.js';

defineEmits(['close']);
const session = useSession();
const mode = ref('view');
const name = ref(session.user.name);
const photo = ref(session.user.photo);
const photoChanged = ref(false);
const photoErr = ref('');
const nameErr = ref('');
const err = ref('');
const busy = ref(false);
const saved = ref(false);
const cur = ref('');
const nw = ref('');
const rep = ref('');
const nwTouched = ref(false);
const curErr = ref('');
const passOk = ref(false);
const resetSent = ref(false);

const initials = computed(() => name.value.trim().split(/\s+/).slice(0, 2).map((w) => w[0] || '').join('').toUpperCase());
const dirty = computed(() => name.value.trim() !== session.user.name || photoChanged.value);
const changedLabel = computed(() => dateTimeLabel(session.user.passwordChangedAt).split(' в ')[0]);

async function pick(e) {
  const f = e.target.files?.[0];
  e.target.value = '';
  photoErr.value = '';
  if (!f) return;
  if (!/image\/(png|jpeg)/.test(f.type)) { photoErr.value = 'Нужен файл JPG или PNG.'; return; }
  if (f.size > 5 * 1024 * 1024) { photoErr.value = 'Файл больше 5 МБ.'; return; }
  photo.value = await fileToDataUrl(f);
  photoChanged.value = true;
  saved.value = false;
}

async function save() {
  busy.value = true;
  err.value = nameErr.value = '';
  try {
    const body = { name: name.value.trim() };
    if (photoChanged.value) body.photo = photo.value;
    session.user = await api.me.update(body);
    photoChanged.value = false;
    saved.value = true;
  } catch (e) {
    if (e.field === 'name') nameErr.value = e.message;
    else if (e.field === 'photo') photoErr.value = e.message;
    else err.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}

async function changePass() {
  busy.value = true;
  err.value = curErr.value = '';
  try {
    session.user = await api.me.changePassword(cur.value, nw.value);
    passOk.value = true;
    cur.value = nw.value = rep.value = '';
  } catch (e) {
    if (e.code === 'wrong_password') curErr.value = 'Неверный текущий пароль.';
    else err.value = e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message;
  } finally {
    busy.value = false;
  }
}

async function forgot() {
  if (resetSent.value) return;
  try { await api.auth.requestReset(session.user.email); resetSent.value = true; } catch (e) { err.value = e.message; }
}
</script>
