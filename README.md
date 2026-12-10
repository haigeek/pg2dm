# pg2dm

[中文](README.md) | [English](README.en.md)

`pg2dm` 将 PostgreSQL 普通非分区表复制到达梦数据库。后端使用 Go 标准库
`net/http` + `database/sql`，不引入 ORM；前端使用 Vue 3 + TypeScript + Vite +
Naive UI。

> **English overview**: `pg2dm` migrates ordinary, non-partitioned PostgreSQL tables
> to Dameng (DM8). The backend uses Go's standard `net/http` and `database/sql`
> without an ORM; the frontend uses Vue 3, TypeScript, Vite, and Naive UI. It supports
> schema conversion, batch data copy, optional uppercase table/column names, path-prefix
> deployment, and Docker.

**关键词 / Keywords**：PostgreSQL、达梦数据库（DM8）、数据库迁移、数据复制、
表结构转换、Go、Vue 3、TypeScript、Docker；PostgreSQL, Dameng (DM8), database
migration, data migration, schema conversion, ETL, Go, Vue 3, TypeScript, Docker.

当前版本面向首版联调：**没有使用真实 PostgreSQL/达梦连接做集成验证**，测试使用
`sqlmock` 和内存假实现覆盖迁移编排、类型转换、HTTP 契约与并发限制。真实环境首次使用前请先用非生产库验证。

生产构建会把 Vue 前端嵌入 Go 二进制，由同一个进程提供页面和 API；也支持部署在
`/pg2dm` 等路径前缀下。Vite 开发服务器仍可用于日常前端调试。

## 快速启动

环境要求：

- Go 1.25+
- Node.js 20+（仅前端）
- 可访问的 PostgreSQL 与达梦数据库
- Docker（仅容器部署时需要）

开发时分别启动两个进程。

### 后端

```bash
go run ./cmd/pg2dm
```

默认监听 `127.0.0.1:8080`。可通过环境变量修改：

```bash
PG2DM_ADDR=127.0.0.1:18080 go run ./cmd/pg2dm
```

数据源配置文件默认是后端工作目录下的 `./config/datasources.json`，可用环境变量覆盖：

```bash
PG2DM_DATASOURCES_FILE=/path/to/datasources.json go run ./cmd/pg2dm
```

文件不存在时按空列表启动；首次保存会自动创建目录（`0700`）和文件（`0600`）。
启动时读取已有文件，手动编辑后必须重启后端才会生效，没有热加载。

监听路径前缀由 `PG2DM_BASE_PATH` 控制，默认空（等价于 `/`，即根路径）：

```bash
PG2DM_BASE_PATH=/pg2dm go run ./cmd/pg2dm
```

前缀必须以 `/` 开头，支持多级路径如 `/team/pg2dm`；尾部斜杠会被去掉。包含
`?`、`#`、`%`、反斜杠、重复斜杠、`.`/`..` 段、空白或控制字符的前缀会在启动时
报错。前缀在进程启动时固定，不支持自动侦测 `X-Forwarded-Prefix`，也不支持
"代理剥掉前缀、后端仍按根路径" 的模式。

> 安全提示：`config/datasources.json` 保存本地数据源连接信息，包含明文密码，
> 已被 `.gitignore` 排除，请勿提交或强制添加。仓库只应提交
> `config/datasources.example.json`；生产环境建议为迁移单独创建最小权限账号。

### 前端

```bash
cd frontend
npm install
npm run dev
```

打开 `http://127.0.0.1:5173`。Vite 会把 `/api` 代理到
`http://127.0.0.1:8080`。开发模式不要求先构建前端；生产部署则由 Go 后端直接
提供嵌入的静态资源，不需要额外 Nginx 静态目录或前端容器。
在「新建迁移」「迁移任务」「数据源管理」之间切换时，新建迁移表单在本次页面
会话内保留（仅内存，不使用浏览器存储）；浏览器刷新后仍会重置。

### 生产构建（单二进制）

仓库根目录执行：

```bash
make build
```

该目标会依次执行 `npm ci`、`npm run build`（内含 `vue-tsc` 类型检查），把
`frontend/dist` 同步到 `internal/webui/assets`（保留 `.gitkeep`，清理旧
bundle），最后编译出 `build/pg2dm`。随后直接运行：

