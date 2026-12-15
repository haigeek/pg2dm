# pg2dm

[中文](README.md) | [English](README.en.md)

`pg2dm` 将 PostgreSQL 普通非分区表迁移到达梦数据库（DM8）。后端使用 Go 标准库
`net/http` + `database/sql`，前端使用 Vue 3 + TypeScript + Vite + Naive UI。

**关键词**：PostgreSQL、达梦数据库（DM8）、数据库迁移、数据复制、表结构转换、
Go、Vue 3、TypeScript、Docker、ETL、pg2dm。

> 当前版本尚未使用真实 PostgreSQL/达梦实例做集成验证；首次上线前请用非生产库
> 验证目标 schema、字符集、兼容模式、空字符串和主键长度。

## 功能

- 迁移 PostgreSQL 普通非分区表，逐表串行执行。
- 自动转换常用字段类型；表名/字段名转大写可独立开启。
- 每 500 行提交一次，批次失败时回滚当前批次。
- 同名目标表直接跳过；仅创建主键，不迁移索引、外键、序列、视图、存储过程。
- 自动适配 PostgreSQL 版本：低于 12 不查询 `attgenerated`，低于 10 不查询
  `relispartition`。
- 支持单二进制部署、Docker 和 `/pg2dm` 等路径前缀。

## 快速开始

要求：Go 1.25+、Node.js 20+（仅前端）、可访问的 PostgreSQL 与达梦数据库。

### 后端

```bash
go run ./cmd/pg2dm
```

默认监听 `127.0.0.1:8080`。常用环境变量：

```bash
PG2DM_ADDR=127.0.0.1:18080 \
PG2DM_BASE_PATH=/pg2dm \
PG2DM_DATASOURCES_FILE=/path/to/datasources.json \
go run ./cmd/pg2dm
```

- 数据源文件默认 `./config/datasources.json`，保存明文密码，已被 `.gitignore`
  忽略；不要提交真实配置，仓库只保留 `config/datasources.example.json`。
- `PG2DM_BASE_PATH` 默认 `/`，修改后需重启；不支持自动剥离代理前缀。

### 前端

```bash
cd frontend
npm install
npm run dev
```

访问 `http://127.0.0.1:5173`，Vite 会把 `/api` 代理到 `127.0.0.1:8080`。

## 构建与部署

```bash
make build          # 前端打包 + Go 二进制，输出 build/pg2dm
./build/pg2dm
```

Docker：

```bash
docker build -t pg2dm:latest .
docker run -d -p 8080:8080 -v pg2dm-data:/data pg2dm:latest
# 或
docker compose up -d --build
```

镜像默认根路径，Compose 示例默认 `/pg2dm`，可用 `PG2DM_BASE_PATH` 覆盖。

### 多架构镜像（可选）

`make image` 仍只构建本机单架构镜像。需要同时发布 amd64/arm64 时使用：

```bash
make image-multi IMAGE=registry.example.com/namespace/pg2dm TAG=latest
```

`IMAGE` 默认留空，缺少时会明确报错，避免误推到 Docker Hub。默认平台为
`linux/amd64,linux/arm64`，默认 builder 为 `pg2dm-multi`，都可分别通过
`PLATFORMS`、`BUILDER` 覆盖。该目标直接执行
`docker buildx build --push`，不会把多架构镜像加载到本机 `docker images`；
推送后用
`docker buildx --builder pg2dm-multi imagetools inspect registry.example.com/namespace/pg2dm:latest`
核对平台；若自定义了 `BUILDER`，验证命令也要使用同名 builder。

前端和 Go 编译阶段固定在构建平台执行，Go 按目标架构交叉编译，避免多架构
构建时重复通过 QEMU 运行 Node/Go。本机内网 Registry、HTTP insecure 配置、
登录、专用 builder 创建与验证命令见被 Git 忽略的 `BUILD.local.md`。

### 路径前缀与 Nginx

`PG2DM_BASE_PATH` 默认 `/`（空），支持 `/team/pg2dm` 等多级前缀；必须以 `/`
开头，尾部斜杠会被去掉，修改后需重启。Nginx 代理需保留前缀，`proxy_pass`
末尾不要加 `/`：

