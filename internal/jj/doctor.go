package jj

import (
	"context"
	"errors"
	"strings"
)

// IdentityReport reflects the effective JJ configuration for this workspace,
// including user, repository, workspace and environment overrides.
type IdentityReport struct{ Name, Email string }

func (r IdentityReport) Healthy() bool { return r.Name != "" && r.Email != "" }

func (c *Client) Doctor(ctx context.Context) (IdentityReport, error) {
	// Limit output to identity values; do not collect unrelated configuration or secrets.
	const template = `if(name == "user.name" || name == "user.email", json(self) ++ "\n")`
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"config", "list", "--include-defaults", "--ignore-working-copy", "-T", template, "user"}})
	if err := resultError("jj config list", res); err != nil {
		return IdentityReport{}, err
	}
	entries, err := parseJSONLines[struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}](res.Stdout, "identity config")
	if err != nil {
		return IdentityReport{}, err
	}
	var r IdentityReport
	for _, e := range entries {
		switch e.Name {
		case "user.name":
			r.Name = strings.TrimSpace(e.Value)
		case "user.email":
			r.Email = strings.TrimSpace(e.Value)
		}
	}
	return r, nil
}

// Positional arguments follow -- so a remote name/URL is never parsed as a CLI option.
func (c *Client) editRemote(ctx context.Context, op string, values ...string) error {
	if (op == "add" || op == "set-url") && !RemoteURLSafeForLog(values[1]) {
		return errors.New("use a remote URL without embedded credentials, query, or fragment; configure a credential helper instead")
	}
	args := []string{"git", "remote", op, "--"}
	for _, v := range values {
		if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\x00\r\n") {
			return errors.New("remote name and URL must be non-empty, single-line values")
		}
		args = append(args, v)
	}
	return resultError("jj git remote "+op, c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}
func (c *Client) RemoteAdd(ctx context.Context, name, url string) error {
	return c.editRemote(ctx, "add", name, url)
}
func (c *Client) RemoteSetURL(ctx context.Context, name, url string) error {
	return c.editRemote(ctx, "set-url", name, url)
}
func (c *Client) RemoteRename(ctx context.Context, name, newName string) error {
	return c.editRemote(ctx, "rename", name, newName)
}
func (c *Client) RemoteRemove(ctx context.Context, name string) error {
	return c.editRemote(ctx, "remove", name)
}
