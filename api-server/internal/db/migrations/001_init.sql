-- Схема Geoxer. Даты дня — текст YYYY-MM-DD в часовом поясе организации,
-- время суток — секунды от полуночи, моменты — timestamptz (UTC).
CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE users (
  id                  text PRIMARY KEY,
  email               text NOT NULL UNIQUE,
  name                text NOT NULL,
  password_hash       text NOT NULL,
  photo               text,
  password_changed_at timestamptz NOT NULL,
  created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  token_hash  text PRIMARY KEY,
  user_id     text NOT NULL REFERENCES users ON DELETE CASCADE,
  client      text NOT NULL DEFAULT 'web',      -- web | app
  created_at  timestamptz NOT NULL,
  expires_at  timestamptz NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE orgs (
  id            text PRIMARY KEY,
  name          text NOT NULL,
  color         int  NOT NULL DEFAULT 0,
  logo          text,
  city          text NOT NULL,
  timezone      text NOT NULL,
  owner_id      text REFERENCES users ON DELETE SET NULL,
  created_at    timestamptz NOT NULL,
  shift_counter int  NOT NULL DEFAULT 0,
  defaults      jsonb NOT NULL,   -- рабочие настройки новых сотрудников
  tracking      jsonb NOT NULL,   -- срок хранения пути, автозакрытие, время на точке
  alerts        jsonb NOT NULL,   -- пороги отклонений
  notifications jsonb NOT NULL    -- какие уведомления присылать
);
CREATE UNIQUE INDEX orgs_name_uq ON orgs (lower(name));

CREATE TABLE memberships (
  org_id    text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  user_id   text NOT NULL REFERENCES users ON DELETE CASCADE,
  role      text NOT NULL CHECK (role IN ('owner','admin','operator','analyst','employee')),
  status    text NOT NULL DEFAULT 'active' CHECK (status IN ('active','removed')),
  work      jsonb NOT NULL,
  joined_at timestamptz NOT NULL,
  PRIMARY KEY (org_id, user_id)
);
CREATE INDEX memberships_user ON memberships (user_id);

CREATE TABLE invitations (
  id         text PRIMARY KEY,
  token_hash text NOT NULL UNIQUE,
  org_id     text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  email      text NOT NULL,
  role       text NOT NULL,
  work       jsonb NOT NULL,
  invited_by text REFERENCES users ON DELETE SET NULL,
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','revoked'))
);
CREATE INDEX invitations_org ON invitations (org_id, status);

CREATE TABLE registrations (
  token_hash text PRIMARY KEY,
  org_name   text NOT NULL,
  email      text NOT NULL,
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);

CREATE TABLE password_resets (
  token_hash text PRIMARY KEY,
  user_id    text NOT NULL REFERENCES users ON DELETE CASCADE,
  created_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  superseded boolean NOT NULL DEFAULT false
);

CREATE TABLE bases (
  id      text PRIMARY KEY,
  org_id  text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  number  int  NOT NULL,
  name    text NOT NULL,
  address text NOT NULL,
  lat     double precision NOT NULL,
  lng     double precision NOT NULL,
  geom    geography(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)::geography) STORED
);
CREATE INDEX bases_org ON bases (org_id);

CREATE TABLE order_counters (
  org_id text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  date   text NOT NULL,
  n      int  NOT NULL,
  PRIMARY KEY (org_id, date)
);

CREATE TABLE shifts (
  id            text PRIMARY KEY,
  org_id        text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  number        int  NOT NULL,
  name          text,
  date          text NOT NULL,
  status        text NOT NULL CHECK (status IN ('draft','ready','active','done','cancelled')),
  user_id       text REFERENCES users ON DELETE SET NULL,
  shift_start   int  NOT NULL,
  shift_end     int  NOT NULL,
  start_base_id text,
  end_base_id   text,
  calculated_at timestamptz,
  stale         boolean NOT NULL DEFAULT false,
  stale_reason  text,
  created_at    timestamptz NOT NULL,
  created_by    text,
  sent_at       timestamptz,
  cancelled_at  timestamptz,
  started_at    timestamptz,
  ended_at      timestamptz,
  auto_closed   boolean NOT NULL DEFAULT false,
  start_lat     double precision,   -- где нажата «Начать смену»
  start_lng     double precision,
  pos_lat       double precision,   -- последняя позиция
  pos_lng       double precision,
  last_seen_at  timestamptz,
  leg_from_lat  double precision,   -- откуда идёт текущий отрезок (для отклонений)
  leg_from_lng  double precision,
  remaining_m   double precision,
  end_eta       int,
  UNIQUE (org_id, number)
);
CREATE INDEX shifts_org_date ON shifts (org_id, date);
CREATE INDEX shifts_active ON shifts (status) WHERE status = 'active';
CREATE INDEX shifts_user ON shifts (user_id, date);

