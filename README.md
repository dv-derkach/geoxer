# Geoxer

Сервис для компаний, у которых сотрудники ездят или ходят по адресам (почта, курьеры, выездные мастера).
Компания заводит заказы-адреса, система сама строит каждому сотруднику оптимальный маршрут на день
и распределяет заказы между сотрудниками, а оператор в веб-панели видит всех на карте в реальном времени.

Учебный проект (дипломная работа). Здесь лежит только сам проект: код, архитектура и решения.

## Репозитории

Два репозитория:

- **`geoxer`** (этот) — всё, что стоит на сервере: API, база, геокодер, веб-панель, развёртывание,
  общий контракт API и документация.
- **`geoxer-app`** — мобильное приложение для сотрудников (Vue + Capacitor 8, iOS и Android).
  Ходит в API по контракту [`openapi.yaml`](openapi.yaml) отсюда. На этом Mac — соседняя папка
  [`../geoxer-app`](../geoxer-app).

```
geoxer/
  compose.yaml     один Compose на всё: db, photon, api, web (+ caddy и nominatim по профилям)
  .env.example     все настройки и адреса частей
  openapi.yaml     общий контракт API (панель + приложение)
  api-server/      сервер на Go: API, SSE, граф дорог, маршруты, миграции базы, карта /map; Dockerfile
  web-panel/       веб-панель (Vue + Vite) и nginx; Dockerfile
  geocoder/        Photon: Dockerfile и build-index.sh (индекс через временный Nominatim)
  database/        PostgreSQL 17 + PostGIS: Dockerfile, postgresql.conf, backup.sh / restore.sh
  deploy/          init.sh (подготовка данных OSM), Caddyfile (HTTPS)
  data/            выгрузка OSM, граф, тайлы и шрифты карты (не в git, готовит init.sh)
  docs/            решения, что сделано, дизайн
```

| Часть | Стек | Статус |
|---|---|---|
| Веб-панель (`web-panel/`) | Vue 3 + Vite + Tailwind CSS v4, SPA без SSR, nginx | **Сделана** |
| Сервер (`api-server/`) | Go (свой граф дорог из OSM, свой алгоритм маршрута), pgx, SMTP | **Сделан** по контракту `openapi.yaml` |
| База (`database/`) | PostgreSQL 17 + PostGIS 3 (схема — миграции сервера) | **Сделана** |
| Геокодер (`geocoder/`) | Photon 1.3, индекс из той же выгрузки OSM | **Сделан** |
| Мобильное приложение (`geoxer-app`) | Vue 3 + Vite + Tailwind CSS v4, Capacitor 8 | **Сделано**, собирается под iOS и Android |

## Быстрый старт

Docker Compose (на macOS — через OrbStack: `open -a OrbStack`).

```bash
cp .env.example .env            # для показа: GEOXER_DEMO=true
./deploy/init.sh                # один раз: граф дорог, карта, индекс Photon (Оренбургская область, ~20 мин)
docker compose up -d --build    # всё: база, геокодер, API, панель
```

- Панель: <http://localhost:8000>, вход `s.kuznetsov@sevpochta.ru` / `demo1234` (владелец) или
  `a.smirnova@sevpochta.ru` / `demo1234` (оператор). Письма демо-режима: <http://localhost:8000/dev/mail>.
- API и карта: <http://localhost:8080/api/server>, <http://localhost:8080/map/style.json>.

