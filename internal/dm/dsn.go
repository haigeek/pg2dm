package dm

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	_ "gitee.com/chunanyong/dm"

	"pg2dm/internal/model"
)

const dsnOptions = "?connectTimeout=5000&socketTimeout=600&logLevel=off"

// BuildDSN 不能使用 url.UserPassword 编码。
// 驱动 v1.8.23 的 parseDSN 是手写解析且不会 unescape，因此这里直接拼接原始凭据，
// 并始终追加固定查询参数，使密码中的 ? / & / = 不会被误当成选项。
func BuildDSN(cfg model.ConnectionConfig) (string, error) {
	if err := model.ValidateConnection(cfg, false); err != nil {
		return "", err
	}
	// parseDSN 用第一个冒号切分用户名和密码，用户名中的冒号必然破坏解析；
	// 其余字符在固定末尾 query 的前提下多数可保留，这里仍保守拒绝，避免驱动升级后行为变化。
	if strings.ContainsAny(cfg.User, ":@?&/") {
		return "", fmt.Errorf("达梦用户名不能包含 : @ ? & /（冒号会破坏驱动解析）")
	}
	// parseDSN 以最后一个 @ 分隔凭据与地址，因此主机和端口经过严格校验后可直接拼接。
	return fmt.Sprintf("dm://%s:%s@%s%s", cfg.User, cfg.Password,
		net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), dsnOptions), nil
}
