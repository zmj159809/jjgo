package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 验证已安装的 JJ 传输层会消费我们临时的、限定于 URL 的 Authorization 请求头。
// 本地 smart-HTTP 广播描述一个空仓库；绝不使用真实宿主配置或凭据。
func TestRealJJAuthenticatedLoopback(t *testing.T) {
	bin, e := exec.LookPath("jj")
	if e != nil {
		t.Skip("jj unavailable")
	}
	base := t.TempDir()
	t.Setenv("JJ_CONFIG", filepath.Join(base, "config.toml"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	var requests atomic.Int32
	const token = "synthetic-jj-loopback-only"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/octo/demo.git/info/refs" || r.URL.Query().Get("service") != "git-upload-pack" {
			http.NotFound(w, r)
			return
		}
		user, pw, ok := r.BasicAuth()
		if !ok || user != "x-access-token" || pw != token {
			http.Error(w, "auth missing", 403)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
		fmt.Fprint(w, "001e# service=git-upload-pack\n00000000")
	}))
	defer srv.Close()
	url := srv.URL + "/octo/demo.git"
	svc := Service{JJ: bin, runClone: func(ctx context.Context, b, dir string, args, env []string, out io.Writer) error {
		args[len(args)-2] = url
		for i, v := range env {
			env[i] = strings.Replace(v, "http.https://github.com/octo/demo.git.extraHeader", "http."+url+".extraHeader", 1)
		}
		return execClone(ctx, b, dir, args, env, out)
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dest, e := svc.Clone(ctx, "octo/demo", base, Auth{token, "octo"}, nil)
	if e != nil || requests.Load() == 0 {
		t.Fatalf("clone err %v, authenticated requests %d", e, requests.Load())
	}
	data, e := os.ReadFile(filepath.Join(dest, ".git", "config"))
	if e != nil || strings.Contains(string(data), token) || strings.Contains(string(data), "extraHeader") {
		t.Fatal("credential leaked into config or config missing")
	}
}