| Сервис | Что это | Порт на машине |
|---|---|---|
| `db` | PostgreSQL 17 + PostGIS 3 (`database/`), том `pgdata` | `127.0.0.1:5432` (`GEOXER_DB_PUBLISH`) |
| `photon` | геокодер Photon (`geocoder/`), индекс в томе `photon` | `127.0.0.1:2322` (`GEOXER_PHOTON_PUBLISH`) |
| `api` | сервер Geoxer (`api-server/`), данные из `data/` | `8080` (`GEOXER_API_PORT`) |
| `web` | панель за nginx (`web-panel/`), проксирует `/api` и `/map` на `GEOXER_API_URL` | `8000` (`GEOXER_PORT`) |
| `caddy` | профиль `https`: HTTPS (Let's Encrypt) для `GEOXER_DOMAIN` перед панелью | `80`, `443` |
| `nominatim` | профиль `init`: только для построения индекса Photon, потом удаляется | — |

### Отдельные сервисы и разные серверы

У каждой части свой Dockerfile, поэтому любую можно запустить отдельно:

```bash
docker compose up -d db                  # только база
docker compose up -d --no-deps api       # только API (база и Photon — по адресам из .env)
docker compose up -d --no-deps web       # только панель (API — по GEOXER_API_URL)
```

Пример на трёх машинах — везде этот же репозиторий и свой `.env`:

| Машина | Запуск | Что указать в `.env` |
|---|---|---|
| `db.example.ru` | `docker compose up -d db photon` | `GEOXER_DB_PUBLISH=0.0.0.0:5432`, `GEOXER_PHOTON_PUBLISH=0.0.0.0:2322` (и закрыть порты файрволом для всех, кроме API) |
| `api.example.ru` | `docker compose up -d --no-deps api` | `DATABASE_URL=postgres://geoxer:…@db.example.ru:5432/geoxer?sslmode=disable`, `GEOXER_PHOTON_URL=http://db.example.ru:2322`, `GEOXER_PUBLIC_URL=https://geoxer.example.ru`, `SMTP_*` |
| `geoxer.example.ru` | `docker compose --profile https up -d --no-deps web caddy` | `GEOXER_API_URL=https://api.example.ru`, `GEOXER_DOMAIN=geoxer.example.ru` |

`GEOXER_PUBLIC_URL` — адрес, по которому люди открывают панель: из него ссылки в письмах и адрес
сервера для мобильного приложения. Данные карты и граф (`data/`) нужны только машине с API,
индекс Photon — только машине с Photon (`./geocoder/build-index.sh`).

### HTTPS

```bash
# в .env: GEOXER_DOMAIN=geoxer.example.ru, GEOXER_PUBLIC_URL=https://geoxer.example.ru, GEOXER_COOKIE_SECURE=true
docker compose --profile https up -d
```

Caddy сам получает сертификат (нужны DNS-запись на сервер и открытые порты 80/443). Настройка —
[`deploy/Caddyfile`](deploy/Caddyfile).

### Бэкапы базы

```bash
./database/backup.sh                                   # database/backups/geoxer-ГГГГММДД-ЧЧММСС.dump, хранит 14 последних
./database/restore.sh database/backups/geoxer-….dump   # восстановить (спросит подтверждение)
```

Настройки PostgreSQL — [`database/postgresql.conf`](database/postgresql.conf), применяются
`docker compose up -d --build db`.

## Разработка

- Панель: `cd web-panel && npm install && npm run dev` → <http://localhost:5173> (`/api` и `/map` → API на :8080).
- Сервер без Docker: см. [api-server/README.md](api-server/README.md#разработка-без-docker).
- Приложение: `cd ../geoxer-app && npm install && npm run dev` → <http://localhost:5174>, адрес сервера
  `localhost:8000` (через панель) или `localhost:8080` (сам API), вход `s.morozov@sevpochta.ru` / `demo1234`.

## Документация

- [docs/decisions.md](docs/decisions.md) — все принятые решения по продукту, архитектуре и алгоритмам.
- [docs/implementation.md](docs/implementation.md) — что уже реализовано, как запустить, что дальше.
- [docs/design.md](docs/design.md) — макеты (Claude Design), визуальный стиль, термины интерфейса.
- [openapi.yaml](openapi.yaml) — контракт API: веб-панель и мобильное приложение (тег `app`).
- [api-server/README.md](api-server/README.md) — сервер: устройство, настройки, демо-режим, init-скрипт.
- [web-panel/README.md](web-panel/README.md) — веб-панель.
- `geoxer-app/README.md` — мобильное приложение: запуск, сборка iOS/Android, работа без сети.

_Документы обновлены 4 декабря 2026 по состоянию решений и кода на эту дату._
