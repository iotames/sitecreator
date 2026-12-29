-- P6 质量门禁、不可变 Release、审批、部署与只追加审计（SQLite）
-- 所有摘要为 SHA-256 十六进制；JSON 列保存规范化契约内容，查询列用于检索。

CREATE TABLE IF NOT EXISTS sc_quality_report (
    report_digest        TEXT PRIMARY KEY,
    project_key          TEXT NOT NULL,
    profile_key          TEXT NOT NULL,
    profile_version      TEXT NOT NULL,
    profile_digest       TEXT NOT NULL,
    policy               TEXT NOT NULL,
    source_commit        TEXT NOT NULL,
    input_digest         TEXT NOT NULL,
    gate_passed          INTEGER NOT NULL DEFAULT 0,
    report_json          TEXT NOT NULL,
    generated_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_quality_finding (
    report_digest        TEXT NOT NULL REFERENCES sc_quality_report(report_digest),
    finding_id           TEXT NOT NULL,
    dimension            TEXT NOT NULL,
    rule                 TEXT NOT NULL,
    severity             TEXT NOT NULL,
    status               TEXT NOT NULL,
    message              TEXT NOT NULL,
    evaluator            TEXT NOT NULL,
    evaluator_version    TEXT NOT NULL,
    input_digest         TEXT NOT NULL,
    PRIMARY KEY (report_digest, finding_id)
);

CREATE TABLE IF NOT EXISTS sc_quality_human_review (
    report_digest        TEXT NOT NULL REFERENCES sc_quality_report(report_digest),
    reviewer             TEXT NOT NULL,
    role                 TEXT NOT NULL,
    actor_kind           TEXT NOT NULL CHECK (actor_kind = 'human'),
    decision             TEXT NOT NULL CHECK (decision IN ('approved','rejected')),
    comment              TEXT NOT NULL DEFAULT '',
    reviewed_at          TEXT NOT NULL,
    PRIMARY KEY (report_digest, reviewer, reviewed_at)
);

CREATE TABLE IF NOT EXISTS sc_release (
    release_digest        TEXT PRIMARY KEY,
    schema_version       TEXT NOT NULL,
    source_commit        TEXT NOT NULL,
    pack_set_digest      TEXT NOT NULL,
    runtime_version      TEXT NOT NULL,
    content_digest       TEXT NOT NULL,
    config_digest        TEXT NOT NULL,
    quality_report_digest TEXT NOT NULL REFERENCES sc_quality_report(report_digest),
    manifest_json        TEXT NOT NULL,
    created_at           TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_release_artifact (
    release_digest       TEXT NOT NULL REFERENCES sc_release(release_digest),
    path                 TEXT NOT NULL,
    digest               TEXT NOT NULL,
    size                 INTEGER NOT NULL CHECK (size >= 0),
    PRIMARY KEY (release_digest, path)
);

CREATE TABLE IF NOT EXISTS sc_release_approval (
    release_digest       TEXT NOT NULL REFERENCES sc_release(release_digest),
    environment          TEXT NOT NULL,
    approver             TEXT NOT NULL,
    role                 TEXT NOT NULL,
    actor_kind           TEXT NOT NULL CHECK (actor_kind = 'human'),
    policy               TEXT NOT NULL,
    quality_report_digest TEXT NOT NULL,
    approved_at          TEXT NOT NULL,
    approval_digest      TEXT NOT NULL,
    PRIMARY KEY (release_digest, environment)
);

CREATE TABLE IF NOT EXISTS sc_deployment (
    deployment_id        TEXT PRIMARY KEY,
    environment          TEXT NOT NULL,
    action               TEXT NOT NULL CHECK (action IN ('deploy','rollback')),
    from_release_digest  TEXT NOT NULL DEFAULT '',
    to_release_digest    TEXT NOT NULL REFERENCES sc_release(release_digest),
    bundle_digest        TEXT NOT NULL,
    actor                TEXT NOT NULL,
    role                 TEXT NOT NULL,
    status               TEXT NOT NULL CHECK (status IN ('healthy','unhealthy','failed')),
    health_detail        TEXT NOT NULL DEFAULT '',
    started_at           TEXT NOT NULL,
    finished_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_deployment_event (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    deployment_id        TEXT NOT NULL REFERENCES sc_deployment(deployment_id),
    environment          TEXT NOT NULL,
    event_type           TEXT NOT NULL,
    release_digest       TEXT NOT NULL DEFAULT '',
    detail               TEXT NOT NULL DEFAULT '',
    created_at           TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_release_event (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    release_digest       TEXT NOT NULL,
    environment          TEXT NOT NULL DEFAULT '',
    event_type           TEXT NOT NULL,
    actor                TEXT NOT NULL DEFAULT '',
    role                 TEXT NOT NULL DEFAULT '',
    detail               TEXT NOT NULL DEFAULT '',
    created_at           TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sc_quality_report_project ON sc_quality_report(project_key, source_commit);
CREATE INDEX IF NOT EXISTS idx_sc_release_source ON sc_release(source_commit);
CREATE INDEX IF NOT EXISTS idx_sc_deployment_env ON sc_deployment(environment, started_at);
CREATE INDEX IF NOT EXISTS idx_sc_deployment_event_dep ON sc_deployment_event(deployment_id);
CREATE INDEX IF NOT EXISTS idx_sc_release_event_release ON sc_release_event(release_digest);