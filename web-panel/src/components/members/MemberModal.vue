<template>
  <ModalDialog :title="invite ? 'Пригласить в организацию' : 'Настройки сотрудника'" :subtitle="invite ? 'Имя и пароль человек задаст сам по ссылке из письма.' : `Только для «${orgName}». В других организациях у него свои настройки.`" :width="560" @close="$emit('close')">
    <form id="member-form" class="modal-body gap-4" novalidate @submit.prevent="submit">
      <div class="flex gap-3 items-center p-3 rounded-xl bg-soft" v-if="!invite">
        <UserAvatar :initials="member.initials" :photo="member.photo" :size="44" bg="#DBEAFE" fg="#1E40AF" />
        <span class="flex-1 min-w-0 flex flex-col gap-0.5"><span class="font-semibold">{{ member.name }}</span><span class="hint">{{ member.email }} · имя и фото сотрудник меняет сам</span></span>
      </div>
      <div v-else class="field">
        <label for="inv-email">Email</label>
        <input id="inv-email" v-model.trim="email" class="input" :class="{ invalid: errors.email }" type="email" autocomplete="off" :aria-invalid="!!errors.email" />
        <span v-if="errors.email" class="hint err">{{ errors.email }}</span>
      </div>
      <div class="field"><label for="mm-role" class="field-label">Роль</label>
        <GxSelect id="mm-role" v-model="role" :options="roleOptions" :invalid="!!errors.role" :searchable="false" />
        <span v-if="errors.role" class="hint err">{{ errors.role }}</span>
        <span v-else-if="role !== 'employee'" class="hint">{{ ROLE_HINT[role] }}</span>
      </div>
      <div v-if="role === 'employee'" class="flex flex-col gap-4 rounded-xl border border-line p-4">
        <span class="font-bold">Работа <span class="text-muted font-normal">· для роли «Сотрудник»</span></span>
        <div class="flex gap-2.5">
          <label class="field flex-1"><span class="field-label">Смена с</span><input v-model="work.shiftStart" class="input" :class="{ invalid: errors.shiftStart }" type="time" /></label>
          <label class="field flex-1"><span class="field-label">до</span><input v-model="work.shiftEnd" class="input" :class="{ invalid: errors.shiftEnd }" type="time" /></label>
        </div>
        <span v-if="errors.shiftEnd || errors.shiftStart" class="hint err -mt-2">{{ errors.shiftEnd || errors.shiftStart }}</span>
        <div class="flex flex-col gap-1.5">
          <div class="flex gap-2.5 flex-wrap">
            <div class="field min-w-0 flex-[1_1_200px]"><label for="mm-start" class="field-label">Начало маршрута</label>
              <GxSelect id="mm-start" v-model="work.startBaseId" :options="[...baseOptions, FREE]" />
            </div>
            <div class="field min-w-0 flex-[1_1_200px]"><label for="mm-end" class="field-label">Конец маршрута</label>
              <GxSelect id="mm-end" v-model="work.endBaseId" :options="[FREE, ...baseOptions]" />
            </div>
          </div>
          <span class="hint">Начало «Произвольное» — там, где сотрудник нажал «Начать смену». Конец «Произвольное» — маршрут заканчивается на последнем заказе, возвращаться на базу не нужно. Оператор может поменять начало и конец на конкретный день.</span>
        </div>
      </div>
      <p v-if="invite" class="hint m-0">Отправим письмо со ссылкой, она действует 7 дней. Новый человек укажет имя и пароль, email станет логином. Если у него уже есть учётная запись на этом сервере, он просто присоединится.</p>
      <div v-if="errors._" class="alert alert-error" role="alert">{{ errors._ }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="member-form" size="btn-md" :busy="busy">{{ invite ? 'Отправить приглашение' : 'Сохранить' }}</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { computed, reactive, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import UserAvatar from '../UserAvatar.vue';
import GxSelect from '../GxSelect.vue';
import { api } from '../../api/index.js';
import { ROLE_OPTION } from '../../lib/format.js';

const props = defineProps({ orgId: String, orgName: String, member: Object, defaults: Object, bases: Array, roles: Array });
const emit = defineEmits(['close', 'saved']);
const invite = !props.member;
const email = ref('');
const role = ref(props.member?.role || 'employee');
const work = reactive({ ...(props.member?.work || props.defaults) });
const busy = ref(false);
const errors = ref({});
const roleOptions = computed(() => props.roles.map((r) => ({ value: r, label: ROLE_OPTION[r] })));
const baseOptions = computed(() => props.bases.map((b) => ({ value: b.id, label: `База ${b.number} · ${b.name}`, sub: b.address })));
const FREE = { value: null, label: 'Произвольное', sub: 'Где нажал «Начать смену» / на последнем заказе' };
const ROLE_HINT = {
  operator: 'Оператор работает в веб-панели: заказы, карта, отслеживание, приглашения сотрудников.',
  analyst: 'Аналитик видит панель только для просмотра.',
  admin: 'Администратор может всё, кроме удаления организации, в том числе менять настройки и базы.'
};

async function submit() {
  errors.value = {};
  busy.value = true;
  try {
    if (invite) {
      const r = await api.members.invite(props.orgId, { email: email.value, role: role.value, work: { ...work } });
      emit('saved', { kind: 'invite', invitation: r });
    } else {
      const r = await api.members.update(props.orgId, props.member.userId, { role: role.value, work: { ...work } });
      emit('saved', { kind: 'member', member: r });
    }
  } catch (e) {
    if (e.field) errors.value = { [e.field]: e.message };
    else errors.value = { _: e.isNetwork ? 'Нет связи с сервером. Попробуйте ещё раз.' : e.message };
  } finally {
    busy.value = false;
  }
}
</script>
