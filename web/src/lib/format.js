// Форматирование для русского интерфейса.

const MONTHS_GEN = ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря'];
const WEEKDAYS = ['Воскресенье', 'Понедельник', 'Вторник', 'Среда', 'Четверг', 'Пятница', 'Суббота'];

export function plural(n, [one, few, many]) {
  const a = Math.abs(n) % 100, b = a % 10;
  if (a > 10 && a < 20) return many;
  if (b > 1 && b < 5) return few;
  if (b === 1) return one;
  return many;
}
export const pl = (n, forms) => `${n} ${plural(n, forms)}`;

export function parseDate(d) {
  const [y, m, day] = d.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, day));
}
export function addDays(d, n) {
  const x = parseDate(d);
  x.setUTCDate(x.getUTCDate() + n);
  return x.toISOString().slice(0, 10);
}
export function dayMonth(d) {
  const x = parseDate(d);
  return `${x.getUTCDate()} ${MONTHS_GEN[x.getUTCMonth()]}`;
}
export function dayLabel(d, today) {
  if (!d) return '';
  if (d === today) return `Сегодня, ${dayMonth(d)}`;
  if (today && d === addDays(today, -1)) return `Вчера, ${dayMonth(d)}`;
  if (today && d === addDays(today, 1)) return `Завтра, ${dayMonth(d)}`;
  return `${WEEKDAYS[parseDate(d).getUTCDay()]}, ${dayMonth(d)}`;
}
export function shortDate(d) {
  const x = parseDate(d);
  return `${x.getUTCDate()} ${MONTHS_GEN[x.getUTCMonth()].slice(0, 3)}.`;
}

// Время в часовом поясе организации (смещение в минутах).
export function hm(isoStr, offsetMin = 180) {
  if (!isoStr) return '';
  const d = new Date(Date.parse(isoStr) + offsetMin * 60000);
  return `${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')}`;
}
export function localDate(isoStr, offsetMin = 180) {
  return new Date(Date.parse(isoStr) + offsetMin * 60000).toISOString().slice(0, 10);
}
export function dateTimeLabel(isoStr, offsetMin = 180) {
  const d = localDate(isoStr, offsetMin);
  return `${dayMonth(d)} в ${hm(isoStr, offsetMin)}`;
}

export function km(m) {
  if (m == null) return '—';
  if (m < 1000) return `${Math.round(m)} м`;
  return `${(m / 1000).toFixed(1).replace('.', ',')} км`;
}
export function duration(min) {
  if (min == null) return '—';
  const h = Math.floor(min / 60), m = Math.round(min % 60);
  if (!h) return `${m} мин`;
  return m ? `${h} ч ${m} мин` : `${h} ч`;
}
export const pad2 = (n) => String(n).padStart(2, '0');
export const orderNo = (n) => `№ ${pad2(n)}`;
export const ordinal = (n) => `${n}-й`;

export function windowLabel(o) {
  if (!o.windowFrom) return 'Без окна';
  if (o.exact) return `Точно в ${o.windowFrom}`;
  return `${o.windowFrom}–${o.windowTo}`;
}
export function windowShort(o) {
  if (!o.windowFrom) return 'без окна';
  if (o.exact) return `точно в ${o.windowFrom}`;
  return `окно ${o.windowFrom}–${o.windowTo}`;
}

export const ROLE_LABEL = { owner: 'Владелец', admin: 'Администратор', operator: 'Оператор', analyst: 'Аналитик', employee: 'Сотрудник' };
export const ROLE_OPTION = { employee: 'Сотрудник (мобильное приложение)', operator: 'Оператор', analyst: 'Аналитик', admin: 'Администратор' };

export const ORDER_STATUS = {
  created: { label: 'Создан', cls: 'pill' },
  assigned: { label: 'Назначен', cls: 'pill pill-blue' },
  enroute: { label: 'В пути', cls: 'pill pill-primary' },
  done: { label: 'Выполнен', cls: 'pill pill-green' },
  failed: { label: 'Не выполнен', cls: 'pill pill-red' },
  cancelled: { label: 'Отменён', cls: 'pill pill-muted pill-strike' }
};

// Статусы смены.
export const SHIFT_STATUS = {
  draft: { label: 'Черновик', cls: 'pill' },
  ready: { label: 'К выполнению', cls: 'pill pill-blue' },
  active: { label: 'Идёт', cls: 'pill pill-green' },
  done: { label: 'Завершена', cls: 'pill pill-gray' },
  cancelled: { label: 'Отменена', cls: 'pill pill-red' }
};
// «Смена № 12» или «Смена № 12 · Вечерняя Заречная», если у смены есть название.
export const shiftNo = (s) => `Смена № ${s.number}`;
export const shiftTitle = (s) => (s?.name ? `${shiftNo(s)} · ${s.name}` : shiftNo(s));

// Цвет сотрудника на карте по статусу.
export const STATUS_COLOR = {
  moving: '#1D4ED8', idle: '#1D4ED8', at_stop: '#15803D', late: '#C2410C', offline: '#64748B',
  not_started: '#94A3B8', no_orders: '#94A3B8', finished: '#15803D', autoclosed: '#94A3B8'
};

// Строка «Сейчас» для сотрудника на смене.
export function liveText(item, nowMs) {
  const sinceMin = (iso) => Math.max(0, Math.round((nowMs - Date.parse(iso)) / 60000));
  switch (item.status) {
    case 'offline': return { text: `Нет связи ${sinceMin(item.lastSeenAt)} мин`, tone: 'gray' };
    case 'late': return { text: `Отстаёт на ${item.behindMin} мин`, tone: 'warn' };
    case 'at_stop': return { text: `На точке №${item.next?.seq ?? ''} · ${sinceMin(item.atStopSince)} мин`, tone: 'ok' };
    case 'moving': return item.next ? { text: `В пути к №${item.next.seq} · прибытие ${item.next.eta}`, tone: 'blue' } : { text: 'Возвращается на базу', tone: 'blue' };
    case 'idle': return { text: 'На смене, заказов нет', tone: 'blue' };
    case 'not_started': return { text: `Смена не начата · с ${item.shiftStart}`, tone: 'muted' };
    case 'no_orders': return { text: 'Нет заказов на день', tone: 'muted' };
    case 'finished': return { text: `Смена завершена в ${hm(item.endedAt, item.serverOffsetMin)}`, tone: 'ok' };
    case 'autoclosed': return { text: 'Смена закрыта автоматически', tone: 'warn' };
    default: return { text: '', tone: 'muted' };
  }
}
export const TONE_COLOR = { blue: '#1E40AF', ok: '#166534', warn: '#9A3412', gray: '#334155', muted: '#475569' };
export const TONE_DOT = { blue: '#1D4ED8', ok: '#15803D', warn: '#C2410C', gray: '#64748B', muted: '#CBD5E1' };

export function fileToDataUrl(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result);
    r.onerror = reject;
    r.readAsDataURL(file);
  });
}
