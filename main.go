// Command worktree-cleaner lists linked Git worktrees and removes stale checkouts.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"go.yaml.in/yaml/v3"
)

var version = "dev"

type paths []string

func (p *paths) String() string     { return strings.Join(*p, ",") }
func (p *paths) Set(s string) error { *p = append(*p, s); return nil }

type config struct {
	Roots   paths `yaml:"roots"`
	Dirs    paths `yaml:"dirs"`
	Exclude paths `yaml:"exclude"`
	Days    int   `yaml:"days"`
}

const defaultDays = 7

const sample = `# Repository discovery roots. Linked worktrees may live elsewhere.
roots: ["~/ghq"]
# Only select worktrees inside these directories. Empty means all.
dirs: []
exclude: ["~/ghq/.worktrees/keep"]
days: %d
`

func load(file string, required bool) (config, error) {
	var c config
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) && !required {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return c, errors.New("expected a single YAML document")
	}
	return c, nil
}

func normalize(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", errors.New("empty path")
	}
	if s == "~" || strings.HasPrefix(s, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		s = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(s, "~"), "/"))
	}
	abs, err := filepath.Abs(s)
	if err != nil {
		return "", err
	}
	// Resolve existing ancestors even for a not-yet-created exclusion.
	base := abs
	for {
		resolved, e := filepath.EvalSymlinks(base)
		if e == nil {
			return filepath.Join(resolved, strings.TrimPrefix(abs, base)), nil
		}
		if !os.IsNotExist(e) || filepath.Dir(base) == base {
			return "", e
		}
		base = filepath.Dir(base)
	}
}

func inside(path, base string) bool {
	return path == base || strings.HasPrefix(path, strings.TrimSuffix(base, "/")+"/")
}
func (ps paths) contains(path string) bool {
	for _, base := range ps {
		if inside(path, base) {
			return true
		}
	}
	return false
}
func (c config) protects(path string) bool {
	for _, x := range c.Exclude {
		if inside(x, path) || inside(path, x) {
			return true
		}
	}
	return false
}

func cutoff(now time.Time, before string, days int) (time.Time, error) {
	if before != "" {
		date, err := time.ParseInLocation(time.DateOnly, before, now.Location())
		if date.After(now) {
			return time.Time{}, errors.New("future cutoff is unsafe")
		}
		return date, err
	}
	if days < 1 || days > 365000 {
		return time.Time{}, errors.New("days must be between 1 and 365000")
	}
	y, m, d := now.Date()
	return time.Date(y, m, d-days, 0, 0, 0, 0, now.Location()), nil
}

func run(args []string, out io.Writer) error { return runAt(args, out, time.Now()) }
func runAt(args []string, out io.Writer, now time.Time) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	command := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	if command == "clean" {
		command = "run"
	}
	flags := flag.NewFlagSet("worktree-cleaner", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: worktree-cleaner [run|list|clean|init] [options]\nDefault: run (dry run). Use --apply to remove eligible worktrees. Dates use local midnight.")
		flags.PrintDefaults()
	}
	var opts config
	flags.Var(&opts.Roots, "root", "scan for repositories under this path (repeatable)")
	flags.Var(&opts.Dirs, "dir", "limit worktree paths to this directory (repeatable)")
	flags.Var(&opts.Exclude, "exclude", "protect a directory and its contents (repeatable)")
	flags.IntVar(&opts.Days, "days", 0, fmt.Sprintf("older than N calendar days (default %d)", defaultDays))
	before := flags.String("before", "", "updated before YYYY-MM-DD, exclusive")
	file := flags.String("config", filepath.Join(home, "worktree-cleaner.yaml"), "YAML settings")
	apply := flags.Bool("apply", false, "remove eligible worktrees (default command, run or clean)")
	dry := flags.Bool("dry-run", false, "preview only (default)")
	ver := flags.Bool("version", false, "print version")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *ver {
		fmt.Fprintln(out, version)
		return nil
	}
	if flags.NArg() != 0 || (*apply && (*dry || command != "run")) {
		return errors.New("unexpected arguments or conflicting mode flags")
	}
	explicit := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if explicit["days"] && explicit["before"] || explicit["before"] && *before == "" {
		return errors.New("choose --days N or --before YYYY-MM-DD")
	}
	location, err := normalize(*file)
	if err != nil {
		return err
	}
	if command == "init" {
		if *dry {
			return errors.New("init writes a config file")
		}
		f, e := os.OpenFile(location, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = fmt.Fprintf(f, sample, defaultDays)
		return errors.Join(e, f.Close())
	}
	if command != "run" && command != "list" {
		return fmt.Errorf("unknown command %q", command)
	}
	c, err := load(location, explicit["config"])
	if err != nil {
		return err
	}
	if len(opts.Roots) > 0 {
		c.Roots = opts.Roots
	}
	if len(opts.Dirs) > 0 {
		c.Dirs = opts.Dirs
	}
	c.Exclude = append(c.Exclude, opts.Exclude...)
	if len(c.Roots) == 0 {
		c.Roots = append(paths{"."}, c.Dirs...)
	}
	if c.Days == 0 {
		c.Days = defaultDays
	}
	if explicit["days"] {
		c.Days = opts.Days
	}
	limit, err := cutoff(now, *before, c.Days)
	if err != nil {
		return err
	}
	for _, group := range []paths{c.Roots, c.Dirs, c.Exclude} {
		for i, p := range group {
			group[i], err = normalize(p)
			if err != nil {
				return err
			}
		}
	}
	trees, err := discover(c)
	if err != nil {
		return err
	}
	var rows []row
	for _, tree := range trees {
		r := inspect(tree, c, limit)
		if command == "list" || r.updated.IsZero() || r.updated.Before(limit) {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].updated.Before(rows[j].updated) })
	if command == "run" {
		mode := "DRY RUN"
		if *apply {
			mode = "APPLY"
		}
		fmt.Fprintf(out, "%s · before %s (local)\n", mode, limit.Format(time.DateOnly))
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "UPDATED\tMiB\tCHANGES\tSTATUS\tBRANCH\tPATH")
	eligible, removed := 0, 0
	var failures []error
	for _, r := range rows {
		if r.status == "eligible" {
			eligible++
			if *apply {
				if e := remove(r, c, limit); e != nil {
					failures = append(failures, e)
					r.status = "failed"
				} else {
					r.status = "removed"
					removed++
				}
			}
		}
		date := "unknown"
		if !r.updated.IsZero() {
			date = r.updated.Format(time.DateTime)
		}
		fmt.Fprintf(w, "%s\t%.1f\t%s\t%s\t%s\t%q\n", date, float64(r.size)/(1<<20), r.changes, r.status, r.branch, r.path)
	}
	if err = w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(out, "%d shown, %d eligible, %d removed\n", len(rows), eligible, removed)
	return errors.Join(failures...)
}

func main() {
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE"} {
		os.Unsetenv(key)
	}
	if err := run(os.Args[1:], os.Stdout); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
