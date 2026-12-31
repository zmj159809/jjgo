package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	DefaultThemeID             = "system"
	DefaultJJBinary            = "jj"
	DefaultBookmarkMode        = "new"
	DefaultLogLimit            = 200
	MaxAllowedLogLimit         = 10000
	DefaultMaxPreviewBytes     = 2 * 1024 * 1024
	MaxAllowedPreviewBytes     = 16 * 1024 * 1024
	DefaultRemoteTimeout       = 120
	MaxAllowedRemoteTimeoutSec = 1800
	DefaultDataDirName         = "data"
	DefaultUIFontSize          = float32(13)
	DefaultMonoFontSize        = float32(12.5)
	DefaultUIZoom              = float32(1.0)
	DefaultRowDensity          = "comfortable"
	DefaultDiffLayoutName      = "split"
	UpdateMirrorAuto           = "auto"
	UpdateMirrorDirect         = "direct"
	DefaultUpdateMirror        = UpdateMirrorAuto
	maxRecentProjects          = 20
	appStorageDirName          = "jjgo"
)

// UpdateMirrorPreset 描述内置的 GitHub Release 加速镜像节点。
type UpdateMirrorPreset struct {
	ID    string
	Label string
	URL   string
}

// PortablePaths 保存便携模式或安装模式下应用所需的全部存储路径。
// ReviewsDir 仅用于标示旧版 JSON 存储位置以支持迁移。
type PortablePaths struct {
	BaseDir    string
	DataDir    string
	CacheDir   string
	LogsDir    string
	ReviewsDir string
	ConfigPath string

	legacyAppDir string // 仅 Linux 的 MyGo 用户安装目录可能留有旧版便携数据。
}

// RevsetFavorite 表示为单个仓库保存的自定义命名 Revset 表达式。
type RevsetFavorite struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// ProjectEntry 保存单个仓库的偏好设置与视图状态。
type ProjectEntry struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Path            string             `json:"path"`
	LastOpened      time.Time          `json:"last_opened"`
	ActiveView      string             `json:"active_view,omitempty"`
	DiffLayout      string             `json:"diff_layout,omitempty"`
	PreviewMode     string             `json:"preview_mode,omitempty"`
	RevsetPreset    string             `json:"revset_preset,omitempty"`
	RevsetFavorites []RevsetFavorite   `json:"revset_favorites,omitempty"`
	SplitRatios     map[string]float32 `json:"split_ratios,omitempty"`
}

// Config 保存持久化的用户偏好与已打开的项目列表。
type Config struct {
	Projects             []ProjectEntry `json:"projects"`
	OpenProjectIDs       []string       `json:"open_project_ids,omitempty"`
	ActiveProjectID      string         `json:"active_project_id,omitempty"`
	ThemeID              string         `json:"theme_id"`
	WindowBackdrop       string         `json:"window_backdrop,omitempty"`
	Locale               string         `json:"locale,omitempty"`
	UIFontFamily         string         `json:"ui_font_family,omitempty"`
	UIFontSize           float32        `json:"ui_font_size,omitempty"`
	MonoFontFamily       string         `json:"mono_font_family,omitempty"`
	MonoFontSize         float32        `json:"mono_font_size,omitempty"`
	UIZoom               float32        `json:"ui_zoom,omitempty"`
	RowDensity           string         `json:"row_density,omitempty"`
	DefaultDiffLayout    string         `json:"default_diff_layout,omitempty"`
	JJBinary             string         `json:"jj_binary"`
	TerminalCommand      string         `json:"terminal_command,omitempty"`
	DefaultCloneDir      string         `json:"default_clone_dir,omitempty"`
	BookmarkSwitchMode   string         `json:"bookmark_switch_mode"`
	HideGitTrackingRefs  bool           `json:"hide_git_tracking_refs"`
	AnnotateShowChangeID bool           `json:"annotate_show_change_id"`
	AnnotateShowAuthor   bool           `json:"annotate_show_author"`
	AnnotateShowTime     bool           `json:"annotate_show_time"`
	SkipChunkRevertConfirm bool         `json:"skip_chunk_revert_confirm,omitempty"`
	LogLimit             int            `json:"log_limit"`
	ReviewGuardEnabled   bool           `json:"review_guard_enabled"`
	SelfEmailAliases     []string       `json:"self_email_aliases,omitempty"`
	MaxPreviewBytes      int64          `json:"max_preview_bytes"`
	RemoteTimeoutSec     int            `json:"remote_timeout_sec"`
	EncryptedGitHubPAT   string                 `json:"encrypted_github_pat,omitempty"`
	GitHubPATRef         *SecretRef             `json:"github_pat_ref,omitempty"`
	PendingSecretCleanup []PendingSecretCleanup `json:"pending_secret_cleanup,omitempty"`
	Revision             uint64                 `json:"config_revision,omitempty"`
	AI                   AIConfig               `json:"ai"`
	AIProfilesMigrated   bool                   `json:"ai_profiles_migrated,omitempty"`
	AIProfileID          string                 `json:"ai_profile_id,omitempty"`
	AIProfiles           map[string]AIProfile   `json:"ai_profiles,omitempty"`
	UpdateMirror         string                 `json:"update_mirror,omitempty"`
	UpdateFallbackDirect bool                   `json:"update_fallback_direct"`
}

