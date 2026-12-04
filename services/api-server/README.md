# api-server — сервер Geoxer

Сервер Geoxer на Go: API веб-панели и мобильного приложения строго по общему контракту
[`openapi.yaml`](../../openapi.yaml) (в корне репозитория `geoxer`), живые данные (SSE), свой граф дорог
из OpenStreetMap и свой алгоритм маршрута. База — PostgreSQL + PostGIS (pgx, схему создают миграции
сервера), геокодер — Photon, письма — внешний SMTP. Сервер сам раздаёт карту (`/map/`: стиль,
векторные тайлы PMTiles, шрифты).

Часть монорепозитория `geoxer`: база — [`../postgres`](../postgres), геокодер — [`../photon`](../photon),
панель — [`../../web`](../../web), запуск — общий [`compose.yaml`](../../compose.yaml) в корне.

## Запуск (Docker Compose, из корня репозитория)

На macOS Docker и Docker Compose стоят через **OrbStack** (если `docker` не отвечает: `open -a OrbStack`).

```bash
cd ../..                         # корень репозитория geoxer
cp .env.example .env             # SMTP_* или GEOXER_DEMO=true
./deploy/prepare-region-data.sh  # данные региона перед первым запуском
docker compose up -d --build     # всё; только сервер: docker compose up -d --build api-server
```

API и карта: <http://localhost:8080/api/server>, <http://localhost:8080/map/style.json>; панель —
<http://localhost:8000>. В демо-режиме (`GEOXER_DEMO=true`) вход `a.smirnova@sevpochta.ru` / `demo1234`
(оператор) или `s.kuznetsov@sevpochta.ru` / `demo1234` (владелец).

В Compose сервис `api-server` берёт граф и карту из `data/` в корне (`/data` в контейнере), базу — из
`DATABASE_URL` (по умолчанию сервис `postgres`), геокодер — из `GEOXER_PHOTON_URL` (по умолчанию сервис
`photon`). На другой машине: `docker compose up -d --no-deps api-server` и адреса в `.env` (см. корневой README).

- **`GEOXER_PUBLIC_URL`** — адрес, по которому люди открывают панель: из него ссылки в письмах и адрес
  сервера для приложения в `geoxer://join?server=…`.
- **Приложение** работает и через адрес панели, и прямо с адресом API: оба отдают `/api` и `/map`.
- Перед API на своей машине можно поставить любой прокси с HTTPS; SSE
  (`/api/orgs/{orgId}/live/stream`) — без буферизации.

### Подготовка данных региона

