-- GFPV Link v2 schema (MySQL / MariaDB)
-- Every table except events is keyed by (event_id, RotorHazard id).

CREATE TABLE events (
  id              INT UNSIGNED NOT NULL AUTO_INCREMENT,
  slug            VARCHAR(64)  NOT NULL,
  name            VARCHAR(120) NOT NULL,
  event_date      DATE         NULL,
  push_token_hash CHAR(64)     NOT NULL,
  status          VARCHAR(16)  NOT NULL DEFAULT 'live',
  current_heat_id INT          NULL,
  live_state      VARCHAR(16)  NOT NULL DEFAULT 'idle',
  live_updated_at BIGINT       NULL,
  revision        INT UNSIGNED NOT NULL DEFAULT 0,
  plugin_version  VARCHAR(32)  NULL,
  created_at      DATETIME     NOT NULL,
  updated_at      DATETIME     NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY events_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE classes (
  event_id      INT UNSIGNED NOT NULL,
  rh_id         INT          NOT NULL,
  name          VARCHAR(120) NOT NULL,
  kind          VARCHAR(16)  NOT NULL,
  format        VARCHAR(32)  NULL,
  sort_order    INT          NOT NULL DEFAULT 0,
  ranking_label VARCHAR(120) NULL,
  PRIMARY KEY (event_id, rh_id),
  CONSTRAINT classes_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE pilots (
  event_id INT UNSIGNED NOT NULL,
  rh_id    INT          NOT NULL,
  callsign VARCHAR(120) NOT NULL,
  name     VARCHAR(120) NULL,
  color    VARCHAR(16)  NULL,
  PRIMARY KEY (event_id, rh_id),
  CONSTRAINT pilots_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE heats (
  event_id    INT UNSIGNED NOT NULL,
  rh_id       INT          NOT NULL,
  class_rh_id INT          NULL,
  name        VARCHAR(120) NOT NULL,
  sort_order  INT          NOT NULL DEFAULT 0,
  status      VARCHAR(16)  NOT NULL DEFAULT 'planned',
  PRIMARY KEY (event_id, rh_id),
  KEY heats_class (event_id, class_rh_id),
  CONSTRAINT heats_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE slots (
  event_id    INT UNSIGNED NOT NULL,
  heat_rh_id  INT          NOT NULL,
  node_index  INT          NOT NULL,
  pilot_rh_id INT          NULL,
  freq_label  VARCHAR(8)   NULL,
  freq_mhz    INT          NULL,
  seed_type   VARCHAR(8)   NULL,
  seed_rh_id  INT          NULL,
  seed_rank   INT          NULL,
  PRIMARY KEY (event_id, heat_rh_id, node_index),
  CONSTRAINT slots_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE races (
  event_id    INT UNSIGNED NOT NULL,
  rh_id       INT          NOT NULL,
  heat_rh_id  INT          NOT NULL,
  class_rh_id INT          NULL,
  round_no    INT          NOT NULL DEFAULT 0,
  started_at  BIGINT       NULL,
  PRIMARY KEY (event_id, rh_id),
  KEY races_heat (event_id, heat_rh_id),
  CONSTRAINT races_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE results (
  event_id    INT UNSIGNED NOT NULL,
  race_rh_id  INT          NOT NULL,
  pilot_rh_id INT          NOT NULL,
  position    INT          NULL,
  laps_json   TEXT         NOT NULL,
  total_ms    INT          NULL,
  best_lap_ms INT          NULL,
  PRIMARY KEY (event_id, race_rh_id, pilot_rh_id),
  CONSTRAINT results_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE rankings (
  event_id    INT UNSIGNED NOT NULL,
  class_rh_id INT          NOT NULL,
  pilot_rh_id INT          NOT NULL,
  position    INT          NOT NULL,
  metric      VARCHAR(120) NULL,
  PRIMARY KEY (event_id, class_rh_id, pilot_rh_id),
  CONSTRAINT rankings_event FOREIGN KEY (event_id) REFERENCES events (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
