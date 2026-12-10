package dm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"pg2dm/internal/dbquote"
	"pg2dm/internal/model"
	"pg2dm/internal/secret"
)

type Target struct {
	db  *sql.DB
	cfg model.ConnectionConfig
}

func NewFromDB(db *sql.DB, cfg model.ConnectionConfig) *Target {
	return &Target{db: db, cfg: cfg}
}

func Open(ctx context.Context, cfg model.ConnectionConfig) (*Target, error) {
	dsn, err := BuildDSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("dm", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开达梦连接失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("达梦连接失败: %s", secret.Sanitize(err.Error(), cfg))
	}
	return &Target{db: db, cfg: cfg}, nil
}

func (target *Target) Close() error { return target.db.Close() }

// SchemaExists 返回数据库中实际保存的 schema 名称，避免大小写导致限定名失配。
func (target *Target) SchemaExists(ctx context.Context, name string) (string, bool, error) {
	const query = `SELECT NAME FROM SYS.SYSOBJECTS WHERE TYPE$ = 'SCH' AND (NAME = ? OR UPPER(NAME) = UPPER(?))`
	rows, err := target.db.QueryContext(ctx, query, name, name)
	if err != nil {
		return "", false, fmt.Errorf("检查目标 schema 失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	defer rows.Close()

	candidates := make([]string, 0, 2)
	for rows.Next() {
		var actual string
		if err := rows.Scan(&actual); err != nil {
			return "", false, fmt.Errorf("检查目标 schema 失败: %s", secret.Sanitize(err.Error(), target.cfg))
		}
		if actual == name {
			// 精确匹配优先，避免同名不同大小写的 schema 被误选。
			return actual, true, nil
		}
		candidates = append(candidates, actual)
	}
	if err := rows.Err(); err != nil {
		return "", false, fmt.Errorf("检查目标 schema 失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	if len(candidates) == 1 {
		return candidates[0], true, nil
	}
	if len(candidates) > 1 {
		return "", false, fmt.Errorf("目标 schema %s 存在大小写歧义（多个候选），请使用精确大小写", name)
	}
	return "", false, nil
}

func (target *Target) TableExists(ctx context.Context, schema, table string) (bool, error) {
	const query = `SELECT COUNT(*) FROM ALL_TABLES WHERE OWNER = ? AND TABLE_NAME = ?`
	var count int
	if err := target.db.QueryRowContext(ctx, query, schema, table).Scan(&count); err != nil {
		return false, fmt.Errorf("检查目标表失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	return count > 0, nil
}

func (target *Target) CreateTable(ctx context.Context, schema, table string, columns []model.Column) error {
	defs := make([]string, 0, len(columns)+1)
	primaryKeys := make([]string, 0)
	for _, column := range columns {
		def := dbquote.Ident(column.Name) + " " + column.SQLType
		if column.NotNull || column.PrimaryKey {
			def += " NOT NULL"
		}
		defs = append(defs, def)
		if column.PrimaryKey {
			primaryKeys = append(primaryKeys, dbquote.Ident(column.Name))
		}
	}
	if len(primaryKeys) > 0 {
		defs = append(defs, "PRIMARY KEY ("+strings.Join(primaryKeys, ", ")+")")
	}
	query := "CREATE TABLE " + dbquote.Qualified(schema, table) + " (\n  " +
		strings.Join(defs, ",\n  ") + "\n)"
	if _, err := target.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("创建目标表失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	return nil
}

// InsertBatch 在一个事务内写入一批数据；调用方仅在返回 nil 时计入已提交行数。
func (target *Target) InsertBatch(ctx context.Context, schema, table string, columns []model.Column, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	names := make([]string, 0, len(columns))
	holders := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, dbquote.Ident(column.Name))
		holders = append(holders, "?")
	}
	query := "INSERT INTO " + dbquote.Qualified(schema, table) + " (" +
		strings.Join(names, ", ") + ") VALUES (" + strings.Join(holders, ", ") + ")"

	transaction, err := target.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启目标事务失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	defer transaction.Rollback()
	statement, err := transaction.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("准备写入语句失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	defer statement.Close()
	for _, row := range rows {
		if _, err := statement.ExecContext(ctx, row...); err != nil {
			return fmt.Errorf("写入目标表失败: %s", secret.Sanitize(err.Error(), target.cfg))
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("提交目标事务失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	return nil
}

func (target *Target) DropTable(ctx context.Context, schema, table string) error {
	query := "DROP TABLE " + dbquote.Qualified(schema, table)
	if _, err := target.db.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("清理目标表失败: %s", secret.Sanitize(err.Error(), target.cfg))
	}
	return nil
}
