<template>
  <div class="flex flex-col gap-4" :class="{ 'lg:h-[calc(100vh-52px)]': tab === 'bases' }">
  <header class="page-head items-baseline">
    <h1 class="page-title">Настройки организации</h1>
    <span class="text-muted">{{ org.name }} · меняют владелец и администраторы</span>
  </header>
  <div role="tablist" aria-label="Разделы настроек" class="tabs">
    <RouterLink v-for="t in TABS" :key="t.key" role="tab" :aria-selected="tab === t.key" :class="{ active: tab === t.key }" :to="{ name: 'settings', params: { orgId, tab: t.key === 'org' ? undefined : t.key } }" replace>{{ t.label }}</RouterLink>
  </div>

  <div class="flex w-full flex-col gap-4" :class="tab === 'bases' ? 'lg:min-h-0 lg:flex-1' : 'max-w-[1000px]'">
    <p v-if="!canEdit" class="note info">Вы видите настройки только для просмотра: менять их могут владелец и администраторы.</p>

    <!-- Организация -->
    <template v-if="tab === 'org'">
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold">
        <div><h2>Профиль организации</h2><p class="hint mt-1 mb-0 mx-0">Логотип и название показываются в меню панели, в приложении сотрудника и в письмах.</p></div>
        <div class="flex flex-wrap gap-6">
          <div class="flex flex-col items-center gap-2.5 flex-none">
            <OrgMark :org="{ ...org, logo: f.logo, initials: initialsOf(f.name || org.name) }" :size="96" />
            <label v-if="canEdit" class="btn btn-sm">{{ f.logo ? 'Заменить логотип' : 'Загрузить логотип' }}<input type="file" accept="image/png,image/jpeg" class="sr-only" @change="pickLogo" /></label>
            <button v-if="canEdit && f.logo" type="button" class="btn-link danger text-[13px]" @click="f.logo = null">Удалить логотип</button>
            <span class="hint text-center" :class="{ err: errs.logo }">{{ errs.logo || 'PNG или JPG, квадрат,' }}<br v-if="!errs.logo" />{{ errs.logo ? '' : 'до 2 МБ' }}</span>
          </div>
          <div class="flex-[1_1_320px] flex flex-col gap-3.5">
            <label class="field"><span class="field-label">Название</span><input v-model="f.name" class="input" :class="{ invalid: errs.name }" :disabled="!canEdit" />
              <span class="hint" :class="{ err: errs.name }">{{ errs.name || 'Видят сотрудники в приложении, в письмах-приглашениях и в списке организаций при входе.' }}</span></label>
            <div class="field"><label for="st-city" class="field-label">Город</label>
              <GxSelect id="st-city" v-model="f.city" :options="cityOptions" placeholder="Выберите город" :invalid="!!errs.city" :disabled="!canEdit" />
              <span class="hint" :class="{ err: errs.city }">{{ errs.city || `Часовой пояс ${cityTz}. По нему считаются дни заказов, окна доставки и смены, а пустая карта открывается на этом городе.` }}</span></div>
          </div>
        </div>
      </section>
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold">
        <h2>Для новых сотрудников</h2>
        <div class="grid grid-cols-[repeat(auto-fit,_minmax(220px,_1fr))] gap-3.5">
          <label class="field"><span class="field-label">Смена</span><span class="flex gap-2 items-center"><input v-model="f.defaults.shiftStart" class="input" type="time" :disabled="!canEdit" /><span>–</span><input v-model="f.defaults.shiftEnd" class="input" :class="{ invalid: errs['defaults.shiftEnd'] }" type="time" :disabled="!canEdit" /></span><span v-if="errs['defaults.shiftEnd']" class="hint err">{{ errs['defaults.shiftEnd'] }}</span></label>
          <div class="field"><label for="st-sb" class="field-label">Начало маршрута</label><GxSelect id="st-sb" v-model="f.defaults.startBaseId" :options="[...baseOptions, { value: null, label: 'Произвольное' }]" :disabled="!canEdit" /></div>
          <div class="field"><label for="st-eb" class="field-label">Конец маршрута</label><GxSelect id="st-eb" v-model="f.defaults.endBaseId" :options="[{ value: null, label: 'Произвольное' }, ...baseOptions]" :disabled="!canEdit" /></div>
        </div>
        <p class="hint m-0">Подставляются в настройки сотрудника, когда он принимает приглашение. Потом их можно поменять каждому в разделе «Сотрудники».</p>
      </section>
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold" :style="{ borderColor: perms.deleteOrg ? '#FECACA' : undefined }">
        <h2 :style="{ color: perms.deleteOrg ? '#991B1B' : undefined }">Удаление организации</h2>
        <div class="flex flex-wrap items-center gap-3">
          <p class="flex-[1_1_360px] m-0 text-danger-dark leading-normal" v-if="perms.deleteOrg">Удалятся заказы, маршруты, пройденный путь и базы. Все участники потеряют доступ к организации, но их профили на сервере останутся.</p>
          <p class="flex-[1_1_360px] m-0 text-muted leading-normal" v-else>Удалить организацию может только владелец — {{ org.owner?.name }}.</p>
          <button type="button" class="btn" :class="{ 'btn-outline-danger': perms.deleteOrg }" :disabled="!perms.deleteOrg" @click="showDeleteOrg = true">Удалить организацию…</button>
        </div>
      </section>
    </template>

    <!-- Базы: список слева, карта справа -->
    <template v-else-if="tab === 'bases'">
      <div class="flex flex-col gap-4 lg:min-h-0 lg:flex-1 lg:flex-row">
      <section class="card flex min-w-0 flex-col gap-4 px-6 py-5 lg:min-h-0 lg:flex-[1_1_0] [&_h2]:text-[17px] [&_h2]:font-bold">
        <div class="flex flex-wrap items-start gap-3">
          <div class="flex-[1_1_260px]"><h2>Базы</h2><p class="hint mt-1 mb-0 mx-0">Отделения и склады, откуда сотрудники начинают или где заканчивают маршрут. Базу выбирают в настройках сотрудника и при смене начала и конца на день.</p></div>
          <button v-if="canEdit" type="button" class="btn btn-primary" @click="modals.open('base', 'new')"><Plus :size="18" />Добавить базу</button>
        </div>
          <div class="-mx-3 flex min-w-0 flex-col lg:min-h-0 lg:flex-1 lg:overflow-y-auto">
            <p v-if="!bases.length" class="text-muted m-0 py-3 px-0">Баз пока нет. Без базы начало и конец маршрута у сотрудников — «Произвольное».</p>
            <div
              v-for="b in bases"
              :id="'base-row-' + b.id"
              :key="b.id"
              class="flex cursor-pointer items-start gap-3 rounded-xl border px-3 py-3"
              :class="focusedBase === b.id ? 'border-primary-200 bg-primary-soft' : 'border-transparent hover:bg-soft-2'"
              @click="focusBase(b)"
            >
              <span class="flex size-8 flex-none items-center justify-center rounded-lg bg-ink font-bold text-white">{{ b.number }}</span>
              <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                <span class="font-semibold">База {{ b.number }} · {{ b.name }}</span>
                <span class="hint">{{ b.address }}</span>
                <span class="text-[13px] text-ink-2">{{ b.usedBy.length ? `Начало или конец у ${pl(b.usedBy.length, ['сотрудника', 'сотрудников', 'сотрудников'])}` : 'Не указана у сотрудников' }}</span>
              </span>
              <span v-if="canEdit" class="flex flex-none flex-wrap justify-end gap-2" @click.stop>
                <button type="button" class="btn btn-sm" @click="modals.open('base', b.id)">Изменить</button>
                <button type="button" class="btn btn-sm text-danger" @click="baseDelete = b">Удалить</button>
              </span>
            </div>
          </div>
      </section>
      <section aria-label="Базы на карте" class="card relative h-75 flex-none overflow-hidden lg:h-auto lg:min-h-[260px] lg:min-w-0 lg:flex-[2_2_0]">
            <MapBox ref="basesMap" :markers="bases.map((b) => ({ id: b.id, kind: 'base', lat: b.lat, lng: b.lng, label: String(b.number), title: `База ${b.number} · ${b.name}` }))" :fit-key="bases.length" :max-fit-zoom="14" @marker-click="(id) => focusBase(bases.find((b) => b.id === id), false)" />
      </section>
      </div>
    </template>

    <!-- Отслеживание и уведомления -->
    <template v-else>
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold">
        <h2>Смены и пройденный путь</h2>
        <div class="grid grid-cols-[repeat(auto-fit,_minmax(260px,_1fr))] gap-4.5">
          <NumField v-model="f.tracking.trackRetentionDays" label="Хранить пройденный путь" unit="дней" :error="errs['tracking.trackRetentionDays']" hint="Точки старше удаляются ночью. Заказы и их история остаются." :disabled="!canEdit" />
          <NumField v-model="f.tracking.autoCloseHours" label="Закрыть забытую смену" unit="ч после конца" :error="errs['tracking.autoCloseHours']" hint="Если сотрудник не нажал «Завершить смену», сервер закроет её сам и пометит." :disabled="!canEdit" />
          <NumField v-model="f.tracking.defaultServiceMin" label="Время на точке по умолчанию" unit="мин" :error="errs['tracking.defaultServiceMin']" hint="Подставляется в новый заказ, учитывается во времени прибытия." :disabled="!canEdit" />
        </div>
        <p class="note">Геолокация передаётся только между «Начать смену» и «Завершить смену», точка раз в 15 секунд. Это не настраивается, чтобы сотрудники видели одинаковые правила во всех организациях.</p>
      </section>
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold">
        <div><h2>Когда предупреждать оператора</h2><p class="hint mt-1 mb-0 mx-0">Одни пороги для всей организации, видны всем участникам панели.</p></div>
        <div class="grid grid-cols-[repeat(auto-fit,_minmax(220px,_1fr))] gap-4.5">
          <NumField v-model="f.alerts.deviationM" label="Ушёл с маршрута" unit="м" :error="errs['alerts.deviationM']" hint="Плашка «Отклонение от маршрута»." :disabled="!canEdit" />
          <NumField v-model="f.alerts.lateMin" label="Отстаёт от графика" unit="мин" :error="errs['alerts.lateMin']" hint="Статус «Отстаёт» на карте и в отслеживании." :disabled="!canEdit" />
          <NumField v-model="f.alerts.offlineMin" label="Нет связи" unit="мин" :error="errs['alerts.offlineMin']" hint="Маркер сотрудника становится серым." :disabled="!canEdit" />
        </div>
      </section>
      <section class="card flex flex-col gap-4 px-6 py-5 [&_h2]:text-[17px] [&_h2]:font-bold">
        <h2>Уведомления в панели</h2>
        <div>
          <div v-for="n in NOTIFS" :key="n.key" class="flex items-start gap-3.5 border-t border-soft py-3 [&_.switch]:mt-0.5">
            <span class="flex-1 flex flex-col gap-0.5"><span class="font-semibold" :id="'n-' + n.key">{{ n.title }}</span><span class="hint">{{ n.text }}</span></span>
            <button type="button" role="switch" class="switch" :aria-checked="f.notifications[n.key]" :aria-labelledby="'n-' + n.key" :disabled="!canEdit" @click="f.notifications[n.key] = !f.notifications[n.key]"></button>
          </div>
        </div>
      </section>
    </template>

    <div v-if="tab !== 'bases' && canEdit">
      <div v-if="dirty" role="status" class="sticky bottom-4 z-[5] flex flex-wrap items-center gap-3 rounded-[14px] bg-ink px-4 py-3 text-white shadow-bar">
        <span class="flex-[1_1_300px] flex flex-col gap-0.5"><b>Есть несохранённые изменения</b><span class="text-line-2 text-[13px]">{{ errCount ? `Исправьте ${pl(errCount, ['ошибку', 'ошибки', 'ошибок'])}, чтобы сохранить` : saveErr || 'Изменения применятся для всей организации' }}</span></span>
        <button type="button" class="btn bg-transparent text-white border-muted" @click="resetForm">Сбросить</button>
        <BusyButton type="button" size="" :busy="saving" :disabled="errCount > 0" :style="errCount ? 'background: #334155; color: #94A3B8' : ''" @click="save">Сохранить</BusyButton>
      </div>
      <div class="flex justify-end" v-else><button type="button" class="btn btn-primary" disabled>{{ justSaved ? 'Сохранено' : 'Сохранено' }}</button></div>
    </div>
  </div>

  </div>
  <BaseDeleteModal v-if="baseDelete" :org-id="orgId" :base="baseDelete" :bases="bases" @close="baseDelete = null" @done="baseDelete = null; loadBases()" />
  <DeleteOrgModal v-if="showDeleteOrg" :org="org" @close="showDeleteOrg = false" @done="onOrgDeleted" />
