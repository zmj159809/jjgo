package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const (
	// MirrorAuto 启用并发测速，按耗时升序选择可用镜像。
	MirrorAuto = "auto"
	// MirrorDirect 直接连接 GitHub Releases。
	MirrorDirect = "direct"
	// DefaultRepo 为 jjgo 默认 GitHub Release 仓库。
	DefaultRepo = "zmj159809/jjgo"

	DefaultProbeTimeout        = 5 * time.Second
	DefaultProbeCacheTTL       = 15 * time.Minute
	DefaultMirrorHeaderTimeout = 15 * time.Second
	DefaultFinalHeaderTimeout  = 30 * time.Second
	DefaultStallTimeout        = time.Minute
	MaxManifestBytes           = 1 << 20

	userAgent = "mygo-updater"
)

var errRedirect = errors.New("refusing the redirect")

var defaultGitHubHosts = map[string]bool{
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
	"codeload.github.com":                  true,
}

var defaultRetries = []time.Duration{time.Second, 3 * time.Second}

// MirrorPreset 描述可供测速优选的镜像节点。
type MirrorPreset struct {
	ID   string
	Name string
	URL  string
}

// MirrorProbeResult 保存单个镜像节点的测速结果。
type MirrorProbeResult struct {
	ID      string
	Name    string
	URL     string
	Latency time.Duration
	Err     error
}

// Options 配置 MirrorSource。
type Options struct {
	CurrentVersion      string // 首次手动测速时，公测版使用随本版发布的清单。
	Repo                string
	Target              string
	Mirrors             []MirrorPreset
	Mirror              string
	FallbackDirect      bool
	HTTPClient          *http.Client
	ProbeTimeout        time.Duration
	ProbeCacheTTL       time.Duration
	MirrorHeaderTimeout time.Duration
	FinalHeaderTimeout  time.Duration
	StallTimeout        time.Duration
	ManifestURL         string
	Now                 func() time.Time
	Retries             []time.Duration
}

// MirrorSource 实现 mygo.UpdateSource：支持内置国内镜像并发测速、
// 有序容灾回退、手动替换镜像以及可选保底回退 GitHub 直连。
// 该包刻意不依赖任何仓库内部包，仅做传输加速与安全收口；
// 签名、SHA-256 与字节大小仍由 mygo.Updater 强制校验。
type MirrorSource struct {
	manifestURL         string
	mirrors             []MirrorPreset
	client              *http.Client
	probeTimeout        time.Duration
	probeCacheTTL       time.Duration
	mirrorHeaderTimeout time.Duration
	finalHeaderTimeout  time.Duration
	stallTimeout        time.Duration
	now                 func() time.Time
	retries             []time.Duration
	rewriteHosts        map[string]bool

	probeMu        sync.Mutex
	mu             sync.RWMutex
	mode           string
	fixedMirror    string
	fallbackDirect bool
	configGen      uint64
	activeMirror   string
	probeResults   []MirrorProbeResult
	probeAt        time.Time
	probeFeed      manifestFeed
}

type stalledBody struct {
	body    io.ReadCloser
	cancel  context.CancelFunc
	d       time.Duration
	last    atomic.Int64
	stalled atomic.Bool
	done    atomic.Bool
	timer   *time.Timer
}

