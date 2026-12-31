// Package github 集成 GitHub.com 能力，且绝不将凭据写入 URL 或命令日志。
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jjgo/internal/secret"
)

var ownerName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

// Service 封装外部边界依赖；零值默认使用 GitHub.com 与系统可执行文件。
type Service struct {
	JJ         string
	Store      secret.Store
	httpClient *http.Client
	ghToken    func(context.Context) string
	runClone   cloneRunner
}

// SavedPAT 是已保存 GitHub PAT 的只读快照；Ciphertext 与 Ref 互斥。
type SavedPAT struct {
	Ciphertext string
	Ref        *secret.Ref
	Policy     secret.InteractionPolicy
}

// Present 报告快照中是否包含任一已保存凭据句柄。
func (p SavedPAT) Present() bool {
	return p.Ciphertext != "" || p.Ref != nil
}

// StoredItem 返回供 secret.Store.Get 使用的只读副本。
func (p SavedPAT) StoredItem() secret.StoredItem {
	var ref *secret.Ref
	if p.Ref != nil {
		cp := *p.Ref
		ref = &cp
	}
	return secret.StoredItem{Ciphertext: p.Ciphertext, Ref: ref}
}

// Auth 保存已通过验证的 GitHub 访问令牌及其登录用户名。
type Auth struct{ token, login string }

// Repo 表示 GitHub API 返回的仓库摘要信息。
type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

type cappedOutput struct{ bytes.Buffer }

// Login 返回已认证的 GitHub 用户名（若可用）。
func (a Auth) Login() string { return a.login }

// Authenticate 优先使用显式提供的 PAT，其次尝试 gh CLI；gh 缺失或验证失败时按需经 secret.Store 读取已保存的 PAT。
// 当 optional=true 且无手动输入、可用凭据耗尽且未被取消/超时时，允许匿名 HTTPS 访问。
func (s Service) Authenticate(ctx context.Context, manual string, saved SavedPAT, optional bool) (Auth, error) {
	try := func(token string) (Auth, error) {
		if !validToken(token) {
			return Auth{}, errors.New("invalid GitHub token")
		}
		var user struct{ Login string }
		_, err := s.api(ctx, "/user", token, &user)
		if err != nil {
			return Auth{}, err
		}
		if !ownerName.MatchString(user.Login) {
			return Auth{}, errors.New("invalid GitHub login")
		}
		return Auth{token, user.Login}, nil
	}
	if manual != "" {
		return try(manual)
	}
	gh := s.ghToken
	if gh == nil {
		gh = readGH
	}
	t := gh(ctx)
	var ghErr error
	if t != "" {
		var a Auth
		a, ghErr = try(t)
		if ghErr == nil {
			return a, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return Auth{}, err
	}
	if saved.Present() {
		item := saved.StoredItem()
		if err := item.Validate(); err != nil {
			ghErr = err
		} else {
			store := s.Store
			if store == nil {
				store = secret.NewPlatformStore()
			}
			raw, err := store.Get(ctx, secret.GetRequest{
				Purpose: secret.PurposeGitHubPAT,
				Target:  secret.GitHubTarget,
				Item:    item,
				Policy:  saved.Policy,
			})
			if raw != nil {
				defer clear(raw)
			}
			if err == nil {
				var a Auth
				a, err = try(string(raw))
				if err == nil {
					return a, nil
				}
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return Auth{}, ctxErr
			}
			if errors.Is(err, secret.ErrCanceled) || errors.Is(err, secret.ErrTimeout) {
				return Auth{}, err
			}
			ghErr = err
		}
	}
	if err := ctx.Err(); err != nil {
		return Auth{}, err
	}
	if optional {
		return Auth{}, nil
	}
	if ghErr != nil {
		return Auth{}, ghErr
	}
	return Auth{}, errors.New("sign in with gh or enter a GitHub PAT")
}

// Repos 浏览当前登录用户拥有的仓库，或按名称搜索这些仓库。
func (s Service) Repos(ctx context.Context, a Auth, query string, page int) ([]Repo, bool, error) {
	if !ownerName.MatchString(a.login) || !validToken(a.token) || page < 1 {
		return nil, false, errors.New("invalid repository list request")
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "per_page": {"8"}}
	query = strings.TrimSpace(query)
	var rows []Repo
	var h http.Header
	var err error
	if query == "" {
		q.Set("affiliation", "owner")
		q.Set("sort", "updated")
		h, err = s.api(ctx, "/user/repos?"+q.Encode(), a.token, &rows)
	} else {
		if len(query) > 100 || strings.ContainsAny(query, ":\"\r\n") {
			return nil, false, errors.New("enter a repository name, not search qualifiers")
		}
		q.Set("q", query+" in:name user:"+a.login)
		var result struct {
			Items []Repo `json:"items"`
		}
		h, err = s.api(ctx, "/search/repositories?"+q.Encode(), a.token, &result)
		rows = result.Items
	}
	if err != nil {
		return nil, false, err
	}
	safe := make([]Repo, 0, 8)
	for _, r := range rows {
		src, e := Parse(r.FullName)
		if e == nil && src.Name == r.FullName && strings.EqualFold(strings.SplitN(r.FullName, "/", 2)[0], a.login) {
			safe = append(safe, r)
		}
	}
	return safe, strings.Contains(h.Get("Link"), `rel="next"`), nil
}

// --- GitHub API 请求与凭据校验内部辅助 ---

func (s Service) api(ctx context.Context, path string, token string, out any) (http.Header, error) {
	return s.request(ctx, http.MethodGet, path, token, nil, http.StatusOK, out)
}

func (s Service) request(ctx context.Context, method, path, token string, body io.Reader, status int, out any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "jjgo")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 25 * time.Second}
	if s.httpClient != nil {
		client = *s.httpClient
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("GitHub API connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		return nil, fmt.Errorf("GitHub API: HTTP %d", resp.StatusCode)
	}
	const cap = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, cap+1))
	if err != nil || len(data) > cap || json.Unmarshal(data, out) != nil {
		return nil, errors.New("invalid or oversized GitHub response")
	}
	return resp.Header, nil
}

func readGH(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com")
	hideWindow(cmd)
	cmd.WaitDelay = time.Second
	var buf cappedOutput
	cmd.Stdout = &buf
	if cmd.Run() != nil {
		return ""
	}
	return strings.TrimSpace(buf.String())
}

func validToken(s string) bool {
	return len(s) > 0 && len(s) <= 4096 && strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) < 0
}

func (b *cappedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 8192 {
		return 0, errors.New("credential output too long")
	}
	return b.Buffer.Write(p)
}

// 防止 io.Copy 经由 bytes.Buffer.ReadFrom 绕过输出大小上限。
func (b *cappedOutput) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{b}, r)
}
