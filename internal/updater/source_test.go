package updater

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testHosts(rawURLs ...string) map[string]bool {
	hosts := map[string]bool{}
	for _, raw := range rawURLs {
		if u, err := url.Parse(raw); err == nil {
			hosts[strings.ToLower(u.Hostname())] = true
		}
	}
	return hosts
}

func TestRewriteGitHubURL(t *testing.T) {
	t.Parallel()
	raw := "https://github.com/zmj159809/jjgo/releases/latest/download/update-windows-amd64.json"
	got := RewriteGitHubURL(raw, "https://ghfast.top")
	want := "https://ghfast.top/" + raw
	if got != want {
		t.Fatalf("RewriteGitHubURL = %q, want %q", got, want)
	}
	if dup := RewriteGitHubURL(want, "https://ghfast.top/"); dup != want {
		t.Fatalf("double prefix occurred: %q", dup)
	}
	if direct := RewriteGitHubURL(raw, MirrorDirect); direct != raw {
		t.Fatalf("direct should not rewrite: %q", direct)
	}
	other := "https://example.com/file.tar.gz"
	if gotOther := RewriteGitHubURL(other, "https://ghfast.top/"); gotOther != other {
		t.Fatalf("non-GitHub URL should pass through: %q", gotOther)
	}
}

func TestProbeMirrorsSelectsFastestHealthyAndSkipsFake200(t *testing.T) {
	t.Parallel()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"version":"0.5.2","url":"https://origin/a.tar.gz","signature":"sig"}`))
	}))
	defer origin.Close()

	fake200 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>blocked</html>"))
	}))
	defer fake200.Close()

	bad502 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer bad502.Close()

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(120 * time.Millisecond)
		_, _ = w.Write([]byte(`{"version":"0.5.2","url":"https://slow/a.tar.gz","signature":"sig"}`))
	}))
	defer slow.Close()

	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "mygo-updater" {
			t.Errorf("unexpected User-Agent: %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Authorization header leaked: %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"version":"0.5.2","url":"https://fast/a.tar.gz","signature":"sig"}`))
	}))
	defer fast.Close()

	src := NewMirrorSource(Options{
		ManifestURL: origin.URL + "/update-windows-amd64.json",
		Mirrors: []MirrorPreset{
			{ID: "fake", Name: "fake", URL: fake200.URL},
			{ID: "bad", Name: "bad", URL: bad502.URL},
			{ID: "slow", Name: "slow", URL: slow.URL},
			{ID: "fast", Name: "fast", URL: fast.URL},
		},
		Mirror:         MirrorAuto,
		FallbackDirect: true,
		ProbeTimeout:   time.Second,
		Retries:        []time.Duration{},
	})
	src.rewriteHosts = testHosts(origin.URL)

	res := src.ProbeMirrors(context.Background())
	if len(res) != 4 {
		t.Fatalf("got %d probe results, want 4", len(res))
	}
	if res[0].ID != "fast" || res[0].Err != nil {
		t.Fatalf("expected fast first & healthy, got %+v", res[0])
	}
	if res[1].ID != "slow" || res[1].Err != nil {
		t.Fatalf("expected slow second & healthy, got %+v", res[1])
	}
	if res[2].Err == nil || res[3].Err == nil {
		t.Fatalf("expected fake & bad to fail, got %+v %+v", res[2], res[3])
	}
	if src.ActiveMirror() != fast.URL+"/" {
		t.Fatalf("ActiveMirror = %q, want %q", src.ActiveMirror(), fast.URL+"/")
	}

	rc, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	defer rc.Close()
	body, _ := io.ReadAll(rc)
	if !strings.Contains(string(body), "https://fast/a.tar.gz") {
		t.Fatalf("unexpected manifest body: %s", body)
	}
}

func TestAutoFallbackToDirectAndDisabledFallbackErrors(t *testing.T) {
	t.Parallel()
	var originHits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originHits.Add(1)
		if strings.HasSuffix(r.URL.Path, ".json") {
			_, _ = w.Write([]byte(`{"version":"0.5.2","url":"` + r.Host + `","signature":"sig"}`))
			return
		}
		_, _ = w.Write([]byte("archive-bytes"))
	}))
	defer origin.Close()

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer dead.Close()

	src := NewMirrorSource(Options{
		ManifestURL: origin.URL + "/update-windows-amd64.json",
		Mirrors: []MirrorPreset{
			{ID: "dead", Name: "dead", URL: dead.URL},
		},
		Mirror:         MirrorAuto,
		FallbackDirect: true,
		ProbeTimeout:   time.Second,
		Retries:        []time.Duration{},
	})
	src.rewriteHosts = testHosts(origin.URL)

	rc, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatalf("expected fallback to direct, got error: %v", err)
	}
	_ = rc.Close()
	if originHits.Load() != 1 || src.ActiveMirror() != MirrorDirect {
		t.Fatalf("expected direct hit & activeMirror=direct, hits=%d active=%q", originHits.Load(), src.ActiveMirror())
	}

	dl, err := src.Open(context.Background(), origin.URL+"/jjgo.tar.gz")
	if err != nil {
		t.Fatalf("Open fallback failed: %v", err)
	}
	got, _ := io.ReadAll(dl)
	_ = dl.Close()
	if string(got) != "archive-bytes" {
		t.Fatalf("Open body = %q, want archive-bytes", got)
	}

	// 关闭保底回退直连后，全部镜像失败应直接报错。
	src.SetMirror(dead.URL, false)
	if _, err := src.Manifest(context.Background(), false); err == nil {
		t.Fatal("expected error when fallbackDirect=false and mirror returns 503")
	}
}

