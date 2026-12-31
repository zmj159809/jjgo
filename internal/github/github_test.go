package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"jjgo/internal/secret"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestParseGitHubSources(t *testing.T) {
	for _, tc := range []struct {
		input string
		ssh   bool
	}{{"octo/project", false}, {"https://github.com/octo/project.git", false}, {"ssh://git@github.com/octo/project.git", true}, {"git@github.com:octo/project.git", true}} {
		s, e := Parse(tc.input)
		if e != nil || s.Name != "octo/project" || s.SSH != tc.ssh {
			t.Fatalf("parse %s: %v %v", tc.input, s, e)
		}
	}
	for _, in := range []string{"https://github.com.evil.example/u/r", "https://pat@github.com/u/r", "git@other:u/r", "-R", "u/.", "u/..", "u/aux", "u/CoM1.txt", "u/NUL.git", "u/.git", "u/.jj", "https://github.com/u%2fr", "https://github.com/u/r?secret=1", "file:///path", "u/repo//", "ssh://me@github.com/u/r", "git@github.com:x/r\\z"} {
		if _, e := Parse(in); e == nil {
			t.Errorf("accepted %s", in)
		}
	}
}
func TestOfflineAuthBrowseSearchClone(t *testing.T) {
	for _, mode := range []string{"gh", "pat", "saved"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "saved" && !CanRemember {
				t.Skip("Windows DPAPI")
			}
			const fake = "synthetic-only"
			var manual string
			var saved SavedPAT
			if mode == "pat" {
				manual = fake
			}
			if mode == "saved" {
				sealed, e := Seal(fake)
				if e != nil {
					t.Fatal(e)
				}
				if strings.Contains(sealed, fake) {
					t.Fatal("plaintext credential")
				}
				saved = SavedPAT{Ciphertext: sealed}
			}
			ghCalls := 0
			svc := Service{ghToken: func(context.Context) string {
				ghCalls++
				if mode == "saved" {
					return "expired"
				}
				return fake
			}, httpClient: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "api.github.com" || r.Method != "GET" {
					t.Fatalf("unexpected outbound request")
				}
				resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
				body := ""
				switch {
				case r.Header.Get("Authorization") == "Bearer expired":
					resp.StatusCode = 401
				case r.Header.Get("Authorization") != "Bearer "+fake:
					t.Fatal("bad auth")
				case r.URL.Path == "/user":
					body = `{"login":"octo"}`
				case r.URL.Path == "/user/repos":
					if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("affiliation") != "owner" {
						t.Fatal(r.URL.Query())
					}
					body = `[{"full_name":"octo/private","private":true}]`
					resp.Header.Set("Link", `<https://api.github.com/user/repos?page=3>; rel="next"`)
				case r.URL.Path == "/search/repositories":
					if !strings.Contains(r.URL.Query().Get("q"), "private in:name user:octo") {
						t.Fatal("unscoped search")
					}
					body = `{"items":[{"full_name":"octo/private","private":true}]}`
				default:
					t.Fatal(r.URL.Path)
				}
				resp.Body = io.NopCloser(strings.NewReader(body))
				return resp, nil
			})}}
			ctx := context.Background()
			a, e := svc.Authenticate(ctx, manual, saved, false)
			if e != nil {
				t.Fatal(e)
			}
			if mode == "pat" && ghCalls != 0 {
				t.Fatal("explicit PAT ignored")
			}
			for _, q := range []string{"", "private"} {
				repos, next, e := svc.Repos(ctx, a, q, 2)
				if e != nil || len(repos) != 1 || !repos[0].Private || next != (q == "") {
					t.Fatalf("list=%+v next=%v err=%v", repos, next, e)
				}
			}
			var events []string
			called := false
			dir := t.TempDir()
			svc.runClone = func(_ context.Context, bin, cwd string, args, env []string, w io.Writer) error {
				called = true
				dest := filepath.Join(dir, "private")
				want := []string{"git", "clone", "--colocate", "--color=never", "--", "https://github.com/octo/private.git", dest}
				if bin != "jj" || cwd != dir || !slices.Equal(args, want) || strings.Contains(strings.Join(args, " "), fake) {
					t.Fatal("bad clone arguments")
				}
				if !slices.Contains(env, "GIT_CONFIG_KEY_0=http.https://github.com/octo/private.git.extraHeader") || !slices.Contains(env, "GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+fake))) {
					t.Fatal("missing scoped auth")
				}
				fmt.Fprint(w, "receiving objects: 42% synthetic-only\r")
				return nil
			}
			dest, e := svc.Clone(ctx, "octo/private", dir, a, func(s string) { events = append(events, s) })
			if e != nil || dest != filepath.Join(dir, "private") || !called || !slices.Equal(events, []string{"receiving objects 42%"}) {
				t.Fatal(dest, e, events)
			}
			called = false
			if _, e = svc.Clone(ctx, "octo/private", dir, a, nil); e == nil || called {
				t.Fatal("existing directory reused")
			}
		})
	}
}

