package dm

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"pg2dm/internal/model"
)

func testConfig() model.ConnectionConfig {
	return model.ConnectionConfig{Host: "127.0.0.1", Port: 5236, User: "u", Password: "p"}
}

func TestSchemaExistsPrefersExactName(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT NAME FROM SYS.SYSOBJECTS`).
		WithArgs("Mixed", "Mixed").
		WillReturnRows(sqlmock.NewRows([]string{"NAME"}).AddRow("MIXED").AddRow("Mixed"))

	actual, ok, err := NewFromDB(db, testConfig()).SchemaExists(context.Background(), "Mixed")
	if err != nil || !ok || actual != "Mixed" {
		t.Fatalf("unexpected result: %q %v %v", actual, ok, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaExistsFallsBackOnlyForSingleCandidate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT NAME FROM SYS.SYSOBJECTS`).
		WithArgs("target", "target").
		WillReturnRows(sqlmock.NewRows([]string{"NAME"}).AddRow("TARGET"))
	actual, ok, err := NewFromDB(db, testConfig()).SchemaExists(context.Background(), "target")
	if err != nil || !ok || actual != "TARGET" {
		t.Fatalf("unexpected result: %q %v %v", actual, ok, err)
	}
}

func TestSchemaExistsRejectsAmbiguousCandidates(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT NAME FROM SYS.SYSOBJECTS`).
		WithArgs("target", "target").
		WillReturnRows(sqlmock.NewRows([]string{"NAME"}).AddRow("TARGET").AddRow("Target"))

	_, ok, err := NewFromDB(db, testConfig()).SchemaExists(context.Background(), "target")
	if err == nil || ok || !strings.Contains(err.Error(), "歧义") {
		t.Fatalf("expected ambiguity error, got ok=%v err=%v", ok, err)
	}
}

func TestInsertBatchPreparesOnceAndCommits(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []model.Column{{Name: "id", SQLType: "INTEGER"}, {Name: "name", SQLType: "CLOB"}}
	query := `INSERT INTO "DM"."t" ("id", "name") VALUES (?, ?)`

	mock.ExpectBegin()
	prep := mock.ExpectPrepare(regexp.QuoteMeta(query))
	prep.ExpectExec().WithArgs(int64(1), "a").WillReturnResult(sqlmock.NewResult(0, 1))
	prep.ExpectExec().WithArgs(int64(2), "b").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = NewFromDB(db, testConfig()).InsertBatch(context.Background(), "DM", "t", columns, [][]any{
		{int64(1), "a"}, {int64(2), "b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestInsertBatchRollsBackOnError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []model.Column{{Name: "id", SQLType: "INTEGER"}}
	query := `INSERT INTO "DM"."t" ("id") VALUES (?)`

	mock.ExpectBegin()
	prep := mock.ExpectPrepare(regexp.QuoteMeta(query))
	prep.ExpectExec().WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	prep.ExpectExec().WithArgs(int64(2)).WillReturnError(errors.New("duplicate"))
	mock.ExpectRollback()

	err = NewFromDB(db, testConfig()).InsertBatch(context.Background(), "DM", "t", columns, [][]any{
		{int64(1)}, {int64(2)},
	})
	if err == nil || !strings.Contains(err.Error(), "写入目标表失败") {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTableQuotesIdentifiersAndPrimaryKey(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expected := "CREATE TABLE \"DM\".\"a\"\"b\" (\n" +
		"  \"i\"\"d\" INTEGER NOT NULL,\n" +
		"  \"name\" CLOB NOT NULL,\n" +
		"  PRIMARY KEY (\"i\"\"d\")\n" +
		")"
	mock.ExpectExec(regexp.QuoteMeta(expected)).WillReturnResult(sqlmock.NewResult(0, 0))

	columns := []model.Column{
		{Name: `i"d`, SQLType: "INTEGER", PrimaryKey: true},
		{Name: "name", SQLType: "CLOB", NotNull: true},
	}
	if err := NewFromDB(db, testConfig()).CreateTable(context.Background(), "DM", `a"b`, columns); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTableExistsAndDropTable(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM ALL_TABLES`).
		WithArgs("DM", "t").
		WillReturnRows(sqlmock.NewRows([]string{"COUNT"}).AddRow(1))
	mock.ExpectExec(regexp.QuoteMeta(`DROP TABLE "DM"."t"`)).WillReturnResult(sqlmock.NewResult(0, 0))

	target := NewFromDB(db, testConfig())
	exists, err := target.TableExists(context.Background(), "DM", "t")
	if err != nil || !exists {
		t.Fatalf("unexpected exists: %v %v", exists, err)
	}
	if err := target.DropTable(context.Background(), "DM", "t"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTableUppercaseCompositePrimaryKey(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	expected := "CREATE TABLE \"DM\".\"ORDERS\" (\n" +
		"  \"TENANT_ID\" INTEGER NOT NULL,\n" +
		"  \"ID\" INTEGER NOT NULL,\n" +
		"  PRIMARY KEY (\"TENANT_ID\", \"ID\")\n" +
		")"
	mock.ExpectExec(regexp.QuoteMeta(expected)).WillReturnResult(sqlmock.NewResult(0, 0))
	columns := []model.Column{
		{SourceName: "tenant_id", Name: "TENANT_ID", SQLType: "INTEGER", PrimaryKey: true},
		{SourceName: "id", Name: "ID", SQLType: "INTEGER", PrimaryKey: true},
	}
	if err := NewFromDB(db, testConfig()).CreateTable(context.Background(), "DM", "ORDERS", columns); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
