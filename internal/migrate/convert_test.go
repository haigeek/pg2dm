package migrate

import (
	"strings"
	"testing"
	"time"

	"pg2dm/internal/model"
)

func numericTypmod(precision, scale int) int {
	return ((precision << 16) | (scale & 0x7ff)) + 4
}

func TestMapColumnsSupportedTypes(t *testing.T) {
	info := model.TableInfo{
		Schema: "public",
		Name:   "demo",
		Columns: []model.ColumnInfo{
			{Name: "i2", PGType: "int2", Typmod: -1},
			{Name: "i4", PGType: "int4", Typmod: -1},
			{Name: "i8", PGType: "int8", Typmod: -1},
			{Name: "f4", PGType: "float4", Typmod: -1},
			{Name: "f8", PGType: "float8", Typmod: -1},
			{Name: "amount", PGType: "numeric", Typmod: numericTypmod(38, 10)},
			{Name: "flag", PGType: "bool", Typmod: -1},
			{Name: "code", PGType: "varchar", Typmod: 10 + 4},
			{Name: "note", PGType: "text", Typmod: -1},
			{Name: "doc", PGType: "jsonb", Typmod: -1},
			{Name: "blob", PGType: "bytea", Typmod: -1},
			{Name: "id", PGType: "uuid", Typmod: -1, PrimaryKey: true},
			{Name: "d", PGType: "date", Typmod: -1},
			{Name: "tm", PGType: "time", Typmod: -1},
			{Name: "ts", PGType: "timestamp", Typmod: -1},
			{Name: "tstz", PGType: "timestamptz", Typmod: -1},
		},
	}
	columns, err := MapColumns(info)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"SMALLINT", "INTEGER", "BIGINT", "REAL", "DOUBLE", "NUMERIC(38,10)",
		"SMALLINT", "VARCHAR(40)", "CLOB", "CLOB", "BLOB", "VARCHAR(36)",
		"DATE", "TIME", "TIMESTAMP(6)", "VARCHAR(64)",
	}
	for i, column := range columns {
		if column.SQLType != want[i] {
			t.Fatalf("column %s: got %s, want %s", column.Name, column.SQLType, want[i])
		}
	}
}

func TestMapColumnsUnsupportedSkipsWholeTable(t *testing.T) {
	tests := []model.ColumnInfo{
		{Name: "n", PGType: "numeric", Typmod: -1},
		{Name: "n", PGType: "numeric", Typmod: numericTypmod(39, 2)},
		{Name: "n", PGType: "numeric", Typmod: numericTypmod(10, 11)},
		{Name: "arr", PGType: "_int4", FormatType: "integer[]", Typmod: -1},
		{Name: "geo", PGType: "geometry", Typmod: -1},
		{Name: "generated", PGType: "int4", Typmod: -1, Generated: true},
		{Name: "pk_text", PGType: "text", Typmod: -1, PrimaryKey: true},
		{Name: "pk_bytea", PGType: "bytea", Typmod: -1, PrimaryKey: true},
	}
	for _, column := range tests {
		_, err := MapColumns(model.TableInfo{Columns: []model.ColumnInfo{column}})
		var unsupported *UnsupportedError
		if err == nil || !strings.Contains(err.Error(), "暂不支持") &&
			!strings.Contains(err.Error(), "精度") &&
			!strings.Contains(err.Error(), "小数位") &&
			!strings.Contains(err.Error(), "主键列") {
			if !asUnsupported(err, &unsupported) {
				t.Fatalf("column %+v: expected unsupported error, got %v", column, err)
			}
		}
	}
}

func asUnsupported(err error, target **UnsupportedError) bool {
	if err == nil {
		return false
	}
	if value, ok := err.(*UnsupportedError); ok {
		*target = value
		return true
	}
	return false
}

