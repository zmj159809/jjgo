package jj

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// JJConfigSnapshot holds editable Jujutsu user/repository configuration fields.
type JJConfigSnapshot struct {
	Scope       string
	UserName    string
	UserEmail   string
	DiffEditor  string
	MergeEditor string
	ConfigPath  string
	Entries     []JJConfigEntry
	Notes       map[string]string
	OtherNotes  map[string]string
}

// JJConfigNotePrefix is the reserved config namespace that stores jjgo notes for other config keys.
const JJConfigNotePrefix = "jjgo-notes."
const jjConfigListTemplate = `if(true, json(self) ++ "\n")`

// JJConfigEntry is one flattened effective configuration value.
type JJConfigEntry struct {
	Name       string
	Value      string
	Source     string
	Path       string
	Overridden bool
	OtherScope string
	OtherValue string
}

// Version returns the installed Jujutsu CLI version string (for example "jj 0.47.1").
func Version(ctx context.Context, runner Runner) (string, error) {
	if runner == nil {
		return "", fmt.Errorf("jj runner is nil")
	}
	res := runner.Run(ctx, RunRequest{
		UseDirOnly: true,
		Args:       []string{"--version"},
	})
	if err := resultError("jj --version", res); err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// ReadJJConfig reads values explicitly set in the selected configuration scope and its config file path.
func ReadJJConfig(ctx context.Context, runner Runner, dir, scope string) (JJConfigSnapshot, error) {
	if runner == nil {
		return JJConfigSnapshot{}, fmt.Errorf("jj runner is nil")
	}
	scopeFlag, useDirOnly, err := jjConfigScopeArgs(scope, dir)
	if err != nil {
		return JJConfigSnapshot{}, err
	}
	req := RunRequest{
		Dir:        dir,
		UseDirOnly: useDirOnly,
		Args:       []string{"config", "list", scopeFlag, "--include-overridden", "--ignore-working-copy", "-T", jjConfigListTemplate},
	}
	res := runner.Run(ctx, req)
	if err := resultError("jj config list", res); err != nil {
		return JJConfigSnapshot{}, err
	}
	entries, err := parseJSONLines[struct {
		Name         string          `json:"name"`
		Value        json.RawMessage `json:"value"`
		Source       string          `json:"source"`
		Path         string          `json:"path"`
		IsOverridden bool            `json:"is_overridden"`
	}](res.Stdout, "jj config")
	if err != nil {
		return JJConfigSnapshot{}, err
	}
	snap := JJConfigSnapshot{Scope: normalizedJJConfigScope(scope), Entries: make([]JJConfigEntry, 0, len(entries))}
	otherScope, otherValues, otherNotes := readOtherJJConfigScope(ctx, runner, dir, snap.Scope)
	for _, e := range entries {
		if strings.HasPrefix(e.Name, JJConfigNotePrefix) {
			target := strings.TrimPrefix(e.Name, JJConfigNotePrefix)
			var note string
			if err := json.Unmarshal(e.Value, &note); err != nil {
				return JJConfigSnapshot{}, fmt.Errorf("read %s: %w", e.Name, err)
			}
			if snap.Notes == nil {
				snap.Notes = make(map[string]string)
			}
			snap.Notes[target] = note
			if otherNote, ok := otherNotes[target]; ok {
				if snap.OtherNotes == nil {
					snap.OtherNotes = make(map[string]string)
				}
				snap.OtherNotes[target] = otherNote
			}
			continue
		}
		var val string
		if isManagedJJConfigKey(e.Name) {
			if len(e.Value) > 0 && e.Value[0] == '[' && isEditorConfigKey(e.Name) {
				var args []string
				if err := json.Unmarshal(e.Value, &args); err != nil {
					return JJConfigSnapshot{}, fmt.Errorf("read %s: %w", e.Name, err)
				}
				encoded, _ := json.Marshal(args)
				val = string(encoded)
			} else if err := json.Unmarshal(e.Value, &val); err != nil {
				return JJConfigSnapshot{}, fmt.Errorf("read %s: %w", e.Name, err)
			} else if isEditorConfigKey(e.Name) {
				trimmed := strings.TrimSpace(val)
				if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, `"`) {
					val = tomlConfigString(val)
				}
			}
		} else {
			val = string(e.Value)
		}
		switch e.Name {
		case "user.name":
			snap.UserName = val
		case "user.email":
			snap.UserEmail = val
		case "ui.diff-editor":
			snap.DiffEditor = val
		case "ui.merge-editor":
			snap.MergeEditor = val
		}
		snap.Entries = append(snap.Entries, JJConfigEntry{
			Name:       e.Name,
			Value:      val,
			Source:     e.Source,
			Path:       e.Path,
			Overridden: e.IsOverridden,
			OtherScope: otherScope,
			OtherValue: otherValues[e.Name],
		})
	}
	slices.SortFunc(snap.Entries, func(a, b JJConfigEntry) int {
		return strings.Compare(a.Name, b.Name)
	})

	pathRes := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: useDirOnly,
		Args:       []string{"config", "path", scopeFlag},
	})
	if pathRes.Err == nil && pathRes.ExitCode == 0 {
		snap.ConfigPath = strings.TrimSpace(pathRes.Stdout)
	}
	return snap, nil
}

