package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

// At a workspace root, include checkouts stored outside the main repository tree.
// Invocations inside an individual project keep their local scope.
func defaultRoots(home string, dirs paths) (paths, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	roots := paths{}
	candidates := paths{"ghq", "projects", ".worktrees", ".codex/worktrees", ".claude/worktrees"}
	for _, name := range candidates {
		p := filepath.Join(home, name)
		if info, e := os.Stat(p); e == nil && info.IsDir() {
			roots = append(roots, p)
		}
	}
	if cwd != home && !slices.Contains(roots, cwd) {
		roots = paths{cwd}
	}
	return append(roots, dirs...), nil
}

// Results and progress have a single writer. No checkout is removed while
// workers are still walking repositories.
func scan(trees []tree, c config, limit time.Time, progress io.Writer) []row {
	jobs := make(chan tree)
	results := make(chan row)
	var workers sync.WaitGroup
	for range min(6, runtime.GOMAXPROCS(0), len(trees)) {
		workers.Go(func() {
			for t := range jobs {
				results <- inspect(t, c, limit)
			}
		})
	}
	go func() {
		for _, t := range trees {
			jobs <- t
		}
		close(jobs)
		workers.Wait()
		close(results)
	}()
	rows := make([]row, 0, len(trees))
	last := time.Now()
	fmt.Fprintf(progress, "Inspecting %d registrations...", len(trees))
	for r := range results {
		rows = append(rows, r)
		if time.Since(last) >= time.Second {
			fmt.Fprintf(progress, "\rInspecting %d/%d registrations...", len(rows), len(trees))
			last = time.Now()
		}
	}
	fmt.Fprintf(progress, "\rInspected %d/%d registrations.     \n", len(rows), len(trees))
	return rows
}
