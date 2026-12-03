<template>
  <div class="flex flex-col gap-4 lg:h-[calc(100vh-52px)]">
  <header class="page-head">
    <h1 class="page-title">Сотрудники</h1>
    <span v-if="data" class="text-muted">{{ pl(data.items.length, ['человек', 'человека', 'человек']) }} · {{ onShiftCount }} на смене</span>
    <button v-if="perms.manageMembers" type="button" class="btn btn-primary btn-md ml-auto" @click="modals.open('member', 'invite')">Пригласить</button>
  </header>

  <div class="flex flex-wrap gap-3 items-center" role="search">
    <SearchBox v-model="q" placeholder="Поиск по имени и фамилии" flex="0 1 420px" />
  </div>

  <div v-for="b in banners" :key="b.id" role="status" class="banner banner-ok">
    <CircleCheck class="flex-none" :size="20" color="#15803D" />
    <span class="flex-1"><b>{{ b.title }}</b> {{ b.text }}</span>
    <button type="button" class="icon-btn [&.on]:bg-line" aria-label="Закрыть" @click="banners = banners.filter((x) => x.id !== b.id)"><X :size="18" /></button>
  </div>

  <section v-if="!data && !error" class="card p-4.5 flex flex-col gap-3.5" aria-busy="true">
    <div v-for="i in 6" :key="i" class="skel h-5.5"></div>
  </section>
  <section v-else-if="error" class="card empty"><span class="ico"><WifiOff :size="26" /></span><span class="ttl">Не удалось загрузить сотрудников</span><span class="txt">{{ error }}</span><button type="button" class="btn" @click="load">Повторить</button></section>

  <section v-else aria-label="Список сотрудников" class="card flex min-h-0 flex-col overflow-hidden lg:flex-1">
    <div class="min-h-0 flex-1 overflow-auto">
      <table class="table min-w-[860px] [&_td]:border-t-0 [&_td]:border-b [&_td]:border-soft [&_td]:px-2 [&_th]:border-b [&_th]:border-line [&_th]:sticky [&_th]:top-0 [&_th]:z-[2] [&_th]:bg-white [&_th]:shadow-[inset_0_-1px_0_var(--color-line)] [&_th]:px-2 [&_th]:text-xs [&_th]:tracking-[.04em] [&_th]:whitespace-normal [&_th]:uppercase [&_tr:last-child_td]:border-b-0">
        <thead><tr>
          <th class="pl-4">Сотрудник</th><th>Роль</th><th>Рабочее время</th><th>Старт</th><th>Смена</th><th class="w-[1%]"><span class="sr-only">Действия</span></th>
        </tr></thead>
        <tbody v-if="rows.length">
          <tr class="bg-soft-2" v-for="inv in invites" :key="inv.id">
            <td class="pl-4"><div class="flex gap-2.5 items-center"><UserAvatar initials="@" dashed :size="34" /><span class="flex flex-col"><span class="font-semibold text-muted">Имя укажет сам</span><span class="hint">{{ inv.email }}</span></span></div></td>
            <td>{{ ROLE_LABEL[inv.role] }}</td>
            <template v-if="inv.role === 'employee'">
              <td class="tabular-nums whitespace-nowrap">{{ inv.work.shiftStart }}–{{ inv.work.shiftEnd }}</td>
              <td>{{ baseLabel(inv.work.startBaseId) }}</td>
            </template>
            <td v-else colspan="2" class="text-muted">Работает в веб-панели, смен и маршрутов нет</td>
            <td><span class="pill text-[13px]" :class="inv.status === 'expired' ? 'pill-orange' : 'pill-blue'">{{ inv.status === 'expired' ? 'Приглашение устарело' : `Ждём ответа · до ${shortDate(localDate(inv.expiresAt, offset))}` }}</span></td>
            <td class="text-right">
              <div class="flex flex-wrap gap-1 justify-end min-w-30" v-if="perms.manageMembers">
                <button type="button" class="btn btn-xs" :disabled="busyId === inv.id" @click="resend(inv)">Отправить ещё раз</button>
                <button type="button" class="btn btn-xs btn-ghost text-danger" :disabled="busyId === inv.id" @click="revoke(inv)">Отозвать</button>
              </div>
            </td>
          </tr>
          <tr v-for="m in members" :key="m.userId">
            <td class="pl-4"><div class="flex gap-2.5 items-center">
              <UserAvatar :initials="m.initials" :photo="m.photo" :size="34" :bg="m.isMe ? '#1D4ED8' : '#DBEAFE'" :fg="m.isMe ? '#fff' : '#1E40AF'" />
              <span class="flex flex-col"><span class="font-semibold">{{ m.name }} <span v-if="m.isMe" class="text-muted font-normal">(вы)</span></span><span class="hint">{{ m.email }}</span></span>
            </div></td>
            <td>{{ ROLE_LABEL[m.role] }}</td>
            <template v-if="m.role === 'employee'">
              <td class="tabular-nums whitespace-nowrap">{{ m.work.shiftStart }}–{{ m.work.shiftEnd }}</td>
              <td>{{ baseLabel(m.work.startBaseId) }}</td>
              <td>
                <RouterLink v-if="m.shift?.shift && m.shift.state !== 'none'" :to="{ name: 'shift', params: { orgId, shiftId: m.shift.shift.id } }" class="flex flex-col no-underline" :title="`Открыть смену № ${m.shift.shift.number}`">
                  <span class="pill self-start text-[13px]" :class="shiftPill(m).cls"><span v-if="shiftPill(m).dot" class="mr-1.5 size-[7px] rounded-full" :style="{ background: shiftPill(m).dot }"></span>{{ shiftPill(m).text }}</span>
                  <span class="hint mt-0.5 text-xs">Смена № {{ m.shift.shift.number }}{{ m.shift.shift.status === 'draft' ? ' · черновик' : '' }}</span>
                </RouterLink>
                <span v-else class="flex flex-col"><span class="pill self-start text-[13px]" :class="shiftPill(m).cls">{{ shiftPill(m).text }}</span><span v-if="m.shift?.autoclosedYesterday" class="hint mt-0.5 text-xs text-warn-ink">Вчера закрыта автоматически</span></span>
              </td>
            </template>
            <td v-else colspan="3" class="text-muted">Работает в веб-панели, смен и маршрутов нет</td>
            <td class="relative text-right">
              <button v-if="m.manageable && perms.manageMembers" type="button" class="icon-btn [&.on]:bg-line" :class="{ on: menuFor === m.userId }" :aria-label="`Действия: ${m.name}`" :aria-expanded="menuFor === m.userId" @click="menuFor = menuFor === m.userId ? null : m.userId"><Ellipsis :size="18" /></button>
              <div v-if="menuFor === m.userId" role="menu" :aria-label="`Действия: ${m.name}`" class="menu right-4 top-12.5 w-75" @keydown.esc="menuFor = null">
                <button class="font-semibold" type="button" role="menuitem" @click="edit(m)">Настройки сотрудника</button>
                <button type="button" role="menuitem" @click="sendReset(m)"><KeyRound :size="18" />Отправить ссылку для сброса пароля</button>
                <span class="pt-0.5 pb-1.5 pr-3 pl-10 text-muted text-xs leading-[1.4]">Ссылку для сброса можно отправить только ролям ниже вашей. Сам пароль задаёт только владелец учётной записи.</span>
                <span class="sep"></span>
                <button type="button" role="menuitem" class="danger" @click="removing = m; menuFor = null">Исключить из организации</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="!rows.length" class="empty">
      <span class="ico"><Search :size="26" /></span>
      <span class="ttl">Никого не нашли по запросу «{{ q }}»</span>
      <span class="txt">Ищем по имени и фамилии среди сотрудников и приглашений этой организации. Если человека ещё нет, пригласите его по email.</span>
      <div class="flex flex-wrap justify-center gap-2 mt-1.5">
        <button type="button" class="btn" @click="q = ''">Сбросить поиск</button>
        <button v-if="perms.manageMembers" type="button" class="btn btn-primary" @click="modals.open('member', 'invite')">Пригласить</button>
      </div>
    </div>
  </section>
  </div>


  <ModalDialog v-if="removing" :title="`Исключить ${removing.name}?`" :subtitle="removing.email" :width="520" @close="removing = null">
    <div class="modal-body pt-2">
      <p class="m-0 text-ink-2 leading-normal">Человек потеряет доступ к «{{ session.org?.name }}». Его учётная запись на сервере и другие организации останутся.<template v-if="removing.role === 'employee'"> Незавершённые заказы на сегодня и будущие дни вернутся в «Без исполнителя».</template></p>
      <div v-if="removeErr" class="alert alert-error" role="alert">{{ removeErr }}</div>
    </div>
    <template #foot><span class="right"><button type="button" class="btn btn-md" @click="removing = null">Отмена</button><BusyButton type="button" variant="btn-danger" size="btn-md" :busy="busyId === removing.userId" @click="remove">Исключить</BusyButton></span></template>
  </ModalDialog>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { CircleCheck, Ellipsis, KeyRound, Search, WifiOff, X } from 'lucide-vue-next';
