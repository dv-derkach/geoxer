<template>
  <ModalDialog :title="`Удалить «${org.name}»?`" subtitle="Это нельзя отменить" :width="560" @close="$emit('close')">
    <form id="org-del" class="modal-body pt-2 gap-3" @submit.prevent="submit">
      <ul class="m-0 pl-5 text-ink-2 leading-[1.6]">
        <li v-if="impact">Удалятся {{ pl(impact.orders, ['заказ', 'заказа', 'заказов']) }}, маршруты, пройденный путь за {{ impact.trackRetentionDays }} дней и {{ pl(impact.bases, ['база', 'базы', 'баз']) }}.</li>
        <li v-if="impact">{{ pl(impact.members, ['участник', 'участника', 'участников']) }} потеряют доступ. Их профили на сервере останутся, другие организации не пострадают.</li>
        <li>Сотрудникам на смене приложение покажет, что организация удалена, и закроет смену.</li>
      </ul>
      <label class="field"><span class="field-label">Введите название организации, чтобы подтвердить</span><input v-model="confirm" class="input" :class="{ invalid: errors.confirmName }" autocomplete="off" /><span v-if="errors.confirmName" class="hint err">{{ errors.confirmName }}</span></label>
      <label class="field"><span class="field-label">Ваш пароль</span><input v-model="password" class="input" :class="{ invalid: errors.password }" type="password" autocomplete="current-password" /><span v-if="errors.password" class="hint err">{{ errors.password }}</span></label>
      <div v-if="errors._" class="alert alert-error" role="alert">{{ errors._ }}</div>
    </form>
    <template #foot>
      <span class="right">
        <button type="button" class="btn btn-md" @click="$emit('close')">Отмена</button>
        <BusyButton form="org-del" variant="btn-danger" size="btn-md" :busy="busy" :disabled="confirm.trim() !== org.name || !password">Удалить навсегда</BusyButton>
      </span>
    </template>
  </ModalDialog>
</template>

<script setup>
import { onMounted, ref } from 'vue';
import ModalDialog from '../ModalDialog.vue';
import BusyButton from '../BusyButton.vue';
import { api } from '../../api/index.js';
import { pl } from '../../lib/format.js';

const props = defineProps({ org: Object });
const emit = defineEmits(['close', 'done']);
const impact = ref(null);
const confirm = ref('');
const password = ref('');
const busy = ref(false);
const errors = ref({});
onMounted(async () => { try { impact.value = await api.orgs.deletionImpact(props.org.id); } catch { /* без цифр */ } });

async function submit() {
  busy.value = true;
  errors.value = {};
  try {
    await api.orgs.remove(props.org.id, confirm.value.trim(), password.value);
    emit('done');
  } catch (e) {
    errors.value = e.field ? { [e.field]: e.message } : { _: e.message };
  } finally {
    busy.value = false;
  }
}
</script>