func TestOptionalAuthFallsBackAfterCredentialFailure(t *testing.T) {
	svc := Service{
		ghToken: func(context.Context) string { return "expired" },
		httpClient: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
		})},
	}
	for _, saved := range []SavedPAT{{}, {Ciphertext: "unreadable-saved-credential"}} {
		auth, err := svc.Authenticate(t.Context(), "", saved, true)
		if err != nil || auth != (Auth{}) {
			t.Fatalf("optional authentication failed: %v", err)
		}
		if _, err := svc.Authenticate(t.Context(), "", saved, false); err == nil {
			t.Fatal("credential failure unexpectedly accepted for required authentication")
		}
	}
	if _, err := svc.Authenticate(t.Context(), "explicit", SavedPAT{}, true); err == nil {
		t.Fatal("a rejected explicit PAT unexpectedly fell back to anonymous authentication")
	}
}

type fakeGHSecretStore struct {
	getCalls []secret.GetRequest
	getVal   []byte
	getErr   error
}

func (f *fakeGHSecretStore) Available(context.Context, secret.InteractionPolicy) secret.Availability {
	return secret.Availability{Status: secret.StatusAvailable, Backend: secret.BackendKeychain, UsesRef: true}
}

func (f *fakeGHSecretStore) Set(context.Context, secret.SetRequest) (secret.StoredItem, error) {
	return secret.StoredItem{}, errors.New("unexpected Set call")
}

func (f *fakeGHSecretStore) Get(_ context.Context, req secret.GetRequest) ([]byte, error) {
	f.getCalls = append(f.getCalls, req)
	if f.getErr != nil {
		return nil, f.getErr
	}
	return append([]byte(nil), f.getVal...), nil
}

func (f *fakeGHSecretStore) Delete(context.Context, secret.DeleteRequest) error {
	return errors.New("unexpected Delete call")
}

