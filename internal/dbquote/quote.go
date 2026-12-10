package dbquote

import "strings"

// Ident 使用双引号包裹标识符，内部双引号按 SQL 标准转义。
func Ident(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// Qualified 生成 schema.table 形式的安全限定名。
func Qualified(schema, table string) string {
	return Ident(schema) + "." + Ident(table)
}
