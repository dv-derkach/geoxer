// Слой запросов: по одной функции на метод контракта (см. ../../../openapi.yaml).
import { http } from './client.js';

const o = (orgId) => `/orgs/${encodeURIComponent(orgId)}`;

export const api = {
  server: () => http.get('/server'),

  auth: {
    login: (email, password, remember) => http.post('/auth/login', { email, password, remember }, { silent401: true }),
    logout: () => http.post('/auth/logout'),
    session: () => http.get('/auth/session', { silent401: true }),
    requestReset: (email) => http.post('/auth/password-reset', { email }),
    checkReset: (token) => http.get(`/auth/password-reset/${token}`),
    confirmReset: (token, password) => http.post(`/auth/password-reset/${token}`, { password })
  },

  registrations: {
    checkName: (name, signal) => http.get('/registrations/check-name', { query: { name }, signal }),
    create: (orgName, email) => http.post('/registrations', { orgName, email }),
    get: (token) => http.get(`/registrations/${token}`),
    confirm: (token, body) => http.post(`/registrations/${token}`, body)
  },

  invitations: {
    get: (token) => http.get(`/invitations/${token}`),
    accept: (token, body) => http.post(`/invitations/${token}/accept`, body)
  },

  me: {
    get: () => http.get('/me'),
    update: (body) => http.patch('/me', body),
    changePassword: (currentPassword, newPassword) => http.post('/me/password', { currentPassword, newPassword })
  },

  orgs: {
    get: (orgId) => http.get(o(orgId)),
    update: (orgId, body) => http.patch(o(orgId), body),
    deletionImpact: (orgId) => http.get(`${o(orgId)}/deletion-impact`),
    remove: (orgId, confirmName, password) => http.del(o(orgId), { confirmName, password })
  },

  bases: {
    list: (orgId) => http.get(`${o(orgId)}/bases`),
    create: (orgId, body) => http.post(`${o(orgId)}/bases`, body),
    update: (orgId, id, body) => http.patch(`${o(orgId)}/bases/${id}`, body),
    remove: (orgId, id, replacement) => http.del(`${o(orgId)}/bases/${id}`, replacement === undefined ? {} : { replacement })
  },

  members: {
    list: (orgId) => http.get(`${o(orgId)}/members`),
    update: (orgId, userId, body) => http.patch(`${o(orgId)}/members/${userId}`, body),
    remove: (orgId, userId) => http.del(`${o(orgId)}/members/${userId}`),
    sendReset: (orgId, userId) => http.post(`${o(orgId)}/members/${userId}/password-reset`),
    invite: (orgId, body) => http.post(`${o(orgId)}/invitations`, body),
    resendInvite: (orgId, id) => http.post(`${o(orgId)}/invitations/${id}/resend`),
    revokeInvite: (orgId, id) => http.del(`${o(orgId)}/invitations/${id}`)
  },

  geocode: {
    search: (q, signal) => http.get('/geocode', { query: { q }, signal }),
    reverse: (lat, lng) => http.get('/geocode/reverse', { query: { lat, lng } })
  },

  orders: {
    list: (orgId, query, signal) => http.get(`${o(orgId)}/orders`, { query, signal }),
    get: (orgId, id) => http.get(`${o(orgId)}/orders/${id}`),
    create: (orgId, body) => http.post(`${o(orgId)}/orders`, body),
    update: (orgId, id, body) => http.patch(`${o(orgId)}/orders/${id}`, body),
    cancel: (orgId, id, reason) => http.post(`${o(orgId)}/orders/${id}/cancel`, { reason })
  },

  shifts: {
    list: (orgId, query, signal) => http.get(`${o(orgId)}/shifts`, { query, signal }),
    get: (orgId, id, signal) => http.get(`${o(orgId)}/shifts/${id}`, { signal }),
    create: (orgId, body) => http.post(`${o(orgId)}/shifts`, body),
    update: (orgId, id, body) => http.patch(`${o(orgId)}/shifts/${id}`, body),
    remove: (orgId, id) => http.del(`${o(orgId)}/shifts/${id}`),
    assignees: (orgId, id) => http.get(`${o(orgId)}/shifts/${id}/assignees`),
    setAssignee: (orgId, id, userId, applyProfile) => http.put(`${o(orgId)}/shifts/${id}/assignee`, { userId, applyProfile }),
    addOrders: (orgId, id, orderIds) => http.post(`${o(orgId)}/shifts/${id}/orders`, { orderIds }),
    removeOrder: (orgId, id, orderId) => http.del(`${o(orgId)}/shifts/${id}/orders/${orderId}`),
    calculate: (orgId, id, dryRun) => http.post(`${o(orgId)}/shifts/${id}/calculate`, { dryRun }),
    send: (orgId, id) => http.post(`${o(orgId)}/shifts/${id}/send`),
    returnToDraft: (orgId, id) => http.post(`${o(orgId)}/shifts/${id}/return`),
    cancel: (orgId, id) => http.post(`${o(orgId)}/shifts/${id}/cancel`),
    ackDeviation: (orgId, id, devId) => http.post(`${o(orgId)}/shifts/${id}/deviations/${devId}/ack`)
  },

  live: {
    snapshot: (orgId) => http.get(`${o(orgId)}/live`),
    streamUrl: (orgId) => `/api${o(orgId)}/live/stream`,
    ackAlert: (orgId, id) => http.post(`${o(orgId)}/alerts/${id}/ack`)
  },

  dev: {
    mailbox: () => http.get('/dev/mailbox'),
    clock: () => http.get('/dev/clock')
  }
};