func TestManifestRejectsUnknownReleaseFeedAndInsecureRedirect(t *testing.T) {
	t.Parallel()
	src := NewMirrorSource(Options{
		ManifestURL: "https://example.invalid/update-windows-amd64.json",
		Mirror:      MirrorDirect,
		Retries:     []time.Duration{},
	})
	if _, err := src.Manifest(context.Background(), true); err == nil {
		t.Fatal("expected a non-GitHub feed to reject prerelease discovery")
	}

	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/downgraded.tar.gz", http.StatusFound)
	}))
	defer redir.Close()
	src2 := NewMirrorSource(Options{
		ManifestURL: redir.URL + "/update-windows-amd64.json",
		Mirror:      MirrorDirect,
		Retries:     []time.Duration{},
	})
	if _, err := src2.Open(context.Background(), redir.URL+"/a.tar.gz"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS redirect refusal, got %v", err)
	}
}

func TestRetryTransientStatusAndCancelStopsFallback(t *testing.T) {
	t.Parallel()
	var tries atomic.Int32
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tries.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer flaky.Close()

	src := NewMirrorSource(Options{
		ManifestURL: flaky.URL + "/update.json",
		Mirror:      MirrorDirect,
		Retries:     []time.Duration{10 * time.Millisecond},
	})
	rc, err := src.Open(context.Background(), flaky.URL+"/pkg.tar.gz")
	if err != nil {
		t.Fatalf("expected retry recovery, got %v", err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "recovered" || tries.Load() != 2 {
		t.Fatalf("body=%q tries=%d, want recovered/2", b, tries.Load())
	}

	var fallbackHits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackHits.Add(1)
		_, _ = w.Write([]byte("ok"))
	}))
	defer origin.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	srcCancel := NewMirrorSource(Options{
		ManifestURL: origin.URL + "/update.json",
		Mirrors:     []MirrorPreset{{ID: "m1", Name: "m1", URL: origin.URL}},
		Mirror:      MirrorAuto,
		FallbackDirect: true,
		Retries:     []time.Duration{},
	})
	srcCancel.rewriteHosts = testHosts(origin.URL)
	if _, err := srcCancel.Open(ctx, origin.URL+"/pkg.tar.gz"); err == nil {
		t.Fatal("expected cancellation error")
	}
	if fallbackHits.Load() != 0 {
		t.Fatalf("expected cancelled context to skip origin hits, got %d", fallbackHits.Load())
	}
}

func TestProbeCacheAndSetMirrorInvalidation(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"version":"0.5.2","url":"https://origin/a.tar.gz","signature":"sig"}`))
	}))
	defer origin.Close()

	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	src := NewMirrorSource(Options{
		ManifestURL:    origin.URL + "/update.json",
		Mirrors:        []MirrorPreset{{ID: "m1", Name: "m1", URL: origin.URL}},
		Mirror:         MirrorAuto,
		FallbackDirect: true,
		ProbeCacheTTL:  15 * time.Minute,
		Now:            func() time.Time { return now },
		Retries:        []time.Duration{},
	})
	src.rewriteHosts = testHosts(origin.URL)

	rc1, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	_ = rc1.Close()
	// 首次：1 次 Probe + 1 次 Manifest GET = 2
	if hits.Load() != 2 {
		t.Fatalf("first call hits=%d, want 2", hits.Load())
	}

	rc2, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	_ = rc2.Close()
	// 命中缓存：跳过 Probe，仅 1 次 Manifest GET = 3
	if hits.Load() != 3 {
		t.Fatalf("cached call hits=%d, want 3", hits.Load())
	}

	src.SetMirror(MirrorDirect, true)
	if src.ActiveMirror() != MirrorDirect {
		t.Fatalf("expected direct active mirror, got %q", src.ActiveMirror())
	}
	src.SetMirror(MirrorAuto, true)
	if src.ActiveMirror() != origin.URL+"/" {
		t.Fatalf("expected valid cached active mirror after returning to auto, got %q", src.ActiveMirror())
	}
}
