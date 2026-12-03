FROM python:3.10.18-bookworm

WORKDIR /app

ARG APT_MIRROR=""
RUN if [ -n "$APT_MIRROR" ]; then \
        sed -i "s@http://deb.debian.org@${APT_MIRROR}@g" /etc/apt/sources.list.d/debian.sources && \
        sed -i "s@http://security.debian.org@${APT_MIRROR}@g" /etc/apt/sources.list.d/debian.sources; \
    fi

# Build deps for psycopg2-binary / duckdb wheels on slim.
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked \
    --mount=type=cache,target=/var/lib/apt/lists,sharing=locked \
    apt-get update && apt-get install -y --no-install-recommends \
    gcc python3-dev libpq-dev curl \
    && rm -rf /var/lib/apt/lists/*

ARG PIP_INDEX_URL_ARG=""
COPY requirements.txt ./
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --no-cache-dir \
    ${PIP_INDEX_URL_ARG:+--index-url "$PIP_INDEX_URL_ARG"} \
    -r requirements.txt

COPY __init__.py ./connector/__init__.py
COPY app.py ./connector/app.py
COPY connectors/ ./connector/connectors/

ENV PYTHONPATH=/app
EXPOSE 8000

# Same contract as the full connector: internal token gate, /health exempt.
CMD ["uvicorn", "connector.app:app", "--host", "0.0.0.0", "--port", "8000"]
