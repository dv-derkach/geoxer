<template>
  <!-- Заказы -->
  <template v-if="q.order">
    <OrderFormModal
      v-if="q.order === 'new' || ((q.do === 'edit' || q.do === 'repeat') && order)"
      :key="'form-' + q.order + q.do"
      :org-id="orgId"
      :order="q.do === 'edit' ? order : null"
      :repeat-of="q.do === 'repeat' ? order : null"
      :default-date="formDate"
      :default-service="session.org?.tracking?.defaultServiceMin ?? 5"
      :default-shift="q.orderShift"
      @close="modals.close()"
      @saved="onOrderSaved"
    />
    <CancelOrderModal v-else-if="q.do === 'cancel' && order" :org-id="orgId" :order="order" @close="modals.close()" @done="done('Заказ отменён')" />
    <OrderCardModal
      v-else-if="!q.do"
      :org-id="orgId"
      :order-id="q.order"
      :can-edit="perms.dispatch"
      :offset="live.offsetMin"
      :version="live.versions.orders"
      @close="modals.close()"
      @edit="(o) => modals.replace('order', o.id, { do: 'edit' })"
      @cancel="(o) => modals.replace('order', o.id, { do: 'cancel' })"
      @reassign="(o) => modals.replace('order', o.id, { do: 'edit' })"
      @repeat="(o) => modals.replace('order', o.id, { do: 'repeat' })"
    />
  </template>

  <!-- Базы -->
  <BaseModal
    v-if="q.base && (q.base === 'new' || base)"
    :key="'base-' + q.base"
    :org-id="orgId"
    :base="q.base === 'new' ? null : base"
    :next-number="Math.max(0, ...bases.map((b) => b.number)) + 1"
    :readonly="!perms.settings"
    @close="modals.close()"
    @saved="(b) => done(q.base === 'new' ? `База ${b.number} добавлена` : 'База сохранена')"
  />

  <!-- Сотрудники -->
  <MemberModal
    v-if="q.member && (q.member === 'invite' || member)"
    :key="'member-' + q.member"
    :org-id="orgId"
    :org-name="session.org?.name"
    :member="q.member === 'invite' ? null : member"
    :defaults="session.org?.defaults"
    :bases="bases"
    :roles="memberRoles"
    @close="modals.close()"
    @saved="onMemberSaved"
  />

  <!-- Смены -->
  <ShiftFormModal
    v-if="q.newShift"
    :org-id="orgId"
    :default-date="q.shiftDate || route.query.date || live.today"
    :today="live.today"
    :employees="employees"
    :bases="bases"
    :defaults="session.org?.defaults"
    @close="modals.close()"
    @saved="onShiftCreated"
  />
  <RecalcModal
    v-if="q.recalc && recalcShift"
    :key="'recalc-' + q.recalc"
    :org-id="orgId"
    :shift-id="q.recalc"
    :number="recalcShift.number"
    :name="recalcShift.employee?.name || ''"
    :end-label="recalcShift.endpoints.end.label"
    :offset="live.offsetMin"
    :remaining="recalcShift.stops.filter((s) => ['assigned', 'enroute'].includes(s.status)).length"
    @close="modals.close()"
    @done="done('Маршрут рассчитан', (recalcShift.employee?.name || 'Исполнитель') + ' получит уведомление «Маршрут обновлён»')"
  />

  <ProfileModal v-if="q.profile" @close="modals.close()" />
</template>

<script setup>
// Общий слой модальных окон: окна не привязаны к странице и открываются с любой.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import OrderCardModal from './orders/OrderCardModal.vue';
import OrderFormModal from './orders/OrderFormModal.vue';
import CancelOrderModal from './orders/CancelOrderModal.vue';
import BaseModal from './settings/BaseModal.vue';
import MemberModal from './members/MemberModal.vue';
import ProfileModal from './ProfileModal.vue';
import RecalcModal from './shifts/RecalcModal.vue';
import ShiftFormModal from './shifts/ShiftFormModal.vue';
import { api } from '../api/index.js';
import { useModals } from '../lib/modals.js';
import { useSession } from '../stores/session.js';
import { useLive } from '../stores/live.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const modals = useModals();
const orgId = computed(() => route.params.orgId);
const perms = computed(() => session.perms);
const q = computed(() => route.query);