Администратор запускает `./deploy/prepare-region-data.sh` вручную из корня репозитория перед
первым запуском Geoxer. При смене региона или обновлении выгрузки OSM он запускает скрипт
с `--force`. Порядок запуска и обновления описан в [корневом README](../../README.md#подготовка-данных-региона).

Скрипт готовит данные из выгрузки OSM региона (`REGION_URL`, по умолчанию Оренбургская область
с download.openstreetmap.fr). Без `--force` он пропускает шаги, результат которых уже есть.

1. `data/region.osm.pbf` — выгрузка OSM;
2. `data/graph.bin` — граф пешеходных дорожек и улиц (`services/osm-build-graph`, секунды);
3. `data/map/region.pmtiles` — векторные тайлы (Planetiler, схема OpenMapTiles; при первом
   запуске Planetiler скачивает в `data/sources` водоёмы и Natural Earth);
4. `data/map/fonts` — шрифты подписей карты (Noto Sans);
5. индекс Photon — [`services/photon/build-index.sh`](../photon/build-index.sh): временный Nominatim
   импортирует выгрузку, Photon строит из него индекс с языками `ru,en`, Nominatim удаляется.
   Индекс уже есть — шаг пропускается.

Карту отдаёт сам сервер на `/map/` из папки `GEOXER_MAP_DIR` (`data/map`): `region.pmtiles`
(Range-запросы), `fonts/…`, стиль `style.json` — встроенный (`internal/maps/style.json`, свой светлый),
файл `style.json` в папке карты его заменяет без пересборки. Пока тайлов нет, `/map/style.json`
отвечает 404 и панель с приложением показывают растровую карту OSM. Внешних тайловых серверов нет.

## Разработка без Docker

```bash
(cd ../.. && docker compose up -d postgres photon)            # база и геокодер (порты 5432 и 2322 на localhost)
(cd ../osm-build-graph && go run ./cmd/osm-build-graph)        # ../../data/region.osm.pbf → ../../data/graph.bin
GEOXER_DEMO=1 go run ./cmd/server -v                           # API на :8080, граф и карта из ../../data
cd ../../web && npm run dev                                   # панель на :5173, /api и /map → :8080
```

Пути по умолчанию (`../../data/…`) рассчитаны на запуск из папки `services/api-server`.

Без графа сервер работает, но расстояния считает по прямой × 1,3. Без Photon поиск адреса
отвечает `503 geocoder_unavailable` (панель предлагает поставить точку на карте).

## Настройки (переменные окружения)

| Переменная | По умолчанию | |
|---|---|---|
| `GEOXER_ADDR` | `:8080` | адрес HTTP |
| `DATABASE_URL` | `postgres://geoxer:geoxer@localhost:5432/geoxer?sslmode=disable` | |
| `GEOXER_PUBLIC_URL` | `http://localhost:5173` | адрес панели для ссылок в письмах и для приложения (в Compose — `http://localhost:8000`) |
| `GEOXER_API_PORT` | `8080` | только Compose: порт API на машине |
| `GEOXER_SERVER_NAME` | `Geoxer` | название на экране входа |
| `GEOXER_ALLOW_REGISTRATION` | `true` | можно ли регистрировать организации |
| `GEOXER_GRAPH` | `../../data/graph.bin` (в Compose `/data/graph.bin`) | граф дорог |
| `GEOXER_MAP_DIR` | `../../data/map` (в Compose `/data/map`) | карта для `/map/`: `region.pmtiles`, `fonts/`, необязательный `style.json` |
| `GEOXER_PHOTON_URL` | `http://localhost:2322` | геокодер |
| `GEOXER_GEO_BIAS` | центр графа | `lat,lng` — приоритет результатов поиска адреса |
| `SMTP_HOST`, `SMTP_PORT` (587), `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_TLS` | | почта; обязательна вне демо-режима |
| `GEOXER_DEMO` | `false` | демо-режим (см. ниже) |
| `GEOXER_DEMO_START`, `GEOXER_DEMO_SPEED` | `11:20`, `2` | виртуальные часы демо |
| `GEOXER_COOKIE_SECURE` | `false` | cookie только по HTTPS |

### Демо-режим

При **каждом запуске база очищается** и заполняется «Северной почтой» (Оренбург, настоящие адреса)
и ещё тремя организациями. Часы виртуальные
(с 11:20, ×2). Вчерашний день и утро прокручиваются при запуске (секунды), дальше автопилот ведёт
сотрудников по дорогам и шлёт точки через тот же движок, что и приложение: отставание, уход
с маршрута, телефон без сети, невыполненные заказы. Смены, которые отправили к выполнению уже
в демо, автопилот начинает сам, когда наступает время начала. Без SMTP письма видны на
`/dev/mail` панели (`GET /api/dev/mailbox`).

## Как устроено

Пешеходный граф из `.osm.pbf` строит отдельный модуль [osm-build-graph](../osm-build-graph).

```
cmd/server        запуск: настройки, база и миграции, граф, демо
internal/routing  граф (CSR), привязка точки к дороге, Дейкстра, матрица, линии пути
internal/optimize маршрут смены: TSP с мягкими окнами (Held–Karp до 10 точек;
                  вставки + 2-opt/Or-opt + имитация отжига)
internal/server   HTTP API, движок смен (engine.go), SSE (live.go), фоновые задачи,
                  API приложения (app.go), демо (demo_*.go)
internal/db       подключение, миграции (migrations/*.sql), очистка для демо
internal/mail     письма через SMTP
internal/geocode  клиент Photon
internal/geo      геометрия, справочник городов
internal/maps     раздача карты /map/ (стиль, PMTiles, шрифты)
```

- Ошибки — формат контракта `{ "error": { code, message, details } }`.
- Изменения одной организации идут по очереди (замок + транзакция), события SSE рассылаются после фиксации.
- Прибытие на точку, уход с маршрута (расстояние до линии пути по дорогам), прогноз опозданий,
  автозакрытие смен считает сервер по точкам от телефона. Раз в 15 с пересчитываются ETA идущих смен.
- Путь смены хранится по точкам (`track_points`), пройденное расстояние считает PostGIS;
  точки удаляются через `trackRetentionDays` после конца смены.

## API мобильного приложения

Вход: `POST /api/auth/login` с `"client": "app"` → в ответе `token`, дальше заголовок
`Authorization: Bearer <token>`. Роль в организации — «Сотрудник».

| Метод | Путь | |
|---|---|---|
| GET | `/api/app/shifts?date=` | мои смены (к выполнению и идущие, во всех организациях) |
| GET | `/api/app/orgs/{orgId}/shifts/{shiftId}` | смена: точки по порядку, линия маршрута по дорогам, ETA |
| POST | `…/start` `{lat, lng, at?}` | «Начать смену» |
| POST | `…/points` `{points: [{t, lat, lng}]}` | точки пути пачкой (и накопленные без сети) |
| POST | `…/orders/{orderId}/complete` `{done, reason?, comment?, photo?, at?}` | отметка заказа |
| POST | `…/recalculate` | пересчитать маршрут от текущей точки |
| POST | `…/finish` | «Завершить смену» |

Полное описание — тег `app` в [`openapi.yaml`](../../openapi.yaml). Приложение — отдельный репозиторий
`geoxer-app` (на этом Mac — [`../../../geoxer-app`](../../../geoxer-app)). Что сервер отдаёт специально для него:

- CORS на `/api` (`Access-Control-Allow-Origin: *`, без cookie — только Bearer-токен) и на `/map/`
  (Range-запросы к PMTiles, `Content-Range`/`ETag` видны скрипту).
- В ответах `serverTime`: приложение считает время действий по часам сервера (в демо они виртуальные).
- Смена: все заказы, включая отменённые (`cancelReason`), результат отметки (`resultComment`,
  `hasPhoto`), `routeM`, `durationMin`, `routeVersion`, `shiftEndAt`, `autoCloseAt`, `autoClosed`,
  `org` (часовой пояс, срок хранения пути, автозакрытие), `tracking` (интервал точек).
- `/api/app/shifts`: начало и конец маршрута, `timezone`, `today` и `notices` — смены, закрытые
  сервером автоматически за последние сутки (плашка на главном экране приложения).
- Приглашение (`GET /api/invitations/{token}` и `accept`) возвращает `serverUrl` (`GEOXER_PUBLIC_URL`)
  для ссылок `geoxer://join` / `geoxer://connect`.

## Проверка

```bash
go test ./...      # маршрутизация на графе Оренбурга, точность алгоритма маршрута
```
