package jj

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var pullHeadID = regexp.MustCompile(`^[a-f0-9]{40}$`)

// CheckoutPullHead creates a working-copy change whose parent is the fetched PR head.
func (c *Client) CheckoutPullHead(ctx context.Context, head string, fetch func(context.Context, string, string) error) (err error) {
	if !pullHeadID.MatchString(head) {
		return errors.New("invalid pull request commit ID")
	}
	gitDir, err := c.GitRoot(ctx)
	if err != nil {
		return err
	}
	var nonce [12]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	remote := "jjgo-pull-" + hex.EncodeToString(nonce[:])
	ref := "refs/remotes/" + remote + "/head"
	var imported bool
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if _, cleanupErr := runPullGit(cleanup, gitDir, "update-ref", "--no-deref", "-d", ref); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
			return
		}
		if imported {
			err = errors.Join(err, c.importPullRefs(cleanup, remote))
		}
	}()
	if err = fetch(ctx, gitDir, ref); err != nil {
		return err
	}
	actual, err := runPullGit(ctx, gitDir, "rev-parse", "--verify", ref)
	if err != nil {
		return err
	}
	if actual != head {
		return errors.New("the pull request head changed. Refresh the pull request and try again")
	}
	imported = true
	if err = c.importPullRefs(ctx, remote); err != nil {
		return err
	}
	return c.New(ctx, head)
}

func (c *Client) importPullRefs(ctx context.Context, remote string) error {
	// Deleting the temporary bookmark must preserve the new working-copy parent.
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{
		"git", "import", "--ignore-working-copy", "--config=git.abandon-unreachable-commits=false",
		"--config=remotes." + remote + `.auto-track-bookmarks='exact:""'`,
	}})
	return resultError("jj git import", res)
}

func runPullGit(ctx context.Context, gitDir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir", gitDir}, args...)...)
	cmd.Env = NonInteractiveGitEnv(os.Environ())
	stdout, stderr := limitedBuffer{limit: 4096}, limitedBuffer{limit: 4096}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := startAndWaitProcess(ctx, cmd); err != nil {
		return "", fmt.Errorf("git %s: %s: %w", args[0], RedactRemoteURLs(strings.TrimSpace(stderr.String())), err)
	}
	return strings.TrimSpace(stdout.String()), nil
}