// NewMirrorSource 创建一个新的 MirrorSource。
func NewMirrorSource(opts Options) *MirrorSource {
	manifestURL := strings.TrimSpace(opts.ManifestURL)
	if manifestURL == "" {
		manifestURL = DefaultManifestURL(opts.Repo, opts.Target)
	}
	probeTimeout := opts.ProbeTimeout
	if probeTimeout <= 0 {
		probeTimeout = DefaultProbeTimeout
	}
	probeCacheTTL := opts.ProbeCacheTTL
	if probeCacheTTL <= 0 {
		probeCacheTTL = DefaultProbeCacheTTL
	}
	mirrorHeaderTimeout := opts.MirrorHeaderTimeout
	if mirrorHeaderTimeout <= 0 {
		mirrorHeaderTimeout = DefaultMirrorHeaderTimeout
	}
	finalHeaderTimeout := opts.FinalHeaderTimeout
	if finalHeaderTimeout <= 0 {
		finalHeaderTimeout = DefaultFinalHeaderTimeout
	}
	stallTimeout := opts.StallTimeout
	if stallTimeout <= 0 {
		stallTimeout = DefaultStallTimeout
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	retries := slices.Clone(opts.Retries)
	if opts.Retries == nil {
		retries = slices.Clone(defaultRetries)
	}
	mirrors := make([]MirrorPreset, 0, len(opts.Mirrors))
	for _, m := range opts.Mirrors {
		u := ensureTrailingSlash(strings.TrimSpace(m.URL))
		if u == "" {
			continue
		}
		mirrors = append(mirrors, MirrorPreset{
			ID:   strings.TrimSpace(m.ID),
			Name: strings.TrimSpace(m.Name),
			URL:  u,
		})
	}

	s := &MirrorSource{
		manifestURL:         manifestURL,
		mirrors:             mirrors,
		client:              buildHardenedClient(opts.HTTPClient),
		probeTimeout:        probeTimeout,
		probeCacheTTL:       probeCacheTTL,
		mirrorHeaderTimeout: mirrorHeaderTimeout,
		finalHeaderTimeout:  finalHeaderTimeout,
		stallTimeout:        stallTimeout,
		now:                 nowFn,
		retries:             retries,
	}
	s.probeFeed = s.feedForTag("latest")
	if IsPrerelease(opts.CurrentVersion) {
		s.probeFeed = s.feedForTag("v" + strings.TrimPrefix(opts.CurrentVersion, "v"))
	}
	s.SetMirror(opts.Mirror, opts.FallbackDirect)
	return s
}

// DefaultManifestURL 返回 GitHub 稳定通道清单地址（避免 GitHub API 限流）。
func DefaultManifestURL(repo, target string) string {
	repo = strings.Trim(strings.TrimSpace(repo), "/")
	if repo == "" {
		repo = DefaultRepo
	}
	target = strings.TrimSpace(target)
	if target == "" {
		target = runtime.GOOS + "-" + runtime.GOARCH
	}
	return fmt.Sprintf("https://github.com/%s/releases/latest/download/update-%s.json", repo, target)
}

// RewriteGitHubURL 将 GitHub Release 下载地址改写为镜像前缀地址；
// 防重复拼接，非 GitHub 允许域名或直连/自动模式时原样返回。
func RewriteGitHubURL(rawURL, mirror string) string {
	return rewriteURLWithHosts(rawURL, mirror, defaultGitHubHosts)
}

// ManifestURL 返回基础 GitHub 清单地址。
func (s *MirrorSource) ManifestURL() string {
	return s.manifestURL
}

// SetMirror 原子更新镜像策略与保底回退开关（不触发网络请求）。
func (s *MirrorSource) SetMirror(mirror string, fallbackDirect bool) {
	trimmed := strings.TrimSpace(mirror)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configGen++
	s.fallbackDirect = fallbackDirect
	switch {
	case trimmed == "" || strings.EqualFold(trimmed, MirrorAuto):
		s.mode = MirrorAuto
		s.fixedMirror = ""
		if s.probeCacheValidLocked(s.now()) {
			s.activeMirror = fastestHealthyMirror(s.probeResults)
		} else {
			s.activeMirror = ""
		}
	case strings.EqualFold(trimmed, MirrorDirect):
		s.mode = MirrorDirect
		s.fixedMirror = ""
		s.activeMirror = MirrorDirect
	default:
		s.mode = "fixed"
		s.fixedMirror = ensureTrailingSlash(trimmed)
		s.activeMirror = s.fixedMirror
	}
}

// ActiveMirror 返回当前实际生效的镜像地址（或 "direct"，尚未确定时为空）。
func (s *MirrorSource) ActiveMirror() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeMirror
}

// LastProbeResults 返回最近一次测速结果的副本。
func (s *MirrorSource) LastProbeResults() []MirrorProbeResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.probeResults)
}

// ProbeMirrors 并发探测内置镜像池的真实清单地址并校验返回包含非空 version 的 JSON。
// 健康节点按耗时升序排列，失败节点排在末尾；上下文取消时不会污染缓存。
func (s *MirrorSource) ProbeMirrors(ctx context.Context) []MirrorProbeResult {
	s.mu.RLock()
	feed := s.probeFeed
	s.mu.RUnlock()
	return s.probeMirrors(ctx, feed)
}

