package migrate

import (
	"context"
	"fmt"
	"time"

	"pg2dm/internal/dm"
	"pg2dm/internal/model"
	"pg2dm/internal/pg"
)

const BatchSize = 500

type Source interface {
	TableInfo(ctx context.Context, schema, table string) (model.TableInfo, error)
	QueryRows(ctx context.Context, schema, table string, columns []model.Column) (model.Rows, error)
	Close() error
}

type Target interface {
	SchemaExists(ctx context.Context, name string) (string, bool, error)
	TableExists(ctx context.Context, schema, table string) (bool, error)
	CreateTable(ctx context.Context, schema, table string, columns []model.Column) error
	InsertBatch(ctx context.Context, schema, table string, columns []model.Column, rows [][]any) error
	DropTable(ctx context.Context, schema, table string) error
	Close() error
}

type Hooks struct {
	Log           func(level, message string)
	RowsCommitted func(total int64)
	TableDone     func(result model.TableResult)
}

type Summary struct {
	Error     string
	TotalRows int64
	Results   []model.TableResult
}

type Runner struct {
	source Source
	target Target
}

func NewRunner(source Source, target Target) *Runner {
	return &Runner{source: source, target: target}
}

// Execute 为一次任务打开独立连接，连接只在本任务内使用并及时关闭。
func Execute(ctx context.Context, request model.MigrationRequest, hooks Hooks) Summary {
	source, err := pg.Open(ctx, request.Source)
	if err != nil {
		hooks.log("error", err.Error())
		return Summary{Error: err.Error()}
	}
	defer source.Close()

	target, err := dm.Open(ctx, request.Target)
	if err != nil {
		hooks.log("error", err.Error())
		return Summary{Error: err.Error()}
	}
	defer target.Close()

	return NewRunner(source, target).Run(ctx, request, hooks)
}

func (runner *Runner) Run(ctx context.Context, request model.MigrationRequest, hooks Hooks) Summary {
	summary := Summary{Results: make([]model.TableResult, 0, len(request.Tables))}

	// 在任何目标写入前拒绝转换冲突，避免只迁移部分表后才发现同名。
	if err := ValidateTargetTableNames(request.Tables, request.UppercaseTableNames); err != nil {
		summary.Error = err.Error()
		hooks.log("error", summary.Error)
		return summary
	}

	actualSchema, ok, err := runner.target.SchemaExists(ctx, request.TargetSchema)
	if err != nil {
		summary.Error = err.Error()
		hooks.log("error", summary.Error)
		return summary
	}
	if !ok {
		summary.Error = fmt.Sprintf("目标 schema %s 不存在，请先在达梦中创建", request.TargetSchema)
		hooks.log("error", summary.Error)
		return summary
	}
	hooks.log("info", "开始迁移，目标 schema: "+actualSchema)

	for _, table := range request.Tables {
		if err := ctx.Err(); err != nil {
			summary.Error = "迁移被中断: " + err.Error()
			hooks.log("error", summary.Error)
			return summary
		}
		targetTable := TargetTableName(table, request.UppercaseTableNames)
		result := runner.migrateTable(ctx, request.SourceSchema, actualSchema, table, targetTable,
			request.UppercaseColumnNames, summary.TotalRows, hooks)
		// Rows 只包含最终仍保留在该表中的行；清理失败时失败表也会贡献残留行数。
		summary.TotalRows += result.Rows
		hooks.rowsCommitted(summary.TotalRows)
		summary.Results = append(summary.Results, result)
		if hooks.TableDone != nil {
			hooks.TableDone(result)
		}
	}
	return summary
}

