# pg2dm

[中文](README.md) | [English](README.en.md)

`pg2dm` copies ordinary, non-partitioned PostgreSQL tables to Dameng (DM8). The
backend uses Go's standard `net/http` and `database/sql` without an ORM; the
frontend uses Vue 3, TypeScript, Vite, and Naive UI.

**Keywords**: PostgreSQL, Dameng (DM8), database migration, data migration,
schema conversion, ETL, Go, Vue 3, TypeScript, Docker, pg2dm.

This is an initial integration release: **no real PostgreSQL/Dameng connection has
been used for integration validation**. Tests use `sqlmock` and in-memory fakes to
cover migration orchestration, type conversion, the HTTP contract, and concurrency
limits. Validate against non-production databases before first production use.

The production build embeds the Vue frontend into the Go binary, so one process
serves both the UI and the API. The app can also be deployed under a path prefix
such as `/pg2dm`. The Vite development server remains available for daily frontend
debugging.

## Quick start

Requirements:

- Go 1.25+
- Node.js 20+ (frontend only)
- Reachable PostgreSQL and Dameng databases
- Docker (container deployment only)

During development, run the backend and frontend as two processes.

### Backend

```bash
go run ./cmd/pg2dm
```

The default listen address is `127.0.0.1:8080`. Override it with an environment
variable:

```bash
PG2DM_ADDR=127.0.0.1:18080 go run ./cmd/pg2dm
```

The data source file defaults to `./config/datasources.json` relative to the
backend working directory. Override it with:

```bash
PG2DM_DATASOURCES_FILE=/path/to/datasources.json go run ./cmd/pg2dm
```

If the file does not exist, the backend starts with an empty list. The first save
creates the directory (`0700`) and file (`0600`). Existing files are read at
startup; after manual edits, restart the backend. There is no hot reload.

The listen path prefix is controlled by `PG2DM_BASE_PATH` and defaults to empty
(equivalent to `/`, the root path):

```bash
PG2DM_BASE_PATH=/pg2dm go run ./cmd/pg2dm
```

The prefix must start with `/`; multi-level prefixes such as `/team/pg2dm` are
supported. A trailing slash is removed. Prefixes containing `?`, `#`, `%`,
backslashes, repeated slashes, `.`/`..` segments, whitespace, or control characters
are rejected at startup. The prefix is fixed for the process lifetime. Automatic
detection of `X-Forwarded-Prefix` is not supported, nor is the mode where a proxy
strips the prefix and the backend still serves from the root path.

> Security note: `config/datasources.json` stores local data source connection
> details, including plaintext passwords. It is excluded by `.gitignore`; do not
> commit it or force-add it. Only `config/datasources.example.json` should be
> committed. For production, use a dedicated least-privilege migration account.

### Frontend

```bash
cd frontend
npm install
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to
`http://127.0.0.1:8080`. Development does not require a frontend build. In
production, the Go backend serves the embedded static assets directly; no
separate Nginx static directory or frontend container is required.

When switching between New Migration, Migration Tasks, and Data Sources, the New
Migration form is kept for the current page session (memory only, not browser
storage). A browser refresh resets it.

### Production build (single binary)

From the repository root:

```bash
make build
```

This target runs `npm ci`, `npm run build` (including `vue-tsc` type checking),
syncs `frontend/dist` to `internal/webui/assets` (keeping `.gitkeep` and removing
old bundles), and finally builds `build/pg2dm`. Run it directly:

```bash
./build/pg2dm
# or deploy under a subpath
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

Open `http://127.0.0.1:8080/` or `http://127.0.0.1:8080/pg2dm/`. Frontend assets
use relative paths, and the page injects `<base>` plus runtime configuration at
the start of `<head>`. The same bundle can therefore switch prefixes by changing
`PG2DM_BASE_PATH` and restarting; no frontend rebuild is needed.

Generated `internal/webui/assets` content and `build/` are ignored by Git. A fresh
checkout keeps only `internal/webui/assets/.gitkeep`. In that state the API still
works, but pages return 503 and ask you to run `make build` or use Vite development
mode; the server does not pretend the frontend was built.

### Docker

Build and run (the image uses the root path by default; the data source file lives
on the `/data` named volume):

```bash
docker build -t pg2dm:latest .
docker run -d --name pg2dm \
  -p 8080:8080 \
  -v pg2dm-data:/data \
  -e PG2DM_BASE_PATH=/ \
  pg2dm:latest
```

You can also use `make image`, or the Compose file in the repository (the example
defaults to `/pg2dm`; override it with an environment variable):

```bash
docker compose up -d --build
PG2DM_BASE_PATH=/ docker compose up -d
```

