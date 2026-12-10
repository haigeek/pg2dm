package migrate

import (
	"fmt"
	"strings"
)

// TargetTableName 只转换目标表名，源 schema/表名始终保持 PostgreSQL 原始大小写。
func TargetTableName(sourceName string, uppercase bool) string {
	if uppercase {
		return strings.ToUpper(sourceName)
	}
	return sourceName
}

// ValidateTargetTableNames 在任务受理和独立 Runner 启动前检查目标表名冲突。
func ValidateTargetTableNames(tables []string, uppercase bool) error {
	if !uppercase {
		return nil
	}
	seen := make(map[string]string, len(tables))
	for _, sourceName := range tables {
		targetName := TargetTableName(sourceName, true)
		if previous, exists := seen[targetName]; exists {
			return fmt.Errorf("表名转大写后冲突: %q 与 %q 都会映射为 %q", previous, sourceName, targetName)
		}
		seen[targetName] = sourceName
	}
	return nil
}
