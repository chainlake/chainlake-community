-- Migration: 000140_dives (down)
DO $$ BEGIN RAISE NOTICE '[Migration 000140 down] Dropping dives table'; END $$;

DROP TABLE IF EXISTS dives;