import SearchBox from '../../components/SearchBox.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import ModalDialog from '../../components/ModalDialog.vue';
import BusyButton from '../../components/BusyButton.vue';
import { useModals } from '../../lib/modals.js';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';
import { addDays, dayMonth, hm, localDate, pl, ROLE_LABEL, shortDate } from '../../lib/format.js';

const route = useRoute();
const session = useSession();
const live = useLive();
const orgId = computed(() => route.params.orgId);
const perms = computed(() => session.perms);
const offset = computed(() => live.offsetMin);
const data = ref(null);
const bases = ref([]);
const error = ref('');
const q = ref('');
const menuFor = ref(null);
const modal = ref(null);
const modals = useModals();
const removing = ref(null);
const removeErr = ref('');
const busyId = ref(null);
const banners = ref([]);

async function load() {
  try {
    data.value = await api.members.list(orgId.value);
    error.value = '';
  } catch (e) {
    error.value = e.isNetwork ? 'Нет связи с сервером.' : e.message;
  }
}
async function loadBases() { try { bases.value = (await api.bases.list(orgId.value)).items; } catch { /* пусто */ } }
watch(orgId, () => { load(); loadBases(); }, { immediate: true });
watch(() => live.versions.members, load);
watch(() => live.versions.routes, load);
watch(() => live.versions.bases, loadBases);

