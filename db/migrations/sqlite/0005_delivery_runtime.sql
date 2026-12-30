-- P6 交付运行时补充表：不可变 Release Bundle 映射与环境当前激活态（SQLite）
-- 内容寻址的 Bundle 二进制保存在 EasyAdmin storage.Local；本表只记录 Release 与 Bundle 摘要的绑定。

CREATE TABLE IF NOT EXISTS sc_release_bundle (
    release_digest TEXT PRIMARY KEY REFERENCES sc_release(release_digest),
    bundle_digest  TEXT NOT NULL,
    size           INTEGER NOT NULL CHECK (size >= 0),
    created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sc_environment_active (
    environment    TEXT PRIMARY KEY,
    release_digest TEXT NOT NULL,
    bundle_digest  TEXT NOT NULL,
    activated_at   TEXT NOT NULL
);