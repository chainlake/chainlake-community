-- Migration: 000139_data_connections (down)
DO $$ BEGIN RAISE NOTICE '[Migration 000139 down] Dropping data_connections table'; END $$;

DROP TABLE IF EXISTS data_connections;