The image is a multi-stage build: Node 22 builds the frontend, Go 1.25.8 compiles
the Linux binary with `CGO_ENABLED=0`, and the final Alpine image contains only the
binary, CA certificates, and timezone data. The container runs as a non-root user;
`/data` is writable and persists `datasources.json` on a named volume. The image
contains no real configuration. Compose does not start PostgreSQL or Dameng
containers; enter database addresses in the UI.

### Subpath and reverse proxy

The backend natively supports `PG2DM_BASE_PATH=/pg2dm`. Nginx must preserve the
prefix when proxying; do not add a trailing `/` to `proxy_pass`:

```nginx
location /pg2dm/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Corresponding backend environment variable:

```bash
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

`/pg2dm` redirects to `/pg2dm/` with a 308 (query parameters preserved), while
`/pg2dm-other` is not matched accidentally. The home page, frontend history deep
links, `/pg2dm/assets/*`, and `/pg2dm/api/*` are all served by the same process.
Unknown API paths and wrong methods still return JSON/text errors from the API
layer and never fall back to HTML.

### Zed backend debugging

The repository provides `.zed/debug.json`. Open the repository root as a Zed
workspace, run `debugger:start` from the command palette, and choose
“Debug pg2dm backend” to start a Delve session; the listen address is
`127.0.0.1:8080` from the configuration. `dlv` must be installed on the host.

## API

All requests and responses are JSON encoded as UTF-8. Task list/detail responses do
not include database connection settings, usernames, or passwords. Data source
detail is the only exception and returns the full config for editing and selection.

Paths below omit the deployment prefix. With `PG2DM_BASE_PATH=/pg2dm`, the actual
endpoint is `/pg2dm/api/...`, for example `POST /pg2dm/api/tasks`; the frontend
adds the runtime prefix automatically.

### Connection test

`POST /api/connections/test`

```json
{
  "kind": "pg",
  "config": {
    "host": "127.0.0.1",
    "port": 5432,
    "database": "postgres",
    "user": "postgres",
    "password": "secret"
  }
}
```

`kind` is `pg` or `dm`. Connection success and failure both return HTTP 200, with
the business result in `ok`:

```json
{ "ok": true, "message": "连接成功" }
```

Invalid parameters (missing required fields, invalid host/port/username) return
400. Actual connection failures still return 200 with `ok: false`.

### Data source management

Data sources are stored in a backend JSON file shaped as follows:

```json
{
  "version": 1,
  "datasources": [
    {
      "id": "server-generated random ID",
      "name": "Example PG",
      "kind": "pg",
      "config": {
        "host": "127.0.0.1",
        "port": 5432,
        "database": "postgres",
        "user": "postgres",
        "password": "secret"
      }
    }
  ]
}
```

`kind` is `pg` or `dm`. The trimmed name must be non-empty and at most 100
characters, and must be globally unique. Passwords are stored in plaintext in the
backend file as required (mode `0600`), with no encryption or login protection.
Restrict file access and never commit a real configuration file.

- `GET /api/datasources`: returns `{ "datasources": [...] }` summaries without
  passwords. Filter with `?kind=pg` or `?kind=dm`. Summaries include
  `hasPassword`.
- `GET /api/datasources/{id}`: returns the full `{id,name,kind,config}`,
  **including the password**, for the management page and migration selection.
- `POST /api/datasources`: body `{name,kind,config}`; returns 201 and a summary on
  success.
- `PUT /api/datasources/{id}`: updates and returns 200 and a summary. If
  `config.password` is omitted, the old password is preserved; an explicit empty
  string clears it.
- `DELETE /api/datasources/{id}`: returns 204 on success.

Invalid fields return 400, duplicate names return 409, missing IDs return 404, and
file write failures return 500. Writes use a temporary file in the same directory,
then `sync`, `close`, and atomic `rename`; on failure the original file and
in-memory state are preserved. Deleting a data source does not affect snapshots
of already-created in-memory tasks.

The frontend Data Sources menu supports create, edit, test connection, and delete.
The New Migration page can select saved PostgreSQL/Dameng data sources and fill the
form. Selection only fills connection fields; it does not connect or create a
migration automatically. After manually editing connection fields, a no-longer-
matching saved data source selection is cleared.

### Source schema and tables

`POST /api/source/schemas`

```json
{ "source": { "host": "127.0.0.1", "port": 5432, "database": "db", "user": "u", "password": "p" } }
```

```json
{ "schemas": ["public"] }
```

`POST /api/source/tables`

```json
{ "source": { "host": "127.0.0.1", "port": 5432, "database": "db", "user": "u", "password": "p" }, "schema": "public" }
```