// BuiltInUpdateMirrors 返回内置国内镜像节点列表（每次返回新切片以避免调用方修改共享状态）。
func BuiltInUpdateMirrors() []UpdateMirrorPreset {
	return []UpdateMirrorPreset{
		{ID: "ghfast", Label: "ghfast.top", URL: "https://ghfast.top/"},
		{ID: "gh-proxy", Label: "gh-proxy.com", URL: "https://gh-proxy.com/"},
		{ID: "ghproxy", Label: "ghproxy.net", URL: "https://ghproxy.net/"},
	}
}

// DefaultConfig 返回填充了应用默认值的 Config。
func DefaultConfig() Config {
	return Config{
		ThemeID:              DefaultThemeID,
		UIFontSize:           DefaultUIFontSize,
		MonoFontSize:         DefaultMonoFontSize,
		UIZoom:               DefaultUIZoom,
		RowDensity:           DefaultRowDensity,
		DefaultDiffLayout:    DefaultDiffLayoutName,
		JJBinary:             DefaultJJBinary,
		BookmarkSwitchMode:   DefaultBookmarkMode,
		HideGitTrackingRefs:  true,
		AnnotateShowChangeID: true,
		AnnotateShowAuthor:   true,
		AnnotateShowTime:     true,
		LogLimit:             DefaultLogLimit,
		ReviewGuardEnabled:   true,
		MaxPreviewBytes:      DefaultMaxPreviewBytes,
		RemoteTimeoutSec:     DefaultRemoteTimeout,
		AI:                   DefaultAIConfig(),
		UpdateMirror:         DefaultUpdateMirror,
		UpdateFallbackDirect: true,
	}
}

// ResolvePortablePaths 解析应用的数据、缓存、日志与配置文件路径。
// 便携运行模式下将状态存放在可执行文件旁的 "data" 目录中（在 `go run` / `go test`
// 临时构建下则使用工作目录）。打包或系统安装的二进制文件直接解析到操作系统的用户配置/缓存目录。
func ResolvePortablePaths() (PortablePaths, error) {
	paths, _, err := resolveCurrentPortablePaths()
	return paths, err
}

// EnsurePortablePaths 解析存储路径，创建 DataDir/CacheDir/LogsDir 并探测 DataDir 可写性。
// 若便携目录不可写，则自动回退到操作系统的用户配置/缓存目录。
func EnsurePortablePaths() (PortablePaths, error) {
	return ensurePortablePathsWith(resolveCurrentPortablePaths, resolveUserFallbackPaths, ensureDirsAndProbeWritable)
}

// DefaultPath 解析 <AppBaseDir>/data/config.json 路径。
func DefaultPath() (string, error) {
	paths, err := ResolvePortablePaths()
	if err != nil {
		return "", err
	}
	return paths.ConfigPath, nil
}

// Load 从 path 读取配置；文件不存在时返回 DefaultConfig。
func Load(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		return Config{}, fmt.Errorf("parse config %q: expected a JSON object", path)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.applyDefaults()
	return cfg, nil
}

// Marshal 校验默认值并将 cfg 编码为格式化后的 JSON 字节。
func Marshal(cfg Config) ([]byte, error) {
	cfg.applyDefaults()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal config: %w", err)
	}
	return append(data, '\n'), nil
}

// WriteAtomic 将预先序列化的 JSON 字节通过规范化路径协调器原子写入 path。
// 先获取同进程队列与跨进程文件锁，拒绝覆盖损坏/意外消失或 Unknown 状态配置，
// 再写入临时文件、fsync 并 os.Rename 替换目标文件（非 Windows 平台同时同步父目录）。
func WriteAtomic(path string, data []byte) error {
	return CoordinatorForPath(path).writeRawAtomic(nil, data)
}

