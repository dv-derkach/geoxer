// HTTP-клиент панели. Все запросы идут на относительный /api — в разработке Vite
// проксирует его на api-server, в продакшене тот же путь отдаёт nginx.

export class ApiError extends Error {
  constructor(status, code, message, details) {
    super(message || 'Ошибка запроса');
    this.status = status;
    this.code = code;
    this.details = details || {};
  }
  get field() {
    return this.details.field;
  }
  get isNetwork() {
    return this.status === 0;
  }
}

const listeners = new Set();
/** Подписка на 401 — сессия истекла. */
export function onUnauthorized(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export async function request(method, path, { body, query, signal, silent401 = false } = {}) {
  let url = '/api' + path;
  if (query) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) if (v !== undefined && v !== null && v !== '') qs.set(k, v);
    const s = qs.toString();
    if (s) url += '?' + s;
  }
  let res;
  try {
    res = await fetch(url, {
      method,
      signal,
      credentials: 'same-origin',
      headers: body !== undefined ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' },
      body: body !== undefined ? JSON.stringify(body) : undefined
    });
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    throw new ApiError(0, 'network', 'Сервер не отвечает');
  }
  if (res.status === 204) return null;
  let data = null;
  const text = await res.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = null; }
  }
  if (!res.ok) {
    const err = data?.error || {};
    if (res.status >= 502 && !err.code) throw new ApiError(0, 'network', 'Сервер не отвечает');
    const e = new ApiError(res.status, err.code || 'http_' + res.status, err.message, err.details);
    if (res.status === 401 && !silent401) listeners.forEach((fn) => fn(e));
    throw e;
  }
  return data;
}

export const http = {
  get: (p, o) => request('GET', p, o),
  post: (p, body, o) => request('POST', p, { ...o, body: body ?? {} }),
  put: (p, body, o) => request('PUT', p, { ...o, body: body ?? {} }),
  patch: (p, body, o) => request('PATCH', p, { ...o, body: body ?? {} }),
  del: (p, body, o) => request('DELETE', p, { ...o, body })
};
