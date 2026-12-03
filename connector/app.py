"""chainlake-connector (slim) API server.

Vendored from chainlake/chainlake-connector @ 3a3704b (DB connectors only).
Deliberately excludes the files/* (parse/docling/browser/web), data-prep and
web-fetch surfaces: those belong to later phases (data ingestion), not to P0
(external database connections + NL->SQL->chart).

Endpoints (all except /health require X-Internal-Token when
CONNECTOR_INTERNAL_TOKEN is set):
  GET  /health
  GET  /connectors/types
  POST /connectors/test
  POST /connectors/execute
  GET  /connectors/metadata/tree | databases | schemas | tables | columns
  GET  /connectors/metadata/database_details | table_details | table_preview
  GET  /connectors/metadata/functions
"""

from __future__ import annotations

import logging
import os
from typing import Any, Dict, List

from fastapi import FastAPI, HTTPException, Request
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

from .connectors.registry import get_registry

logger = logging.getLogger(__name__)

app = FastAPI(
    title="chainlake-connector (slim)",
    version="0.1.0",
    description="DB-only connector bridge for WeKnora data connections (P0).",
)

_INTERNAL_TOKEN = os.environ.get("CONNECTOR_INTERNAL_TOKEN")
if not _INTERNAL_TOKEN:
    logger.warning(
        "CONNECTOR_INTERNAL_TOKEN is not set — every endpoint except /health is "
        "unauthenticated. Set it in every environment reachable from outside "
        "the app container."
    )


@app.middleware("http")
async def require_internal_token(request: Request, call_next):
    if _INTERNAL_TOKEN and request.url.path != "/health":
        if request.headers.get("X-Internal-Token") != _INTERNAL_TOKEN:
            return JSONResponse(
                status_code=401,
                content={"detail": "Missing or invalid internal token."},
            )
    return await call_next(request)


class ConnectorTypeModel(BaseModel):
    name: str
    label: str
    parameters: List[Dict[str, Any]]
    supports_schemas: bool = False
    supports_catalogs: bool = False


class TestConnectionRequest(BaseModel):
    type: str = Field(..., description="Database type, e.g. mysql, postgresql")
    parameters: Dict[str, Any] = Field(
        ..., description="Connection parameters: host, port, user, password, database"
    )


class ExecuteQueryRequest(BaseModel):
    type: str = Field(..., description="Database type")
    parameters: Dict[str, Any] = Field(..., description="Connection parameters")
    sql: str = Field(..., description="SQL query to execute (SELECT only)")
    query_params: List[Any] | None = Field(
        None, description="Ordered bind-parameter values matching the '?' placeholders in sql"
    )
    max_rows: int | None = Field(
        None, description="Per-request row cap (clamped to CONNECTOR_MAX_ROWS)"
    )


CONNECTOR_MAX_ROWS_DEFAULT = 100_000


def effective_max_rows(limit: int | None) -> int:
    """Resolve the applicable row cap. Env misconfiguration fails closed
    to the default rather than to unlimited."""
    try:
        env_cap = int(os.environ.get("CONNECTOR_MAX_ROWS", str(CONNECTOR_MAX_ROWS_DEFAULT)))
    except (TypeError, ValueError):
        env_cap = CONNECTOR_MAX_ROWS_DEFAULT
    env_cap = max(1, env_cap)
    if limit is None:
        return env_cap
    try:
        want = int(limit)
    except (TypeError, ValueError):
        return env_cap
    return max(1, min(want, env_cap))


class TestConnectionResponse(BaseModel):
    ok: bool
    error: str | None = None


class ExecuteQueryResponse(BaseModel):
    columns: List[str]
    column_types: List[str]
    rows: List[List[Any]]
    row_count: int
    stats: Dict[str, int] = {}
    truncated: bool = False


@app.get("/health")
async def health() -> Dict[str, str]:
    return {"status": "ok"}


@app.get("/connectors/types", response_model=List[ConnectorTypeModel])
async def list_connector_types() -> List[Dict[str, Any]]:
    """Return all supported database types with their parameter schemas.

    The UI renders the connection form from these schemas.
    """
    return get_registry().get_types()