</template>

<script setup>
import { computed, defineComponent, h, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';
import { Plus } from 'lucide-vue-next';
import MapBox from '../../components/MapBox.vue';
import OrgMark from '../../components/OrgMark.vue';
import BusyButton from '../../components/BusyButton.vue';
import GxSelect from '../../components/GxSelect.vue';
import { useModals } from '../../lib/modals.js';
import BaseDeleteModal from '../../components/settings/BaseDeleteModal.vue';
import DeleteOrgModal from '../../components/settings/DeleteOrgModal.vue';
import { api } from '../../api/index.js';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';
import { fileToDataUrl, pl } from '../../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const orgId = computed(() => route.params.orgId);
const org = computed(() => session.org);
const perms = computed(() => session.perms);
const canEdit = computed(() => !!perms.value.settings);
const tab = computed(() => route.params.tab || 'org');
const TABS = [{ key: 'org', label: 'Организация' }, { key: 'bases', label: 'Базы' }, { key: 'tracking', label: 'Отслеживание и уведомления' }];
const NOTIFS = [
  { key: 'deviation', title: 'Сотрудник ушёл с маршрута', text: 'Всплывающее уведомление у операторов, которые сейчас в панели.' },
  { key: 'late', title: 'Прогноз опоздания к окну доставки', text: 'Когда время прибытия выходит за окно заказа.' },
  { key: 'failed', title: 'Заказ не выполнен', text: 'С причиной и комментарием сотрудника.' },
  { key: 'autoclosed', title: 'Смена закрыта автоматически', text: 'Сотрудник забыл нажать «Завершить смену».' }
];

const NumField = defineComponent({
  props: { modelValue: [Number, String], label: String, unit: String, hint: String, error: String, disabled: Boolean },
  emits: ['update:modelValue'],
  setup(p, { emit }) {
    return () => h('label', { class: 'field' }, [
      h('span', { class: 'field-label' }, p.label),
      h('span', { class: 'flex items-center gap-2' }, [
        h('input', { class: ['input max-w-[120px]', { invalid: !!p.error }], inputmode: 'numeric', value: p.modelValue, disabled: p.disabled, 'aria-invalid': !!p.error,
          onInput: (e) => emit('update:modelValue', e.target.value === '' ? '' : Number(e.target.value.replace(/\D/g, ''))) }),
        h('span', { class: 'text-muted' }, p.unit)
      ]),
      p.error ? h('span', { class: 'hint err font-semibold' }, p.error) : null,
      h('span', { class: 'hint' }, p.hint)
    ]);
  }
});

const cities = ref([]);
const cityOptions = computed(() => cities.value.map((c) => ({ value: c.city, label: c.city, sub: c.label })));
const cityTz = computed(() => cities.value.find((c) => c.city === f.city)?.label || '—');
const bases = ref([]);
const baseOptions = computed(() => bases.value.map((b) => ({ value: b.id, label: `База ${b.number} · ${b.name}`, sub: b.address })));
api.server().then((s) => (cities.value = s.cities || [])).catch(() => {});
async function loadBases() { try { bases.value = (await api.bases.list(orgId.value)).items; } catch { /* пусто */ } }
loadBases();
watch(() => live.versions.bases, loadBases);

function snapshot() {
  const o = org.value;
  return { name: o.name, city: o.city, logo: o.logo, defaults: { ...o.defaults }, tracking: { ...o.tracking }, alerts: { ...o.alerts }, notifications: { ...o.notifications } };
}
const f = reactive(snapshot());
const saved = ref(JSON.stringify(snapshot()));
const serverErrs = ref({});
const saving = ref(false);
const saveErr = ref('');
const justSaved = ref(false);
const dirty = computed(() => JSON.stringify(f) !== saved.value);
watch(() => live.versions.org, () => { if (!dirty.value) { Object.assign(f, snapshot()); saved.value = JSON.stringify(snapshot()); } });

const RANGES = {
  'tracking.trackRetentionDays': [1, 3650, 'Не меньше 1 дня'],
  'tracking.autoCloseHours': [1, 24, 'От 1 до 24 часов'],
  'tracking.defaultServiceMin': [0, 240, 'От 0 до 240 минут'],
  'alerts.deviationM': [50, 5000, 'От 50 до 5000 м'],
  'alerts.lateMin': [1, 240, 'От 1 до 240 минут'],
  'alerts.offlineMin': [1, 240, 'От 1 до 240 минут']
};
const errs = computed(() => {
  const e = { ...serverErrs.value };
  for (const [k, [min, max, msg]] of Object.entries(RANGES)) {
    const [g, n] = k.split('.');
    const v = f[g][n];
    if (v === '' || !Number.isInteger(v) || v < min || v > max) e[k] = msg; else if (!serverErrs.value[k]) delete e[k];
  }
  if (!f.name.trim()) e.name = 'Укажите название';
  if (f.defaults.shiftStart && f.defaults.shiftEnd && f.defaults.shiftEnd <= f.defaults.shiftStart) e['defaults.shiftEnd'] = 'Конец смены позже начала';
  return e;
});
const errCount = computed(() => Object.keys(errs.value).filter((k) => k !== 'logo').length);

const initialsOf = (n) => n.split(/[\s-]+/).filter(Boolean).slice(0, 2).map((w) => w[0]).join('').toUpperCase();
async function pickLogo(e) {
  const file = e.target.files?.[0];
  e.target.value = '';
  if (!file) return;
  const x = { ...serverErrs.value }; delete x.logo; serverErrs.value = x;
  if (!/image\/(png|jpeg)/.test(file.type)) { serverErrs.value = { ...serverErrs.value, logo: 'Нужен PNG или JPG' }; return; }
  if (file.size > 2 * 1024 * 1024) { serverErrs.value = { ...serverErrs.value, logo: 'Файл больше 2 МБ' }; return; }
  f.logo = await fileToDataUrl(file);
}
function resetForm() { Object.assign(f, JSON.parse(saved.value)); serverErrs.value = {}; saveErr.value = ''; }
async function save() {
  saving.value = true;
  saveErr.value = '';
  serverErrs.value = {};
  try {
    const before = JSON.parse(saved.value);
    const body = {};
    for (const k of Object.keys(f)) if (JSON.stringify(f[k]) !== JSON.stringify(before[k])) body[k] = f[k];
    session.org = await api.orgs.update(orgId.value, body);
    await session.refreshOrg();
    Object.assign(f, snapshot());
    saved.value = JSON.stringify(snapshot());
    justSaved.value = true;
    live.pushToast({ title: 'Настройки сохранены', kind: 'ok' });
  } catch (e) {
    if (e.details?.errors) serverErrs.value = Object.fromEntries(e.details.errors.map((x) => [x.field, x.message]));
    else saveErr.value = e.isNetwork ? 'Нет связи с сервером, изменения не сохранены' : e.message;
  } finally {
    saving.value = false;
  }
}
onBeforeRouteLeave((to) => {
  if (dirty.value && canEdit.value && to.name !== 'settings') return window.confirm('Есть несохранённые изменения. Уйти без сохранения?');
  return true;
});

async function onOrgDeleted() {
  showDeleteOrg.value = false;
  live.disconnect();
  session.org = null;
  await session.load(true);
  router.replace({ name: 'orgs' });
}
const baseModal = ref(null);
const modals = useModals();
const basesMap = ref(null);
const focusedBase = ref(null);
function focusBase(b, fly = true) {
  if (!b) return;
  focusedBase.value = b.id;
  if (fly) basesMap.value?.flyTo(b.lat, b.lng, 15);
  document.getElementById('base-row-' + b.id)?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
}
const baseDelete = ref(null);
const showDeleteOrg = ref(false);
</script>