// ---------- Данные, которые нужны окнам ----------
const order = ref(null);
const members = ref([]);
const bases = ref([]);
const employees = computed(() => members.value.filter((m) => m.role === 'employee'));

async function loadOrder() {
  order.value = null;
  if (!q.value.order || q.value.order === 'new' || !q.value.do) return;
  try { order.value = await api.orders.get(orgId.value, q.value.order); } catch (e) { live.pushToast({ title: 'Заказ не найден', text: e.message }); modals.close(); }
}
async function loadMembers() { try { members.value = (await api.members.list(orgId.value)).items; } catch { /* окно покажет пусто */ } }
async function loadBases() { try { bases.value = (await api.bases.list(orgId.value)).items; } catch { /* нет баз */ } }

const needMembers = computed(() => !!(q.value.member || q.value.newShift));
const needBases = computed(() => !!(q.value.base || q.value.member || q.value.newShift));
watch(() => [q.value.order, q.value.do], loadOrder, { immediate: true });
watch(needMembers, (v) => v && loadMembers(), { immediate: true });
watch(needBases, (v) => v && loadBases(), { immediate: true });
watch(() => live.versions.members, () => needMembers.value && loadMembers());
watch(() => live.versions.bases, () => needBases.value && loadBases());

// Расчёт маршрута идущей смены от текущей точки: окно открывается с карты, со страницы смены или по ссылке.
const recalcShift = ref(null);
watch(() => q.value.recalc, async () => {
  recalcShift.value = null;
  if (!q.value.recalc) return;
  try { recalcShift.value = await api.shifts.get(orgId.value, q.value.recalc); }
  catch (e) { live.pushToast({ title: 'Смена не найдена', text: e.message }); modals.close(); }
}, { immediate: true });

const base = computed(() => bases.value.find((b) => b.id === q.value.base) || null);
const member = computed(() => members.value.find((m) => m.userId === q.value.member) || null);
const memberRoles = computed(() => {
  const list = perms.value.assignableRoles || [];
  return member.value && !list.includes(member.value.role) ? [member.value.role, ...list] : list;
});
watch([() => q.value.base, bases], () => {
  if (q.value.base && q.value.base !== 'new' && bases.value.length && !base.value) { live.pushToast({ title: 'База не найдена' }); modals.close(); }
});

const formDate = computed(() => {
  if (q.value.do === 'repeat' && order.value) return live.today && order.value.date < live.today ? live.today : order.value.date;
  if (q.value.do === 'edit' && order.value) return order.value.date;
  return q.value.orderDate || route.query.date || live.today || new Date().toISOString().slice(0, 10);
});

// ---------- Итоги ----------
function done(title, text) {
  modals.close();
  live.pushToast({ title, text, kind: 'ok' });
}
function onOrderSaved(o) {
  if (route.name === 'orders' && o.date !== (route.query.date || live.today)) {
    const query = { ...route.query, date: o.date };
    for (const k of ['order', 'do', 'orderDate']) delete query[k];
    router.replace({ query });
  } else if (q.value.order !== 'new') modals.close();
  live.pushToast({ title: q.value.do === 'edit' ? `Заказ № ${String(o.number).padStart(2, '0')} сохранён` : `Заказ № ${String(o.number).padStart(2, '0')} создан`, kind: 'ok' });
}
function onShiftCreated(sh) {
  live.pushToast({ title: `Смена № ${sh.number} создана`, text: 'Добавьте заказы и назначьте исполнителя', kind: 'ok' });
  router.push({ name: 'shift', params: { orgId: orgId.value, shiftId: sh.id }, query: { add: '1' } });
}
function onMemberSaved(r) {
  modals.close();
  if (r.kind === 'invite') live.pushToast({ title: 'Приглашение отправлено', text: `на ${r.invitation.email}. Ссылка действует 7 дней.`, kind: 'ok' });
  else live.pushToast({ title: 'Настройки сохранены', text: r.member.name, kind: 'ok' });
}
</script>