func TestAuthenticateOrderRefIsolationAndCancel(t *testing.T) {
	id, err := secret.NewID()
	if err != nil {
		t.Fatal(err)
	}
	ref := &secret.Ref{Version: secret.RefVersion, Backend: secret.BackendKeychain, ID: id}
	saved := SavedPAT{Ref: ref, Policy: secret.InteractionNone}

	// 1. gh success skips Store.Get completely.
	store := &fakeGHSecretStore{getVal: []byte("saved-pat")}
	svc := Service{
		Store:   store,
		ghToken: func(context.Context) string { return "gh-valid" },
		httpClient: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer gh-valid" {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"login":"octo"}`))}, nil
		})},
	}
	auth, err := svc.Authenticate(t.Context(), "", saved, false)
	if err != nil || auth.Login() != "octo" || len(store.getCalls) != 0 {
		t.Fatalf("gh success accessed saved PAT: auth=%+v err=%v calls=%d", auth, err, len(store.getCalls))
	}

	// 2. gh failure falls back to saved ref with PurposeGitHubPAT + GitHubTarget + caller Policy.
	store = &fakeGHSecretStore{getVal: []byte("saved-pat")}
	svc.Store = store
	svc.ghToken = func(context.Context) string { return "gh-expired" }
	svc.httpClient = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") == "Bearer saved-pat" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"login":"octo"}`))}, nil
		}
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	auth, err = svc.Authenticate(t.Context(), "", saved, true)
	if err != nil || auth.Login() != "octo" || len(store.getCalls) != 1 {
		t.Fatalf("saved ref fallback failed: auth=%+v err=%v calls=%d", auth, err, len(store.getCalls))
	}
	gotReq := store.getCalls[0]
	if gotReq.Purpose != secret.PurposeGitHubPAT || gotReq.Target != secret.GitHubTarget || gotReq.Policy != secret.InteractionNone || gotReq.Item.Ref == nil || gotReq.Item.Ref.ID != id {
		t.Fatalf("unexpected Get request: %+v", gotReq)
	}

	// 3. Canceled / timeout from store returns immediately even when optional=true.
	for _, sentinel := range []error{secret.ErrCanceled, secret.ErrTimeout} {
		store = &fakeGHSecretStore{getErr: &secret.Error{Kind: sentinel, Backend: secret.BackendKeychain, Op: "get"}}
		svc.Store = store
		svc.ghToken = func(context.Context) string { return "" }
		if _, err := svc.Authenticate(t.Context(), "", saved, true); !errors.Is(err, sentinel) {
			t.Fatalf("optional auth swallowed %v: got %v", sentinel, err)
		}
	}

	// 4. Locked, denied, corrupt, foreign-ref, conflict errors surface when required and fall back when optional.
	for _, sentinel := range []error{secret.ErrLocked, secret.ErrDenied, secret.ErrCorrupt, secret.ErrUnsupportedPlatform} {
		store = &fakeGHSecretStore{getErr: &secret.Error{Kind: sentinel, Backend: secret.BackendKeychain, Op: "get"}}
		svc.Store = store
		if _, err := svc.Authenticate(t.Context(), "", saved, false); !errors.Is(err, sentinel) {
			t.Fatalf("required auth err = %v, want %v", err, sentinel)
		}
		if a, err := svc.Authenticate(t.Context(), "", saved, true); err != nil || a != (Auth{}) {
			t.Fatalf("optional auth err = %v, auth=%+v", err, a)
		}
	}
	dual := SavedPAT{Ciphertext: "dpapi-blob", Ref: ref}
	store = &fakeGHSecretStore{getVal: []byte("should-not-read")}
	svc.Store = store
	if _, err := svc.Authenticate(t.Context(), "", dual, false); !errors.Is(err, secret.ErrConflict) || len(store.getCalls) != 0 {
		t.Fatalf("dual saved PAT err = %v calls=%d, want ErrConflict without Get", err, len(store.getCalls))
	}

	// 5. Canceled context aborts before reading saved PAT.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store = &fakeGHSecretStore{getVal: []byte("saved-pat")}
	svc.Store = store
	if _, err := svc.Authenticate(ctx, "", saved, true); !errors.Is(err, context.Canceled) || len(store.getCalls) != 0 {
		t.Fatalf("canceled ctx err=%v calls=%d", err, len(store.getCalls))
	}

	// 6. Store error never leaks raw PAT.
	const rawPAT = "ghp_never_leak_me_12345"
	store = &fakeGHSecretStore{getVal: []byte(rawPAT)}
	svc.Store = store
	svc.httpClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if _, err := svc.Authenticate(t.Context(), "", saved, false); err == nil || strings.Contains(err.Error(), rawPAT) {
		t.Fatalf("unsafe error leaked PAT: %v", err)
	}
}
func TestCloneErrorNeverEchoesSecret(t *testing.T) {
	s := Service{runClone: func(_ context.Context, _, _ string, _, _ []string, w io.Writer) error {
		fmt.Fprintln(w, "server says: topsecret")
		return errors.New("topsecret")
	}}
	var log string
	path, err := s.Clone(context.Background(), "octo/project", t.TempDir(), Auth{"topsecret", "octo"}, func(s string) { log += s })
	if path != "" || err == nil || strings.Contains(err.Error()+log, "topsecret") {
		t.Fatal("unsafe error")
	}
}

// 在本地直接运行已安装的 JJ 克隆命令；仅替换远端 URL，不替换可执行文件、目标目录、参数或子进程流处理逻辑。
func TestRealJJLocalClone(t *testing.T) {
	bin, e := exec.LookPath("jj")
	if e != nil {
		t.Skip("jj unavailable")
	}
	base := t.TempDir()
	cfg := filepath.Join(base, "config.toml")
	if e = os.WriteFile(cfg, []byte("[user]\nname='tester'\nemail='tester@example.invalid'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("JJ_CONFIG", cfg)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	src := filepath.Join(base, "source")
	if out, e := exec.Command(bin, "git", "init", "--colocate", src).CombinedOutput(); e != nil {
		t.Fatalf("init %v %s", e, out)
	}
	svc := Service{JJ: bin, runClone: func(ctx context.Context, b, dir string, args, env []string, log io.Writer) error {
		args[len(args)-2] = src
		return execClone(ctx, b, dir, args, append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1"), log)
	}}
	dest, e := svc.Clone(context.Background(), "octo/checkout", base, Auth{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, sub := range []string{".git", ".jj"} {
		if _, e = os.Stat(filepath.Join(dest, sub)); e != nil {
			t.Fatal(e)
		}
	}
}
