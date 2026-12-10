package migrate

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"pg2dm/internal/model"
)

type fakeRows struct {
	data   [][]any
	index  int
	err    error
	closed bool
}

func (r *fakeRows) Next() bool {
	return r.index < len(r.data)
}

func (r *fakeRows) Scan(dest ...any) error {
	row := r.data[r.index]
	r.index++
	for i := range dest {
		*(dest[i].(*any)) = row[i]
	}
	return nil
}

func (r *fakeRows) Err() error   { return r.err }
func (r *fakeRows) Close() error { r.closed = true; return nil }

type fakeSource struct {
	info         map[string]model.TableInfo
	data         map[string][][]any
	infoErr      map[string]error
	queryErr     map[string]error
	lastSchema   string
	queryCalled  bool
	queryColumns map[string][]model.Column
}

func (s *fakeSource) TableInfo(_ context.Context, schema, table string) (model.TableInfo, error) {
	s.lastSchema = schema
	if err := s.infoErr[table]; err != nil {
		return model.TableInfo{}, err
	}
	return s.info[table], nil
}

func (s *fakeSource) QueryRows(_ context.Context, _, table string, columns []model.Column) (model.Rows, error) {
	s.queryCalled = true
	if s.queryColumns == nil {
		s.queryColumns = make(map[string][]model.Column)
	}
	s.queryColumns[table] = append([]model.Column(nil), columns...)
	if err := s.queryErr[table]; err != nil {
		return nil, err
	}
	return &fakeRows{data: s.data[table]}, nil
}

func (s *fakeSource) Close() error { return nil }

type fakeTarget struct {
	actualSchema   string
	schemaFound    bool
	schemaErr      error
	existing       map[string]bool
	tableErr       map[string]error
	createErr      map[string]error
	failBatch      map[string]int
	dropErr        map[string]error
	created        []string
	dropped        []string
	batchSizes     map[string][]int
	committed      map[string]int
	schemaCalls    int
	existsChecked  []string
	createdColumns map[string][]model.Column
	insertColumns  map[string][]model.Column
	insertRows     map[string][][]any
}

func newFakeTarget() *fakeTarget {
	return &fakeTarget{
		actualSchema:   "DM",
		schemaFound:    true,
		existing:       map[string]bool{},
		tableErr:       map[string]error{},
		createErr:      map[string]error{},
		failBatch:      map[string]int{},
		dropErr:        map[string]error{},
		batchSizes:     map[string][]int{},
		committed:      map[string]int{},
		createdColumns: map[string][]model.Column{},
		insertColumns:  map[string][]model.Column{},
		insertRows:     map[string][][]any{},
	}
}

func (t *fakeTarget) SchemaExists(_ context.Context, _ string) (string, bool, error) {
	t.schemaCalls++
	return t.actualSchema, t.schemaFound, t.schemaErr
}

func (t *fakeTarget) TableExists(_ context.Context, _, table string) (bool, error) {
	t.existsChecked = append(t.existsChecked, table)
	if err := t.tableErr[table]; err != nil {
		return false, err
	}
	return t.existing[table], nil
}

func (t *fakeTarget) CreateTable(_ context.Context, _, table string, columns []model.Column) error {
	if err := t.createErr[table]; err != nil {
		return err
	}
	t.created = append(t.created, table)
	t.createdColumns[table] = append([]model.Column(nil), columns...)
	return nil
}

func (t *fakeTarget) InsertBatch(_ context.Context, _, table string, columns []model.Column, rows [][]any) error {
	t.insertColumns[table] = append([]model.Column(nil), columns...)
	clonedRows := make([][]any, len(rows))
	for index := range rows {
		clonedRows[index] = append([]any(nil), rows[index]...)
	}
	t.insertRows[table] = clonedRows
	t.batchSizes[table] = append(t.batchSizes[table], len(rows))
	if t.failBatch[table] == len(t.batchSizes[table]) {
		return errors.New("insert failed")
	}
	t.committed[table] += len(rows)
	return nil
}

