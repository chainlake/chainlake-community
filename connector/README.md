# chainlake-connector (slim, vendored for WeKnora P0)

DB-only subset of `chainlake/chainlake-connector @ 3a3704b`
(`src/chainlake_connector/connectors/*`, vendored verbatim).

## Kept

- `connectors/` — registry + RDBMS/ClickHouse/Pinot connectors (unchanged)
- `app.py` — slim FastAPI surface: `/health`, `/connectors/types|test|execute`,
  `/connectors/metadata/*` (tree/databases/schemas/tables/columns/details/preview/functions)

## Deliberately excluded (later phases)

- `files/*` (parse/docling/browser/web), data-prep, web-fetch — data ingestion, out of P0 scope
- S3/DuckDB read path in `/connectors/execute` — no workspace datasets in P0

## Drivers

`requirements.txt` installs the P0 set (Postgres/MySQL/ClickHouse/SQLite/DuckDB).
The registry advertises every db_type it knows; a type becomes usable once its
driver package is installed. Extend `requirements.txt` (or a build arg) for
Oracle/MSSQL/Snowflake/etc.

## Auth

Same contract as upstream: `CONNECTOR_INTERNAL_TOKEN` env → `X-Internal-Token`
header required on every route except `/health`. The WeKnora app container is
the only caller (compose private network, no published port).
