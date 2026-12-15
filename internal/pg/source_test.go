package pg

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"pg2dm/internal/model"
)

func TestTablesExcludesPartitions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`(?s)SELECT c\.relname.*relispartition`).
		WithArgs("public").
		WillReturnRows(sqlmock.NewRows([]string{"relname"}).AddRow("a").AddRow("b"))

	tables, err := NewFromDB(db, model.ConnectionConfig{}).Tables(context.Background(), "public")
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 || tables[0] != "a" || tables[1] != "b" {
		t.Fatalf("unexpected tables: %v", tables)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTablesBeforePG10OmitsPartitionFilter(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`(?s)WHERE n\.nspname = \$1 AND c\.relkind = 'r'\s+ORDER BY c\.relname`).
		WithArgs("public").
		WillReturnRows(sqlmock.NewRows([]string{"relname"}).AddRow("legacy"))

	source := &Source{db: db, serverVersion: 90600}
	tables, err := source.Tables(context.Background(), "public")
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 || tables[0] != "legacy" {
		t.Fatalf("unexpected tables: %v", tables)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTableInfoExcludesPartitionsAndReadsCatalog(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows([]string{
		"attname", "typname", "format_type", "attnotnull", "is_pk", "atttypmod", "generated",
	}).
		AddRow("id", "int4", "integer", true, true, -1, false).
		AddRow("doc", "jsonb", "jsonb", false, false, -1, false)
	mock.ExpectQuery(`(?s)FROM pg_attribute.*relispartition`).
		WithArgs("public", "t").
		WillReturnRows(rows)

	info, err := NewFromDB(db, model.ConnectionConfig{}).TableInfo(context.Background(), "public", "t")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Columns) != 2 || info.Columns[0].Name != "id" || !info.Columns[0].PrimaryKey {
		t.Fatalf("unexpected info: %+v", info)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTableInfoBeforePG12UsesGeneratedFallback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows([]string{
		"attname", "typname", "format_type", "attnotnull", "is_pk", "atttypmod", "generated",
	}).AddRow("id", "int4", "integer", true, true, -1, false)
	mock.ExpectQuery(`(?s)FALSE\s+FROM pg_attribute.*relkind = 'r'\s+ORDER BY a\.attnum`).
		WithArgs("public", "legacy").
		WillReturnRows(rows)

	source := &Source{db: db, serverVersion: 90600}
	info, err := source.TableInfo(context.Background(), "public", "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Columns) != 1 || info.Columns[0].Generated {
		t.Fatalf("unexpected info: %+v", info)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestQueryRowsCastsTextAndKeepsBytea(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []model.Column{
		{Name: "amount", SourceType: "numeric"},
		{Name: "payload", SourceType: "bytea"},
		{Name: "flag", SourceType: "bool"},
		{Name: "doc", SourceType: "jsonb"},
		{Name: `i"d`, SourceType: "int4"},
	}
	expected := `SELECT CAST("amount" AS text), "payload", "flag", CAST("doc" AS text), CAST("i""d" AS text) FROM "public"."t"`
	mock.ExpectQuery(regexp.QuoteMeta(expected)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e"}).
			AddRow("1234567890.1234", []byte{1, 2}, true, `{"a":1}`, "7"))

	rows, err := NewFromDB(db, model.ConnectionConfig{}).QueryRows(
		context.Background(), "public", "t", columns)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("expected one row")
	}
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	if err := rows.Scan(dest...); err != nil {
		t.Fatal(err)
	}
	if values[0] != "1234567890.1234" {
		t.Fatalf("numeric lost precision: %#v", values[0])
	}
	if len(values[1].([]byte)) != 2 {
		t.Fatalf("bytea mismatch: %#v", values[1])
	}
	if values[2] != true {
		t.Fatalf("bool mismatch: %#v", values[2])
	}
	if !strings.Contains(values[3].(string), `"a"`) {
		t.Fatalf("json mismatch: %#v", values[3])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestQueryRowsUsesSourceColumnNames(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []model.Column{
		{SourceName: "amount", Name: "AMOUNT", SourceType: "numeric"},
		{SourceName: "id", Name: "ID", SourceType: "int4"},
	}
	expected := `SELECT CAST("amount" AS text), CAST("id" AS text) FROM "public"."orders"`
	mock.ExpectQuery(regexp.QuoteMeta(expected)).
		WillReturnRows(sqlmock.NewRows([]string{"amount", "id"}).AddRow("12.30", "7"))

	rows, err := NewFromDB(db, model.ConnectionConfig{}).QueryRows(
		context.Background(), "public", "orders", columns)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("expected one row")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