@app.post("/connectors/test", response_model=TestConnectionResponse)
async def test_connection(req: TestConnectionRequest) -> Dict[str, Any]:
    """Test a database connection without persisting anything."""
    try:
        connector_cls = get_registry().get_connector(req.type)
        connector = connector_cls.from_config(req.parameters)
        try:
            ok = connector.ping()
            if ok:
                return {"ok": True, "error": None}
            return {"ok": False, "error": "Connection test returned False"}
        finally:
            connector.close()
    except ValueError as e:
        return {"ok": False, "error": str(e)}
    except Exception as e:
        logger.warning("Connection test failed (%s): %s", req.type, e)
        return {"ok": False, "error": str(e)}


@app.post("/connectors/execute", response_model=ExecuteQueryResponse)
async def execute_query(req: ExecuteQueryRequest) -> Dict[str, Any]:
    """Execute a read-only SQL query, capped server-side."""
    sql_upper = req.sql.strip().upper()
    if not (
        sql_upper.startswith("SELECT")
        or sql_upper.startswith("WITH")
        or sql_upper.startswith("DESCRIBE")
        or sql_upper.startswith("SHOW")
    ):
        raise HTTPException(status_code=400, detail="Only read-only queries allowed")
    try:
        connector_cls = get_registry().get_connector(req.type)
        connector = connector_cls.from_config(dict(req.parameters))
        try:
            cols, types, rows, stats = connector.run(req.sql, params=req.query_params)
            cap = effective_max_rows(req.max_rows)
            truncated = len(rows) > cap
            if truncated:
                rows = rows[:cap]
            return {
                "columns": list(cols),
                "column_types": list(types),
                "rows": [[v for v in row] for row in rows],
                "row_count": len(rows),
                "truncated": truncated,
                "stats": stats,
            }
        finally:
            connector.close()
    except HTTPException:
        raise
    except ValueError as e:
        raise HTTPException(status_code=400, detail=str(e))
    except Exception as e:
        logger.error("Query execution failed (%s): %s", req.type, e)
        raise HTTPException(status_code=500, detail=str(e))


def _metadata_connector(type: str, params: Dict[str, Any]):
    connector_cls = get_registry().get_connector(type)
    return connector_cls.from_config(params)


@app.get("/connectors/metadata/tree")
async def metadata_tree(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"databases": connector.get_tree()}
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/databases")
async def metadata_databases(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"databases": connector.get_databases()}
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/schemas")
async def metadata_schemas(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"schemas": connector.get_schemas()}
        finally:
            connector.close()
    except NotImplementedError:
        return {"schemas": []}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/tables")
async def metadata_tables(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
    schema: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"tables": connector.get_tables(schema)}
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/columns")
async def metadata_columns(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
    table: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {
                "columns": connector.get_columns(table),
                "engine": connector.get_table_engine(table),
            }
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/database_details")
async def metadata_database_details(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"details": connector.get_database_details()}
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/table_details")
async def metadata_table_details(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
    schema: str = "",
    table: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"details": connector.get_table_details(schema, table)}
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/table_preview")
async def metadata_table_preview(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
    schema: str = "",
    table: str = "",
    limit: int = 10,
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            cols, types, rows, stats = connector.get_table_preview(schema, table, limit)
            return {
                "columns": cols,
                "column_types": types,
                "rows": rows,
                "row_count": len(rows),
                "stats": stats,
            }
        finally:
            connector.close()
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))


@app.get("/connectors/metadata/functions")
async def metadata_functions(
    type: str,
    host: str,
    port: int,
    user: str = "",
    password: str = "",
    database: str = "",
):
    params = {"host": host, "port": port, "user": user, "password": password, "database": database}
    try:
        connector = _metadata_connector(type, params)
        try:
            return {"functions": connector.get_function_names()}
        finally:
            connector.close()
    except NotImplementedError:
        return {"functions": []}
    except Exception as e:
        raise HTTPException(status_code=500, detail=str(e))
