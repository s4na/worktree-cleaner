package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type tree struct {
	repo, path, head, branch string
	locked, prunable         bool
}
type row struct {
	tree
	updated, filesAt, gitAt time.Time
	size                    int64
	changes, status         string
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s in %q: %w", args[0], dir, err)
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

func registered(repo string) ([]tree, error) {
	raw, err := git(repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var result []tree
	for i, record := range strings.Split(raw, "\x00\x00") {
		if i == 0 || record == "" {
			continue
		} // The first entry is the main checkout or bare repository.
		t := tree{repo: repo, branch: "(detached)"}
		for _, item := range strings.Split(record, "\x00") {
			key, value, _ := strings.Cut(item, " ")
			switch key {
			case "worktree":
				t.path = value
			case "HEAD":
				t.head = value
			case "branch":
				t.branch = strings.TrimPrefix(value, "refs/heads/")
			case "prunable":
				t.prunable = true
			case "locked":
				t.locked = true
			}
		}
		if filepath.IsAbs(t.path) {
			result = append(result, t)
		}
	}
	return result, nil
}

func discover(c config) ([]tree, error) {
	seen := map[string]bool{}
	var result []tree
	for _, root := range c.Roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				if p == root {
					return fmt.Errorf("%q is not a directory", p)
				}
				return nil
			}
			if c.Exclude.contains(p) || d.Name() == ".git" {
				return filepath.SkipDir
			}
			meta := filepath.Join(p, ".git")
			info, e := os.Lstat(meta)
			if os.IsNotExist(e) {
				return nil
			} else if e != nil {
				return e
			}
			// A standard checkout with no linked worktree metadata needs no Git process.
			if info.IsDir() {
				if _, err := os.Stat(filepath.Join(meta, "worktrees")); os.IsNotExist(err) {
					return filepath.SkipDir
				}
			}
			common, e := git(p, "rev-parse", "--path-format=absolute", "--git-common-dir")
			if e != nil {
				return e
			}
			if seen[common] {
				return filepath.SkipDir
			}
			seen[common] = true
			entries, e := registered(common)
			if e != nil {
				return e
			}
			for _, t := range entries {
				if !c.Exclude.contains(t.path) && (len(c.Dirs) == 0 || c.Dirs.contains(t.path)) {
					result = append(result, t)
				}
			}
			return filepath.SkipDir
		})
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (r *row) measure() error {
	metadata := filepath.Join(r.path, ".git")
	return filepath.WalkDir(r.path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if p == metadata {
			return nil
		}
		if info.ModTime().After(r.filesAt) {
			r.filesAt = info.ModTime()
		}
		// Count allocated blocks, including small files rounded up by the filesystem.
		if stat, ok := info.Sys().(*syscall.Stat_t); ok {
			r.size += stat.Blocks * 512
		} else if info.Mode().IsRegular() {
			r.size += info.Size()
		}
		if d.Name() == ".git" {
			r.status = "nested-repo"
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
}

// Read the recorded checkout event time. Repacking or expiring reflogs
// can change the log file's mtime without any activity in the worktree.
func activity(path string) (time.Time, error) {
	entry, err := git(path, "reflog", "show", "-1", "--date=unix", "--format=%gD", "HEAD")
	if err != nil {
		return time.Time{}, err
	}
	if entry == "" {
		// With reflogs disabled, at least protect a recent checkout.
		dir, err := git(path, "rev-parse", "--absolute-git-dir")
		if err != nil {
			return time.Time{}, err
		}
		info, err := os.Stat(filepath.Join(dir, "HEAD"))
		if err != nil {
			return time.Time{}, err
		}
		return info.ModTime(), nil
	}
	stamp, ok := strings.CutPrefix(entry, "HEAD@{")
	if !ok || !strings.HasSuffix(stamp, "}") {
		return time.Time{}, errors.New("unexpected HEAD reflog date")
	}
	sec, err := strconv.ParseInt(strings.TrimSuffix(stamp, "}"), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}

func (t tree) owner() string {
	switch {
	case strings.Contains(t.path, "/.codex/worktrees/"):
		return "Codex"
	case strings.Contains(t.path, "/.claude/worktrees/"):
		return "Claude"
	default:
		return "Manual"
	}
}

// This is a display hint, never permission to delete ignored data.
func changes(state string) string {
	result := "clean"
	for _, line := range strings.Split(state, "\x00") {
		if line == "" {
			continue
		}
		path, ignored := strings.CutPrefix(line, "!! ")
		if !ignored {
			return "dirty"
		}
		if result == "ignored" {
			continue
		}
		switch {
		case path == "node_modules/", strings.HasSuffix(path, "/node_modules/"),
			path == "log/test.log", strings.HasSuffix(path, "_test.log") && strings.HasPrefix(path, "log/"),
			strings.HasSuffix(path, ".tsbuildinfo"), path == "tmp/cache/":
			result = "generated"
		default:
			result = "ignored"
		}
	}
	return result
}

func inspect(t tree, c config, limit time.Time) row {
	r := row{tree: t, changes: "unknown", status: "unreadable"}
	if t.prunable {
		if _, err := os.Lstat(t.path); os.IsNotExist(err) {
			r.status = "prunable"
		}
		return r
	}
	real, err := filepath.EvalSymlinks(t.path)
	if err != nil || real != t.path {
		return r
	}
	common, err := git(t.path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common != t.repo {
		return r
	}
	top, err := git(t.path, "rev-parse", "--show-toplevel")
	if err != nil || top != t.path {
		return r
	}
	dir, err := git(t.path, "rev-parse", "--absolute-git-dir")
	if err != nil || r.measure() != nil {
		r.updated = time.Time{}
		return r
	}
	r.gitAt, err = activity(t.path)
	if err != nil {
		return r
	}
	r.updated = r.filesAt
	if r.gitAt.After(r.updated) {
		r.updated = r.gitAt
	}
	state, err := git(t.path, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "status", "--porcelain", "-z", "--untracked-files=normal", "--ignored", "--ignore-submodules=none")
	if err != nil {
		return r
	}
	r.changes = changes(state)
	cwd, err := os.Getwd()
	if err != nil {
		return r
	}
	switch {
	case r.status == "nested-repo":
		return r
	case t.locked:
		r.status = "locked"
	case c.protects(t.path):
		r.status = "excluded"
	case inside(cwd, t.path):
		r.status = "current"
	case t.owner() != "Manual":
		r.status = "managed"
		if r.updated.Before(limit) && (r.changes == "clean" || r.changes == "generated") {
			r.status = "managed-review"
			if c.IncludeManaged && r.changes == "clean" && t.head != "" && r.updated.Before(c.managedLimit) {
				r.status = mergeStatus(t, dir)
			}
		}
	case t.branch == "(detached)" || t.head == "":
		r.status = "detached"
	case r.changes == "generated" && r.updated.Before(limit):
		r.status = "review"
	case state != "":
		r.status = "protected"
	case !r.updated.Before(limit):
		r.status = "recent"
	default:
		r.status = mergeStatus(t, dir)
	}
	return r
}

func mergeStatus(t tree, dir string) string {
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "BISECT_START", "sequencer", "index.lock", "locked"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return "busy"
		}
	}
	files, err := git(t.path, "ls-files", "-v", "-z")
	if err != nil {
		return "unreadable"
	}
	for _, f := range strings.Split(files, "\x00") {
		if f != "" && !strings.HasPrefix(f, "H ") {
			return "special-index"
		}
	}
	ref, err := git(t.path, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil || !strings.HasPrefix(ref, "refs/remotes/origin/") {
		return "no-origin-HEAD"
	}
	if ref == "refs/remotes/origin/"+t.branch {
		return "default-branch"
	}
	if _, err = git(t.path, "merge-base", "--is-ancestor", t.head, ref); err != nil {
		return "unmerged"
	}
	return "eligible"
}

// A stale tracking ref alone must never authorize deleting a managed checkout.
// Query only HEAD, leaving local refs, branches and the working tree untouched.
func verifyManaged(t tree) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", t.path, "ls-remote", "--symref", "origin", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	b, err := cmd.Output()
	if err != nil {
		return errors.New("cannot read origin HEAD")
	}
	var ref, tip string
	for _, line := range strings.Split(string(b), "\n") {
		value, key, _ := strings.Cut(line, "\t")
		if key != "HEAD" {
			continue
		}
		if name, ok := strings.CutPrefix(value, "ref: refs/heads/"); ok {
			ref = name
		} else {
			tip = value
		}
	}
	if ref == "" || ref == t.branch || tip == "" || strings.HasPrefix(tip, "-") {
		return errors.New("cannot confirm remote default branch")
	}
	if _, err := git(t.path, "--no-replace-objects", "merge-base", "--is-ancestor", t.head, tip); err != nil {
		return errors.New("cannot confirm merge at origin HEAD; fetch and retry")
	}
	return nil
}

func remove(r row, c config, limit time.Time) error {
	if r.owner() != "Manual" {
		if !c.IncludeManaged {
			return errors.New("managed cleanup disabled")
		}
		if err := verifyManaged(r.tree); err != nil {
			return fmt.Errorf("keeping %q: %w", r.path, err)
		}
	}
	entries, err := registered(r.repo)
	if err != nil {
		return err
	}
	for _, t := range entries {
		if t == r.tree && inspect(t, c, limit).status == "eligible" {
			_, err = git(r.repo, "worktree", "remove", "--", t.path)
			return err
		}
	}
	return errors.New("worktree changed during scan: " + r.path)
}
