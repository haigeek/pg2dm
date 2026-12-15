package pg

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"pg2dm/internal/dbquote"
	"pg2dm/internal/model"
	"pg2dm/internal/secret"
)

const metadataQueryTemplate = `
SELECT
	a.attname,
	t.typname,
	format_type(a.atttypid, a.atttypmod),
	a.attnotnull,
	(pk.attnum IS NOT NULL),
	a.atttypmod,
	%s
FROM pg_attribute a
JOIN pg_class c ON c.oid = a.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_type t ON t.oid = a.atttypid
LEFT JOIN (
	SELECT i.indrelid, unnest(i.indkey) AS attnum
	FROM pg_index i
	WHERE i.indisprimary
) pk ON pk.indrelid = a.attrelid AND pk.attnum = a.attnum
WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
  AND c.relkind = 'r' %s
ORDER BY a.attnum`

const tablesQuery = `
SELECT c.relname
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relkind = 'r' AND NOT c.relispartition
ORDER BY c.relname`

// PostgreSQL 9.6 没有分区标记，移除 relispartition 条件。
const tablesQueryBeforePG10 = `
SELECT c.relname
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relkind = 'r'
ORDER BY c.relname`

type Source struct {
	db            *sql.DB
	cfg           model.ConnectionConfig
	serverVersion int
}

// NewFromDB 便于测试注入数据库连接。
func NewFromDB(db *sql.DB, cfg model.ConnectionConfig) *Source {
	return &Source{db: db, cfg: cfg}
}

func Open(ctx context.Context, cfg model.ConnectionConfig) (*Source, error) {
	if err := model.ValidateConnection(cfg, true); err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", BuildDSN(cfg))
	if err != nil {
		return nil, fmt.Errorf("打开 PostgreSQL 连接失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("PostgreSQL 连接失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	// 除了 DSN options 外，再显式设置一次当前会话，保证使用该连接时格式固定。
	if _, err := db.ExecContext(pingCtx, "SET DateStyle TO ISO"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("设置 PostgreSQL 日期格式失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	if _, err := db.ExecContext(pingCtx, "SET extra_float_digits TO 3"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("设置 PostgreSQL 浮点格式失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	var versionText string
	if err := db.QueryRowContext(pingCtx, "SHOW server_version_num").Scan(&versionText); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("读取 PostgreSQL 版本失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	serverVersion, err := strconv.Atoi(strings.TrimSpace(versionText))
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("PostgreSQL 版本号无效: %s", versionText)
	}
	return &Source{db: db, cfg: cfg, serverVersion: serverVersion}, nil
}

func (source *Source) Close() error { return source.db.Close() }

func (source *Source) Schemas(ctx context.Context) ([]string, error) {
	const query = `
SELECT nspname
FROM pg_namespace
WHERE nspname NOT IN ('pg_catalog', 'information_schema')
  AND nspname NOT LIKE 'pg_toast%'
  AND nspname NOT LIKE 'pg_temp_%'
ORDER BY nspname`
	rows, err := source.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("读取 schema 失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	defer rows.Close()

	result := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("读取 schema 失败: %s", secret.Sanitize(err.Error(), source.cfg))
		}
		result = append(result, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取 schema 失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	return result, nil
}

func (source *Source) Tables(ctx context.Context, schema string) ([]string, error) {
	// relkind='r' 只返回普通表，排除分区父表、视图、外部表等。
	query := tablesQuery
	if source.serverVersion > 0 && source.serverVersion < 100000 {
		query = tablesQueryBeforePG10
	}
	rows, err := source.db.QueryContext(ctx, query, schema)
	if err != nil {
		return nil, fmt.Errorf("读取表列表失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	defer rows.Close()

	result := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("读取表列表失败: %s", secret.Sanitize(err.Error(), source.cfg))
		}
		result = append(result, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取表列表失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	return result, nil
}

func (source *Source) TableInfo(ctx context.Context, schema, table string) (model.TableInfo, error) {
	// attgenerated 从 PostgreSQL 12 开始存在；旧版本用 FALSE 补齐同一列。
	generatedExpression := "(a.attgenerated <> '')"
	if source.serverVersion > 0 && source.serverVersion < 120000 {
		generatedExpression = "FALSE"
	}
	partitionFilter := "AND NOT c.relispartition"
	if source.serverVersion > 0 && source.serverVersion < 100000 {
		partitionFilter = ""
	}
	query := fmt.Sprintf(metadataQueryTemplate, generatedExpression, partitionFilter)
	rows, err := source.db.QueryContext(ctx, query, schema, table)
	if err != nil {
		return model.TableInfo{}, fmt.Errorf("读取表结构失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	defer rows.Close()

	info := model.TableInfo{Schema: schema, Name: table}
	for rows.Next() {
		var column model.ColumnInfo
		if err := rows.Scan(&column.Name, &column.PGType, &column.FormatType, &column.NotNull,
			&column.PrimaryKey, &column.Typmod, &column.Generated); err != nil {
			return model.TableInfo{}, fmt.Errorf("读取表结构失败: %s", secret.Sanitize(err.Error(), source.cfg))
		}
		info.Columns = append(info.Columns, column)
	}
	if err := rows.Err(); err != nil {
		return model.TableInfo{}, fmt.Errorf("读取表结构失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	if len(info.Columns) == 0 {
		return model.TableInfo{}, fmt.Errorf("表 %s 不存在或没有可迁移列", table)
	}
	return info, nil
}

// QueryRows 以流式方式读取数据。除 bytea 和 bool 外统一 CAST 为 text：
// numeric 因此保持十进制原值，uuid/date/time/timestamp/json 也不会经过 float64。
func (source *Source) QueryRows(ctx context.Context, schema, table string, columns []model.Column) (model.Rows, error) {
	if len(columns) == 0 {
		return nil, fmt.Errorf("表 %s 没有可迁移列", table)
	}
	selectList := make([]string, 0, len(columns))
	for _, column := range columns {
		sourceName := column.SourceName
		if sourceName == "" {
			sourceName = column.Name
		}
		identifier := dbquote.Ident(sourceName)
		if column.SourceType == "bytea" || column.SourceType == "bool" {
			selectList = append(selectList, identifier)
		} else {
			selectList = append(selectList, "CAST("+identifier+" AS text)")
		}
	}
	query := "SELECT " + strings.Join(selectList, ", ") + " FROM " + dbquote.Qualified(schema, table)
	rows, err := source.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("读取表数据失败: %s", secret.Sanitize(err.Error(), source.cfg))
	}
	return rows, nil
}
