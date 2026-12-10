# pg2dm

[中文](README.md) | [English](README.en.md)

`pg2dm` migrates ordinary, non-partitioned PostgreSQL tables to Dameng (DM8).
The backend uses Go's standard `net/http` and `database/sql`; the frontend uses
Vue 3, TypeScript, Vite, and Naive UI.

**Keywords**: PostgreSQL, Dameng (DM8), database migration, data migration,
schema conversion, Go, Vue 3, TypeScript, Docker, ETL, pg2dm.

> This release has not been validated against real PostgreSQL/Dameng instances.
> Before production use, verify the target schema, character set, compatibility
> mode, empty-string semantics, and primary-key lengths with non-production databases.

## Features

- Migrates ordinary, non-partitioned PostgreSQL tables serially, one table at a time.
- Converts common column types; optional uppercase table/column names.
- Commits every 500 rows and rolls back the current batch on failure.
- Skips existing target tables; creates primary keys only. Indexes, foreign keys,
  sequences, views, and stored procedures are not migrated.
- Supports a single binary, Docker, and path prefixes such as `/pg2dm`.

## Quick start

Requirements: Go 1.25+, Node.js 20+ (frontend only), and reachable PostgreSQL and
Dameng databases.

### Backend

```bash
go run ./cmd/pg2dm
```

The default address is `127.0.0.1:8080`. Common environment variables:

```bash
PG2DM_ADDR=127.0.0.1:18080 \
PG2DM_BASE_PATH=/pg2dm \
PG2DM_DATASOURCES_FILE=/path/to/datasources.json \
go run ./cmd/pg2dm
```

- The data source file defaults to `./config/datasources.json` and stores
  plaintext passwords. It is ignored by `.gitignore`; never commit a real
  configuration. Only `config/datasources.example.json` belongs in the repository.
- `PG2DM_BASE_PATH` defaults to `/`; restart after changing it. Automatic proxy
  prefix stripping is not supported.

### Frontend

```bash
cd frontend
npm install
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to `127.0.0.1:8080`.

## Build and deployment

```bash
make build          # frontend bundle + Go binary; output: build/pg2dm
./build/pg2dm
```

Docker:

```bash
docker build -t pg2dm:latest .
docker run -d -p 8080:8080 -v pg2dm-data:/data pg2dm:latest
# or
docker compose up -d --build
```

The image defaults to the root path; the Compose example defaults to `/pg2dm`.
Override it with `PG2DM_BASE_PATH`.

### Path prefix and Nginx

`PG2DM_BASE_PATH` defaults to `/` (empty) and supports multi-level prefixes such
as `/team/pg2dm`. It must start with `/`; a trailing slash is removed. Restart
after changing it. Nginx must preserve the prefix when proxying; do not add a
trailing `/` to `proxy_pass`:

```nginx
location /pg2dm/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

```bash
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

`/pg2dm` redirects to `/pg2dm/` with a 308 (query parameters preserved), while
`/pg2dm-other` is not matched. Pages, SPA deep links, `/pg2dm/assets/*`, and
`/pg2dm/api/*` are all served by the same process. Automatic detection of
`X-Forwarded-Prefix` and proxy prefix stripping are not supported.

## API

All endpoints return JSON; paths omit the deployment prefix. Task responses do
not include passwords; data source detail is the exception.

| Method | Path | Description |
| --- | --- | --- |
| POST | `/api/connections/test` | Test a PostgreSQL/Dameng connection |
| GET/POST | `/api/datasources` | List/create data sources |
| GET/PUT/DELETE | `/api/datasources/{id}` | Get/update/delete a data source |
| POST | `/api/source/schemas` | List source schemas |
| POST | `/api/source/tables` | List source tables |
| POST | `/api/tasks` | Create a migration task |
| GET | `/api/tasks` | List tasks |
| GET | `/api/tasks/{id}` | Get task details |

Create-task example:

```json
{
  "source": { "host": "127.0.0.1", "port": 5432, "database": "db", "user": "u", "password": "p" },
  "target": { "host": "127.0.0.1", "port": 5236, "user": "SYSDBA", "password": "p" },
  "sourceSchema": "public",
  "targetSchema": "SYSDBA",
  "tables": ["orders", "users"]
}
```

`uppercaseTableNames` and `uppercaseColumnNames` can be enabled independently.
The UI enables them by default; the API defaults to `false`.

## Migration rules

- The target schema must already exist.
- Only ordinary, non-partitioned tables are migrated. Existing target tables are
  skipped; no overwrite or incremental resume.
- A table-name conflict after uppercasing returns 400 when the task is accepted.
  Column-name collisions after uppercasing skip the whole table with an explanation.
- Only primary keys are created; identity columns are copied as ordinary integers.
- Only one task may run at once. Every batch of 500 rows is committed; a failed
  batch is rolled back.
- `numeric` without precision, precision over 38, arrays, spatial types, generated
  columns, and other unsupported types skip the whole table with a reason.

### Type mapping

| PostgreSQL | Dameng |
| --- | --- |
| `smallint` / `integer` / `bigint` | `SMALLINT` / `INTEGER` / `BIGINT` |
| `real` / `double precision` | `REAL` / `DOUBLE` |
| `numeric(p,s)`, `p <= 38` | `NUMERIC(p,s)` |
| `boolean` | `SMALLINT`, written as 0/1 |
| `varchar(n)` / `char(n)` | Reserve UTF-8 space as `VARCHAR(4n)`; over 8188 becomes `CLOB` |
| `text` / `json` / `jsonb` | `CLOB` |
| `bytea` | `BLOB` |
| `uuid` | `VARCHAR(36)` |
| `date` / `time` / `timestamp` | `DATE` / `TIME` / `TIMESTAMP(6)` |
| `timestamptz` | `VARCHAR(64)`, preserving timestamp text with offset |

## Limitations

- Tasks live only in memory and are lost on restart; there is no authentication,
  cancellation, retry, or incremental migration.
- Data source configuration is stored as JSON with plaintext passwords; restrict
  file access.
- The server listens on `127.0.0.1` by default and is intended for local or
  trusted networks.
- Dameng empty-string/NULL semantics, identifier case, and `VARCHAR` length depend
  on target database configuration.
- No real database integration tests are included; validate before production use.

## Tests

```bash
go test ./...
go vet ./...
cd frontend && npm run typecheck
```

## Directory

```text
cmd/pg2dm/          backend entry point
internal/           connections, type mapping, migration, task manager, HTTP API, Web UI
config/             data source example and local configuration
frontend/           Vue 3 admin console
Dockerfile          multi-stage image build
compose.yaml        Compose example
Makefile            make build / make image
```
