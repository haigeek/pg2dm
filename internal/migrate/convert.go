package migrate

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"pg2dm/internal/model"
)

// UnsupportedError 表示整表无法迁移，调用方应跳过该表并记录原因。
type UnsupportedError struct {
	Column string
	Type   string
	Reason string
}

func (unsupported *UnsupportedError) Error() string {
	if unsupported.Column == "" {
		return unsupported.Reason
	}
	return fmt.Sprintf("列 %s (%s): %s", unsupported.Column, unsupported.Type, unsupported.Reason)
}

// MapColumns 将 PostgreSQL 列映射为达梦列。任何一个列不支持都返回错误，
// 由调用方跳过整表，不会静默丢列。
func MapColumns(info model.TableInfo) ([]model.Column, error) {
	return MapColumnsWithOptions(info, false)
}

// MapColumnsWithOptions 可独立转换目标列名；源列名始终保留在 SourceName。
func MapColumnsWithOptions(info model.TableInfo, uppercaseColumnNames bool) ([]model.Column, error) {
	result := make([]model.Column, 0, len(info.Columns))
	targetNames := make(map[string]string, len(info.Columns))
	for _, column := range info.Columns {
		if column.Generated {
			return nil, &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "生成列暂不支持"}
		}
		sqlType, err := mapType(column)
		if err != nil {
			return nil, err
		}
		// CLOB/BLOB 不能作为达梦主键，提前阻止建表失败。
		if column.PrimaryKey && (sqlType == "CLOB" || sqlType == "BLOB") {
			return nil, &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "主键列无法映射为 CLOB/BLOB"}
		}
		targetName := column.Name
		if uppercaseColumnNames {
			targetName = strings.ToUpper(column.Name)
		}
		if uppercaseColumnNames {
			if previous, exists := targetNames[targetName]; exists {
				return nil, &UnsupportedError{
					Column: targetName,
					Type:   column.FormatType,
					Reason: fmt.Sprintf("字段名转大写后重复: %q 与 %q 都会变为 %q", previous, column.Name, targetName),
				}
			}
			targetNames[targetName] = column.Name
		}
		result = append(result, model.Column{
			SourceName: column.Name,
			Name:       targetName,
			SourceType: column.PGType,
			SQLType:    sqlType,
			NotNull:    column.NotNull,
			PrimaryKey: column.PrimaryKey,
		})
	}
	if len(result) == 0 {
		return nil, &UnsupportedError{Reason: "表没有可迁移列"}
	}
	return result, nil
}

func mapType(column model.ColumnInfo) (string, error) {
	if strings.HasPrefix(column.PGType, "_") || strings.HasSuffix(column.FormatType, "[]") {
		return "", &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "数组类型暂不支持"}
	}
	switch column.PGType {
	case "int2":
		return "SMALLINT", nil
	case "int4":
		return "INTEGER", nil
	case "int8":
		return "BIGINT", nil
	case "float4":
		return "REAL", nil
	case "float8":
		return "DOUBLE", nil
	case "numeric":
		return numericType(column)
	case "bool":
		return "SMALLINT", nil
	case "varchar", "bpchar", "char":
		return charType(column)
	case "text":
		return "CLOB", nil
	case "json", "jsonb":
		return "CLOB", nil
	case "bytea":
		return "BLOB", nil
	case "uuid":
		return "VARCHAR(36)", nil
	case "date":
		return "DATE", nil
	case "time":
		return "TIME", nil
	case "timestamp":
		return "TIMESTAMP(6)", nil
	case "timestamptz":
		// 达梦没有完全等价的时区类型，保留含偏移的文本，避免丢失时区信息。
		return "VARCHAR(64)", nil
	default:
		return "", &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "不支持的类型"}
	}
}

