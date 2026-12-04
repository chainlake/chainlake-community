-- dives registry (Lite/SQLite). Mirrors migrations/versioned/000140.

CREATE TABLE IF NOT EXISTS dives (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    title VARCHAR(255) NOT NULL,
    spec_json TEXT NOT NULL DEFAULT '{}',
    artifact_url TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    deleted_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_dives_tenant_id ON dives (tenant_id);
