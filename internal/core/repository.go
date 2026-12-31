package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"myherdr/internal/core/protocol"
)

type Repository struct {
	Root, Common, Branch, Name string
	Linked                     bool
	Ahead, Behind              int
}

type checkout struct {
	client    Client
	ctx       context.Context
	host, cwd string
	wire      *protocol.Wire
}

func (c *checkout) run(argv ...string) (string, error) {
	params := map[string]any{"argv": argv, "cwd": c.cwd, "timeout": 10}
	if c.host != "" {
		params["on"] = c.host
	}
	var out struct {
		Code           *int
		Stdout, Stderr []byte
		Truncated      bool
	}
	var err error
	if c.wire == nil {
		c.wire, err = c.client.connect(c.ctx, "machine.exec", params, &out)
	} else {
		err = c.wire.Request("machine.exec", params, &out)
	}
	if err != nil {
		return "", err
	}
	if out.Code == nil || *out.Code != 0 || out.Truncated {
		return "", fmt.Errorf("%s failed: %s", argv[0], strings.TrimSpace(string(out.Stderr)))
	}
	return strings.TrimSpace(string(out.Stdout)), nil
}

func (c Client) Repository(ctx context.Context, host, cwd string) (Repository, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	work := checkout{client: c, ctx: ctx, host: host, cwd: cwd}
	out, err := work.run("git", "--no-optional-locks", "rev-parse", "--show-toplevel", "--path-format=absolute", "--git-common-dir", "--abbrev-ref", "HEAD")
	if err != nil {
		return Repository{}, err
	}
	parts := strings.Split(strings.ReplaceAll(out, `\`, "/"), "\n")
	if len(parts) != 3 {
		return Repository{}, errors.New("could not determine the repository path")
	}
	r := Repository{Root: parts[0], Common: parts[1], Branch: parts[2]}
	r.Linked = r.Common != path.Join(r.Root, ".git")
	r.Name = strings.TrimSuffix(path.Base(strings.TrimSuffix(r.Common, "/.git")), ".git")
	if r.Branch == "HEAD" {
		r.Branch = "detached"
	}
	counts, err := work.run("git", "--no-optional-locks", "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if err == nil {
		fmt.Sscan(counts, &r.Ahead, &r.Behind)
	}
	return r, nil
}

func (c Client) Worktree(ctx context.Context, host string, repo Repository, action, branch string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	work := checkout{client: c, ctx: ctx, host: host, cwd: repo.Root}
	if repo.Root == "" || repo.Common == "" {
		return "", errors.New("missing repository information")
	}
	if action == "Remove worktree" {
		if !repo.Linked {
			return "", errors.New("cannot remove the main worktree")
		}
		_, err := work.run("wt", "remove", "--no-delete-branch", "--foreground", repo.Root)
		return "", err
	}
	if branch == "" || strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, " \r\n\t") {
		return "", errors.New("enter a valid branch name")
	}
	if action == "New worktree" {
		if _, err := work.run("wt", "switch", "--create", "--no-cd", branch); err != nil {
			return "", err
		}
	} else if action != "Open worktree" {
		return "", errors.New("unknown action")
	}
	out, err := work.run("wt", "list", "--minimal", "--format", "json")
	if err != nil {
		return "", err
	}
	var list struct {
		Items []struct {
			Branch   string
			Worktree struct{ Path string }
		}
	}
	if err = json.Unmarshal([]byte(out), &list); err != nil {
		return "", err
	}
	for _, item := range list.Items {
		if item.Branch == branch && item.Worktree.Path != "" {
			return item.Worktree.Path, nil
		}
	}
	return "", errors.New("no worktree found for this branch")
}
