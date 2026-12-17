package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type tree struct {
	repo, path, head, branch string
	locked                   bool
}
type row struct {
	tree
	updated         time.Time
	size            int64
	changes, status string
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
			case "locked", "prunable":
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
			if _, e := os.Lstat(filepath.Join(p, ".git")); os.IsNotExist(e) {
				return nil
			} else if e != nil {
				return e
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
	return filepath.WalkDir(r.path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(r.updated) {
			r.updated = info.ModTime()
		}
		if info.Mode().IsRegular() {
			r.size += info.Size()
		}
		if d.Name() == ".git" && p != filepath.Join(r.path, ".git") {
			r.status = "nested-repo"
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
}

func inspect(t tree, c config, limit time.Time) row {
	r := row{tree: t, changes: "unknown", status: "unreadable"}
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
	for _, name := range []string{"HEAD", "logs/HEAD", "index"} {
		info, e := os.Stat(filepath.Join(dir, name))
		if e != nil && !os.IsNotExist(e) {
			return r
		}
		if e == nil && info.ModTime().After(r.updated) {
			r.updated = info.ModTime()
		}
	}
	state, err := git(t.path, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "status", "--porcelain", "-z", "--untracked-files=normal", "--ignored", "--ignore-submodules=none")
	if err != nil {
		return r
	}
	r.changes = "clean"
	if state != "" {
		r.changes = "ignored"
		for _, line := range strings.Split(state, "\x00") {
			if line != "" && !strings.HasPrefix(line, "!! ") {
				r.changes = "dirty"
				break
			}
		}
	}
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
	case strings.Contains(t.path, "/.codex/worktrees/") || strings.Contains(t.path, "/.claude/worktrees/"):
		r.status = "managed"
	case inside(cwd, t.path):
		r.status = "current"
	case t.branch == "(detached)" || t.head == "":
		r.status = "detached"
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

func remove(r row, c config, limit time.Time) error {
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