func writeAtomic(path string, data []byte, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if replace {
		if err := os.Rename(tmpPath, path); err != nil {
			return fmt.Errorf("replace config %q: %w", path, err)
		}
		cleanup = false
	} else if err := os.Link(tmpPath, path); err != nil {
		// 并发启动或保存时，以已经发布的配置为准。
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return fmt.Errorf("migrate config %q: %w", path, err)
	}
	if runtime.GOOS != "windows" {
		d, err := os.Open(dir)
		if err != nil {
			return fmt.Errorf("open config directory for sync: %w", err)
		}
		defer d.Close()
		if err := d.Sync(); err != nil {
			return fmt.Errorf("sync config directory: %w", err)
		}
	}
	return nil
}

// Save 将 cfg 通过规范化路径协调器原子写入 path，并递增 config_revision。
func Save(path string, cfg Config) error {
	res := CoordinatorForPath(path).Commit(nil, CommitRequest{
		Kind: CommitSettings,
		Apply: func(latest *Config) (bool, error) {
			next := cfg.Clone()
			next.Revision = latest.Revision
			*latest = next
			return true, nil
		},
	})
	if res.Status != PublishPublished {
		return res.Err
	}
	return nil
}

// UpsertProject 在 Projects 中注册或更新仓库路径，并将其设为当前活动项目。
func (c *Config) UpsertProject(repoPath string, now time.Time) ProjectEntry {
	clean := filepath.Clean(repoPath)
	id := projectIDForPath(clean)
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = clean
	}

	var existing ProjectEntry
	found := false
	filtered := make([]ProjectEntry, 0, len(c.Projects)+1)
	for _, p := range c.Projects {
		if SameProjectPath(p.Path, clean) {
			existing = p
			found = true
			continue
		}
		filtered = append(filtered, p)
	}

	if !found {
		existing = ProjectEntry{
			ID:         id,
			ActiveView: "log",
			DiffLayout: "split",
		}
	}
	existing.Name = name
	existing.Path = clean
	existing.LastOpened = now.UTC()

	c.Projects = append([]ProjectEntry{existing}, filtered...)
	if len(c.Projects) > maxRecentProjects {
		c.Projects = slices.Clone(c.Projects[:maxRecentProjects])
	}
	c.AddOpenProject(existing.ID)
	c.ActiveProjectID = existing.ID
	return existing
}

// AddOpenProject 在 id 非空且尚未存在时将其追加到 OpenProjectIDs。
func (c *Config) AddOpenProject(id string) {
	if id == "" || slices.Contains(c.OpenProjectIDs, id) {
		return
	}
	c.OpenProjectIDs = append(c.OpenProjectIDs, id)
}

// RemoveOpenProject 从 OpenProjectIDs 中移除 id，并在需要时更新 ActiveProjectID。
func (c *Config) RemoveOpenProject(id string) {
	idx := slices.Index(c.OpenProjectIDs, id)
	if idx >= 0 {
		c.OpenProjectIDs = append(c.OpenProjectIDs[:idx], c.OpenProjectIDs[idx+1:]...)
	}
	if c.ActiveProjectID == id {
		if len(c.OpenProjectIDs) == 0 {
			c.ActiveProjectID = ""
		} else if idx >= 0 && idx < len(c.OpenProjectIDs) {
			c.ActiveProjectID = c.OpenProjectIDs[idx]
		} else {
			c.ActiveProjectID = c.OpenProjectIDs[len(c.OpenProjectIDs)-1]
		}
	}
}

// FindProject 返回与 id 匹配的 ProjectEntry（若存在）。
func (c *Config) FindProject(id string) (ProjectEntry, bool) {
	for _, p := range c.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return ProjectEntry{}, false
}

// RemoveProject 删除最近仓库条目，并清理对应的打开标签页状态。
func (c *Config) RemoveProject(id string) bool {
	idx := slices.IndexFunc(c.Projects, func(project ProjectEntry) bool {
		return project.ID == id
	})
	if idx < 0 {
		return false
	}
	c.Projects = slices.Delete(c.Projects, idx, idx+1)
	c.RemoveOpenProject(id)
	return true
}

// UpdateProject 在存在与 id 匹配的条目时调用 fn 对其进行修改。
func (c *Config) UpdateProject(id string, fn func(*ProjectEntry)) bool {
	for i := range c.Projects {
		if c.Projects[i].ID == id {
			fn(&c.Projects[i])
			return true
		}
	}
	return false
}

