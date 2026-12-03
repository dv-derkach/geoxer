import { createApp } from 'vue';
import { createPinia } from 'pinia';
import 'maplibre-gl/dist/maplibre-gl.css';
import './styles/main.css';
import App from './App.vue';
import { router } from './router.js';
import { onUnauthorized } from './api/client.js';
import { useSession } from './stores/session.js';

const app = createApp(App);
app.use(createPinia());
app.use(router);

// Сессия истекла или пароль сменили на другом устройстве — возвращаем на вход.
onUnauthorized(() => {
  const session = useSession();
  session.reset();
  const cur = router.currentRoute.value;
  if (!cur.meta.public && cur.name !== 'login') router.replace({ name: 'login', query: { next: cur.fullPath, expired: '1' } });
});

app.mount('#app');