func numericType(column model.ColumnInfo) (string, error) {
	if column.Typmod < 4 {
		return "", &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "numeric 未指定精度，无法保证精度"}
	}
	raw := column.Typmod - 4
	precision := (raw >> 16) & 0xffff
	scale := raw & 0x7ff
	if scale&0x400 != 0 {
		scale -= 0x800
	}
	if precision < 1 || precision > 38 {
		return "", &UnsupportedError{Column: column.Name, Type: column.FormatType,
			Reason: fmt.Sprintf("numeric 精度 %d 超出达梦支持范围 1-38", precision)}
	}
	if scale < 0 || scale > precision {
		return "", &UnsupportedError{Column: column.Name, Type: column.FormatType,
			Reason: fmt.Sprintf("numeric 小数位 %d 不在合法范围 0-%d", scale, precision)}
	}
	return fmt.Sprintf("NUMERIC(%d,%d)", precision, scale), nil
}

func charType(column model.ColumnInfo) (string, error) {
	length := column.Typmod - 4
	if length <= 0 {
		if column.PrimaryKey {
			return "", &UnsupportedError{Column: column.Name, Type: column.FormatType, Reason: "无长度字符主键无法安全映射"}
		}
		return "CLOB", nil
	}
	// 按 UTF-8 最坏 4 字节/字符预留长度，避免达梦按字节计长时截断中文。
	dmLength := length * 4
	if dmLength > 8188 {
		if column.PrimaryKey {
			return "", &UnsupportedError{Column: column.Name, Type: column.FormatType,
				Reason: "字符主键按 UTF-8 扩容后超过达梦 VARCHAR 上限 8188"}
		}
		return "CLOB", nil
	}
	return fmt.Sprintf("VARCHAR(%d)", dmLength), nil
}

// ConvertValue 将 pgx 扫描值转换为达梦写入参数。numeric 始终以字符串传递，
// 不经过 float64；[]byte 先复制，避免驱动复用缓冲区导致批次数据被覆盖。
func ConvertValue(value any, column model.Column) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch typedValue := value.(type) {
	case []byte:
		if column.SQLType == "BLOB" {
			cloned := make([]byte, len(typedValue))
			copy(cloned, typedValue)
			return cloned, nil
		}
		return convertText(string(typedValue), column)
	case string:
		return convertText(typedValue, column)
	case bool:
		if column.SQLType == "SMALLINT" {
			if typedValue {
				return int64(1), nil
			}
			return int64(0), nil
		}
		return typedValue, nil
	case int:
		return int64(typedValue), nil
	case int32:
		return int64(typedValue), nil
	case int64:
		return typedValue, nil
	case float32:
		return float64(typedValue), nil
	case float64:
		return typedValue, nil
	case time.Time:
		return formatTime(typedValue, column), nil
	default:
		return typedValue, nil
	}
}

func convertText(value string, column model.Column) (any, error) {
	switch {
	case column.SQLType == "SMALLINT":
		if value == "true" || value == "t" {
			return int64(1), nil
		}
		if value == "false" || value == "f" {
			return int64(0), nil
		}
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("列 %s 整数转换失败: %w", column.Name, err)
		}
		return parsed, nil
	case column.SQLType == "INTEGER", column.SQLType == "BIGINT":
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("列 %s 整数转换失败: %w", column.Name, err)
		}
		return parsed, nil
	case column.SQLType == "REAL", column.SQLType == "DOUBLE":
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return nil, fmt.Errorf("列 %s 浮点转换失败: %w", column.Name, err)
		}
		return parsed, nil
	default:
		// NUMERIC、日期时间文本、字符/CLOB 等均保留原始字符串。
		return value, nil
	}
}

func formatTime(value time.Time, column model.Column) string {
	switch column.SQLType {
	case "DATE":
		return value.Format("2006-01-02")
	case "TIME":
		return value.Format("15:04:05.999999")
	case "TIMESTAMP(6)":
		return value.Format("2006-01-02 15:04:05.999999")
	default:
		return value.Format("2006-01-02 15:04:05.999999Z07:00")
	}
}
