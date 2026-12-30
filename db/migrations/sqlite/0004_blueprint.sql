-- P3 Experience Blueprint 版本与只追加治理记录（SQLite）。
CREATE TABLE IF NOT EXISTS sc_blueprint_version (
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  version        INTEGER NOT NULL,
  digest         TEXT NOT NULL,
  status         TEXT NOT NULL,
  blueprint_json TEXT NOT NULL,
  created_at     TEXT NOT NULL,
  created_by     TEXT NOT NULL,
  from_version   INTEGER NOT NULL DEFAULT 0,
  note           TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (project_key, experience_key, version)
);

CREATE TABLE IF NOT EXISTS sc_blueprint_governance (
  id               INTEGER PRIMARY KEY AUTOINCREMENT,
  record_id        TEXT NOT NULL UNIQUE,
  project_key      TEXT NOT NULL,
  experience_key   TEXT NOT NULL,
  version          INTEGER NOT NULL,
  digest           TEXT NOT NULL,
  decision         TEXT NOT NULL,
  actor_id         TEXT NOT NULL,
  actor_kind       TEXT NOT NULL,
  actor_roles_json TEXT NOT NULL,
  reason           TEXT NOT NULL DEFAULT '',
  policy_version   TEXT NOT NULL,
  created_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sc_blueprint_governance_scope ON sc_blueprint_governance(project_key, experience_key, version);
