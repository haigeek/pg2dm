package secret

import (
	"regexp"
	"strings"

	"pg2dm/internal/model"
)

var (
	urlPattern      = regexp.MustCompile(`(?i)(postgres(?:ql)?|dm)://[^\s"']+`)
	passwordPattern = regexp.MustCompile(`(?i)(password|pwd)\s*=\s*[^;\s]+`)
)

// Sanitize 清除错误文本中的密码和连接串，保证日志/响应不会泄露凭据。
func Sanitize(message string, cfg model.ConnectionConfig) string {
	if cfg.Password != "" {
		message = strings.ReplaceAll(message, cfg.Password, "***")
	}
	message = urlPattern.ReplaceAllString(message, "$1://***")
	message = passwordPattern.ReplaceAllString(message, "$1=***")
	message = sanitizeUsername(message, cfg.User)
	return message
}

// sanitizeUsername 只处理带 user/username/role 上下文的用户名，
// 避免单字符用户名把普通句子中的同名文本全部替换。
func sanitizeUsername(message, username string) string {
	if username == "" {
		return message
	}
	quoted := regexp.QuoteMeta(username)
	value := `(?:"` + quoted + `"|'` + quoted + `'|` + quoted + `)`
	// 允许错误信息末尾或常见分隔符；Go RE2 不支持 lookahead，因此捕获分隔符后原样保留。
	delimiter := "([\\s,;)&`]|$)"
	keyValue := regexp.MustCompile(`(?i)\b(user|username|role)\s*[:=]\s*` + value + delimiter)
	spaceValue := regexp.MustCompile(`(?i)\b(user|username|role)\s+` + value + delimiter)
	message = keyValue.ReplaceAllString(message, "$1=***$2")
	message = spaceValue.ReplaceAllString(message, "$1 ***$2")
	return message
}
