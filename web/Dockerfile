# Веб-панель Geoxer за nginx: статика панели, прокси /api (с SSE) и /map
# (стиль, тайлы PMTiles, шрифты) на сервер Geoxer по адресу GEOXER_API_URL.
FROM node:22-alpine AS build
WORKDIR /panel
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM nginx:1.29-alpine
# Шаблон: при запуске образ nginx подставляет переменные окружения
# (${GEOXER_API_URL}) и кладёт результат в /etc/nginx/conf.d/default.conf.
COPY deploy/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /panel/dist /usr/share/nginx/html
# GEOXER_API_URL — адрес сервера API; GEOXER_RESOLVER — DNS (127.0.0.11 — встроенный DNS Docker).
ENV GEOXER_API_URL=http://host.docker.internal:8080 GEOXER_RESOLVER=127.0.0.11
EXPOSE 80
