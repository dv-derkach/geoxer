<template>
  <div class="flex min-h-screen flex-col bg-bg lg:flex-row">
    <AppSidebar />
    <main class="flex min-w-0 flex-1 flex-col gap-4 p-4 lg:px-6 lg:pt-5 lg:pb-8">
      <div v-if="error" class="card p-[18px] max-w-140">
        <h1 class="font-head text-[22px] mb-2">{{ error.title }}</h1>
        <p class="text-muted mt-0 mb-3.5 mx-0">{{ error.text }}</p>
        <RouterLink to="/orgs" class="btn btn-primary">К списку организаций</RouterLink>
      </div>
      <RouterView v-else-if="session.org?.id === route.params.orgId" />
      <div v-else class="text-muted flex items-center gap-2.5"><LoaderCircle :size="20" class="animate-spin" />Загружаем организацию…</div>
    </main>
    <ModalHost v-if="session.org?.id === route.params.orgId" />
    <div class="fixed right-5 bottom-5 z-[80] flex w-[min(380px,calc(100vw-32px))] flex-col gap-2.5" aria-live="polite">
      <div v-for="t in live.toasts" :key="t.id" class="flex animate-toast gap-3 rounded-xl border border-line bg-white px-3.5 py-3 shadow-pop" role="status">
        <component class="flex-none mt-px" :is="toastIcon(t.kind)" :size="20" :color="toastColor(t.kind)" />
        <div class="flex-1 flex flex-col gap-0.5"><span class="font-semibold">{{ t.title }}</span><span v-if="t.text" class="text-[13px] leading-[1.4] text-muted">{{ t.text }}</span></div>
        <button type="button" class="icon-btn w-7 h-7" aria-label="Скрыть" @click="live.dropToast(t.id)"><X :size="16" /></button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { LoaderCircle, X, TriangleAlert, Navigation, CircleAlert, Clock, CircleCheck, Info } from 'lucide-vue-next';
import AppSidebar from '../../components/AppSidebar.vue';
import ModalHost from '../../components/ModalHost.vue';
import { useSession } from '../../stores/session.js';
import { useLive } from '../../stores/live.js';

const route = useRoute();
const router = useRouter();
const session = useSession();
const live = useLive();
const error = ref(null);

async function open(orgId) {
  error.value = null;
  try {
    await session.openOrg(orgId);
    live.connect(orgId);
  } catch (e) {
    if (e.code === 'panel_forbidden') error.value = { title: 'В панели вам пока нечего открыть', text: 'В этой организации у вас роль «Сотрудник». Заказы и маршрут доступны в мобильном приложении Geoxer.' };
    else if (e.status === 403 || e.status === 404) error.value = { title: 'Организация недоступна', text: 'Вы не состоите в этой организации или её удалили.' };
    else error.value = { title: 'Сервер не отвечает', text: 'Проверьте интернет и обновите страницу.' };
  }
}
watch(() => route.params.orgId, (id) => id && open(id), { immediate: true });

watch(() => live.versions.org, () => session.refreshOrg().catch(() => {}));
watch(() => live.orgDeleted, async (d) => {
  if (!d) return;
  live.disconnect();
  await session.load(true);
  error.value = { title: 'Организация удалена', text: 'Владелец удалил эту организацию. Ваш профиль на сервере остался, другие организации доступны.' };
});

onBeforeUnmount(() => live.disconnect());

function closeProfile() {
  const q = { ...route.query };
  delete q.profile;
  router.replace({ query: q });
}

const toastIcon = (k) => ({ deviation: Navigation, late: Clock, failed: CircleAlert, autoclosed: TriangleAlert, ok: CircleCheck }[k] || Info);
const toastColor = (k) => ({ deviation: '#1D4ED8', late: '#C2410C', failed: '#B91C1C', autoclosed: '#C2410C', ok: '#15803D' }[k] || '#475569');
</script>