```json
{ "tables": ["orders", "users"] }
```

The table list contains only ordinary, non-partitioned PostgreSQL tables
(partition parents and leaves, views, and foreign tables are excluded). Invalid
connection parameters for these endpoints return 400; actual connection or query
failures return 502.

### Migration tasks

`POST /api/tasks`

```json
{
  "source": {
    "host": "127.0.0.1",
    "port": 5432,
    "database": "db",
    "user": "u",
    "password": "p"
  },
  "target": {
    "host": "127.0.0.1",
    "port": 5236,
    "user": "SYSDBA",
    "password": "p"
  },
  "sourceSchema": "public",
  "targetSchema": "SYSDBA",
  "tables": ["orders", "users"],
  "uppercaseTableNames": false,
  "uppercaseColumnNames": false
}
```

`uppercaseTableNames` and `uppercaseColumnNames` default to `false` in the API and
can be enabled independently. They only change target Dameng table/column names;
the source schema, source table names, and PostgreSQL read column names keep their
original case. A conflict after table-name conversion returns 400 when the task is
accepted.

Validation failures return 400, an already-running task returns 409, and successful
creation returns 201 with task details. Background tasks use an independent
context and do not depend on the HTTP request lifetime.

`GET /api/tasks` returns:

```json
{ "tasks": [] }
```

`GET /api/tasks/{id}` returns a single task. Example task:

```json
{
  "id": "0123456789abcdef",
  "status": "partial",
  "createdAt": "2026-01-01T00:00:00Z",
  "startedAt": "2026-01-01T00:00:01Z",
  "finishedAt": "2026-01-01T00:00:05Z",
  "durationMs": 4000,
  "sourceSchema": "public",
  "targetSchema": "SYSDBA",
  "tablesRequested": 2,
  "tablesCompleted": 1,
  "tablesSkipped": 0,
  "tablesFailed": 1,
  "totalRows": 1200,
  "uppercaseTableNames": true,
  "uppercaseColumnNames": true,
  "tables": [
    { "name": "orders", "targetName": "ORDERS", "status": "completed", "rows": 1200 },
    { "name": "users", "targetName": "USERS", "status": "failed", "rows": 0, "message": "写入目标表失败…" }
  ],
  "logs": [
    { "time": "2026-01-01T00:00:01Z", "level": "info", "message": "开始处理表 orders -> ORDERS" }
  ]
}
```

`tables` and `logs` are always arrays (`[]` when empty, never `null`). Task
statuses: `pending`, `running`, `success`, `partial`, `failed`. Table result
statuses: `completed`, `skipped`, `failed`. `name` is always the source table name,
while `targetName` is the actual target table name; task details show both and the
case settings used for the task.

## Migration rules

- The target schema must already exist; this tool does not create schemas.
- “Uppercase table names” and “Uppercase column names” in Migration Settings are
  enabled by default and can be selected independently. They only affect target
  Dameng tables and columns; the source schema/table names and PostgreSQL queries
  remain unchanged.
- If multiple source tables map to the same target name after uppercasing, task
  acceptance returns 400 and the migration does not start.
- If column names collide after uppercasing (for example `id` and `ID`), the whole
  table is skipped with an explanation; the tool does not rename automatically or
  write data first.
- An existing target table with the same name is skipped directly: no overwrite,
  truncation, or incremental resume.
- Only primary keys are created; identity defaults, sequences, regular indexes,
  foreign keys, views, and stored procedures are not migrated.
- Identity columns are copied as ordinary integers; defaults and identity
  properties are not preserved.
- Tables are migrated serially, one table at a time; only one task may run at once.
- Source tables are streamed instead of cached in memory, and `COUNT(*)` is not run
  first.
- Each 500 rows are committed as one transaction; a failed batch is rolled back.
- After a table fails, the next table continues. Only target tables successfully
  created by this task are dropped; tables that existed before migration are never
  dropped.
- If cleanup fails, committed residual rows are retained and recorded in the table
  result/logs for manual cleanup.
- `totalRows` counts only rows that remain in the target database. A failed table
  counts 0 if dropped successfully, or its residual rows if cleanup fails.
- At most 800 log entries are retained.

### Type mapping