CREATE TABLE orders (
  id              text PRIMARY KEY,
  org_id          text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  date            text NOT NULL,
  number          int  NOT NULL,
  address         text NOT NULL,
  address_extra   text,
  point           boolean NOT NULL DEFAULT false,
  lat             double precision NOT NULL,
  lng             double precision NOT NULL,
  geom            geography(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)::geography) STORED,
  window_from     int,
  window_to       int,
  exact           boolean NOT NULL DEFAULT false,
  service_min     int NOT NULL,
  comment         text,
  status          text NOT NULL CHECK (status IN ('created','assigned','enroute','done','failed','cancelled')),
  shift_id        text REFERENCES shifts ON DELETE SET NULL,
  seq_pos         int,      -- порядок внутри смены
  in_route        boolean NOT NULL DEFAULT false, -- входит в последний расчёт маршрута
  seq             int,      -- номер в маршруте
  planned_arrival int,
  eta             int,
  late_sec        int NOT NULL DEFAULT 0,
  late_alerted    boolean NOT NULL DEFAULT false,
  arrived_at      timestamptz,
  completed_at    timestamptz,
  fail_reason     text,
  fail_comment    text,
  fail_photo      text,
  done_comment    text,
  done_photo      text,
  cancel_reason   text,
  cancelled_at    timestamptz,
  cancelled_by    text,
  created_at      timestamptz NOT NULL,
  created_by      text,
  UNIQUE (org_id, date, number)
);
CREATE INDEX orders_org_date ON orders (org_id, date);
CREATE INDEX orders_shift ON orders (shift_id);

CREATE TABLE order_history (
  id       bigserial PRIMARY KEY,
  order_id text NOT NULL REFERENCES orders ON DELETE CASCADE,
  at       timestamptz NOT NULL,
  title    text NOT NULL,
  subtitle text NOT NULL DEFAULT '',
  kind     text NOT NULL DEFAULT 'info'
);
CREATE INDEX order_history_order ON order_history (order_id, id);

-- Пройденный путь: точка раз в 15 секунд. Старые точки удаляет ночная задача.
CREATE TABLE track_points (
  shift_id text NOT NULL REFERENCES shifts ON DELETE CASCADE,
  t        timestamptz NOT NULL,
  lat      double precision NOT NULL,
  lng      double precision NOT NULL,
  geom     geography(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)::geography) STORED,
  PRIMARY KEY (shift_id, t)
);
CREATE INDEX track_points_t ON track_points (t);

CREATE TABLE deviations (
  id       text PRIMARY KEY,
  shift_id text NOT NULL REFERENCES shifts ON DELETE CASCADE,
  from_t   timestamptz NOT NULL,
  to_t     timestamptz,
  max_m    double precision NOT NULL,
  path     jsonb NOT NULL DEFAULT '[]',
  ack      boolean NOT NULL DEFAULT false
);
CREATE INDEX deviations_shift ON deviations (shift_id);

CREATE TABLE alerts (
  id       text PRIMARY KEY,
  org_id   text NOT NULL REFERENCES orgs ON DELETE CASCADE,
  kind     text NOT NULL,
  user_id  text,
  shift_id text,
  order_id text,
  at       timestamptz NOT NULL,
  title    text NOT NULL,
  text     text NOT NULL,
  ack      boolean NOT NULL DEFAULT false
);
CREATE INDEX alerts_org_at ON alerts (org_id, at DESC);
