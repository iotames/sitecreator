-- P4 内容/素材/工作流核心表（SQLite）。应用层通过 Repository Port 访问，业务包不直接打开连接。

CREATE TABLE IF NOT EXISTS sc_content_type (
  content_type_key TEXT NOT NULL,
  version          TEXT NOT NULL,
  pack             TEXT NOT NULL,
  lifecycle        TEXT NOT NULL,
  description      TEXT NOT NULL DEFAULT '',
  localized        INTEGER NOT NULL DEFAULT 0,
  schema_json      TEXT NOT NULL,
  created_at       TEXT NOT NULL,
  PRIMARY KEY (content_type_key, version)
);

CREATE TABLE IF NOT EXISTS sc_content_entry (
  project_key          TEXT NOT NULL,
  experience_key       TEXT NOT NULL,
  entry_key            TEXT NOT NULL,
  content_type_key     TEXT NOT NULL,
  content_type_version TEXT NOT NULL,
  status               TEXT NOT NULL,
  current_revision     INTEGER NOT NULL,
  published_revision   INTEGER NOT NULL DEFAULT 0,
  created_at           TEXT NOT NULL,
  updated_at           TEXT NOT NULL,
  created_by           TEXT NOT NULL,
  updated_by           TEXT NOT NULL,
  PRIMARY KEY (project_key, experience_key, entry_key)
);

CREATE TABLE IF NOT EXISTS sc_content_revision (
  project_key          TEXT NOT NULL,
  experience_key       TEXT NOT NULL,
  entry_key            TEXT NOT NULL,
  revision             INTEGER NOT NULL,
  parent_revision      INTEGER NOT NULL DEFAULT 0,
  content_type_key     TEXT NOT NULL,
  content_type_version TEXT NOT NULL,
  payload_json         TEXT NOT NULL,
  provenance_json      TEXT NOT NULL,
  created_at           TEXT NOT NULL,
  created_by           TEXT NOT NULL,
  PRIMARY KEY (project_key, experience_key, entry_key, revision)
);

CREATE TABLE IF NOT EXISTS sc_content_relation (
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  from_entry_key TEXT NOT NULL,
  to_entry_key   TEXT NOT NULL,
  relation_type  TEXT NOT NULL,
  field          TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (project_key, experience_key, from_entry_key, to_entry_key, relation_type)
);

CREATE TABLE IF NOT EXISTS sc_taxonomy_term (
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  term_key       TEXT NOT NULL,
  label          TEXT NOT NULL,
  parent_key     TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (project_key, experience_key, term_key)
);

CREATE TABLE IF NOT EXISTS sc_taxonomy_binding (
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  entry_key      TEXT NOT NULL,
  term_key       TEXT NOT NULL,
  PRIMARY KEY (project_key, experience_key, entry_key, term_key)
);

CREATE TABLE IF NOT EXISTS sc_asset (
  asset_id       TEXT PRIMARY KEY,
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL DEFAULT '',
  file_name      TEXT NOT NULL,
  media_type     TEXT NOT NULL,
  size_bytes     INTEGER NOT NULL,
  sha256         TEXT NOT NULL,
  storage_key    TEXT NOT NULL,
  source         TEXT NOT NULL DEFAULT '',
  source_url     TEXT NOT NULL DEFAULT '',
  rights_json    TEXT NOT NULL,
  status         TEXT NOT NULL,
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL,
  created_by     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_asset_rendition (
  rendition_id TEXT PRIMARY KEY,
  asset_id     TEXT NOT NULL,
  kind         TEXT NOT NULL,
  media_type   TEXT NOT NULL,
  width        INTEGER NOT NULL,
  height       INTEGER NOT NULL,
  size_bytes   INTEGER NOT NULL,
  sha256       TEXT NOT NULL,
  transform    TEXT NOT NULL,
  created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_asset_reference (
  asset_id  TEXT NOT NULL,
  reference TEXT NOT NULL,
  PRIMARY KEY (asset_id, reference)
);

CREATE TABLE IF NOT EXISTS sc_asset_audit (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  asset_id TEXT NOT NULL,
  actor    TEXT NOT NULL,
  action   TEXT NOT NULL,
  detail   TEXT NOT NULL DEFAULT '',
  at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_content_transition (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  project_key   TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  entry_key     TEXT NOT NULL,
  from_state    TEXT NOT NULL,
  to_state      TEXT NOT NULL,
  actor         TEXT NOT NULL,
  role          TEXT NOT NULL,
  reason        TEXT NOT NULL DEFAULT '',
  scheduled_for TEXT NOT NULL DEFAULT '',
  at            TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_content_locale_variant (
  project_key    TEXT NOT NULL,
  experience_key TEXT NOT NULL,
  entry_key      TEXT NOT NULL,
  locale         TEXT NOT NULL,
  source_locale  TEXT NOT NULL,
  revision       INTEGER NOT NULL,
  status         TEXT NOT NULL,
  translated     INTEGER NOT NULL DEFAULT 0,
  reviewer       TEXT NOT NULL DEFAULT '',
  reviewed_at    TEXT NOT NULL DEFAULT '',
  fallback_locale TEXT NOT NULL DEFAULT '',
  payload_json   TEXT NOT NULL,
  updated_at     TEXT NOT NULL,
  PRIMARY KEY (project_key, experience_key, entry_key, locale)
);