```bash
./build/pg2dm
# 或部署到子路径
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

浏览器访问 `http://127.0.0.1:8080/` 或
`http://127.0.0.1:8080/pg2dm/`。前端资源使用相对路径，页面在 `<head>` 最前注入
`<base>` 和运行时配置，因此同一份 bundle 只需修改 `PG2DM_BASE_PATH` 并重启即可
更换前缀，不需要重新构建前端。

生成的 `internal/webui/assets` 内容和 `build/` 均已加入 `.gitignore`。全新
checkout 只保留 `internal/webui/assets/.gitkeep`：此时 API 仍可正常使用，但页面
会返回 503 并提示运行 `make build` 或使用 Vite 开发模式，不会伪装成已打包成功。

### Docker

构建并运行（镜像默认根路径，数据源文件放在 `/data` 命名卷）：

```bash
docker build -t pg2dm:latest .
docker run -d --name pg2dm \
  -p 8080:8080 \
  -v pg2dm-data:/data \
  -e PG2DM_BASE_PATH=/ \
  pg2dm:latest
```

也可以使用 `make image`，或直接使用仓库内的 Compose 配置（默认示例前缀为
`/pg2dm`，可用环境变量覆盖）：

```bash
docker compose up -d --build
PG2DM_BASE_PATH=/ docker compose up -d
```

镜像为多阶段构建：Node 22 构建前端，Go 1.25.8 以 `CGO_ENABLED=0` 编译 Linux
二进制，最终 Alpine 镜像只包含该二进制、CA 证书和时区数据。容器以非 root
用户运行，`/data` 可写并以命名卷持久化 `datasources.json`；镜像不包含任何真实
配置。Compose 不会启动 PostgreSQL 或达梦容器，数据库地址仍通过页面填写。

### 子路径与反向代理

后端自身直接支持 `PG2DM_BASE_PATH=/pg2dm`。Nginx 需要保留前缀转发，`proxy_pass`
末尾不要加 `/`：

```nginx
location /pg2dm/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

对应后端环境变量：

```bash
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

这样访问 `/pg2dm` 会 308 到 `/pg2dm/`（保留查询参数），`/pg2dm-other` 不会
误匹配；首页、前端 history 深链、`/pg2dm/assets/*` 和 `/pg2dm/api/*` 都由同一
进程处理。未知 API 与错误方法仍由 API 层返回 JSON/文本错误，不会回退成 HTML。

### Zed 调试后端

仓库根目录已提供 `.zed/debug.json`。在 Zed 中以仓库根目录作为工作区打开，
通过命令面板执行 `debugger:start`，选择「调试 pg2dm 后端」即可启动 Delve
调试会话；监听地址使用配置中的 `127.0.0.1:8080`。主机需安装 `dlv`。

## API

所有请求和响应均为 JSON，字符编码为 UTF-8。任务列表/详情不包含数据库连接配置、
用户名或密码；数据源详情是唯一例外，会返回完整 config 以便编辑和选择。

下文路径均省略部署前缀。若设置 `PG2DM_BASE_PATH=/pg2dm`，实际接口为
`/pg2dm/api/...`，例如 `POST /pg2dm/api/tasks`；前端会自动拼接运行时前缀。

### 连接测试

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

`kind` 为 `pg` 或 `dm`。连接成功或失败均以 HTTP 200 返回，业务结果在 `ok`：

```json
{ "ok": true, "message": "连接成功" }
```

参数格式错误（缺少必填项、主机/端口/用户名不合法）返回 400；实际连接失败
仍返回 200 和 `ok: false`。

### 数据源管理

数据源保存在后端 JSON 文件中，形状如下：

