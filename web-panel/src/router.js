import { createRouter, createWebHistory } from 'vue-router';
import { useSession } from './stores/session.js';

const routes = [
  { path: '/login', name: 'login', component: () => import('./views/auth/LoginView.vue'), meta: { guest: true } },
  { path: '/register', name: 'register', component: () => import('./views/auth/RegisterView.vue'), meta: { public: true } },
  { path: '/register/confirm/:token', name: 'register-confirm', component: () => import('./views/auth/RegisterConfirmView.vue'), meta: { public: true } },
  { path: '/reset/:token', name: 'reset', component: () => import('./views/auth/ResetView.vue'), meta: { public: true } },
  { path: '/join/:token', name: 'join', component: () => import('./views/auth/JoinView.vue'), meta: { public: true } },
  { path: '/orgs', name: 'orgs', component: () => import('./views/auth/OrgSelectView.vue'), meta: { auth: true } },
  { path: '/dev/mail', name: 'mailbox', component: () => import('./views/dev/MailboxView.vue'), meta: { public: true } },
  {
    path: '/org/:orgId',
    component: () => import('./views/panel/PanelLayout.vue'),
    meta: { auth: true },
    children: [
      { path: '', name: 'map', component: () => import('./views/panel/MapPage.vue') },
      { path: 'orders', name: 'orders', component: () => import('./views/panel/OrdersPage.vue') },
      { path: 'shifts', name: 'shifts', component: () => import('./views/panel/ShiftsPage.vue') },
      { path: 'shifts/board', name: 'shifts-board', component: () => import('./views/panel/ShiftsBoardPage.vue') },
      { path: 'shifts/:shiftId', name: 'shift', component: () => import('./views/panel/ShiftPage.vue') },
      { path: 'employees', name: 'employees', component: () => import('./views/panel/EmployeesPage.vue') },
      { path: 'settings/:tab(org|bases|tracking)?', name: 'settings', component: () => import('./views/panel/SettingsPage.vue') }
    ]
  },
  { path: '/', name: 'home', component: { render: () => null }, meta: { auth: true, home: true } },
  { path: '/:pathMatch(.*)*', name: 'notfound', component: () => import('./views/NotFound.vue'), meta: { public: true } }
];

export const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 })
});

// Куда вести пользователя после входа.
export function homeFor(session) {
  const orgs = session.panelOrgs;
  if (orgs.length === 1 && session.activeOrgs.length === 1) return { name: 'map', params: { orgId: orgs[0].id } };
  const last = session.lastOrgId;
  if (orgs.length === 1) return { name: 'map', params: { orgId: orgs[0].id } };
  return { name: 'orgs', query: last ? { last } : {} };
}

router.beforeEach(async (to) => {
  const session = useSession();
  if (to.meta.public) return true;
  try {
    await session.load();
  } catch {
    // сервер недоступен — пусть страница сама покажет ошибку
    if (to.meta.guest) return true;
    return { name: 'login', query: { next: to.fullPath, unreachable: '1' } };
  }
  if (to.meta.guest) return session.user ? homeFor(session) : true;
  if (to.matched.some((r) => r.meta.auth) && !session.user) {
    return { name: 'login', query: to.fullPath !== '/' ? { next: to.fullPath } : {} };
  }
  if (to.meta.home) return homeFor(session);
  return true;
});
