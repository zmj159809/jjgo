// Package github integrates with GitHub.com without placing credentials in URLs or command logs.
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
)

// Service owns the external boundaries; its zero value uses GitHub.com and system executables.
type Service struct {
	JJ         string
	httpClient *http.Client
	ghToken    func(context.Context) string
	runClone   cloneRunner
}

type Auth struct{ token, login string }

// Login returns the authenticated GitHub username when available.
func (a Auth) Login() string { return a.login }

var ownerName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)

func validToken(s string) bool {
	return len(s) > 0 && len(s) <= 4096 && strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) < 0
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

type cappedOutput struct{ bytes.Buffer }

func (b *cappedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 8192 {
		return 0, errors.New("credential output too long")
	}
	return b.Buffer.Write(p)
}

// Prevent io.Copy from bypassing the output cap through bytes.Buffer.ReadFrom.
func (b *cappedOutput) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{b}, r)
}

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

// Authenticate prefers gh unless an explicit PAT was supplied; a rejected or absent gh login falls back to a saved PAT.
// With optional=true a missing credential permits an anonymous HTTPS clone.
func (s Service) Authenticate(ctx context.Context, manual, sealed string, optional bool) (Auth, error) {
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
	if sealed != "" {
		t, err := Unseal(sealed)
		if err == nil {
			var a Auth
			a, err = try(t)
			if err == nil {
				return a, nil
			}
		}
		ghErr = err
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

type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}

// Repos browses the signed-in user's own repositories, or searches them by name.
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
