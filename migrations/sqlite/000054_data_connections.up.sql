-- data_connections (Lite/SQLite). Mirrors migrations/versioned/000139.
-- Row ids are generated in Go, so there is no server-side default here.

CREATE TABLE IF NOT EXISTS data_connections (
    id VARCHAR(36) PRIMARY KEY,
    tenant_id INTEGER NOT NULL,
    name VARCHAR(255) NOT NULL,
    db_type VARCHAR(50) NOT NULL,
    config_json TEXT NOT NULL DEFAULT '{}',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    fingerprint VARCHAR(64) NOT NULL DEFAULT '',
    last_tested_at DATETIME,
    last_test_ok BOOLEAN NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    deleted_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_data_connections_tenant_id ON data_connections (tenant_id);
CREATE INDEX IF NOT EXISTS idx_data_connections_db_type ON data_connections (db_type);
CREATE INDEX IF NOT EXISTS idx_data_connections_status ON data_connections (status);
CREATE INDEX IF NOT EXISTS idx_data_connections_deleted_at ON data_connections (deleted_at);