function onDoc(e) { if (menuFor.value && !e.target.closest('.menu') && !e.target.closest('[aria-expanded]')) menuFor.value = null; }
onMounted(() => document.addEventListener('mousedown', onDoc));
onBeforeUnmount(() => document.removeEventListener('mousedown', onDoc));

const ql = computed(() => q.value.trim().toLowerCase());
const roleRank = { owner: 5, admin: 4, operator: 3, analyst: 2, employee: 1 };
const members = computed(() => (data.value?.items || [])
  .filter((m) => !ql.value || m.name.toLowerCase().includes(ql.value) || m.email.includes(ql.value))
  .sort((a, b) => (a.isMe - b.isMe) || ((a.role === 'employee' ? 0 : 1) - (b.role === 'employee' ? 0 : 1)) || (roleRank[b.role] - roleRank[a.role]) || a.name.localeCompare(b.name, 'ru')));
const invites = computed(() => (data.value?.invitations || []).filter((i) => !ql.value || i.email.includes(ql.value)));
const rows = computed(() => [...invites.value, ...members.value]);
const onShiftCount = computed(() => (data.value?.items || []).filter((m) => m.shift && ['active', 'offline'].includes(m.shift.state)).length);
const baseLabel = (id) => { if (!id) return 'Произвольное'; const b = bases.value.find((x) => x.id === id); return b ? `База ${b.number}` : '—'; };
// Колонка «Смена»: идущая смена, иначе ближайшая назначенная, иначе «Нет смен».
function shiftPill(m) {
  const s = m.shift || { state: 'none' };
  const hmShort = (t) => t.replace(/^0/, '');
  switch (s.state) {
    case 'active': return { cls: 'pill-green', dot: '#16A34A', text: `Идёт, до ${s.to}` };
    case 'offline': return { cls: '', dot: '#64748B', text: `Идёт, до ${s.to} · нет связи` };
    case 'upcoming': return { cls: 'pill-blue', text: `${dayWord(s.date)}, ${hmShort(s.from)}–${hmShort(s.to)}` };
    default: return { cls: 'pill-muted', text: 'Нет смен' };
  }
}
// «Сегодня», «Завтра» или «4 декабря».
function dayWord(d) {
  const t = live.today;
  if (d === t) return 'Сегодня';
  if (t && d === addDays(t, 1)) return 'Завтра';
  return dayMonth(d).replace(/^./, (c) => c.toUpperCase());
}
function rolesFor(m) {
  const list = perms.value.assignableRoles || [];
  return list.includes(m.role) ? list : [m.role, ...list];
}

function edit(m) { menuFor.value = null; modals.open('member', m.userId); }
function banner(title, text) { banners.value = [{ id: Math.random(), title, text }, ...banners.value].slice(0, 2); }
function onSaved(r) {
  modal.value = null;
  if (r.kind === 'invite') banner('Приглашение отправлено', `на ${r.invitation.email}. Ссылка действует 7 дней. Пока человек не принял приглашение, оно висит в списке со статусом «Ждём ответа».`);
  else live.pushToast({ title: 'Настройки сохранены', text: r.member.name, kind: 'ok' });
  load();
}
async function sendReset(m) {
  menuFor.value = null;
  try {
    const r = await api.members.sendReset(orgId.value, m.userId);
    banner('Ссылка отправлена.', `${m.name} получит письмо на ${r.email}, ссылка действует 1 час. Текущий пароль работает, пока он не задаст новый.`);
  } catch (e) { live.pushToast({ title: 'Не удалось отправить ссылку', text: e.message }); }
}
async function resend(inv) {
  busyId.value = inv.id;
  try { await api.members.resendInvite(orgId.value, inv.id); banner('Приглашение отправлено ещё раз', `на ${inv.email}. Старая ссылка больше не работает, новая действует 7 дней.`); await load(); }
  catch (e) { live.pushToast({ title: 'Не получилось', text: e.message }); }
  finally { busyId.value = null; }
}
async function revoke(inv) {
  busyId.value = inv.id;
  try { await api.members.revokeInvite(orgId.value, inv.id); await load(); live.pushToast({ title: 'Приглашение отозвано', text: inv.email, kind: 'ok' }); }
  catch (e) { live.pushToast({ title: 'Не получилось', text: e.message }); }
  finally { busyId.value = null; }
}
async function remove() {
  const m = removing.value;
  busyId.value = m.userId;
  removeErr.value = '';
  try { await api.members.remove(orgId.value, m.userId); removing.value = null; await load(); live.pushToast({ title: `${m.name} исключён из организации`, kind: 'ok' }); }
  catch (e) { removeErr.value = e.message; }
  finally { busyId.value = null; }
}
</script>