func (t *fakeTarget) DropTable(_ context.Context, _, table string) error {
	t.dropped = append(t.dropped, table)
	return t.dropErr[table]
}

func (t *fakeTarget) Close() error { return nil }

func intInfo(name string) model.TableInfo {
	return model.TableInfo{
		Schema: "public",
		Name:   name,
		Columns: []model.ColumnInfo{
			{Name: "id", PGType: "int4", FormatType: "integer", NotNull: true},
		},
	}
}

func intRows(count int) [][]any {
	result := make([][]any, 0, count)
	for i := 0; i < count; i++ {
		result = append(result, []any{strconv.Itoa(i)})
	}
	return result
}

func TestRunCommitsEvery500Rows(t *testing.T) {
	source := &fakeSource{
		info: map[string]model.TableInfo{"t": intInfo("t")},
		data: map[string][][]any{"t": intRows(1200)},
	}
	target := newFakeTarget()
	var lastCommitted int64
	hooks := Hooks{
		RowsCommitted: func(total int64) { lastCommitted = total },
	}
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public",
		TargetSchema: "DM",
		Tables:       []string{"t"},
	}, hooks)

	if summary.Error != "" {
		t.Fatal(summary.Error)
	}
	if source.lastSchema != "public" {
		t.Fatalf("source schema mismatch: %q", source.lastSchema)
	}
	got := target.batchSizes["t"]
	want := []int{500, 500, 200}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("batch sizes = %v, want %v", got, want)
	}
	if summary.TotalRows != 1200 || lastCommitted != 1200 {
		t.Fatalf("rows = %d/%d", summary.TotalRows, lastCommitted)
	}
	if len(summary.Results) != 1 || summary.Results[0].Status != "completed" || summary.Results[0].Rows != 1200 {
		t.Fatalf("unexpected result: %+v", summary.Results)
	}
	if summary.Results[0].TargetName != "t" {
		t.Fatalf("target name mismatch: %+v", summary.Results[0])
	}
	if len(target.dropped) != 0 {
		t.Fatal("successful table must not be dropped")
	}
}

func TestRunFailureRollsBackAndDropsOnlyCreatedTable(t *testing.T) {
	source := &fakeSource{
		info: map[string]model.TableInfo{"t": intInfo("t")},
		data: map[string][][]any{"t": intRows(800)},
	}
	target := newFakeTarget()
	target.failBatch["t"] = 2
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "DM", Tables: []string{"t"},
	}, Hooks{})

	if len(summary.Results) != 1 {
		t.Fatalf("unexpected results: %+v", summary.Results)
	}
	result := summary.Results[0]
	if result.Status != "failed" || result.Rows != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(target.dropped) != 1 || target.dropped[0] != "t" {
		t.Fatalf("expected cleanup drop, got %v", target.dropped)
	}
	if summary.TotalRows != 0 {
		t.Fatalf("dropped rows must not count: %d", summary.TotalRows)
	}
	if !strings.Contains(result.Message, "500") || !strings.Contains(result.Message, "已随新建表回滚删除") {
		t.Fatalf("unexpected message: %s", result.Message)
	}
	if strings.Contains(result.Message, "仍残留") {
		t.Fatalf("must not claim residual rows after successful drop: %s", result.Message)
	}
}