func (runner *Runner) migrateTable(ctx context.Context, sourceSchema, targetSchema, sourceTable, targetTable string,
	uppercaseColumnNames bool, totalBefore int64, hooks Hooks) model.TableResult {
	hooks.log("info", fmt.Sprintf("开始处理表 %s -> %s", sourceTable, targetTable))

	exists, err := runner.target.TableExists(ctx, targetSchema, targetTable)
	if err != nil {
		hooks.log("error", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, err.Error()))
		return tableResult(sourceTable, targetTable, "failed", 0, err.Error())
	}
	if exists {
		message := fmt.Sprintf("目标表 %s 已存在，已跳过（不覆盖）", targetTable)
		hooks.log("warn", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, message))
		return tableResult(sourceTable, targetTable, "skipped", 0, message)
	}

	info, err := runner.source.TableInfo(ctx, sourceSchema, sourceTable)
	if err != nil {
		hooks.log("error", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, err.Error()))
		return tableResult(sourceTable, targetTable, "failed", 0, err.Error())
	}
	columns, err := MapColumnsWithOptions(info, uppercaseColumnNames)
	if err != nil {
		message := "整表跳过: " + err.Error()
		hooks.log("warn", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, message))
		return tableResult(sourceTable, targetTable, "skipped", 0, message)
	}

	if err := runner.target.CreateTable(ctx, targetSchema, targetTable, columns); err != nil {
		hooks.log("error", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, err.Error()))
		return tableResult(sourceTable, targetTable, "failed", 0, err.Error())
	}
	hooks.log("info", fmt.Sprintf("表 %s -> %s: 已创建目标表", sourceTable, targetTable))

	committed, copyErr := runner.copyTable(ctx, info, columns, targetSchema, targetTable, totalBefore, hooks)
	if copyErr != nil {
		// 当前批次已由 InsertBatch 内部回滚；随后只删除本任务成功新建的表。
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cleanupErr := runner.target.DropTable(cleanupCtx, targetSchema, targetTable)
		cancel()
		message := copyErr.Error()
		if cleanupErr != nil {
			if committed > 0 {
				message += fmt.Sprintf("；失败前已提交 %d 行仍残留在新建表中", committed)
			}
			message += "；清理失败: " + cleanupErr.Error() + "，请手工删除该表并核对残留数据"
			hooks.log("error", fmt.Sprintf("表 %s -> %s: 清理失败: %s", sourceTable, targetTable, cleanupErr.Error()))
			hooks.rowsCommitted(totalBefore + committed)
			return tableResult(sourceTable, targetTable, "failed", committed, message)
		}
		if committed > 0 {
			message += fmt.Sprintf("；失败前已提交 %d 行，已随新建表回滚删除", committed)
		} else {
			message += "；已删除本任务新建的目标表"
		}
		hooks.log("warn", fmt.Sprintf("表 %s -> %s: 迁移失败，已删除本任务新建的目标表", sourceTable, targetTable))
		hooks.rowsCommitted(totalBefore)
		hooks.log("error", fmt.Sprintf("表 %s -> %s: %s", sourceTable, targetTable, message))
		return tableResult(sourceTable, targetTable, "failed", 0, message)
	}

	hooks.log("info", fmt.Sprintf("表 %s -> %s 完成，写入 %d 行", sourceTable, targetTable, committed))
	return tableResult(sourceTable, targetTable, "completed", committed, "")
}

func (runner *Runner) copyTable(ctx context.Context, info model.TableInfo, columns []model.Column,
	targetSchema, table string, totalBefore int64, hooks Hooks) (int64, error) {
	rows, err := runner.source.QueryRows(ctx, info.Schema, info.Name, columns)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	batch := make([][]any, 0, BatchSize)
	var committed int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := runner.target.InsertBatch(ctx, targetSchema, table, columns, batch); err != nil {
			return err
		}
		committed += int64(len(batch))
		batch = batch[:0]
		hooks.rowsCommitted(totalBefore + committed)
		return nil
	}

	for rows.Next() {
		raw := make([]any, len(columns))
		dest := make([]any, len(columns))
		for index := range raw {
			dest[index] = &raw[index]
		}
		if err := rows.Scan(dest...); err != nil {
			return committed, fmt.Errorf("读取源数据失败: %w", err)
		}
		converted := make([]any, len(columns))
		for index, value := range raw {
			converted[index], err = ConvertValue(value, columns[index])
			if err != nil {
				return committed, err
			}
		}
		batch = append(batch, converted)
		if len(batch) == BatchSize {
			if err := flush(); err != nil {
				return committed, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return committed, fmt.Errorf("读取源数据失败: %w", err)
	}
	if err := flush(); err != nil {
		return committed, err
	}
	return committed, nil
}

func tableResult(sourceName, targetName, status string, rows int64, message string) model.TableResult {
	return model.TableResult{
		Name:       sourceName,
		TargetName: targetName,
		Status:     status,
		Rows:       rows,
		Message:    message,
	}
}

func (hooks Hooks) log(level, message string) {
	if hooks.Log != nil {
		hooks.Log(level, message)
	}
}

func (hooks Hooks) rowsCommitted(total int64) {
	if hooks.RowsCommitted != nil {
		hooks.RowsCommitted(total)
	}
}
