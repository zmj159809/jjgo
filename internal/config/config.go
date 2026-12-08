package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	MaxJJConfigNoteLength      = 2000
	maxRecentProjects          = 20
	maxJJConfigNotes           = 2000
	appStorageDirName          = "jjgo"
)

// PortablePaths holds all application storage paths for portable or installed runs.
// ReviewsDir names the legacy JSON storage location for migration only.
type PortablePaths struct {
	BaseDir    string
	DataDir    string
	CacheDir   string
	LogsDir    string
	ReviewsDir string
	ConfigPath string
}

// RevsetFavorite is a user-named Revset expression saved for one repository.
type RevsetFavorite struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// ProjectEntry stores per-repository preferences and view state.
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

// Config holds persisted user preferences and opened projects.
type Config struct {
	Projects             []ProjectEntry    `json:"projects"`
	OpenProjectIDs       []string          `json:"open_project_ids,omitempty"`
	ActiveProjectID      string            `json:"active_project_id,omitempty"`
	ThemeID              string            `json:"theme_id"`
	Locale               string            `json:"locale,omitempty"`
	UIFontFamily         string            `json:"ui_font_family,omitempty"`
	UIFontSize           float32           `json:"ui_font_size,omitempty"`
	MonoFontFamily       string            `json:"mono_font_family,omitempty"`
	MonoFontSize         float32           `json:"mono_font_size,omitempty"`
	UIZoom               float32           `json:"ui_zoom,omitempty"`
	RowDensity           string            `json:"row_density,omitempty"`
	DefaultDiffLayout    string            `json:"default_diff_layout,omitempty"`
	JJBinary             string            `json:"jj_binary"`
	DefaultCloneDir      string            `json:"default_clone_dir,omitempty"`
	BookmarkSwitchMode   string            `json:"bookmark_switch_mode"`
	HideGitTrackingRefs  bool              `json:"hide_git_tracking_refs"`
	AnnotateShowChangeID bool              `json:"annotate_show_change_id"`
	AnnotateShowAuthor   bool              `json:"annotate_show_author"`
	AnnotateShowTime     bool              `json:"annotate_show_time"`
	LogLimit             int               `json:"log_limit"`
	ReviewGuardEnabled   bool              `json:"review_guard_enabled"`
	SelfEmailAliases     []string          `json:"self_email_aliases,omitempty"`
	MaxPreviewBytes      int64             `json:"max_preview_bytes"`
	RemoteTimeoutSec     int               `json:"remote_timeout_sec"`
	JJConfigNotes        map[string]string `json:"jj_config_notes,omitempty"`
	EncryptedGitHubPAT   string            `json:"encrypted_github_pat,omitempty"`
}

// DefaultConfig returns a Config populated with application defaults.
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
	}
}

// ResolvePortablePaths resolves application data, cache, logs, and config paths.
// Portable runs store state in a "data" directory next to the executable (or working
// directory under temporary `go run` / `go test` builds). Packaged or system-installed
// binaries resolve directly to OS user config/cache directories.
func ResolvePortablePaths() (PortablePaths, error) {
	paths, _, err := resolveCurrentPortablePaths()
	return paths, err
}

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

// EnsurePortablePaths resolves storage paths, creates DataDir/CacheDir/LogsDir,
// and probes DataDir writability. If a portable directory is unwritable, it falls
// back automatically to OS user config/cache directories.
func EnsurePortablePaths() (PortablePaths, error) {
	return ensurePortablePathsWith(resolveCurrentPortablePaths, resolveUserFallbackPaths, ensureDirsAndProbeWritable)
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
		if isInstalledExecutablePath(resolvedExe, goos, uninstallerPresent) {
			paths, err := fallback()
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

// DefaultPath resolves <AppBaseDir>/data/config.json.
func DefaultPath() (string, error) {
	paths, err := ResolvePortablePaths()
	if err != nil {
		return "", err
	}
	return paths.ConfigPath, nil
}

// Load reads config from path, returning DefaultConfig when the file does not exist.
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

// Save atomically writes cfg as formatted JSON to path.
func Save(path string, cfg Config) error {
	cfg.applyDefaults()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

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
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config %q: %w", path, err)
	}
	cleanup = false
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

// UpsertProject registers or updates a repository path in Projects and marks it active.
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

// AddOpenProject appends id to OpenProjectIDs if non-empty and not already present.
func (c *Config) AddOpenProject(id string) {
	if id == "" || slices.Contains(c.OpenProjectIDs, id) {
		return
	}
	c.OpenProjectIDs = append(c.OpenProjectIDs, id)
}

// RemoveOpenProject removes id from OpenProjectIDs and updates ActiveProjectID if needed.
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

// FindProject returns the ProjectEntry matching id, if present.
func (c *Config) FindProject(id string) (ProjectEntry, bool) {
	for _, p := range c.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return ProjectEntry{}, false
}

// RemoveProject deletes a recent repository entry and clears stale open-tab state.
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

// UpdateProject mutates the entry matching id if present.
func (c *Config) UpdateProject(id string, fn func(*ProjectEntry)) bool {
	for i := range c.Projects {
		if c.Projects[i].ID == id {
			fn(&c.Projects[i])
			return true
		}
	}
	return false
}

func (c *Config) applyDefaults() {
	if strings.TrimSpace(c.ThemeID) == "" {
		c.ThemeID = DefaultThemeID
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
	c.JJConfigNotes = normalizeJJConfigNotes(c.JJConfigNotes)
	if len(c.Projects) > 0 {
		c.Projects = slices.Clone(c.Projects)
		for i := range c.Projects {
			c.Projects[i].RevsetFavorites = normalizeRevsetFavorites(c.Projects[i].RevsetFavorites)
		}
	}
}

func normalizeJJConfigNotes(notes map[string]string) map[string]string {
	if len(notes) == 0 {
		return nil
	}
	out := make(map[string]string, min(len(notes), maxJJConfigNotes))
	for key, note := range notes {
		key = strings.TrimSpace(key)
		note = strings.TrimSpace(note)
		if key == "" || note == "" {
			continue
		}
		if len(note) > MaxJJConfigNoteLength {
			note = note[:MaxJJConfigNoteLength]
		}
		out[key] = note
		if len(out) >= maxJJConfigNotes {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// SameRevsetFavoriteName compares favorite names with the same trimming and
// case-insensitive rules used when configuration is loaded and saved.
func SameRevsetFavoriteName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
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

// SameProjectPath handles spelling differences on case-insensitive volumes.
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
