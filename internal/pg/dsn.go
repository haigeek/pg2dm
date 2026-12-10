package pg

import (
	"net"
	"net/url"
	"strconv"

	"pg2dm/internal/model"
)

// BuildDSN 使用 url.URL 构造 PG 连接串，特殊字符由标准库正确转义。
func BuildDSN(cfg model.ConnectionConfig) string {
	connectionURL := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/" + cfg.Database,
	}
	params := connectionURL.Query()
	params.Set("connect_timeout", "8")
	// 固定日期与浮点文本格式，避免源库 DateStyle/extra_float_digits 影响 CAST AS text。
	params.Set("options", "-c DateStyle=ISO -c extra_float_digits=3")
	connectionURL.RawQuery = params.Encode()
	return connectionURL.String()
}
