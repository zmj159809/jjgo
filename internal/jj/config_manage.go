package jj

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// JJConfigSnapshot holds editable Jujutsu user/repository configuration fields.
type JJConfigSnapshot struct {
	UserName       string
	UserEmail      string
	DiffEditor     string
	MergeEditor    string
	UserConfigPath string
}

var allowedJJConfigKeys = map[string]bool{
	"user.name":       true,
	"user.email":      true,
	"ui.diff-editor":  true,
	"ui.merge-editor": true,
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

// ReadJJConfig reads effective user/UI configuration values and the user config file path.
func ReadJJConfig(ctx context.Context, runner Runner, dir string) (JJConfigSnapshot, error) {
	if runner == nil {
		return JJConfigSnapshot{}, fmt.Errorf("jj runner is nil")
	}
	const template = `if(name == "user.name" || name == "user.email" || name == "ui.diff-editor" || name == "ui.merge-editor", json(self) ++ "\n")`
	req := RunRequest{
		Dir:        dir,
		UseDirOnly: strings.TrimSpace(dir) == "",
		Args:       []string{"config", "list", "--include-defaults", "--ignore-working-copy", "-T", template},
	}
	res := runner.Run(ctx, req)
	if err := resultError("jj config list", res); err != nil {
		return JJConfigSnapshot{}, err
	}
	entries, err := parseJSONLines[struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}](res.Stdout, "jj config")
	if err != nil {
		return JJConfigSnapshot{}, err
	}
	var snap JJConfigSnapshot
	for _, e := range entries {
		var val string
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
	}

	pathRes := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: true,
		Args:       []string{"config", "path", "--user"},
	})
	if pathRes.Err == nil && pathRes.ExitCode == 0 {
		snap.UserConfigPath = strings.TrimSpace(pathRes.Stdout)
	}
	return snap, nil
}

// SetJJConfig updates or unsets an allowlisted JJ configuration key at the requested scope ("user" or "repo").
func SetJJConfig(ctx context.Context, runner Runner, dir, scope, key, value string) error {
	if runner == nil {
		return fmt.Errorf("jj runner is nil")
	}
	if !allowedJJConfigKeys[key] {
		return fmt.Errorf("unsupported jj config key %q", key)
	}
	scopeFlag := "--user"
	useDirOnly := true
	switch scope {
	case "user", "":
		scopeFlag = "--user"
	case "repo":
		if strings.TrimSpace(dir) == "" {
			return fmt.Errorf("repository directory required for --repo config")
		}
		scopeFlag = "--repo"
		useDirOnly = false
	default:
		return fmt.Errorf("unsupported jj config scope %q", scope)
	}

	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		res := runner.Run(ctx, RunRequest{
			Dir:        dir,
			UseDirOnly: useDirOnly,
			Args:       []string{"config", "unset", scopeFlag, key},
		})
		// Unsetting a key that is not set in that scope is benign; ignore missing-key errors.
		if res.Err != nil && strings.Contains(strings.ToLower(res.Stderr), "not found") {
			return nil
		}
		return resultError("jj config unset", res)
	}
	if strings.ContainsAny(value, "\x00\r\n") {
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
	res := runner.Run(ctx, RunRequest{
		Dir:        dir,
		UseDirOnly: useDirOnly,
		Args:       []string{"config", "set", scopeFlag, "--", key, encoded},
	})
	return resultError("jj config set", res)
}

func isEditorConfigKey(key string) bool {
	return key == "ui.diff-editor" || key == "ui.merge-editor"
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