// SameRevsetFavoriteName 使用与配置加载和保存一致的去首尾空白及不区分大小写规则比较收藏名称。
func SameRevsetFavoriteName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// SameProjectPath 在不区分大小写的卷上兼容路径拼写差异。
func SameProjectPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	if !strings.EqualFold(a, b) {
		return false
	}
	ai, aErr := os.Stat(a)
	bi, bErr := os.Stat(b)
	if aErr == nil && bErr == nil {
		return os.SameFile(ai, bi)
	}
	return runtime.GOOS == "windows" && aErr != nil && bErr != nil
}

// NormalizeUpdateMirror 规范化更新镜像设置；空值与非法值回退为 UpdateMirrorAuto。
func NormalizeUpdateMirror(raw string) string {
	normalized, err := ValidateUpdateMirror(raw)
	if err != nil {
		return DefaultUpdateMirror
	}
	return normalized
}

// ValidateUpdateMirror 校验并规范化应用更新镜像地址。
// 允许 "auto"（或空值，表示自动测速优选）、"direct"（GitHub 直连），
// 以及不含 userinfo、查询参数和片段的 https:// 前缀地址（自动补全尾部 "/"）。
func ValidateUpdateMirror(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, UpdateMirrorAuto) {
		return UpdateMirrorAuto, nil
	}
	if strings.EqualFold(s, UpdateMirrorDirect) {
		return UpdateMirrorDirect, nil
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", errors.New("update mirror URL must not contain whitespace")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid update mirror URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", errors.New("update mirror URL must use HTTPS")
	}
	if u.User != nil {
		return "", errors.New("update mirror URL must not contain credentials")
	}
	if u.Hostname() == "" {
		return "", errors.New("update mirror URL is missing a host")
	}
	if u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("update mirror URL must not contain query parameters or fragments")
	}
	if u.Path == "" {
		u.Path = "/"
	} else if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String(), nil
}

// --- 配置默认值规范化 ---

func (c *Config) applyDefaults() {
	if strings.TrimSpace(c.ThemeID) == "" {
		c.ThemeID = DefaultThemeID
	}
	switch wb := strings.ToLower(strings.TrimSpace(c.WindowBackdrop)); wb {
	case "tabbed", "mica", "acrylic", "system", "in-window", "none":
		c.WindowBackdrop = wb
	default:
		c.WindowBackdrop = ""
	}
	if strings.TrimSpace(c.JJBinary) == "" {
		c.JJBinary = DefaultJJBinary
	}
	if strings.TrimSpace(c.BookmarkSwitchMode) == "" {
		c.BookmarkSwitchMode = DefaultBookmarkMode
	}
	if c.LogLimit <= 0 {
		c.LogLimit = DefaultLogLimit
	} else if c.LogLimit > MaxAllowedLogLimit {
		c.LogLimit = MaxAllowedLogLimit
	}
	if c.MaxPreviewBytes <= 0 {
		c.MaxPreviewBytes = DefaultMaxPreviewBytes
	} else if c.MaxPreviewBytes > MaxAllowedPreviewBytes {
		c.MaxPreviewBytes = MaxAllowedPreviewBytes
	}
	if c.RemoteTimeoutSec <= 0 {
		c.RemoteTimeoutSec = DefaultRemoteTimeout
	} else if c.RemoteTimeoutSec > MaxAllowedRemoteTimeoutSec {
		c.RemoteTimeoutSec = MaxAllowedRemoteTimeoutSec
	}
	if c.UIFontSize <= 0 {
		c.UIFontSize = DefaultUIFontSize
	} else {
		c.UIFontSize = min(max(c.UIFontSize, 11), 18)
	}
	if c.MonoFontSize <= 0 {
		c.MonoFontSize = DefaultMonoFontSize
	} else {
		c.MonoFontSize = min(max(c.MonoFontSize, 10), 20)
	}
	if c.UIZoom <= 0 {
		c.UIZoom = DefaultUIZoom
	} else {
		c.UIZoom = min(max(c.UIZoom, 0.80), 1.50)
	}
	switch strings.TrimSpace(c.RowDensity) {
	case "compact", "comfortable", "spacious":
		c.RowDensity = strings.TrimSpace(c.RowDensity)
	default:
		c.RowDensity = DefaultRowDensity
	}
	switch strings.TrimSpace(c.DefaultDiffLayout) {
	case "split", "unified":
		c.DefaultDiffLayout = strings.TrimSpace(c.DefaultDiffLayout)
	default:
		c.DefaultDiffLayout = DefaultDiffLayoutName
	}
	c.UpdateMirror = NormalizeUpdateMirror(c.UpdateMirror)
	c.AI.applyDefaults()
	if len(c.Projects) > 0 {
		c.Projects = slices.Clone(c.Projects)
		for i := range c.Projects {
			c.Projects[i].RevsetFavorites = normalizeRevsetFavorites(c.Projects[i].RevsetFavorites)
		}
	}
}

