-- P7 Solution Pack 注册、激活与升级审计（SQLite）

CREATE TABLE IF NOT EXISTS sc_pack_version (
    pack_key        TEXT NOT NULL,
    version         TEXT NOT NULL,
    digest          TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('capability','solution')),
    license         TEXT NOT NULL,
    manifest_json   TEXT NOT NULL,
    registered_at   TEXT NOT NULL,
    PRIMARY KEY (pack_key, version)
);

CREATE TABLE IF NOT EXISTS sc_pack_activation (
    plan_digest     TEXT PRIMARY KEY,
    root_key        TEXT NOT NULL,
    packs_json      TEXT NOT NULL,
    host_json       TEXT NOT NULL,
    created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_pack_upgrade (
    plan_digest     TEXT PRIMARY KEY,
    pack_key        TEXT NOT NULL,
    from_version    TEXT NOT NULL,
    to_version      TEXT NOT NULL,
    plan_json       TEXT NOT NULL,
    backup_required INTEGER NOT NULL DEFAULT 0,
    reversible      INTEGER NOT NULL DEFAULT 1,
    checkpoint      TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL CHECK (status IN ('applied','rolled_back','failed')),
    approver        TEXT NOT NULL,
    applied_at      TEXT NOT NULL,
    rolled_back_at  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sc_pack_event (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    event_type      TEXT NOT NULL,
    pack_key        TEXT NOT NULL,
    plan_digest     TEXT NOT NULL DEFAULT '',
    actor           TEXT NOT NULL DEFAULT '',
    role            TEXT NOT NULL DEFAULT '',
    detail          TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sc_pack_version_kind ON sc_pack_version(kind);
CREATE INDEX IF NOT EXISTS idx_sc_pack_upgrade_pack ON sc_pack_upgrade(pack_key, applied_at);
CREATE INDEX IF NOT EXISTS idx_sc_pack_event_pack ON sc_pack_event(pack_key);