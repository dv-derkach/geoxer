<template>
  <AuthShell :width="480">
    <div class="flex gap-3 items-center">
      <UserAvatar :initials="session.user.initials" :photo="session.user.photo" :size="44" />
      <span class="flex-1 min-w-0 flex flex-col gap-0.5">
        <span class="font-semibold">{{ session.user.name }}</span><span class="hint">{{ session.user.email }}</span>
      </span>
      <a class="font-semibold text-sm" href="#" @click.prevent="logout">Выйти</a>
    </div>

    <div v-if="session.panelOrgs.length" class="flex flex-col gap-4">
      <div class="flex flex-col gap-1.5">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Выберите организацию</h1>
        <p class="m-0 leading-normal text-muted">Вы состоите в нескольких организациях. Переключиться можно потом в меню панели, заново входить не нужно.</p>
      </div>
      <ul class="m-0 flex list-none flex-col gap-2 p-0">
        <li v-for="o in session.orgs" :key="o.id">
          <RouterLink v-if="o.status === 'active' && o.role !== 'employee'" :to="{ name: 'map', params: { orgId: o.id } }" class="flex items-center gap-3 rounded-[14px] border border-line p-3 text-inherit no-underline hover:text-inherit [&.last]:border-2 [&.last]:border-primary [&.last]:bg-primary-soft [&.last]:p-[11px] [&.off]:bg-soft-2 [&:is(a)]:hover:border-primary-200 [&:is(a)]:hover:bg-soft-2" :class="{ last: o.id === last }">
            <OrgMark :org="o" />
            <span class="flex min-w-0 flex-1 flex-col gap-0.5"><span class="font-semibold">{{ o.name }}</span><span class="hint">{{ ROLE_LABEL[o.role] }}<template v-if="o.id === last"> · в прошлый раз в этом браузере</template></span></span>
            <ChevronRight :size="20" color="#475569" />
          </RouterLink>
          <div v-else class="flex items-center gap-3 rounded-[14px] border border-line p-3 text-inherit no-underline hover:text-inherit [&.last]:border-2 [&.last]:border-primary [&.last]:bg-primary-soft [&.last]:p-[11px] [&.off]:bg-soft-2 [&:is(a)]:hover:border-primary-200 [&:is(a)]:hover:bg-soft-2 off" aria-disabled="true">
            <OrgMark :org="o" :dim="o.status === 'active'" />
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span class="font-semibold text-ink-2">{{ o.name }}</span>
              <span v-if="o.status === 'removed'" class="hint err">Вас исключили из организации</span>
              <span v-else class="hint">Сотрудник · работает только в мобильном приложении</span>
            </span>
          </div>
        </li>
      </ul>
      <p class="hint m-0">Если организация одна, этот шаг пропускается и панель открывается сразу.</p>
    </div>

    <div v-else class="flex flex-col items-center gap-3.5 py-2 text-center">
      <div class="flex size-16 items-center justify-center rounded-full bg-soft"><Building2 :size="30" color="#475569" /></div>
      <template v-if="session.activeOrgs.length">
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">В панели вам пока нечего открыть</h1>
        <p class="m-0 leading-normal text-muted">Во всех ваших организациях у вас роль «Сотрудник». Заказы и маршрут доступны в мобильном приложении Geoxer, войдите туда с этим же email и паролем.</p>
      </template>
      <template v-else>
        <h1 class="font-head text-[26px] leading-[1.2] font-extrabold">Вы пока не состоите ни в одной организации</h1>
        <p class="m-0 leading-normal text-muted">Учётная запись есть, но организаций в ней нет: вас исключили или вы ещё не приняли приглашение. Попросите оператора компании прислать приглашение на {{ session.user.email }}.</p>
      </template>
      <RouterLink to="/register" class="btn btn-lg btn-block">Зарегистрировать свою организацию</RouterLink>
    </div>

    <template v-if="session.panelOrgs.length" #after>Нужна ещё одна организация? <RouterLink class="font-semibold" to="/register">Зарегистрировать</RouterLink></template>
  </AuthShell>
</template>

<script setup>
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { Building2, ChevronRight } from 'lucide-vue-next';
import AuthShell from '../../components/AuthShell.vue';
import OrgMark from '../../components/OrgMark.vue';
import UserAvatar from '../../components/UserAvatar.vue';
import { useSession } from '../../stores/session.js';
import { ROLE_LABEL } from '../../lib/format.js';

const session = useSession();
const router = useRouter();
const last = computed(() => session.lastOrgId);

async function logout() {
  await session.logout();
  router.replace({ name: 'login' });
}
</script>
