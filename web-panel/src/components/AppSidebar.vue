<template>
  <nav
    class="relative flex w-full flex-none flex-row flex-wrap items-center gap-1.5 bg-side px-3 py-2.5 text-[#E2E8F0] lg:sticky lg:top-0 lg:h-screen lg:w-[260px] lg:flex-col lg:flex-nowrap lg:items-stretch lg:self-start lg:px-3.5 lg:py-5"
    aria-label="Основное меню"
  >
    <RouterLink :to="{ name: 'map', params: { orgId } }" class="px-2 py-1 text-white no-underline hover:text-white lg:pb-[18px]" aria-label="Geoxer — карта"><GxLogo light /></RouterLink>
    <RouterLink
      v-for="it in items"
      :key="it.name"
      :to="{ name: it.name, params: { orgId } }"
      class="flex items-center gap-3 rounded-[10px] px-2.5 py-2 no-underline lg:px-3 lg:py-2.5"
      :class="isActive(it) ? 'bg-side-2 font-semibold text-white hover:text-white' : 'text-side-text hover:bg-side-2/60 hover:text-white'"
      :aria-current="isActive(it) ? 'page' : undefined"
    >
      <component :is="it.icon" :size="18" stroke-width="1.8" aria-hidden="true" />{{ it.label }}
    </RouterLink>
    <div class="hidden lg:mt-auto lg:block"></div>

    <div
      v-if="menuOpen"
      ref="menuEl"
      role="menu"
      aria-label="Организации"
      class="animate-pop-in absolute top-[60px] right-3 z-40 flex w-80 flex-col gap-0.5 rounded-xl bg-white p-1.5 text-ink shadow-menu-dark lg:static lg:mx-[-4px] lg:mb-1.5 lg:w-auto"
      @keydown.esc="closeMenu"
    >
      <template v-for="o in session.orgs.filter((x) => x.status === 'active')" :key="o.id">
        <RouterLink
          v-if="o.role !== 'employee'"
          :to="{ name: 'map', params: { orgId: o.id } }"
          role="menuitem"
          class="flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-ink no-underline hover:text-ink"
          :class="o.id === orgId ? 'bg-primary-soft' : 'hover:bg-soft'"
          @click="closeMenu"
        >
          <OrgMark :org="o" :size="32" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="truncate font-semibold">{{ o.name }}</span><span class="truncate text-xs text-muted">{{ ROLE_LABEL[o.role] }}</span></span>
          <Check v-if="o.id === orgId" :size="16" color="#1D4ED8" stroke-width="2.6" />
        </RouterLink>
        <div v-else class="flex items-center gap-2.5 rounded-lg px-2.5 py-2 opacity-70">
          <OrgMark :org="o" :size="32" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="truncate font-semibold">{{ o.name }}</span><span class="truncate text-xs text-muted">Сотрудник · только в приложении</span></span>
        </div>
      </template>
      <span class="my-1 h-px bg-line"></span>
      <RouterLink :to="{ query: { ...route.query, profile: '1' } }" role="menuitem" :class="mi" @click="closeMenu"><UserRound :size="18" />Настройки профиля</RouterLink>
      <button type="button" role="menuitem" :class="miBase + ' font-semibold text-danger hover:bg-danger-soft hover:text-danger'" @click="logout"><LogOut :size="18" />Выйти</button>
    </div>

    <button
      ref="switchEl"
      type="button"
      class="ml-auto flex items-center gap-2.5 rounded-[10px] border-0 p-2.5 text-left text-side-text hover:bg-side-2 lg:ml-0 lg:w-full lg:border-t lg:border-side-2"
      :class="{ 'bg-side-2': menuOpen }"
      aria-haspopup="menu"
      :aria-expanded="menuOpen"
      @click="menuOpen = !menuOpen"
    >
      <UserAvatar :initials="session.user?.initials" :photo="session.user?.photo" :size="34" />
      <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="truncate font-semibold text-white">{{ session.user?.name }}</span><span class="truncate text-[13px] text-quiet">{{ current.name }} · {{ ROLE_LABEL[current.role] }}</span></span>
      <ChevronsUpDown :size="16" />
    </button>
  </nav>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Map as MapIcon, ClipboardList, CalendarDays, Users, Settings, ChevronsUpDown, Check, UserRound, LogOut } from 'lucide-vue-next';
import GxLogo from './GxLogo.vue';
import OrgMark from './OrgMark.vue';
import UserAvatar from './UserAvatar.vue';
import { useSession } from '../stores/session.js';
import { useLive } from '../stores/live.js';
import { ROLE_LABEL } from '../lib/format.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const orgId = computed(() => route.params.orgId);
const current = computed(() => session.org || session.orgs.find((o) => o.id === orgId.value) || { name: '', initials: '', color: {} });
const miBase = 'flex min-h-10 w-full items-center gap-2.5 rounded-lg border-0 bg-transparent px-2.5 text-left no-underline';
const mi = miBase + ' font-semibold text-ink hover:bg-soft hover:text-ink';

const items = [
  { name: 'map', label: 'Карта', icon: MapIcon },
  { name: 'orders', label: 'Заказы', icon: ClipboardList },
  { name: 'shifts', label: 'Смены', icon: CalendarDays, also: ['shift', 'shifts-board'] },
  { name: 'employees', label: 'Сотрудники', icon: Users },
  { name: 'settings', label: 'Настройки', icon: Settings }
];
const isActive = (it) => route.name === it.name || it.also?.includes(route.name);

const menuOpen = ref(false);
const menuEl = ref(null);
const switchEl = ref(null);
const closeMenu = () => (menuOpen.value = false);
function onDoc(e) {
  if (!menuOpen.value) return;
  if (menuEl.value?.contains(e.target) || switchEl.value?.contains(e.target)) return;
  menuOpen.value = false;
}
onMounted(() => document.addEventListener('mousedown', onDoc));
onBeforeUnmount(() => document.removeEventListener('mousedown', onDoc));

async function logout() {
  closeMenu();
  live.disconnect();
  await session.logout();
  router.replace({ name: 'login' });
}
</script>
