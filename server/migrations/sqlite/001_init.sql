-- GFPV Link v2 schema (SQLite: local development and tests).
-- Must stay equivalent to migrations/mysql/001_init.sql.

CREATE TABLE events (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  slug            TEXT    NOT NULL UNIQUE,
  name            TEXT    NOT NULL,
  event_date      TEXT    NULL,
  push_token_hash TEXT    NOT NULL,
  status          TEXT    NOT NULL DEFAULT 'live',
  current_heat_id INTEGER NULL,
  live_state      TEXT    NOT NULL DEFAULT 'idle',
  live_updated_at INTEGER NULL,
  revision        INTEGER NOT NULL DEFAULT 0,
  plugin_version  TEXT    NULL,
  created_at      TEXT    NOT NULL,
  updated_at      TEXT    NOT NULL
);

CREATE TABLE classes (
  event_id      INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  rh_id         INTEGER NOT NULL,
  name          TEXT    NOT NULL,
  kind          TEXT    NOT NULL,
  format        TEXT    NULL,
  sort_order    INTEGER NOT NULL DEFAULT 0,
  ranking_label TEXT    NULL,
  PRIMARY KEY (event_id, rh_id)
);

CREATE TABLE pilots (
  event_id INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  rh_id    INTEGER NOT NULL,
  callsign TEXT    NOT NULL,
  name     TEXT    NULL,
  color    TEXT    NULL,
  PRIMARY KEY (event_id, rh_id)
);

CREATE TABLE heats (
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  rh_id       INTEGER NOT NULL,
  class_rh_id INTEGER NULL,
  name        TEXT    NOT NULL,
  sort_order  INTEGER NOT NULL DEFAULT 0,
  status      TEXT    NOT NULL DEFAULT 'planned',
  PRIMARY KEY (event_id, rh_id)
);
CREATE INDEX heats_class ON heats (event_id, class_rh_id);

CREATE TABLE slots (
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  heat_rh_id  INTEGER NOT NULL,
  node_index  INTEGER NOT NULL,
  pilot_rh_id INTEGER NULL,
  freq_label  TEXT    NULL,
  freq_mhz    INTEGER NULL,
  seed_type   TEXT    NULL,
  seed_rh_id  INTEGER NULL,
  seed_rank   INTEGER NULL,
  PRIMARY KEY (event_id, heat_rh_id, node_index)
);

CREATE TABLE races (
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  rh_id       INTEGER NOT NULL,
  heat_rh_id  INTEGER NOT NULL,
  class_rh_id INTEGER NULL,
  round_no    INTEGER NOT NULL DEFAULT 0,
  started_at  INTEGER NULL,
  PRIMARY KEY (event_id, rh_id)
);
CREATE INDEX races_heat ON races (event_id, heat_rh_id);

CREATE TABLE results (
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  race_rh_id  INTEGER NOT NULL,
  pilot_rh_id INTEGER NOT NULL,
  position    INTEGER NULL,
  laps_json   TEXT    NOT NULL,
  total_ms    INTEGER NULL,
  best_lap_ms INTEGER NULL,
  PRIMARY KEY (event_id, race_rh_id, pilot_rh_id)
);

CREATE TABLE rankings (
  event_id    INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
  class_rh_id INTEGER NOT NULL,
  pilot_rh_id INTEGER NOT NULL,
  position    INTEGER NOT NULL,
  metric      TEXT    NULL,
  PRIMARY KEY (event_id, class_rh_id, pilot_rh_id)
);
