# База Geoxer: PostgreSQL 17 + PostGIS 3. Официальный образ postgis/postgis есть
# только для amd64, этот собирается и на Apple Silicon.
# Схему создаёт сам сервер (миграции в services/api-server/internal/db/migrations).
FROM postgres:17-bookworm
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends postgresql-17-postgis-3 \
 && rm -rf /var/lib/apt/lists/*
COPY postgresql.conf /etc/postgresql/postgresql.conf
CMD ["postgres", "-c", "config_file=/etc/postgresql/postgresql.conf"]
