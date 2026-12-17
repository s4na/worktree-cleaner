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
	call("init")
	if run([]string{"init"}, &out) == nil {
		t.Fatal("overwrote config")
	}
	cfg := filepath.Join(base, "worktree-cleaner.yaml")
	generated, err := load(cfg, true)
	must(err)
	if generated.Days != 7 {
		t.Fatalf("init days = %d", generated.Days)
	}
	write(cfg, "roots: [~/repo]\ndirs: ['~/linked trees']\nexclude: ['~/linked trees/older']\n")
	previewDefault := call()
	if !strings.Contains(previewDefault, "DRY RUN") || previewDefault != call("run", "--days", "7") || previewDefault != call("clean") {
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
	preview := call("--before", future)
	if !strings.Contains(preview, "1 eligible, 0 removed") || !strings.Contains(preview, "unmerged") {
		t.Fatal(preview)
	}
	for _, extra := range [][]string{{"--dry-run"}, {"--dir", path("old")}, {"--exclude", path("old"), "--apply"}} {
		call(append([]string{"clean", "--before", future}, extra...)...)
		_, e := os.Stat(path("old"))
		must(e)
	}
	if !strings.Contains(call("--apply", "--before", future), "1 removed") {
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