func (s *MirrorSource) probeMirrors(ctx context.Context, feed manifestFeed) []MirrorProbeResult {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()

	s.mu.RLock()
	gen := s.configGen
	mode := s.mode
	mirrors := slices.Clone(s.mirrors)
	s.mu.RUnlock()

	if len(mirrors) == 0 {
		return nil
	}

	results := make([]MirrorProbeResult, len(mirrors))
	var wg sync.WaitGroup
	for i, m := range mirrors {
		wg.Add(1)
		go func(idx int, preset MirrorPreset) {
			defer wg.Done()
			results[idx] = s.probeSingleMirror(ctx, preset, feed)
		}(i, m)
	}
	wg.Wait()

	// 稳定排序：健康节点优先且按耗时升序，故障节点保持相对顺序在后。
	slices.SortStableFunc(results, func(a, b MirrorProbeResult) int {
		aOK := a.Err == nil
		bOK := b.Err == nil
		if aOK != bOK {
			if aOK {
				return -1
			}
			return 1
		}
		if aOK && bOK {
			switch {
			case a.Latency < b.Latency:
				return -1
			case a.Latency > b.Latency:
				return 1
			}
		}
		return 0
	})

	if ctx.Err() == nil {
		s.mu.Lock()
		s.probeResults = slices.Clone(results)
		s.probeAt = s.now()
		s.probeFeed = feed
		if s.configGen == gen && mode == MirrorAuto && s.mode == MirrorAuto {
			s.activeMirror = fastestHealthyMirror(results)
		}
		s.mu.Unlock()
	}
	return slices.Clone(results)
}

// Manifest 实现 mygo.UpdateSource，按当前策略获取 update-<target>.json。
func (s *MirrorSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	feed := s.feedForTag("latest")
	if prereleases {
		var err error
		feed, err = s.prereleaseManifest(ctx)
		if err != nil {
			return nil, err
		}
	}
	candidates, err := s.resolveCandidates(ctx, feed)
	if err != nil {
		return nil, err
	}
	body, used, err := s.fetchWithCandidates(ctx, feed.url, candidates, feed.tag)
	if err != nil {
		return nil, err
	}
	s.recordActive(used)
	return body, nil
}

// Open 实现 mygo.UpdateSource，按当前策略下载归档或增量补丁。
func (s *MirrorSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	if !s.shouldRewrite(rawURL) {
		return s.httpGetWithRetry(ctx, rawURL, false)
	}
	candidates, err := s.resolveCandidates(ctx, manifestFeed{})
	if err != nil {
		return nil, err
	}
	body, used, err := s.fetchWithCandidates(ctx, rawURL, candidates, "")
	if err != nil {
		return nil, err
	}
	s.recordActive(used)
	return body, nil
}

// --- MirrorSource 内部探测与回退流程 ---

func (s *MirrorSource) probeCacheValidLocked(now time.Time) bool {
	return !s.probeAt.IsZero() && now.Sub(s.probeAt) < s.probeCacheTTL
}

func (s *MirrorSource) probeSingleMirror(ctx context.Context, preset MirrorPreset, feed manifestFeed) MirrorProbeResult {
	res := MirrorProbeResult{
		ID:   preset.ID,
		Name: preset.Name,
		URL:  preset.URL,
	}
	target := rewriteURLWithHosts(feed.url, preset.URL, s.rewriteHosts)
	probeCtx, cancel := context.WithTimeout(ctx, s.probeTimeout)
	defer cancel()

	start := s.now()
	body, err := s.httpGetOnce(probeCtx, target, s.probeTimeout)
	if err != nil {
		res.Err = err
		return res
	}
	defer body.Close()

	if _, err := readManifest(body, feed.tag); err != nil {
		res.Err = err
		return res
	}
	res.Latency = max(s.now().Sub(start), 0)
	return res
}

func readManifest(body io.Reader, tag string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, MaxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxManifestBytes {
		return nil, errors.New("manifest exceeds 1 MiB")
	}
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || strings.TrimSpace(payload.Version) == "" {
		return nil, errors.New("invalid manifest JSON")
	}
	if (tag == "latest" && IsPrerelease(payload.Version)) || (tag != "latest" && "v"+payload.Version != tag) {
		return nil, fmt.Errorf("manifest version %q does not match %s", payload.Version, tag)
	}
	return data, nil
}

func (s *MirrorSource) shouldRewrite(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	hosts := s.rewriteHosts
	if hosts == nil {
		hosts = defaultGitHubHosts
	}
	return hosts[strings.ToLower(u.Hostname())]
}

