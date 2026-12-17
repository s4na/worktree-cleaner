package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	now := time.Date(2026, 4, 1, 17, 0, 0, 0, time.Local)
	got, e := cutoff(now, "", 1)
	want, _ := cutoff(now, "2026-03-31", 0)
	if e != nil || !got.Equal(want) || got.Hour() != 0 {
		t.Fatal(got, e)
	}
}

func TestClean(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", base)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := filepath.Join(base, "repo")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	do := func(dir string, args ...string) { t.Helper(); _, e := git(dir, args...); must(e) }
	do(base, "init", "-b", "main", repo)
	do(repo, "config", "user.name", "test")
	do(repo, "config", "user.email", "fixture")
	write := func(p, content string) { must(os.WriteFile(p, []byte(content), 0600)) }
	write(filepath.Join(repo, ".gitignore"), "ignored\n")
	do(repo, "add", ".")
	do(repo, "commit", "-m", "initial")
	do(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	do(repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	dir := filepath.Join(base, "linked trees")
	path := func(name string) string { return filepath.Join(dir, name) }
	names := []string{"old", "older", "modified", "newfile", "ignored", "locked", "unique", ".codex/worktrees/task"}
	for i, name := range names {
		do(repo, "worktree", "add", "-b", string(rune('a'+i)), path(name))
	}
	write(path("modified/.gitignore"), "changed")
	write(path("newfile/file"), "data")
	write(path("ignored/ignored"), "data")
	do(repo, "worktree", "lock", path("locked"))
	do(path("unique"), "commit", "--allow-empty", "-m", "local")
	var out bytes.Buffer
	call := func(args ...string) string {
		t.Helper()
		out.Reset()
		must(runAt(args, &out, time.Now().AddDate(0, 0, 2)))
		return out.String()
	}
	cfg := filepath.Join(base, "worktree-cleaner.yaml")
	for _, args := range [][]string{{"init"}, {"init", "--days", "2", "--include-managed"}} {
		call(args...)
		if _, err := os.Stat(cfg); !os.IsNotExist(err) {
			t.Fatalf("%v: expected no config file, got %v", args, err)
		}
	}
	call("init", "--days", "2", "--include-managed=false")
	data, err := os.ReadFile(cfg)
	must(err)
	if string(data) != "include_managed: false\n" {
		t.Fatalf("unexpected config: %s", data)
	}
	if run([]string{"init", "--days", "5"}, &out) == nil {
		t.Fatal("overwrote config")
	}
	write(cfg, "roots: [~/repo]\ndirs: ['~/linked trees']\nexclude: ['~/linked trees/older']\n")
	previewDefault := call()
	if !strings.Contains(previewDefault, "DRY RUN") || previewDefault != call("run", "--days", "2") || previewDefault != call("clean") {
		t.Fatal(previewDefault)
	}
	if run([]string{"--apply", "--dry-run"}, &out) == nil || run([]string{"list", "--apply"}, &out) == nil {
		t.Fatal("unsafe apply accepted")
	}
	listing := call("list")
	for _, s := range []string{"dirty", "ignored", "managed", "locked", "recent", "7 shown"} {
		if !strings.Contains(listing, s) {
			t.Fatal(listing)
		}
	}
	if !strings.Contains(call("clean", "--days", "3"), "0 shown") {
		t.Fatal(out.String())
	}
	// Simulate two days passing without editing Git metadata.
	future := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	preview := call("--include-managed=false", "--before", future)
	if !strings.Contains(preview, "1 eligible, 0 removed") || !strings.Contains(preview, "unmerged") {
		t.Fatal(preview)
	}
	for _, extra := range [][]string{{"--dry-run"}, {"--dir", path("old")}, {"--exclude", path("old"), "--apply"}} {
		call(append([]string{"clean", "--include-managed=false", "--before", future}, extra...)...)
		_, e := os.Stat(path("old"))
		must(e)
	}
	if !strings.Contains(call("--apply", "--include-managed=false", "--before", future), "1 removed") {
		t.Fatal(out.String())
	}
	if _, e := os.Stat(path("old")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	for _, n := range names[1:] {
		_, e := os.Stat(path(n))
		must(e)
	}
	do(repo, "show-ref", "--verify", "refs/heads/a")
	write(cfg, "exclud: [~/repo]")
	if run([]string{"clean", "--apply"}, &out) == nil {
		t.Fatal("unknown key accepted")
	}
}

func TestHomeDiscoveryAndReview(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Chdir(home)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do := func(p string, args ...string) string {
		t.Helper()
		result, e := git(p, args...)
		must(e)
		return result
	}
	// A dotfiles repository at home must not hide nested workspace roots.
	do(home, "init", "-b", "main")
	repo := filepath.Join(home, "ghq", "sample")
	do(home, "init", "-b", "main", repo)
	do(repo, "config", "user.name", "test")
	do(repo, "config", "user.email", "fixture")
	must(os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("node_modules/\n.env\n"), 0600))
	do(repo, "add", ".")
	do(repo, "commit", "-m", "base")
	do(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	do(repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	for name, folder := range map[string]string{"large": "projects", "stale": ".worktrees", "tool": ".codex/worktrees", "second": ".claude/worktrees"} {
		dir := filepath.Join(home, folder, name)
		do(repo, "worktree", "add", "-b", name, dir)
		switch name {
		case "stale":
			must(os.RemoveAll(dir))
		case "large":
			must(os.Mkdir(filepath.Join(dir, "node_modules"), 0700))
			must(os.WriteFile(filepath.Join(dir, "node_modules", "dep"), make([]byte, 4096), 0600))
		case "second":
			do(dir, "switch", "--detach")
		case "tool":
			stamp := time.Now().AddDate(0, 0, 90)
			log := filepath.Join(do(dir, "rev-parse", "--absolute-git-dir"), "logs/HEAD")
			must(os.Chtimes(log, stamp, stamp))
		}
	}
	var out bytes.Buffer
	cfg := filepath.Join(home, "worktree-cleaner.yaml")
	must(os.WriteFile(cfg, []byte("include_managed: false\n"), 0600))
	now := time.Now().AddDate(0, 0, 3)
	must(runAt([]string{"list", "--sort", "size", "--long"}, &out, now))
	text := out.String()
	for _, label := range []string{"Worktrees: 3", "1 prunable", "managed-review", "generated", "review in Codex/Claude: 2", "4 shown, 0 eligible"} {
		if !strings.Contains(text, label) {
			t.Fatalf("missing %s in %s", label, text)
		}
	}
	if !strings.Contains(text, "/projects/large") || !strings.Contains(text, "/tool") || strings.Index(text, "/projects/large") > strings.Index(text, "/tool") {
		t.Fatal(text)
	}
	out.Reset()
	must(runAt([]string{"--apply"}, &out, now))
	for _, p := range []string{"projects/large", ".codex/worktrees/tool", ".claude/worktrees/second"} {
		_, e := os.Stat(p)
		must(e)
	}
	if !strings.Contains(do(repo, "worktree", "list", "--porcelain"), "prunable") {
		t.Fatal("removed stale metadata")
	}
	out.Reset()
	must(runAt([]string{"list", "--exclude", filepath.Join(home, ".codex"), "--root", repo}, &out, now))
	if strings.Contains(out.String(), "Codex     1") || !strings.Contains(out.String(), "3 shown") {
		t.Fatal(out.String())
	}
	// Use a real local remote. A stale tracking ref must not authorize removal.
	remote := filepath.Join(home, "remote")
	do(home, "init", "-b", "main", remote)
	do(remote, "config", "user.name", "test")
	do(remote, "config", "user.email", "fixture")
	do(remote, "commit", "--allow-empty", "-m", "unrelated history")
	do(repo, "remote", "add", "origin", remote)
	out.Reset()
	if err := runAt([]string{"--apply", "--include-managed"}, &out, now); err == nil || !strings.Contains(err.Error(), "cannot confirm merge") {
		t.Fatalf("expected stale origin rejection, got %v: %s", err, out.String())
	}
	must(os.Remove(cfg))
	do(repo, "remote", "set-url", "origin", repo)
	for _, test := range []struct {
		args []string
		now  time.Time
	}{
		{[]string{"--apply", "--include-managed=false"}, now},
		{[]string{"--apply"}, time.Now().AddDate(0, 0, 2)},
		{[]string{"--dry-run"}, now},
	} {
		out.Reset()
		must(runAt(test.args, &out, test.now))
		for _, path := range []string{".codex/worktrees/tool", ".claude/worktrees/second"} {
			_, err = os.Stat(filepath.Join(home, path))
			must(err)
		}
	}
	if !strings.Contains(out.String(), "2 eligible, 0 removed") {
		t.Fatal(out.String())
	}
	out.Reset()
	must(runAt([]string{"--apply"}, &out, now))
	if !strings.Contains(out.String(), "2 removed") {
		t.Fatal(out.String())
	}
	for _, path := range []string{".codex/worktrees/tool", ".claude/worktrees/second"} {
		if _, err = os.Stat(filepath.Join(home, path)); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	do(repo, "show-ref", "--verify", "refs/heads/tool")
	_, err = os.Stat(filepath.Join(home, "projects/large"))
	must(err)
}

func TestIgnoredClassification(t *testing.T) {
	for state, want := range map[string]string{
		"!! node_modules/\x00!! log/test.log\x00": "generated",
		"!! node_modules/\x00!! .env\x00":         "ignored",
		"!! .env\x00!! log/test.log\x00":          "ignored",
		"!! tmp/cache/\x00?? changes\x00":         "dirty",
		"!! notes.log\x00":                        "ignored",
	} {
		if got := changes(state); got != want {
			t.Errorf("%q: got %s want %s", state, got, want)
		}
	}
}
