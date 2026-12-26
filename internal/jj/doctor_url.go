package jj

import (
	"net/url"
	"strings"
)

// RemoteURLSafeForLog 报告远端目标 URL 是否允许展示或写入日志。
// 签名查询参数可能以任意参数名携带密钥，因此拒绝所有包含查询或片段的 URL；
// SSH 用户名与 scp 风格路径仍受支持。
func RemoteURLSafeForLog(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.ContainsAny(s, "?#\r\n\x00") {
		return false
	}
	if !strings.Contains(s, "://") {
		return !strings.HasPrefix(strings.ToLower(s), "http:") && !strings.HasPrefix(strings.ToLower(s), "https:") && !strings.Contains(s, "::") && !strings.HasPrefix(s, "//")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return false
	}
	if u.User == nil {
		return true
	}
	_, password := u.User.Password()
	return strings.EqualFold(u.Scheme, "ssh") && !password
}
