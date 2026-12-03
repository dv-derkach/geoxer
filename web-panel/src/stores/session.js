// Сессия: пользователь, его организации и текущая организация панели.
import { defineStore } from 'pinia';
import { api } from '../api/index.js';

const LAST_ORG = 'geoxer:lastOrg';
const store = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* приватный режим */ } }
};

export const useSession = defineStore('session', {
  state: () => ({
    user: null,
    orgs: [],
    loaded: false,
    org: null, // полные данные текущей организации (настройки, права)
    server: null
  }),
  getters: {
    panelOrgs: (s) => s.orgs.filter((o) => o.status === 'active' && o.role !== 'employee'),
    activeOrgs: (s) => s.orgs.filter((o) => o.status === 'active'),
    perms: (s) => s.org?.permissions || {},
    lastOrgId: () => store.get(LAST_ORG)
  },
  actions: {
    async load(force = false) {
      if (this.loaded && !force) return this.user;
      try {
        const s = await api.auth.session();
        this.user = s.user;
        this.orgs = s.orgs;
      } catch (e) {
        if (e.status !== 401) throw e;
        this.user = null;
        this.orgs = [];
      }
      this.loaded = true;
      return this.user;
    },
    async loadServer() {
      if (!this.server) {
        try { this.server = await api.server(); } catch { this.server = { host: location.host }; }
      }
      return this.server;
    },
    async login(email, password, remember) {
      const s = await api.auth.login(email, password, remember);
      this.user = s.user;
      this.orgs = s.orgs;
      this.loaded = true;
      return s;
    },
    setFromAuth(user, orgs) {
      this.user = user;
      if (orgs) this.orgs = orgs;
      this.loaded = true;
    },
    async logout() {
      try { await api.auth.logout(); } catch { /* всё равно выходим */ }
      this.reset();
    },
    reset() {
      this.user = null;
      this.orgs = [];
      this.org = null;
      this.loaded = true;
    },
    async openOrg(orgId) {
      if (this.org?.id === orgId) return this.org;
      this.org = await api.orgs.get(orgId);
      store.set(LAST_ORG, orgId);
      return this.org;
    },
    async refreshOrg() {
      if (!this.org) return;
      this.org = await api.orgs.get(this.org.id);
      const i = this.orgs.findIndex((x) => x.id === this.org.id);
      if (i >= 0) this.orgs[i] = { ...this.orgs[i], name: this.org.name, logo: this.org.logo, initials: this.org.initials };
    },
    rememberOrg(orgId) {
      store.set(LAST_ORG, orgId);
    }
  }
});
