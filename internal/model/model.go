package model

import "time"

// ConnectionConfig 是数据库连接配置。该结构只在后端内部保存，
// 任务查询响应中不会返回，避免凭据泄露。
type ConnectionConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database,omitempty"` // DM 忽略该字段
	User     string `json:"user"`
	Password string `json:"password"`
}

type TestConnectionRequest struct {
	Kind   string           `json:"kind"`
	Config ConnectionConfig `json:"config"`
}

type TestConnectionResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type SchemasRequest struct {
	Source ConnectionConfig `json:"source"`
}

type SchemasResponse struct {
	Schemas []string `json:"schemas"`
}

type TablesRequest struct {
	Source ConnectionConfig `json:"source"`
	Schema string           `json:"schema"`
}

type TablesResponse struct {
	Tables []string `json:"tables"`
}

type CreateTaskRequest struct {
	Source               ConnectionConfig `json:"source"`
	Target               ConnectionConfig `json:"target"`
	SourceSchema         string           `json:"sourceSchema"`
	TargetSchema         string           `json:"targetSchema"`
	Tables               []string         `json:"tables"`
	UppercaseTableNames  bool             `json:"uppercaseTableNames"`
	UppercaseColumnNames bool             `json:"uppercaseColumnNames"`
}

type MigrationRequest struct {
	Source               ConnectionConfig
	Target               ConnectionConfig
	SourceSchema         string
	TargetSchema         string
	Tables               []string
	UppercaseTableNames  bool
	UppercaseColumnNames bool
}

// ColumnInfo 来自 PostgreSQL catalog，保留原始类型信息供映射层判断。
type ColumnInfo struct {
	Name       string
	PGType     string
	FormatType string
	NotNull    bool
	PrimaryKey bool
	Typmod     int
	Generated  bool
}

type TableInfo struct {
	Schema  string
	Name    string
	Columns []ColumnInfo
}

// Rows 抽象 *sql.Rows，便于迁移编排层使用内存测试数据。
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

// Column 同时保留源列名和目标列名。
// SourceName 用于读取 PostgreSQL；Name 是达梦建表/写入使用的目标列名。
type Column struct {
	SourceName string
	Name       string
	SourceType string
	SQLType    string
	NotNull    bool
	PrimaryKey bool
}

type TableResult struct {
	Name       string `json:"name"`
	TargetName string `json:"targetName,omitempty"`
	Status     string `json:"status"` // completed / skipped / failed
	Rows       int64  `json:"rows"`
	Message    string `json:"message,omitempty"`
}

type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// TaskView 是 API 唯一对外暴露的任务结构，不含任何连接配置。
type TaskView struct {
	ID                   string        `json:"id"`
	Status               string        `json:"status"` // pending / running / success / partial / failed
	CreatedAt            time.Time     `json:"createdAt"`
	StartedAt            *time.Time    `json:"startedAt,omitempty"`
	FinishedAt           *time.Time    `json:"finishedAt,omitempty"`
	DurationMs           int64         `json:"durationMs"`
	SourceSchema         string        `json:"sourceSchema"`
	TargetSchema         string        `json:"targetSchema"`
	TablesRequested      int           `json:"tablesRequested"`
	TablesCompleted      int           `json:"tablesCompleted"`
	TablesSkipped        int           `json:"tablesSkipped"`
	TablesFailed         int           `json:"tablesFailed"`
	TotalRows            int64         `json:"totalRows"`
	UppercaseTableNames  bool          `json:"uppercaseTableNames"`
	UppercaseColumnNames bool          `json:"uppercaseColumnNames"`
	Tables               []TableResult `json:"tables"`
	Logs                 []LogEntry    `json:"logs"`
	Error                string        `json:"error,omitempty"`
}

type TaskListResponse struct {
	Tasks []TaskView `json:"tasks"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