```json
{
  "version": 1,
  "datasources": [
    {
      "id": "服务端生成的随机 ID",
      "name": "示例 PG",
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

`kind` 为 `pg` 或 `dm`。名称修剪后必须非空且不超过 100 个字符，名称全局唯一。
密码按需求以明文保存在后端文件中（权限 `0600`），没有加密或登录保护；
请限制文件访问权限，不要提交真实配置文件。

- `GET /api/datasources`：返回 `{ "datasources": [...] }` 摘要，不含密码；
  可用 `?kind=pg` 或 `?kind=dm` 过滤。摘要包含 `hasPassword`。
- `GET /api/datasources/{id}`：返回完整 `{id,name,kind,config}`，**包含密码**，
  供管理页编辑和新建迁移页选择使用。
- `POST /api/datasources`：body `{name,kind,config}`，创建成功返回 201 摘要。
- `PUT /api/datasources/{id}`：更新并返回 200 摘要。`config.password`
  未传时保留旧密码，显式传空串时清空。
- `DELETE /api/datasources/{id}`：成功返回 204。

字段非法返回 400，名称重复返回 409，ID 不存在返回 404，文件写入失败返回 500。
写入采用同目录临时文件、`sync`、`close`、`rename` 原子替换；失败时保留原文件和
原内存状态。删除数据源不会影响已经创建的内存任务快照。

前端「数据源管理」菜单支持新建、编辑、测试连接和删除；「新建迁移」页可按
PostgreSQL/达梦分别选择已保存数据源并回填表单。选择只回填连接字段，不自动
连接或创建迁移；手工修改连接字段后，不匹配的已保存数据源选择会被清除。

### 源 schema 与表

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

表列表只包含 PostgreSQL 普通非分区表（排除分区父表和分区叶子、视图、外部表）。
这两个接口的连接参数格式错误返回 400，实际连接或查询失败返回 502。

### 迁移任务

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

`uppercaseTableNames` 与 `uppercaseColumnNames` 默认均为 `false`，可独立开启。
开启后只转换目标达梦表名/列名；源 schema、源表名和 PostgreSQL 读取列名始终保持
原始大小写。转换后的表名冲突会在任务受理时返回 400。

校验失败返回 400；已有任务在运行返回 409；创建成功返回 201 和任务详情。
后台任务使用独立 context，不依赖 HTTP 请求生命周期。

`GET /api/tasks` 返回：

```json
{ "tasks": [] }
```

`GET /api/tasks/{id}` 返回单个任务。任务结构示例：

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

`tables` 与 `logs` 始终为数组（空时为 `[]`，不会返回 `null`）。任务状态：
`pending`、`running`、`success`、`partial`、`failed`。表结果状态：
`completed`、`skipped`、`failed`。`name` 始终是源表名，`targetName` 是实际
目标表名；前端详情会同时展示两者和本次任务的大小写设置。

## 迁移规则

- 目标 schema 必须已存在；本工具不会创建 schema。
- 「迁移设置」中的“表名转大写”“字段名转大写”默认开启，可独立选择；仅作用
  目标达梦表和列，源 schema/表名及 PostgreSQL 查询保持不变。
- 表名转大写后若多个源表映射到同一目标名，任务受理返回 400，迁移也不会开始。
- 字段名转大写后若出现重名（如 `id` 与 `ID`），整表跳过并说明原因，不会自动改名
  或先写入数据。
- 同名目标表直接跳过，不覆盖、不清空、不增量续传。
- 仅创建主键；不迁移自增默认值、序列、普通索引、外键、视图、存储过程。
- 自增列按普通整数复制，不保留默认值或 identity 属性。
- 逐表串行迁移，一次只允许一个任务运行。
- 流式读取源表，不整表缓存，也不先执行 `COUNT(*)`。
- 每 500 行一个事务提交；当前批次失败时回滚该批次。
- 单表失败后继续下一表；仅删除本任务成功新建的失败表，不删除迁移前已存在的表。
- 清理失败会保留已提交的残留行数并写入表结果/日志，提示人工清理。
- `totalRows` 只统计最终保留在目标库中的行；失败表若删除成功计 0，删除失败则计入残留行。
- 日志最多保留 800 条。

### 类型映射

| PostgreSQL | 达梦 |
| --- | --- |
| `smallint` / `integer` / `bigint` | `SMALLINT` / `INTEGER` / `BIGINT` |
| `real` / `double precision` | `REAL` / `DOUBLE` |
| `numeric(p,s)`，`p <= 38` | `NUMERIC(p,s)` |
| `boolean` | `SMALLINT`，写 0/1 |
| `varchar(n)` / `char(n)` | 普通列按 `VARCHAR(4n)` 预留 UTF-8 中文空间；超过 8188 转 `CLOB` |
| `text` / `json` / `jsonb` | `CLOB` |
| `bytea` | `BLOB` |
| `uuid` | `VARCHAR(36)` |
| `date` / `time` / `timestamp` | `DATE` / `TIME` / `TIMESTAMP(6)` |
| `timestamptz` | `VARCHAR(64)`，保留含偏移时间文本 |

以下情况整表跳过并在结果中说明，不会静默丢列：无精度 `numeric`、精度超过 38、
负数或非法小数位、数组、空间类型、生成列、无长度字符主键、无法映射为
`CLOB/BLOB` 的主键，以及其他未支持类型。字符主键按 `4n` 扩容后超过达梦
`VARCHAR` 上限时也会跳过。

### 数据读取注意

- PostgreSQL 会话固定 `DateStyle=ISO` 和 `extra_float_digits=3`。
- `numeric` 以精确十进制文本读取，不经过 `float64`。
- `uuid`、日期时间、JSON 以文本读取；`bytea` 以字节读取并复制后再写入批次。
- 所有标识符使用双引号包裹并正确转义，值通过参数绑定，不拼接数据值 SQL。

## 限制与语义提示

- 迁移任务仅保存在内存：重启服务后清空；没有认证、取消、重试或增量迁移。
- 数据源配置会落盘到 JSON 文件并在重启后恢复；密码为明文，无加密/登录保护，
  请自行保护配置文件。手动编辑后需重启，无热加载；文件损坏、版本不支持或记录
  非法时启动会清晰失败且不会覆盖原文件。
- 工作台适合本机/受信网络使用，默认只监听 `127.0.0.1`。
- 单进程只服务一个部署前缀；修改 `PG2DM_BASE_PATH` 后需重启。镜像默认根路径，
  Compose 示例默认 `/pg2dm`。不支持自动侦测或剥离代理前缀，也未实现登录认证。
- 数据源列表、保存响应、任务查询响应和日志不包含密码；`GET /api/datasources/{id}`
  例外返回完整配置。前端不会把密码写入 `localStorage`。
- 达梦的空字符串/NULL 语义可能受兼容模式配置影响：PostgreSQL 的空字符串可能
  在达梦侧表现为 NULL，首次迁移请重点核对。
- 达梦标识符大小写、`VARCHAR` 长度按字符还是字节、兼容模式等均取决于目标库配置。
  本工具按精确大小写优先匹配目标 schema；存在多个大小写候选时会报歧义。
- 达梦驱动 v1.8.23 的 DSN 解析不会 URL 解码，因此达梦 DSN 由后端按驱动规则
  直接构造；达梦用户名保守限制不能包含 `: @ ? & /`（其中冒号会破坏驱动解析），
  密码中的这些特殊字符可保留。
- 未实现真实数据库集成测试。上线前建议使用非生产 PG/DM 实例验证目标 schema
  大小写、字符集、兼容模式、空字符串和主键长度。

## 测试

后端：

```bash
go test ./...
go test -race ./...
go vet ./...
```

前端开发阶段只做类型检查即可；生产发布需要实际打包（见上文 `make build`）：

```bash
cd frontend
npm run typecheck
```

测试覆盖类型映射、精确 numeric/NULL/二进制/时间、标识符引用、同名跳过、
500 行分批提交、失败回滚与清理、清理失败残留行、任务并发冲突、API 凭据不泄露、
空数组契约、HTTP 错误，以及数据源文件恢复、原子保存失败、名称冲突、
密码保留/清空和 CRUD API。`internal/webui` 另有根路径/多级前缀路由、308 与
查询参数、边界路径、SPA 深链、相对资源、运行时配置注入顺序、缺失 bundle 的
503 提示、未知 API/错误方法不回退 HTML、HEAD 与配置/源码不可访问等测试。

## 目录

```text
cmd/pg2dm/          后端入口
internal/           连接、类型映射、迁移编排、任务管理、HTTP API
internal/datasource/ 数据源 JSON 文件存储
internal/webui/     嵌入前端资源、路径前缀、SPA 回退与运行时 base 注入
config/datasources.example.json  数据源文件示例（空列表）
config/datasources.json          本地数据源文件（含密码，已忽略，不提交）
frontend/           Vue 3 管理台（含数据源管理）
frontend/src/ui-template/  复用模板，局部修正 AppShell 布局
Dockerfile          多阶段镜像构建
compose.yaml        单服务 Compose 示例（命名卷持久化 /data）
Makefile            make build（前端打包 + Go 二进制）与 make image
.zed/debug.json     Zed/Delve 调试配置
```