func TestRunCleanupFailureReportsResidualRows(t *testing.T) {
	source := &fakeSource{
		info: map[string]model.TableInfo{"t": intInfo("t")},
		data: map[string][][]any{"t": intRows(800)},
	}
	target := newFakeTarget()
	target.failBatch["t"] = 2
	target.dropErr["t"] = errors.New("drop denied")
	var lastCommitted int64
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "DM", Tables: []string{"t"},
	}, Hooks{RowsCommitted: func(total int64) { lastCommitted = total }})

	result := summary.Results[0]
	if result.Status != "failed" || result.Rows != 500 {
		t.Fatalf("residual rows not reported: %+v", result)
	}
	if summary.TotalRows != 500 || lastCommitted != 500 {
		t.Fatalf("total residual mismatch: summary=%d hook=%d", summary.TotalRows, lastCommitted)
	}
	if !strings.Contains(result.Message, "500") ||
		!strings.Contains(result.Message, "仍残留") ||
		!strings.Contains(result.Message, "清理失败") {
		t.Fatalf("unexpected message: %s", result.Message)
	}
	if strings.Contains(result.Message, "已随新建表回滚删除") {
		t.Fatalf("must not claim deletion when cleanup failed: %s", result.Message)
	}
}

func TestRunSkipsExistingAndUnsupportedTables(t *testing.T) {
	unsupported := model.TableInfo{Schema: "public", Name: "geo", Columns: []model.ColumnInfo{
		{Name: "shape", PGType: "geometry", FormatType: "geometry"},
	}}
	source := &fakeSource{
		info: map[string]model.TableInfo{"existing": intInfo("existing"), "geo": unsupported},
	}
	target := newFakeTarget()
	target.existing["existing"] = true
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "DM", Tables: []string{"existing", "geo"},
	}, Hooks{})

	if len(summary.Results) != 2 {
		t.Fatalf("unexpected results: %+v", summary.Results)
	}
	if summary.Results[0].Status != "skipped" || !strings.Contains(summary.Results[0].Message, "不覆盖") {
		t.Fatalf("existing table not skipped: %+v", summary.Results[0])
	}
	if summary.Results[1].Status != "skipped" || !strings.Contains(summary.Results[1].Message, "整表跳过") {
		t.Fatalf("unsupported table not skipped: %+v", summary.Results[1])
	}
	if len(target.created) != 0 || len(target.dropped) != 0 {
		t.Fatalf("skipped tables must not create/drop: created=%v dropped=%v", target.created, target.dropped)
	}
}

func TestRunCreateFailureDoesNotDrop(t *testing.T) {
	source := &fakeSource{
		info: map[string]model.TableInfo{"t": intInfo("t")},
		data: map[string][][]any{"t": intRows(10)},
	}
	target := newFakeTarget()
	target.createErr["t"] = errors.New("create failed")
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "DM", Tables: []string{"t"},
	}, Hooks{})

	if summary.Results[0].Status != "failed" {
		t.Fatalf("expected failed: %+v", summary.Results[0])
	}
	if len(target.dropped) != 0 {
		t.Fatalf("must not drop when create failed: %v", target.dropped)
	}
}

func TestRunContinuesAfterTableError(t *testing.T) {
	source := &fakeSource{
		info:    map[string]model.TableInfo{"broken": intInfo("broken"), "ok": intInfo("ok")},
		data:    map[string][][]any{"ok": intRows(3)},
		infoErr: map[string]error{"broken": errors.New("metadata failed")},
	}
	target := newFakeTarget()
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "DM", Tables: []string{"broken", "ok"},
	}, Hooks{})

	if len(summary.Results) != 2 || summary.Results[0].Status != "failed" ||
		summary.Results[1].Status != "completed" {
		t.Fatalf("runner did not continue: %+v", summary.Results)
	}
	if summary.TotalRows != 3 {
		t.Fatalf("unexpected total rows: %d", summary.TotalRows)
	}
}

func TestRunMissingTargetSchema(t *testing.T) {
	source := &fakeSource{}
	target := newFakeTarget()
	target.schemaFound = false
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema: "public", TargetSchema: "missing", Tables: []string{"t"},
	}, Hooks{})
	if !strings.Contains(summary.Error, "不存在") {
		t.Fatalf("unexpected error: %q", summary.Error)
	}
	if source.queryCalled {
		t.Fatal("must not query tables when schema missing")
	}
}

