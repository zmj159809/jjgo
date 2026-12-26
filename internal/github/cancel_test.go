package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 阻塞真实的回环拉取 HTTP 请求后执行取消，验证子进程与底层传输连接均能及时终止。
func TestCancelRealJJTransfer(t *testing.T) {
	bin, e := exec.LookPath("jj")
	if e != nil {
		t.Skip("jj unavailable")
	}
	dir := t.TempDir()
	t.Setenv("JJ_CONFIG", filepath.Join(dir, "config.toml"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	started := make(chan struct{}, 1)
	stopped := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
			select {
			case stopped <- struct{}{}:
			default:
			}
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	svc := Service{JJ: bin, runClone: func(ctx context.Context, b, cwd string, args, env []string, w io.Writer) error {
		args[len(args)-2] = srv.URL + "/test.git"
		return execClone(ctx, b, cwd, args, env, w)
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := svc.Clone(ctx, "octo/test", dir, Auth{}, nil); done <- e }()
	select {
	case <-started:
	case e := <-done:
		t.Fatalf("clone exited before request: %v", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("JJ did not exit")
	}
	select {
	case <-stopped:
	case <-time.After(4 * time.Second):
		t.Fatal("transfer helper outlived cancellation")
	}
}

func TestRunCloneProcessFastExitAndPreCancelled(t *testing.T) {
	bin, err := exec.LookPath("jj")
	if err != nil {
		t.Skip("jj unavailable")
	}

	// 重复执行快速退出的命令，验证 CREATE_SUSPENDED + Job Object 绑定
	// 不会在 AssignProcessToJobObject / 恢复线程前与进程退出产生竞态。
	for i := 0; i < 15; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := execClone(ctx, bin, t.TempDir(), []string{"--version"}, os.Environ(), io.Discard)
		cancel()
		if err != nil {
			t.Fatalf("iter %d fast-exit execClone failed: %v", i, err)
		}
	}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	err = execClone(cancelledCtx, bin, t.TempDir(), []string{"--version"}, os.Environ(), io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on pre-cancelled ctx, got %v", err)
	}
}
