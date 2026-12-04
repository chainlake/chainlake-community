-- Migration: 000140_dives
-- Description: dives registry for P2 snapshot Dives (agent-built interactive
-- dashboard apps). The executable bundle (self-contained HTML) is stored as
-- a file blob; this table is the workspace-level entry for listing,
-- versioning and sharing.
DO $$ BEGIN RAISE NOTICE '[Migration 000140] Creating dives table'; END $$;

CREATE TABLE IF NOT EXISTS dives (
    id VARCHAR(36) NOT NULL PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    title VARCHAR(255) NOT NULL,
    spec_json JSONB NOT NULL DEFAULT '{}',
    artifact_url TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX IF NOT EXISTS idx_dives_tenant_id ON dives (tenant_id);