func normalizeRevsetFavorites(favorites []RevsetFavorite) []RevsetFavorite {
	if len(favorites) == 0 {
		return nil
	}
	out := make([]RevsetFavorite, 0, len(favorites))
	for _, favorite := range favorites {
		favorite.Name = strings.TrimSpace(favorite.Name)
		favorite.Expression = strings.TrimSpace(favorite.Expression)
		if favorite.Name == "" || favorite.Expression == "" {
			continue
		}
		if slices.ContainsFunc(out, func(existing RevsetFavorite) bool {
			return SameRevsetFavoriteName(existing.Name, favorite.Name)
		}) {
			continue
		}
		out = append(out, favorite)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func projectIDForPath(cleanPath string) string {
	sum := sha256.Sum256([]byte("project:" + filepath.ToSlash(cleanPath)))
	return hex.EncodeToString(sum[:8])
}

// --- 便携与安装路径解析内部辅助 ---

func resolveCurrentPortablePaths() (PortablePaths, bool, error) {
	exe, err := os.Executable()
	if err != nil {
		if fallback, fbErr := resolveUserFallbackPaths(); fbErr == nil {
			return fallback, true, nil
		}
		return PortablePaths{}, false, fmt.Errorf("resolve executable path: %w", err)
	}
	wd, _ := os.Getwd()
	return resolvePortablePathsWith(exe, wd, runtime.GOOS, hasNSISUninstaller, resolveUserFallbackPaths)
}

func resolvePortablePathsWith(
	exePath string,
	wd string,
	goos string,
	hasUninstaller func(exeDir string) bool,
	fallback func() (PortablePaths, error),
) (PortablePaths, bool, error) {
	resolvedExe := exePath
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		resolvedExe = resolved
	}
	exeDir := filepath.Dir(resolvedExe)
	if !isGoBuildTempDir(exeDir) {
		uninstallerPresent := goos == "windows" && hasUninstaller != nil && hasUninstaller(exeDir)
		userInstall := goos == "linux" && isMyGoUserInstall(exeDir)
		if userInstall || isInstalledExecutablePath(resolvedExe, goos, uninstallerPresent) {
			paths, err := fallback()
			if userInstall {
				paths.legacyAppDir = exeDir
			}
			return paths, true, err
		}
	}
	base := resolveAppBaseDir(resolvedExe, wd)
	dataDir := filepath.Join(base, DefaultDataDirName)
	return PortablePaths{
		BaseDir:    base,
		DataDir:    dataDir,
		CacheDir:   filepath.Join(dataDir, "cache"),
		LogsDir:    filepath.Join(dataDir, "logs"),
		ReviewsDir: filepath.Join(dataDir, "reviews"),
		ConfigPath: filepath.Join(dataDir, "config.json"),
	}, false, nil
}

func ensurePortablePathsWith(
	resolve func() (PortablePaths, bool, error),
	fallback func() (PortablePaths, error),
	ensureWritable func(PortablePaths) error,
) (PortablePaths, error) {
	paths, usedFallback, err := resolve()
	if err != nil {
		fbPaths, fbErr := fallback()
		if fbErr != nil {
			return PortablePaths{}, err
		}
		if ensureErr := ensureWritable(fbPaths); ensureErr != nil {
			return PortablePaths{}, ensureErr
		}
		return fbPaths, nil
	}
	if err := ensureWritable(paths); err == nil {
		if paths.legacyAppDir != "" {
			return paths, migrateUserInstall(paths)
		}
		return paths, nil
	} else if usedFallback {
		return PortablePaths{}, err
	} else {
		fbPaths, fbErr := fallback()
		if fbErr != nil {
			return PortablePaths{}, fmt.Errorf("%w (fallback unavailable: %v)", err, fbErr)
		}
		if ensureErr := ensureWritable(fbPaths); ensureErr != nil {
			return PortablePaths{}, fmt.Errorf("%w (fallback unusable: %v)", err, ensureErr)
		}
		return fbPaths, nil
	}
}

func isInstalledExecutablePath(exePath string, goos string, hasUninstaller bool) bool {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return false
	}
	norm := strings.ReplaceAll(trimmed, `\`, `/`)
	if strings.HasPrefix(norm, "//?/") || strings.HasPrefix(norm, "//./") {
		norm = norm[4:]
	}
	norm = path.Clean(norm)
	lower := strings.ToLower(norm)

	switch goos {
	case "darwin":
		return strings.Contains(lower, ".app/contents/macos/") ||
			hasPOSIXPathPrefix(lower, "/applications") ||
			hasPOSIXPathPrefix(lower, "/opt") ||
			hasPOSIXPathPrefix(lower, "/usr") ||
			hasPOSIXPathPrefix(lower, "/bin")
	case "windows":
		if hasUninstaller {
			return true
		}
		withoutDrive := lower
		if len(withoutDrive) >= 2 && withoutDrive[0] >= 'a' && withoutDrive[0] <= 'z' && withoutDrive[1] == ':' {
			withoutDrive = withoutDrive[2:]
		}
		return hasPOSIXPathPrefix(withoutDrive, "/program files") ||
			hasPOSIXPathPrefix(withoutDrive, "/program files (x86)")
	default:
		return hasPOSIXPathPrefix(norm, "/opt") ||
			hasPOSIXPathPrefix(norm, "/usr") ||
			hasPOSIXPathPrefix(norm, "/bin") ||
			hasPOSIXPathPrefix(norm, "/sbin")
	}
}

func hasPOSIXPathPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func hasNSISUninstaller(exeDir string) bool {
	if strings.TrimSpace(exeDir) == "" {
		return false
	}
	for _, name := range []string{"uninstall.exe", "Uninstall.exe"} {
		if info, err := os.Stat(filepath.Join(exeDir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func resolveUserFallbackPaths() (PortablePaths, error) {
	return resolveUserFallbackPathsWith(os.UserConfigDir, os.UserCacheDir)
}

func resolveUserFallbackPathsWith(
	userConfigDir func() (string, error),
	userCacheDir func() (string, error),
) (PortablePaths, error) {
	cfgRoot, err := userConfigDir()
	if err != nil {
		return PortablePaths{}, fmt.Errorf("resolve user config dir: %w", err)
	}
	cfgRoot = strings.TrimSpace(cfgRoot)
	if cfgRoot == "" {
		return PortablePaths{}, errors.New("resolve user config dir: empty path")
	}
	dataDir := filepath.Join(filepath.Clean(cfgRoot), appStorageDirName)
	cacheDir := filepath.Join(dataDir, "cache")
	if cacheRoot, err := userCacheDir(); err == nil && strings.TrimSpace(cacheRoot) != "" {
		cacheDir = filepath.Join(filepath.Clean(cacheRoot), appStorageDirName)
	}
	return PortablePaths{
		BaseDir:    dataDir,
		DataDir:    dataDir,
		CacheDir:   cacheDir,
		LogsDir:    filepath.Join(dataDir, "logs"),
		ReviewsDir: filepath.Join(dataDir, "reviews"),
		ConfigPath: filepath.Join(dataDir, "config.json"),
	}, nil
}

func ensureDirsAndProbeWritable(paths PortablePaths) error {
	for _, dir := range []string{paths.DataDir, paths.CacheDir, paths.LogsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create storage dir %q: %w", dir, err)
		}
	}
	return probeDirWritable(paths.DataDir)
}

func probeDirWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".jjgo-write-probe-*")
	if err != nil {
		return fmt.Errorf("probe writable dir %q: %w", dir, err)
	}
	name := f.Name()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	if closeErr != nil {
		return fmt.Errorf("close write probe %q: %w", name, closeErr)
	}
	if removeErr != nil {
		return fmt.Errorf("remove write probe %q: %w", name, removeErr)
	}
	return nil
}

func resolveAppBaseDir(exePath, wd string) string {
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	dir := filepath.Dir(exePath)
	if isGoBuildTempDir(dir) && strings.TrimSpace(wd) != "" {
		return filepath.Clean(wd)
	}
	return filepath.Clean(dir)
}

func isGoBuildTempDir(dir string) bool {
	cur := filepath.Clean(dir)
	for i := 0; i < 3; i++ {
		if strings.HasPrefix(filepath.Base(cur), "go-build") {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return false
}
