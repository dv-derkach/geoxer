// Живые данные организации: позиции, статусы, уведомления (Server-Sent Events).
import { defineStore } from 'pinia';
import { api } from '../api/index.js';
import { useSession } from './session.js';

let es = null;
let reconnectTimer = null;

export const useLive = defineStore('live', {
  state: () => ({
    orgId: null,
    connected: false,
    everConnected: false,
    lostAt: null,
    snapshot: null,
    receivedAt: 0,
    versions: { orders: 0, routes: 0, members: 0, org: 0, bases: 0 },
    toasts: [],
    orgDeleted: false
  }),
  getters: {
    items: (s) => s.snapshot?.items || [],
    alerts: (s) => s.snapshot?.alerts || [],
    today: (s) => s.snapshot?.date || null,
    offsetMin: (s) => s.snapshot?.serverOffsetMin ?? useSession().org?.utcOffsetMin ?? 300
  },
  actions: {
    now() {
      if (!this.snapshot) return Date.now();
      return Date.parse(this.snapshot.serverTime) + (Date.now() - this.receivedAt);
    },
    connect(orgId) {
      if (this.orgId === orgId && es) return;
      this.disconnect();
      this.orgId = orgId;
      this.snapshot = null;
      this.everConnected = false;
      this.orgDeleted = false;
      this.open();
    },
    open() {
      const orgId = this.orgId;
      es = new EventSource(api.live.streamUrl(orgId));
      es.addEventListener('open', () => {
        this.connected = true;
        this.everConnected = true;
        this.lostAt = null;
      });
      es.addEventListener('live', (ev) => {
        this.snapshot = JSON.parse(ev.data);
        this.receivedAt = Date.now();
        this.connected = true;
      });
      es.addEventListener('changed', (ev) => {
        const d = JSON.parse(ev.data);
        if (d.deleted) this.orgDeleted = true;
        if (d.scope in this.versions) this.versions[d.scope]++;
        if (d.scope === 'orders') this.versions.routes++;
        if (d.scope === 'bases' || d.scope === 'members') { this.versions.routes++; }
      });
      es.addEventListener('route_updated', () => {
        this.versions.routes++;
        this.versions.orders++;
      });
      es.addEventListener('alert', (ev) => {
        const a = JSON.parse(ev.data);
        this.pushToast({ title: a.title, text: a.text, kind: a.kind });
      });
      es.addEventListener('error', () => {
        this.connected = false;
        if (!this.lostAt) this.lostAt = Date.now();
        if (es && es.readyState === EventSource.CLOSED) {
          es = null;
          clearTimeout(reconnectTimer);
          reconnectTimer = setTimeout(() => { if (this.orgId === orgId) this.open(); }, 3000);
        }
      });
    },
    disconnect() {
      clearTimeout(reconnectTimer);
      if (es) es.close();
      es = null;
      this.orgId = null;
      this.connected = false;
    },
    pushToast(t) {
      const id = Math.random().toString(36).slice(2);
      this.toasts.push({ id, ...t });
      setTimeout(() => this.dropToast(id), 8000);
      if (this.toasts.length > 4) this.toasts.shift();
    },
    dropToast(id) {
      this.toasts = this.toasts.filter((t) => t.id !== id);
    }
  }
});