func readOtherJJConfigScope(ctx context.Context, runner Runner, dir, scope string) (string, map[string]string, map[string]string) {
	values := make(map[string]string)
	notes := make(map[string]string)
	if strings.TrimSpace(dir) == "" {
		return "", values, notes
	}
	otherScope := "repo"
	if scope == "repo" {
		otherScope = "user"
	}
	scopeFlag, useDirOnly, err := jjConfigScopeArgs(otherScope, dir)
	if err != nil {
		return "", values, notes
	}
	res := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: useDirOnly,
		Args:       []string{"config", "list", scopeFlag, "--include-overridden", "--ignore-working-copy", "-T", jjConfigListTemplate},
	})
	if resultError("jj config list", res) != nil {
		return "", values, notes
	}
	entries, err := parseJSONLines[struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}](res.Stdout, "jj config")
	if err != nil {
		return "", values, notes
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name, JJConfigNotePrefix) {
			target := strings.TrimPrefix(entry.Name, JJConfigNotePrefix)
			var note string
			if json.Unmarshal(entry.Value, &note) == nil {
				notes[target] = note
			}
			continue
		}
		values[entry.Name] = string(entry.Value)
	}
	return otherScope, values, notes
}

// SetJJConfig updates or unsets any valid dotted JJ configuration key at the requested scope ("user" or "repo").
func SetJJConfig(ctx context.Context, runner Runner, dir, scope, key, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return setJJConfigEncoded(ctx, runner, dir, scope, key, "")
	}
	if trimmed != "" && strings.ContainsAny(value, "\x00\r\n") {
		return fmt.Errorf("jj config value must be a single-line string")
	}
	encoded := tomlConfigString(value)
	if isEditorConfigKey(key) {
		switch trimmed[0] {
		case '[':
			var args []string
			if err := json.Unmarshal([]byte(trimmed), &args); err != nil || len(args) == 0 {
				return fmt.Errorf("%s expects a nonempty JSON array of strings", key)
			}
			for i, arg := range args {
				args[i] = tomlConfigString(arg)
			}
			encoded = "[" + strings.Join(args, ", ") + "]"
		case '"':
			var text string
			if json.Unmarshal([]byte(trimmed), &text) == nil {
				encoded = tomlConfigString(text)
			}
		}
	}
	return setJJConfigEncoded(ctx, runner, dir, scope, key, encoded)
}

// SetJJConfigJSON updates a configuration key using a JSON value.
// Empty input unsets the key. JSON is converted to a one-line TOML expression.
func SetJJConfigJSON(ctx context.Context, runner Runner, dir, scope, key, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return setJJConfigEncoded(ctx, runner, dir, scope, key, "")
	}
	encoded, err := jsonValueToTOML(trimmed)
	if err != nil {
		return fmt.Errorf("invalid JSON value for %s: %w", strings.TrimSpace(key), err)
	}
	return setJJConfigEncoded(ctx, runner, dir, scope, key, encoded)
}

// SetJJConfigNote stores a note for a configuration key inside the same config file.
// An empty note removes the stored note.
func SetJJConfigNote(ctx context.Context, runner Runner, dir, scope, key, note string) error {
	return SetJJConfig(ctx, runner, dir, scope, JJConfigNotePrefix+key, note)
}

func setJJConfigEncoded(ctx context.Context, runner Runner, dir, scope, key, encoded string) error {
	if runner == nil {
		return fmt.Errorf("jj runner is nil")
	}
	key = strings.TrimSpace(key)
	if err := validateJJConfigKey(key); err != nil {
		return err
	}
	scopeFlag, useDirOnly, err := jjConfigScopeArgs(scope, dir)
	if err != nil {
		return err
	}
	if strings.TrimSpace(encoded) == "" {
		res := runner.Run(ctx, RunRequest{
			Dir:        dir,
			UseDirOnly: useDirOnly,
			Args:       []string{"config", "unset", scopeFlag, "--", key},
		})
		// Unsetting a key that is not set in that scope is benign; ignore missing-key errors.
		if res.Err != nil && strings.Contains(strings.ToLower(res.Stderr), "not found") {
			return nil
		}
		return resultError("jj config unset", res)
	}
	res := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: useDirOnly,
		Args:       []string{"config", "set", scopeFlag, "--", key, encoded},
	})
	return resultError("jj config set", res)
}

