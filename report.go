package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

type total struct {
	count int
	size  int64
}

func (t *total) add(r row) { t.count++; t.size += r.size }

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func sortRows(rows []row, order string) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if order == "size" && a.size != b.size {
			return a.size > b.size
		}
		if a.updated.IsZero() != b.updated.IsZero() {
			return b.updated.IsZero()
		}
		if !a.updated.Equal(b.updated) {
			return a.updated.Before(b.updated)
		}
		return a.path < b.path
	})
}

func compact(value string, width int) string {
	chars := []rune(value)
	if len(chars) > width {
		half := width / 2
		value = string(chars[:half]) + "…" + string(chars[len(chars)-(width-half-1):])
	}
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}

func shortPath(t tree) string {
	name := filepath.Base(t.path)
	if t.owner() == "Codex" {
		name = filepath.Base(filepath.Dir(t.path)) + "/" + name
	}
	return compact(name, 30)
}

func table(out io.Writer, rows []row, long bool) error {
	w := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)

	layout := time.DateOnly
	fmt.Fprint(w, "SIZE\tGIT\tFILES\tOWNER\tCHANGES\tSTATUS\t")
	if long {
		layout = time.DateTime
		fmt.Fprint(w, "BRANCH\t")
	}
	if long {
		fmt.Fprintln(w, "PATH")
	} else {
		fmt.Fprintln(w, "REPO\tWORKTREE")
	}
	date := func(t time.Time) string {
		if t.IsZero() {
			return "-"
		}
		return t.Format(layout)
	}
	for _, r := range rows {
		size := human(r.size)
		if r.status == "prunable" || r.status == "unreadable" {
			size = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t", size, date(r.gitAt), date(r.filesAt), r.owner(), r.changes, r.status)
		if long {
			fmt.Fprintf(w, "%s\t%q\n", r.branch, r.path)
		} else {
			fmt.Fprintf(w, "%s\t%s\n", compact(filepath.Base(filepath.Dir(r.repo)), 14), shortPath(r.tree))
		}
	}
	return w.Flush()
}

func report(out io.Writer, rows []row, c config, limit time.Time, list, apply, long bool, order string) error {
	mode := "DRY RUN"
	if list {
		mode = "LIST"
	} else if apply {
		mode = "APPLY"
	}
	fmt.Fprintf(out, "%s · before %s (local)\n", mode, limit.Format(time.DateOnly))
	var all, eligible, review, generated total
	var missing, unreadable int
	owners := map[string]*total{"Codex": {}, "Claude": {}, "Manual": {}}
	var selected, largest []row
	counts := map[string]int{}
	for _, r := range rows {
		switch r.status {
		case "prunable":
			missing++
		case "unreadable":
			unreadable++
		default:
			all.add(r)
			owners[r.owner()].add(r)
			largest = append(largest, r)
		}
		old := !r.updated.IsZero() && r.updated.Before(limit)
		if r.status == "managed-review" {
			review.add(r)
		}
		if r.status == "review" {
			generated.add(r)
		}
		if r.status == "eligible" {
			eligible.add(r)
		}
		if list || old || r.updated.IsZero() {
			selected = append(selected, r)
			counts[r.status]++
		}
	}
	fmt.Fprintf(out, "Worktrees: %d · %s on disk · %d prunable · %d unreadable\n", all.count, human(all.size), missing, unreadable)
	for _, name := range []string{"Codex", "Claude", "Manual"} {
		t := owners[name]
		if t.count == 0 {
			continue
		}
		length := 0
		if all.size > 0 {
			length = int(24*float64(t.size)/float64(all.size) + 0.5)
		}
		fmt.Fprintf(out, "  %-6s %4d  %-24s %10s\n", name, t.count, strings.Repeat("█", length), human(t.size))
	}
	fmt.Fprintf(out, "\nEligible: %d (%s) · review in Codex/Claude: %d (%s) · review generated files: %d (%s)\n", eligible.count, human(eligible.size), review.count, human(review.size), generated.count, human(generated.size))
	sortRows(selected, order)
	if !list {
		sortRows(largest, "size")
		if len(largest) > 0 {
			fmt.Fprintln(out, "\nLargest worktrees (all dates)")
			if err := table(out, largest[:min(5, len(largest))], false); err != nil {
				return err
			}
		}
		labels := make([]string, 0, len(counts))
		for status, n := range counts {
			labels = append(labels, fmt.Sprintf("%s %d", status, n))
		}
		sort.Strings(labels)
		if len(labels) > 0 {
			fmt.Fprintln(out, "\nBefore cutoff or date unknown:")
			for len(labels) > 0 {
				n := min(4, len(labels))
				fmt.Fprintln(out, " ", strings.Join(labels[:n], " · "))
				labels = labels[n:]
			}
		}
	}
	// Always identify removal targets unambiguously, even in compact mode.
	var detail []row
	for _, r := range selected {
		if list || long || r.status == "eligible" || r.status == "review" || r.status == "managed-review" {
			detail = append(detail, r)
		}
	}
	if len(detail) > 0 {
		fmt.Fprintln(out)
		if err := table(out, detail, long || (!list && eligible.count > 0)); err != nil {
			return err
		}
	}
	if !list && len(detail) < len(selected) {
		fmt.Fprintln(out, "Use --long for all matching rows, or list --sort size for all dates.")
	}
	removed := 0
	var failures []error
	if apply {
		for _, r := range selected {
			if r.status != "eligible" {
				continue
			}
			if e := remove(r, c, limit); e != nil {
				failures = append(failures, e)
				continue
			}
			removed++
			fmt.Fprintf(out, "Removed %q\n", r.path)
		}
	}
	fmt.Fprintf(out, "%d shown, %d eligible, %d removed\n", len(detail), eligible.count, removed)
	return errors.Join(failures...)
}
