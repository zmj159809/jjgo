package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	DefaultThemeID         = "system"
	DefaultJJBinary        = "jj"
	DefaultBookmarkMode    = "new"
	DefaultLogLimit        = 200
	DefaultMaxPreviewBytes = 2 * 1024 * 1024
	DefaultRemoteTimeout   = 120
	DefaultDataDirName     = "data"
	DefaultUIFontSize      = float32(13)
	DefaultMonoFontSize    = float32(12.5)
	DefaultUIZoom          = float32(1.0)
	DefaultRowDensity      = "comfortable"
	DefaultDiffLayoutName  = "split"
	maxRecentProjects      = 20
)

// PortablePaths holds all application storage paths rooted next to the executable.
type PortablePaths struct {
	BaseDir    string
	DataDir    string
	CacheDir   string
	LogsDir    string
	ReviewsDir string
	ConfigPath string
}

// ProjectEntry stores per-repository preferences and view state.
type ProjectEntry struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Path         string             `json:"path"`
	LastOpened   time.Time          `json:"last_opened"`
	ActiveView   string             `json:"active_view,omitempty"`
	DiffLayout   string             `json:"diff_layout,omitempty"`
	PreviewMode  string             `json:"preview_mode,omitempty"`
	RevsetPreset string             `json:"revset_preset,omitempty"`
	SplitRatios  map[string]float32 `json:"split_ratios,omitempty"`
}

// Config holds persisted user preferences and opened projects.
type Config struct {
	Projects           []ProjectEntry `json:"projects"`
	OpenProjectIDs     []string       `json:"open_project_ids,omitempty"`
	ActiveProjectID    string         `json:"active_project_id,omitempty"`
	ThemeID              string         `json:"theme_id"`
	Locale               string         `json:"locale,omitempty"`
	UIFontFamily         string         `json:"ui_font_family,omitempty"`
	UIFontSize           float32        `json:"ui_font_size,omitempty"`
	MonoFontFamily       string         `json:"mono_font_family,omitempty"`
	MonoFontSize         float32        `json:"mono_font_size,omitempty"`
	UIZoom               float32        `json:"ui_zoom,omitempty"`
	RowDensity           string         `json:"row_density,omitempty"`
	DefaultDiffLayout    string         `json:"default_diff_layout,omitempty"`
	JJBinary             string         `json:"jj_binary"`
	DefaultCloneDir      string         `json:"default_clone_dir,omitempty"`
	BookmarkSwitchMode   string         `json:"bookmark_switch_mode"`
	HideGitTrackingRefs  bool           `json:"hide_git_tracking_refs"`
	AnnotateShowChangeID bool           `json:"annotate_show_change_id"`
	AnnotateShowAuthor   bool           `json:"annotate_show_author"`
	AnnotateShowTime     bool           `json:"annotate_show_time"`
	LogLimit             int            `json:"log_limit"`
	ReviewGuardEnabled  bool           `json:"review_guard_enabled"`
	ReviewGitRefEnabled bool           `json:"review_git_ref_enabled,omitempty"`
	ReviewGitRefAutoPush bool          `json:"review_git_ref_auto_push,omitempty"`
	SelfEmailAliases    []string       `json:"self_email_aliases,omitempty"`
	MaxPreviewBytes    int64          `json:"max_preview_bytes"`
	RemoteTimeoutSec   int            `json:"remote_timeout_sec"`
	EncryptedGitHubPAT string         `json:"encrypted_github_pat,omitempty"`
}

// DefaultConfig returns a Config populated with application defaults.
func DefaultConfig() Config {
	return Config{
		ThemeID:            DefaultThemeID,
		UIFontSize:         DefaultUIFontSize,
		MonoFontSize:       DefaultMonoFontSize,
		UIZoom:             DefaultUIZoom,
		RowDensity:         DefaultRowDensity,
		DefaultDiffLayout:  DefaultDiffLayoutName,
		JJBinary:            DefaultJJBinary,
		BookmarkSwitchMode:   DefaultBookmarkMode,
		HideGitTrackingRefs:  true,
		AnnotateShowChangeID: true,
		AnnotateShowAuthor:   true,
		AnnotateShowTime:     true,
		LogLimit:             DefaultLogLimit,
		ReviewGuardEnabled: true,
		MaxPreviewBytes:    DefaultMaxPreviewBytes,
		RemoteTimeoutSec:   DefaultRemoteTimeout,
	}
}

// ResolvePortablePaths resolves the portable data, cache, logs, and config paths
// inside a "data" directory next to the running executable (or working directory
// under temporary `go run` / `go test` builds).
func ResolvePortablePaths() (PortablePaths, error) {
	exe, err := os.Executable()
	if err != nil {
		return PortablePaths{}, fmt.Errorf("resolve executable path: %w", err)
	}
	wd, _ := os.Getwd()
	base := resolveAppBaseDir(exe, wd)
	dataDir := filepath.Join(base, DefaultDataDirName)
	return PortablePaths{
		BaseDir:    base,
		DataDir:    dataDir,
		CacheDir:   filepath.Join(dataDir, "cache"),
		LogsDir:    filepath.Join(dataDir, "logs"),
		ReviewsDir: filepath.Join(dataDir, "reviews"),
		ConfigPath: filepath.Join(dataDir, "config.json"),
	}, nil
}

// EnsurePortablePaths resolves portable paths and ensures DataDir, CacheDir, LogsDir, and ReviewsDir exist.
func EnsurePortablePaths() (PortablePaths, error) {
	paths, err := ResolvePortablePaths()
	if err != nil {
		return PortablePaths{}, err
	}
	for _, dir := range []string{paths.DataDir, paths.CacheDir, paths.LogsDir, paths.ReviewsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return PortablePaths{}, fmt.Errorf("create portable dir %q: %w", dir, err)
		}
	}
	return paths, nil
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
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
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
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config %q: %w", path, err)
	}
	cleanup = false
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
		if strings.EqualFold(filepath.Clean(p.Path), clean) || p.ID == id {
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
	existing.ID = id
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
		} else if idx < len(c.OpenProjectIDs) {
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
	}
	if c.MaxPreviewBytes <= 0 {
		c.MaxPreviewBytes = DefaultMaxPreviewBytes
	}
	if c.RemoteTimeoutSec <= 0 {
		c.RemoteTimeoutSec = DefaultRemoteTimeout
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
}

func projectIDForPath(cleanPath string) string {
	norm := strings.ToLower(filepath.ToSlash(cleanPath))
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:8])
}