func validateJJConfigKey(key string) error {
	if key == "" {
		return fmt.Errorf("jj config key is required")
	}
	if strings.ContainsAny(key, "\x00\r\n") {
		return fmt.Errorf("jj config key must be a single-line TOML dotted key")
	}
	rest := key
	for rest != "" {
		if rest[0] == '.' {
			return fmt.Errorf("invalid jj config key %q", key)
		}
		if rest[0] == '"' {
			decoder := json.NewDecoder(strings.NewReader(rest))
			var segment string
			if err := decoder.Decode(&segment); err != nil || segment == "" {
				return fmt.Errorf("invalid quoted segment in jj config key %q", key)
			}
			consumed := decoder.InputOffset()
			if consumed <= 0 || int(consumed) > len(rest) {
				return fmt.Errorf("invalid quoted segment in jj config key %q", key)
			}
			rest = rest[consumed:]
		} else {
			end := strings.IndexByte(rest, '.')
			segment := rest
			if end >= 0 {
				segment = rest[:end]
			}
			if segment == "" || !isBareTOMLKey(segment) {
				return fmt.Errorf("invalid segment %q in jj config key %q", segment, key)
			}
			if end >= 0 {
				rest = rest[end:]
			} else {
				rest = ""
			}
		}
		if rest == "" {
			break
		}
		if rest[0] != '.' {
			return fmt.Errorf("invalid jj config key %q", key)
		}
		rest = rest[1:]
		if rest == "" {
			return fmt.Errorf("invalid jj config key %q", key)
		}
	}
	return nil
}

func isBareTOMLKey(segment string) bool {
	for _, r := range segment {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func jsonValueToTOML(raw string) (string, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return "", fmt.Errorf("unexpected trailing data")
		}
		return "", err
	}
	return tomlValue(value)
}

func tomlValue(value any) (string, error) {
	switch typed := value.(type) {
	case nil:
		return "", fmt.Errorf("TOML has no null value")
	case bool:
		if typed {
			return "true", nil
		}
		return "false", nil
	case string:
		return tomlConfigString(typed), nil
	case json.Number:
		return typed.String(), nil
	case []any:
		parts := make([]string, len(typed))
		for i, item := range typed {
			encoded, err := tomlValue(item)
			if err != nil {
				return "", err
			}
			parts[i] = encoded
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		parts := make([]string, len(keys))
		for i, key := range keys {
			encoded, err := tomlValue(typed[key])
			if err != nil {
				return "", err
			}
			parts[i] = tomlConfigString(key) + " = " + encoded
		}
		return "{" + strings.Join(parts, ", ") + "}", nil
	default:
		return "", fmt.Errorf("unsupported JSON value %T", value)
	}
}

func isEditorConfigKey(key string) bool {
	return key == "ui.diff-editor" || key == "ui.merge-editor"
}

func normalizedJJConfigScope(scope string) string {
	if scope == "repo" {
		return "repo"
	}
	return "user"
}

func jjConfigScopeArgs(scope, dir string) (string, bool, error) {
	switch normalized := normalizedJJConfigScope(scope); normalized {
	case "repo":
		if strings.TrimSpace(dir) == "" {
			return "", false, fmt.Errorf("repository directory required for --repo config")
		}
		return "--repo", false, nil
	case "user":
		if scope != "" && scope != "user" {
			return "", false, fmt.Errorf("unsupported jj config scope %q", scope)
		}
		return "--user", true, nil
	default:
		return "", false, fmt.Errorf("unsupported jj config scope %q", scope)
	}
}

func isManagedJJConfigKey(key string) bool {
	return key == "user.name" || key == "user.email" || isEditorConfigKey(key)
}

func tomlConfigString(s string) string {
	quoted, _ := json.Marshal(s)
	return strings.ReplaceAll(string(quoted), "\x7f", `\u007f`)
}

// InitGitRepo initializes a new colocated Jujutsu repository in dir.
func InitGitRepo(ctx context.Context, runner Runner, dir string) error {
	if runner == nil {
		return fmt.Errorf("jj runner is nil")
	}
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("directory is required")
	}
	res := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: true,
		Args:       []string{"git", "init"},
	})
	return resultError("jj git init", res)
}