```nginx
# 只匹配无尾斜杠的入口，跳转到带斜杠路径；否则 /pg2dm/ 的 location 不会命中
location = /pg2dm {
    return 308 /pg2dm/$is_args$args;
}

location /pg2dm/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

```bash
PG2DM_BASE_PATH=/pg2dm ./build/pg2dm
```

访问 `/pg2dm` 会 308 到 `/pg2dm/`（保留查询参数），`/pg2dm-other` 不会误匹配
（Nginx 需保留上面的精确匹配块，否则请求不会转发到后端）；
页面、SPA 深链、`/pg2dm/assets/*` 和 `/pg2dm/api/*` 均由同一进程处理。不支持
自动侦测 `X-Forwarded-Prefix`，也不支持代理剥掉前缀后按根路径访问。

## API

所有接口返回 JSON；路径省略部署前缀。任务响应不含密码，数据源详情除外。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/connections/test` | 测试 PG/达梦连接 |
| GET/POST | `/api/datasources` | 数据源列表/新建 |
| GET/PUT/DELETE | `/api/datasources/{id}` | 数据源详情/更新/删除 |
| POST | `/api/source/schemas` | 读取源 schema |
| POST | `/api/source/tables` | 读取源表列表 |
| POST | `/api/tasks` | 创建迁移任务 |
| GET | `/api/tasks` | 任务列表 |
| GET | `/api/tasks/{id}` | 任务详情 |

创建任务示例：

```json
{
  "source": { "host": "127.0.0.1", "port": 5432, "database": "db", "user": "u", "password": "p" },
  "target": { "host": "127.0.0.1", "port": 5236, "user": "SYSDBA", "password": "p" },
  "sourceSchema": "public",
  "targetSchema": "SYSDBA",
  "tables": ["orders", "users"]
}
```

`uppercaseTableNames`、`uppercaseColumnNames` 可独立开启；页面默认开启，API
默认 `false`。

## 迁移规则

- 目标 schema 必须已存在。
- 仅迁移普通非分区表；同名目标表跳过，不覆盖、不增量续传。
- 表名转大写后冲突，任务受理返回 400；字段名转大写后重名，整表跳过并说明原因。
- 仅创建主键；自增列按普通整数复制。
- 一次只允许一个任务运行；每 500 行提交一次，失败回滚当前批次。
- 不支持无精度 `numeric`、精度超过 38、数组、空间类型、生成列等；遇到时整表
  跳过并记录原因。

### 类型映射

| PostgreSQL | 达梦 |
| --- | --- |
| `smallint` / `integer` / `bigint` | `SMALLINT` / `INTEGER` / `BIGINT` |
| `real` / `double precision` | `REAL` / `DOUBLE` |
| `numeric(p,s)`，`p <= 38` | `NUMERIC(p,s)` |
| `boolean` | `SMALLINT`，写 0/1 |
| `varchar(n)` / `char(n)` | 按 `VARCHAR(4n)` 预留 UTF-8 空间；超过 8188 转 `CLOB` |
| `text` / `json` / `jsonb` | `CLOB` |
| `bytea` | `BLOB` |
| `uuid` | `VARCHAR(36)` |
| `date` / `time` / `timestamp` | `DATE` / `TIME` / `TIMESTAMP(6)` |
| `timestamptz` | `VARCHAR(64)`，保留含偏移时间文本 |

## 限制

- 任务只保存在内存，重启后清空；没有认证、取消、重试或增量迁移。
- 数据源配置落盘为 JSON，密码明文，请限制文件权限。
- 默认只监听 `127.0.0.1`，适合本机或可信网络。
- 达梦空字符串/NULL、标识符大小写和 `VARCHAR` 长度语义依赖目标库配置。
- 未实现真实数据库集成测试，上线前请自行验证。

## 测试

```bash
go test ./...
go vet ./...
cd frontend && npm run typecheck
```

## 目录

```text
cmd/pg2dm/          后端入口
internal/           连接、类型映射、迁移编排、任务管理、HTTP API、Web UI
config/             数据源示例与本地配置
frontend/           Vue 3 管理台
Dockerfile          多阶段镜像构建
compose.yaml        Compose 示例
Makefile            make build / make image / make image-multi
```