func (s *MirrorSource) resolveCandidates(ctx context.Context, feed manifestFeed) ([]string, error) {
	s.mu.RLock()
	mode := s.mode
	fixed := s.fixedMirror
	fallbackDirect := s.fallbackDirect
	if feed.url == "" {
		feed = s.probeFeed
	}
	cacheValid := s.probeCacheValidLocked(s.now()) && feed == s.probeFeed
	cached := slices.Clone(s.probeResults)
	hasMirrors := len(s.mirrors) > 0
	s.mu.RUnlock()

	if mode == MirrorDirect {
		return []string{""}, nil
	}
	if mode == "fixed" {
		out := []string{fixed}
		if fallbackDirect {
			out = append(out, "")
		}
		return out, nil
	}

	// auto 模式：缓存失效或尚未测速时先并发探测内置镜像池。
	if !cacheValid && hasMirrors {
		cached = s.probeMirrors(ctx, feed)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	var out []string
	var probeErrs []error
	for _, r := range cached {
		if r.Err == nil && r.URL != "" {
			out = append(out, r.URL)
		} else if r.Err != nil {
			probeErrs = append(probeErrs, fmt.Errorf("%s: %w", r.Name, r.Err))
		}
	}
	if fallbackDirect {
		out = append(out, "")
	}
	if len(out) == 0 {
		if len(probeErrs) > 0 {
			return nil, fmt.Errorf("all update mirrors failed: %w", errors.Join(probeErrs...))
		}
		return nil, errors.New("no reachable update mirror")
	}
	return out, nil
}

func (s *MirrorSource) fetchWithCandidates(ctx context.Context, rawURL string, candidates []string, tag string) (io.ReadCloser, string, error) {
	var errs []error
	for i, mirror := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		hasFallback := i < len(candidates)-1
		target := rewriteURLWithHosts(rawURL, mirror, s.rewriteHosts)
		body, err := s.httpGetWithRetry(ctx, target, hasFallback)
		if err != nil {
			label := MirrorDirect
			if mirror != "" {
				label = mirror
			}
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
			continue
		}
		if tag != "" {
			data, readErr := readManifest(body, tag)
			_ = body.Close()
			if readErr != nil {
				errs = append(errs, fmt.Errorf("%s: %w", candidateLabel(mirror), readErr))
				continue
			}
			return io.NopCloser(bytes.NewReader(data)), candidateLabel(mirror), nil
		}
		return body, candidateLabel(mirror), nil
	}
	if len(errs) == 1 {
		return nil, "", errs[0]
	}
	return nil, "", fmt.Errorf("all update sources failed: %w", errors.Join(errs...))
}

func (s *MirrorSource) recordActive(used string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mode == MirrorAuto || s.mode == MirrorDirect || s.fixedMirror == used {
		s.activeMirror = used
	}
}

func (s *MirrorSource) httpGetOnce(ctx context.Context, rawURL string, headerTimeout time.Duration) (io.ReadCloser, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if err := checkScheme(u); err != nil {
		return nil, fmt.Errorf("refusing to download %s: %w", rawURL, err)
	}
	reqCtx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Del("Authorization")
	req.Header.Set("User-Agent", userAgent)
	headers := time.AfterFunc(headerTimeout, cancel)
	resp, err := s.client.Do(req)
	if !headers.Stop() && ctx.Err() == nil {
		if err == nil {
			_ = resp.Body.Close()
		}
		cancel()
		return nil, fmt.Errorf("GET %s: no response within %v", rawURL, headerTimeout)
	}
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("GET %s: %s", rawURL, resp.Status)
	}
	return newStalledBody(resp.Body, cancel, s.stallTimeout), nil
}

