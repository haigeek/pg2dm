package model

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

var hostnamePattern = regexp.MustCompile(`^(?i)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`)

// ValidateConnection 只做格式校验，不触发网络连接。
func ValidateConnection(cfg ConnectionConfig, needDatabase bool) error {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return errors.New("主机不能为空")
	}
	if net.ParseIP(cfg.Host) == nil {
		if strings.ContainsAny(cfg.Host, "@?/&:#% \t\r\n") {
			return errors.New("主机包含非法字符")
		}
		if !hostnamePattern.MatchString(cfg.Host) {
			return errors.New("主机格式不正确")
		}
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	if strings.TrimSpace(cfg.User) == "" {
		return errors.New("用户名不能为空")
	}
	if strings.ContainsAny(cfg.User+cfg.Password, "\x00\r\n") {
		return errors.New("用户名或密码包含非法控制字符")
	}
	if needDatabase && strings.TrimSpace(cfg.Database) == "" {
		return errors.New("数据库名不能为空")
	}
	return nil
}

func ValidateIdentifier(name, label string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s不能为空", label)
	}
	if strings.ContainsRune(name, '\x00') {
		return fmt.Errorf("%s包含非法字符", label)
	}
	if len([]rune(name)) > 128 {
		return fmt.Errorf("%s长度不能超过 128 个字符", label)
	}
	return nil
}

func ValidateTables(tables []string) error {
	if len(tables) == 0 {
		return errors.New("表列表不能为空")
	}
	seen := make(map[string]struct{}, len(tables))
	for _, table := range tables {
		if err := ValidateIdentifier(table, "表名"); err != nil {
			return err
		}
		if _, ok := seen[table]; ok {
			return fmt.Errorf("表名重复: %s", table)
		}
		seen[table] = struct{}{}
	}
	return nil
}

func PortText(port int) string {
	return strconv.Itoa(port)
}
