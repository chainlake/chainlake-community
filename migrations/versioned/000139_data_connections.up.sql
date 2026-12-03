-- Migration: 000139_data_connections
-- Description: data_connections table for external analytical databases (P0).
-- WeKnora owns the connection registry; execution goes through the connector
-- sidecar, which receives credentials per request and never stores them.
DO $$ BEGIN RAISE NOTICE '[Migration 000139] Creating data_connections table'; END $$;

CREATE TABLE IF NOT EXISTS data_connections (
    id VARCHAR(36) NOT NULL PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    name VARCHAR(255) NOT NULL,
    db_type VARCHAR(50) NOT NULL,
    config_json JSONB NOT NULL DEFAULT '{}',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    fingerprint VARCHAR(64) NOT NULL DEFAULT '',
    last_tested_at TIMESTAMP NULL,
    last_test_ok BOOLEAN NOT NULL DEFAULT FALSE,
    error_message TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX IF NOT EXISTS idx_data_connections_tenant_id ON data_connections (tenant_id);
CREATE INDEX IF NOT EXISTS idx_data_connections_db_type ON data_connections (db_type);
CREATE INDEX IF NOT EXISTS idx_data_connections_status ON data_connections (status);
CREATE INDEX IF NOT EXISTS idx_data_connections_deleted_at ON data_connections (deleted_at);

DO $$ BEGIN RAISE NOTICE '[Migration 000139] data_connections table created successfully'; END $$;
