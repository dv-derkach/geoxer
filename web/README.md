# web — веб-панель Geoxer для компаний

Vue 3 + Vite + Tailwind CSS v4, SPA без SSR. Панель ходит в API только по относительному пути `/api`,
поэтому её можно раздавать отдельно от сервера (любой статический сервер или nginx,
который проксирует `/api` и `/map` на сервер Geoxer).

Часть монорепозитория `geoxer`. API реализует [`../services/api-server`](../services/api-server) (Go) по общему контракту
[`../openapi.yaml`](../openapi.yaml).

## Docker (nginx)

Сервис `web` общего [`compose.yaml`](../compose.yaml): nginx раздаёт сборку и проксирует `/api` (с SSE)
и `/map` (стиль, тайлы PMTiles, шрифты — их отдаёт сервер Geoxer) на адрес из `GEOXER_API_URL`.
На macOS Docker — через OrbStack.

```bash
cd ..                                       # корень репозитория
docker compose up -d --build                # всё, панель на http://localhost:8000
docker compose up -d --build --no-deps web  # только панель, API — по GEOXER_API_URL из .env
```

| Переменная | По умолчанию | |
|---|---|---|
| `GEOXER_API_URL` | `http://api-server:8080` (сервис `api-server` того же Compose) | адрес сервера Geoxer, без `/` в конце; другой сервер — например `https://api.example.ru` |
| `GEOXER_PORT` | `8000` | порт панели на машине |
| `GEOXER_RESOLVER` | `127.0.0.11` (DNS Docker) | DNS, через который nginx заново находит адрес API (после перезапуска контейнера `api-server`) |

Файлы: `Dockerfile` (сборка Node → nginx), `deploy/nginx.conf.template` (адрес API подставляется
при запуске контейнера). Тот же образ можно запустить и без Compose:
`docker run -p 8000:80 -e GEOXER_API_URL=https://api.example.ru -e GEOXER_RESOLVER=1.1.1.1 geoxer-web`.
Адрес API nginx ищет через DNS, поэтому `/etc/hosts` (и `host-gateway` на Linux) он не видит: для API
на той же машине вне Compose укажите IP или имя, которое резолвит DNS (в OrbStack и Docker Desktop
`host.docker.internal` работает).

На сервере Geoxer `GEOXER_PUBLIC_URL` должен быть адресом этой панели: по нему строятся ссылки в письмах
(`/join/…`, `/reset/…`), и мобильное приложение берёт его как адрес сервера.

## Запуск

Нужен Node.js 20.19 или новее (в `.nvmrc` указана 26).

```bash
cd web
npm install
npm run dev        # нужен api-server на :8080 (docker compose up -d в корне или GEOXER_DEMO=1 go run ./cmd/server из services/api-server)
```

Откроется <http://localhost:5173>, Vite проксирует `/api` и `/map` на сервер.

Демо-вход (пароль у всех `demo1234`):

| Email | Роль в «Северной почте» |
|---|---|
| a.smirnova@sevpochta.ru | Оператор (ещё админ в «Быстром курьере», сотрудник в «Городской доставке») |
| s.kuznetsov@sevpochta.ru | Владелец |
| i.lebedeva@sevpochta.ru | Администратор |
| n.orlov@sevpochta.ru | Аналитик (только просмотр) |

Письма (приглашения, подтверждение регистрации, сброс пароля) демо-режим сервера без SMTP не отправляет,
а складывает в почтовый ящик: <http://localhost:5173/dev/mail>. Ссылки из писем
также печатаются в консоль.

## Команды

| Команда | Что делает |
|---|---|
| `npm run dev` | Vite, `/api` и `/map` → `API_TARGET` (по умолчанию `http://localhost:8080`) |
| `npm run build` | сборка в `dist/` |
| `npm run preview` | просмотр сборки с тем же прокси `/api` |

Переменные окружения:

- `API_TARGET` — куда проксировать `/api` и `/map` (по умолчанию `http://localhost:8080`).
- `VITE_TILES_URL` — растровые тайлы, если сервер не отдаёт свою карту `/map/style.json`
  (по умолчанию `tile.openstreetmap.org`).

## Структура фронтенда

```
src/
  api/          HTTP-клиент и функции по методам контракта
  stores/       сессия и текущая организация (Pinia), живые данные по SSE
  components/   карта MapLibre, модальные окна, формы заказов, маршрута, сотрудников, настроек
  views/auth/   вход, регистрация, подтверждение, сброс пароля, приглашение, выбор организации
  views/panel/  Карта, Заказы, Смены (список, Распределение, страница смены), Сотрудники, Настройки
  lib/format.js русские форматы дат, чисел, статусов
  styles/main.css  Tailwind: токены дизайна в @theme и базовые элементы (кнопки, поля, плашки) в слое components
```