func TestRunUppercaseOptionCombinations(t *testing.T) {
	cases := []struct {
		name            string
		uppercaseTable  bool
		uppercaseColumn bool
		wantTable       string
		wantColumn      string
	}{
		{name: "both off", uppercaseTable: false, uppercaseColumn: false, wantTable: "orders", wantColumn: "id"},
		{name: "table only", uppercaseTable: true, uppercaseColumn: false, wantTable: "ORDERS", wantColumn: "id"},
		{name: "column only", uppercaseTable: false, uppercaseColumn: true, wantTable: "orders", wantColumn: "ID"},
		{name: "both on", uppercaseTable: true, uppercaseColumn: true, wantTable: "ORDERS", wantColumn: "ID"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			source := &fakeSource{
				info: map[string]model.TableInfo{
					"orders": intInfo("orders"),
				},
				data: map[string][][]any{"orders": intRows(2)},
			}
			target := newFakeTarget()
			var logs []string
			summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
				SourceSchema:         "public",
				TargetSchema:         "DM",
				Tables:               []string{"orders"},
				UppercaseTableNames:  test.uppercaseTable,
				UppercaseColumnNames: test.uppercaseColumn,
			}, Hooks{Log: func(_, message string) { logs = append(logs, message) }})

			if summary.Error != "" || len(summary.Results) != 1 {
				t.Fatalf("unexpected summary: %+v", summary)
			}
			result := summary.Results[0]
			if result.Name != "orders" || result.TargetName != test.wantTable || result.Status != "completed" {
				t.Fatalf("unexpected result: %+v", result)
			}
			if len(target.created) != 1 || target.created[0] != test.wantTable {
				t.Fatalf("created tables = %v", target.created)
			}
			if got := target.createdColumns[test.wantTable][0]; got.Name != test.wantColumn || got.SourceName != "id" {
				t.Fatalf("DDL columns = %+v", got)
			}
			if got := target.insertColumns[test.wantTable][0]; got.Name != test.wantColumn || got.SourceName != "id" {
				t.Fatalf("DML columns = %+v", got)
			}
			if got := source.queryColumns["orders"][0]; got.Name != test.wantColumn || got.SourceName != "id" {
				t.Fatalf("source query columns = %+v", got)
			}
			if len(target.existsChecked) != 1 || target.existsChecked[0] != test.wantTable {
				t.Fatalf("exists checks = %v", target.existsChecked)
			}
			if test.uppercaseTable {
				joined := strings.Join(logs, "\n")
				if !strings.Contains(joined, "orders -> ORDERS") {
					t.Fatalf("logs do not show source -> target: %v", logs)
				}
			}
		})
	}
}

func TestRunRejectsTableNameConversionConflictBeforeTargetWork(t *testing.T) {
	source := &fakeSource{}
	target := newFakeTarget()
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema:        "public",
		TargetSchema:        "DM",
		Tables:              []string{"foo", "FOO"},
		UppercaseTableNames: true,
	}, Hooks{})

	if !strings.Contains(summary.Error, "冲突") {
		t.Fatalf("unexpected error: %q", summary.Error)
	}
	if len(summary.Results) != 0 || target.schemaCalls != 0 ||
		len(target.existsChecked) != 0 || len(target.created) != 0 || source.queryCalled {
		t.Fatalf("target work happened before conflict rejection: %+v", target)
	}
}

func TestRunColumnConversionConflictSkipsWholeTable(t *testing.T) {
	info := model.TableInfo{
		Schema: "public",
		Name:   "orders",
		Columns: []model.ColumnInfo{
			{Name: "id", PGType: "int4", FormatType: "integer"},
			{Name: "ID", PGType: "int4", FormatType: "integer"},
		},
	}
	source := &fakeSource{info: map[string]model.TableInfo{"orders": info}}
	target := newFakeTarget()
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema:         "public",
		TargetSchema:         "DM",
		Tables:               []string{"orders"},
		UppercaseColumnNames: true,
	}, Hooks{})

	if len(summary.Results) != 1 {
		t.Fatalf("unexpected results: %+v", summary.Results)
	}
	result := summary.Results[0]
	if result.Status != "skipped" || result.TargetName != "orders" ||
		!strings.Contains(result.Message, "字段名转大写后重复") {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(target.created) != 0 || source.queryCalled {
		t.Fatal("column conflict must skip before DDL/DML")
	}
}