func (s *MirrorSource) httpGetWithRetry(ctx context.Context, rawURL string, hasFallback bool) (io.ReadCloser, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if err := checkScheme(u); err != nil {
		return nil, fmt.Errorf("refusing to download %s: %w", rawURL, err)
	}
	headerTimeout := s.finalHeaderTimeout
	retries := s.retries
	maxRetryAfter := 30 * time.Second
	if hasFallback {
		headerTimeout = s.mirrorHeaderTimeout
		if len(retries) > 1 {
			retries = retries[:1]
		}
		maxRetryAfter = 2 * time.Second
	}

	for try := 0; ; try++ {
		reqCtx, cancel := context.WithCancel(ctx)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		req.Header.Del("Authorization")
		req.Header.Set("User-Agent", userAgent)
		headers := time.AfterFunc(headerTimeout, cancel)
		resp, err := s.client.Do(req)
		if !headers.Stop() && ctx.Err() == nil {
			if err == nil {
				_ = resp.Body.Close()
			}
			err = fmt.Errorf("GET %s: no response within %v", rawURL, headerTimeout)
		}
		var wait time.Duration
		switch {
		case err != nil:
			cancel()
			if ctx.Err() != nil || try >= len(retries) || errors.Is(err, errRedirect) {
				return nil, err
			}
		case resp.StatusCode == http.StatusOK:
			return newStalledBody(resp.Body, cancel, s.stallTimeout), nil
		default:
			_ = resp.Body.Close()
			cancel()
			if !transientStatus(resp.StatusCode) || try >= len(retries) {
				return nil, fmt.Errorf("GET %s: %s", rawURL, resp.Status)
			}
			wait = min(retryAfter(resp.Header.Get("Retry-After")), maxRetryAfter)
		}
		if try < len(retries) {
			wait = max(wait, retries[try])
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// --- 底层 HTTP 安全策略、URL 改写与停滞检测 ---

func buildHardenedClient(base *http.Client) *http.Client {
	var c http.Client
	if base != nil {
		c = *base
	} else {
		c.Transport = netproxy.Transport().Clone()
	}
	c.Timeout = 0
	policy := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := checkRedirect(req, via); err != nil {
			return err
		}
		req.Header.Del("Authorization")
		if policy != nil {
			if err := policy(req, via); err != nil {
				return fmt.Errorf("%w: %w", errRedirect, err)
			}
		}
		return checkRedirect(req, via)
	}
	return &c
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("%w: stopped after 10", errRedirect)
	}
	if err := checkScheme(req.URL); err != nil {
		return fmt.Errorf("%w to %s: %w", errRedirect, req.URL.Redacted(), err)
	}
	return nil
}

func checkScheme(u *url.URL) error {
	if u == nil {
		return errors.New("empty update URL")
	}
	if strings.EqualFold(u.Scheme, "https") {
		return nil
	}
	if strings.EqualFold(u.Scheme, "http") && isLoopback(u.Hostname()) {
		return nil
	}
	return errors.New("updates need HTTPS")
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func ensureTrailingSlash(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasSuffix(raw, "/") {
		return raw
	}
	return raw + "/"
}

func rewriteURLWithHosts(rawURL, mirror string, allowedHosts map[string]bool) string {
	m := strings.TrimSpace(mirror)
	if m == "" || strings.EqualFold(m, MirrorDirect) || strings.EqualFold(m, MirrorAuto) {
		return rawURL
	}
	m = ensureTrailingSlash(m)
	if strings.HasPrefix(rawURL, m) {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !(strings.EqualFold(u.Scheme, "http") && isLoopback(u.Hostname()))) {
		return rawURL
	}
	host := strings.ToLower(u.Hostname())
	if allowedHosts == nil {
		allowedHosts = defaultGitHubHosts
	}
	if !allowedHosts[host] {
		return rawURL
	}
	return m + rawURL
}

func fastestHealthyMirror(results []MirrorProbeResult) string {
	for _, r := range results {
		if r.Err == nil && r.URL != "" {
			return r.URL
		}
	}
	return ""
}

func candidateLabel(mirror string) string {
	if mirror == "" {
		return MirrorDirect
	}
	return mirror
}

func transientStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n <= 0 {
		return 0
	}
	return min(time.Duration(n)*time.Second, 30*time.Second)
}

func newStalledBody(body io.ReadCloser, cancel context.CancelFunc, d time.Duration) *stalledBody {
	b := &stalledBody{body: body, cancel: cancel, d: d}
	b.last.Store(time.Now().UnixNano())
	b.timer = time.AfterFunc(1<<63-1, b.check)
	b.timer.Stop()
	b.timer.Reset(max(d/4, 10*time.Millisecond))
	return b
}

func (b *stalledBody) check() {
	if b.done.Load() {
		return
	}
	if time.Since(time.Unix(0, b.last.Load())) >= b.d {
		b.stalled.Store(true)
		b.cancel()
		return
	}
	b.timer.Reset(max(b.d/4, 10*time.Millisecond))
}

func (b *stalledBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 {
		b.last.Store(time.Now().UnixNano())
	}
	if err != nil && b.stalled.Load() {
		return n, errors.New("the download stalled: the connection sent nothing")
	}
	return n, err
}

func (b *stalledBody) Close() error {
	b.done.Store(true)
	b.timer.Stop()
	b.cancel()
	return b.body.Close()
}
