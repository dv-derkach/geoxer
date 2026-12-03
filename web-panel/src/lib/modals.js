// Модальные окна панели открываются через параметры адресной строки, поэтому
// их можно открыть с любой страницы и поделиться ссылкой:
//   ?order=<id>                 карточка заказа
//   ?order=<id>&do=edit|cancel|reassign|repeat
//   ?order=new[&orderDate=YYYY-MM-DD]   новый заказ
//   ?base=<id> | ?base=new      настройки базы
//   ?member=<userId> | ?member=invite   настройки сотрудника, приглашение
//   ?profile=1                  профиль
//   ?order=new&orderShift=<shiftId>    новый заказ сразу в смену
//   ?newShift=1[&shiftDate=YYYY-MM-DD] новая смена
//   ?recalc=<shiftId>           рассчитать маршрут идущей смены от текущей точки
import { useRoute, useRouter } from 'vue-router';

export const MODAL_KEYS = ['order', 'do', 'orderDate', 'orderShift', 'base', 'member', 'profile', 'newShift', 'shiftDate', 'recalc'];

export function useModals() {
  const route = useRoute();
  const router = useRouter();
  const clean = () => {
    const q = { ...route.query };
    for (const k of MODAL_KEYS) delete q[k];
    return q;
  };
  return {
    open(key, value = '1', extra = {}) {
      router.push({ query: { ...clean(), [key]: value, ...extra } });
    },
    replace(key, value = '1', extra = {}) {
      router.replace({ query: { ...clean(), [key]: value, ...extra } });
    },
    close() {
      router.replace({ query: clean() });
    }
  };
}