func TestMapColumnsLongVarcharFallsBackToCLOB(t *testing.T) {
	columns, err := MapColumns(model.TableInfo{Columns: []model.ColumnInfo{
		{Name: "v", PGType: "varchar", Typmod: 3000 + 4},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if columns[0].SQLType != "CLOB" {
		t.Fatalf("want CLOB, got %s", columns[0].SQLType)
	}
	if _, err := MapColumns(model.TableInfo{Columns: []model.ColumnInfo{
		{Name: "v", PGType: "varchar", Typmod: 3000 + 4, PrimaryKey: true},
	}}); err == nil {
		t.Fatal("expected long PK varchar error")
	}
}

func TestMapColumnsWithUppercaseNames(t *testing.T) {
	info := model.TableInfo{
		Schema: "public",
		Name:   "orders",
		Columns: []model.ColumnInfo{
			{Name: "tenant_id", PGType: "int4", FormatType: "integer", PrimaryKey: true},
			{Name: "id", PGType: "int4", FormatType: "integer", PrimaryKey: true},
		},
	}
	columns, err := MapColumnsWithOptions(info, true)
	if err != nil {
		t.Fatal(err)
	}
	if columns[0].SourceName != "tenant_id" || columns[0].Name != "TENANT_ID" ||
		columns[1].SourceName != "id" || columns[1].Name != "ID" {
		t.Fatalf("unexpected mapping: %+v", columns)
	}
	if !columns[0].PrimaryKey || !columns[1].PrimaryKey {
		t.Fatal("primary key flags were lost")
	}

	conflict := model.TableInfo{Columns: []model.ColumnInfo{
		{Name: "id", PGType: "int4"},
		{Name: "ID", PGType: "int4"},
	}}
	if _, err := MapColumnsWithOptions(conflict, false); err != nil {
		t.Fatalf("case-distinct columns should be allowed without conversion: %v", err)
	}
	if _, err := MapColumnsWithOptions(conflict, true); err == nil ||
		!strings.Contains(err.Error(), "字段名转大写后重复") {
		t.Fatalf("expected uppercase column conflict, got %v", err)
	}
}

func TestConvertValuePreservesPrecisionAndNull(t *testing.T) {
	numeric := model.Column{Name: "amount", SQLType: "NUMERIC(38,10)"}
	value, err := ConvertValue("1234567890123456789012345678.1234567890", numeric)
	if err != nil {
		t.Fatal(err)
	}
	if value != "1234567890123456789012345678.1234567890" {
		t.Fatalf("numeric was altered: %v", value)
	}
	nullValue, err := ConvertValue(nil, numeric)
	if err != nil || nullValue != nil {
		t.Fatalf("null conversion failed: %v %v", nullValue, err)
	}
}

func TestConvertValueBoolBytesAndTime(t *testing.T) {
	flag := model.Column{Name: "flag", SQLType: "SMALLINT"}
	value, _ := ConvertValue(true, flag)
	if value != int64(1) {
		t.Fatalf("bool conversion failed: %v", value)
	}
	value, _ = ConvertValue("t", flag)
	if value != int64(1) {
		t.Fatalf("text bool conversion failed: %v", value)
	}
	value, _ = ConvertValue([]byte("f"), flag)
	if value != int64(0) {
		t.Fatalf("bytes bool conversion failed: %v", value)
	}

	blob := model.Column{Name: "blob", SQLType: "BLOB"}
	source := []byte{1, 2, 3}
	value, _ = ConvertValue(source, blob)
	source[0] = 9
	if value.([]byte)[0] != 1 {
		t.Fatal("blob bytes were not cloned")
	}

	tz := model.Column{Name: "tstz", SQLType: "VARCHAR(64)"}
	zone := time.FixedZone("IST", 5*3600+30*60)
	value, _ = ConvertValue(time.Date(2024, 1, 2, 3, 4, 5, 123456000, zone), tz)
	if value != "2024-01-02 03:04:05.123456+05:30" {
		t.Fatalf("offset text mismatch: %v", value)
	}

	date := model.Column{Name: "d", SQLType: "DATE"}
	value, _ = ConvertValue(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), date)
	if value != "2024-01-02" {
		t.Fatalf("date mismatch: %v", value)
	}
}