| PostgreSQL | Dameng |
| --- | --- |
| `smallint` / `integer` / `bigint` | `SMALLINT` / `INTEGER` / `BIGINT` |
| `real` / `double precision` | `REAL` / `DOUBLE` |
| `numeric(p,s)`, `p <= 38` | `NUMERIC(p,s)` |
| `boolean` | `SMALLINT`, written as 0/1 |
| `varchar(n)` / `char(n)` | Regular columns reserve UTF-8 space as `VARCHAR(4n)`; over 8188 becomes `CLOB` |
| `text` / `json` / `jsonb` | `CLOB` |
| `bytea` | `BLOB` |
| `uuid` | `VARCHAR(36)` |
| `date` / `time` / `timestamp` | `DATE` / `TIME` / `TIMESTAMP(6)` |
| `timestamptz` | `VARCHAR(64)`, preserving the timestamp text with offset |

The whole table is skipped with an explanation, rather than silently dropping
columns, for: `numeric` without precision, precision over 38, negative or invalid
scale, arrays, spatial types, generated columns, character primary keys without
length, primary keys that cannot map to `CLOB/BLOB`, and other unsupported types.
Character primary keys are also skipped if their `4n` expansion exceeds the Dameng
`VARCHAR` limit.

### Data reading notes

- PostgreSQL sessions pin `DateStyle=ISO` and `extra_float_digits=3`.
- `numeric` is read as exact decimal text, never through `float64`.
- `uuid`, date/time, and JSON are read as text; `bytea` is read as bytes and copied
  before writing the batch.
- All identifiers are double-quoted and escaped correctly; values are bound as
  parameters, not concatenated into SQL.

## Limitations and semantics

- Migration tasks live only in memory: restarting the service clears them. There is
  no authentication, cancellation, retry, or incremental migration.
- Data source configuration is persisted to a JSON file and restored on restart.
  Passwords are plaintext with no encryption/login protection; protect the file
  yourself. Manual edits require a restart; there is no hot reload. Corrupt files,
  unsupported versions, or invalid records fail clearly at startup without
  overwriting the original file.
- The workbench is intended for local or trusted networks and listens on
  `127.0.0.1` by default.
- A process serves only one deployment prefix; changing `PG2DM_BASE_PATH` requires
  a restart. The image defaults to the root path, while the Compose example defaults
  to `/pg2dm`. Automatic proxy-prefix detection/stripping and login authentication
  are not implemented.
- Data source lists, save responses, task query responses, and logs do not contain
  passwords; `GET /api/datasources/{id}` is the exception and returns the full
  config. The frontend does not write passwords to `localStorage`.
- Dameng empty-string/NULL semantics may depend on compatibility mode: a
  PostgreSQL empty string may appear as NULL on the Dameng side. Check this first
  during the first migration.
- Dameng identifier case, whether `VARCHAR` length is measured in characters or
  bytes, and compatibility modes depend on target database configuration. This tool
  matches the target schema with exact case first and reports ambiguity when
  multiple case candidates exist.
- Dameng driver v1.8.23 does not URL-decode DSNs, so this backend builds Dameng DSNs
  directly according to driver rules. Dameng usernames are conservatively limited
  to exclude `: @ ? & /` (a colon breaks driver parsing); these special characters
  are allowed in passwords.
- No real database integration tests are implemented. Before going live, validate
  target schema case, character set, compatibility mode, empty strings, and primary
  key lengths with non-production PG/DM instances.

## Tests

Backend:

```bash
go test ./...
go test -race ./...
go vet ./...
```

Frontend development only needs type checking; production releases require an
actual build (see `make build` above):

```bash
cd frontend
npm run typecheck
```

Tests cover type mapping, exact numeric/NULL/binary/time, identifier quoting,
same-name skipping, 500-row batch commits, failure rollback and cleanup, residual
rows after cleanup failure, task concurrency conflicts, API credential
non-disclosure, empty-array contracts, HTTP errors, data source file recovery,
atomic save failures, name conflicts, password preservation/clearing, and CRUD
APIs. `internal/webui` additionally covers root/multi-level prefix routing, 308 and
query parameters, boundary paths, SPA deep links, relative assets, runtime config
injection order, the 503 prompt when the bundle is missing, unknown API/wrong
methods not falling back to HTML, and inaccessibility of HEAD/config/source.

## Directory

```text
cmd/pg2dm/          backend entry point
internal/           connections, type mapping, migration orchestration, task manager, HTTP API
internal/datasource/ data source JSON file storage
internal/webui/     embedded frontend assets, path prefix, SPA fallback, runtime base injection
config/datasources.example.json  data source example (empty list)
config/datasources.json          local data source file (contains passwords, ignored, do not commit)
frontend/           Vue 3 admin console (including data source management)
frontend/src/ui-template/  reusable template with local AppShell layout fixes
Dockerfile          multi-stage image build
compose.yaml        single-service Compose example (named volume persists /data)
Makefile            make build (frontend bundle + Go binary) and make image
.zed/debug.json     Zed/Delve debugging configuration
```