func TestRunSkipsExistingConvertedTargetTable(t *testing.T) {
	source := &fakeSource{info: map[string]model.TableInfo{"orders": intInfo("orders")}}
	target := newFakeTarget()
	target.existing["ORDERS"] = true
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema:        "public",
		TargetSchema:        "DM",
		Tables:              []string{"orders"},
		UppercaseTableNames: true,
	}, Hooks{})

	result := summary.Results[0]
	if result.Status != "skipped" || result.Name != "orders" || result.TargetName != "ORDERS" {
		t.Fatalf("unexpected skip result: %+v", result)
	}
	if len(target.existsChecked) != 1 || target.existsChecked[0] != "ORDERS" {
		t.Fatalf("existing check used wrong name: %v", target.existsChecked)
	}
	if len(target.created) != 0 || source.queryCalled {
		t.Fatal("existing target must be skipped without source read or create")
	}
}

func TestRunCleanupUsesConvertedTargetName(t *testing.T) {
	source := &fakeSource{
		info: map[string]model.TableInfo{"orders": intInfo("orders")},
		data: map[string][][]any{"orders": intRows(800)},
	}
	target := newFakeTarget()
	target.failBatch["ORDERS"] = 2
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema:        "public",
		TargetSchema:        "DM",
		Tables:              []string{"orders"},
		UppercaseTableNames: true,
	}, Hooks{})

	result := summary.Results[0]
	if result.Status != "failed" || result.Name != "orders" || result.TargetName != "ORDERS" {
		t.Fatalf("unexpected failure result: %+v", result)
	}
	if len(target.dropped) != 1 || target.dropped[0] != "ORDERS" {
		t.Fatalf("cleanup used wrong target: %v", target.dropped)
	}
}

func TestRunUppercasePreservesValueOrder(t *testing.T) {
	info := model.TableInfo{
		Schema: "public",
		Name:   "orders",
		Columns: []model.ColumnInfo{
			{Name: "tenant_id", PGType: "int4", FormatType: "integer", PrimaryKey: true},
			{Name: "id", PGType: "int4", FormatType: "integer", PrimaryKey: true},
		},
	}
	source := &fakeSource{
		info: map[string]model.TableInfo{"orders": info},
		data: map[string][][]any{"orders": {{"7", "9"}}},
	}
	target := newFakeTarget()
	summary := NewRunner(source, target).Run(context.Background(), model.MigrationRequest{
		SourceSchema:         "public",
		TargetSchema:         "DM",
		Tables:               []string{"orders"},
		UppercaseTableNames:  true,
		UppercaseColumnNames: true,
	}, Hooks{})
	if summary.Error != "" {
		t.Fatal(summary.Error)
	}
	columns := target.createdColumns["ORDERS"]
	if len(columns) != 2 || columns[0].Name != "TENANT_ID" || columns[1].Name != "ID" ||
		!columns[0].PrimaryKey || !columns[1].PrimaryKey ||
		columns[0].SourceName != "tenant_id" || columns[1].SourceName != "id" {
		t.Fatalf("composite key mapping mismatch: %+v", columns)
	}
	if target.committed["ORDERS"] != 1 {
		t.Fatalf("row count mismatch: %v", target.committed)
	}
	inserted := target.insertRows["ORDERS"]
	if len(inserted) != 1 || inserted[0][0] != int64(7) || inserted[0][1] != int64(9) {
		t.Fatalf("values/order changed: %+v", inserted)
	}
}
