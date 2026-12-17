// Command worktree-cleaner lists linked Git worktrees and removes stale checkouts.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

var version = "dev"

type paths []string

func (p *paths) String() string     { return strings.Join(*p, ",") }
func (p *paths) Set(s string) error { *p = append(*p, s); return nil }

type config struct {
	IncludeManaged *bool `yaml:"include_managed,omitempty"`
	Roots          paths `yaml:"roots,omitempty"`
	Dirs           paths `yaml:"dirs,omitempty"`
	Exclude        paths `yaml:"exclude,omitempty"`
	Days           int   `yaml:"days,omitempty"`
}

const defaultDays = 2

func (c config) includesManaged() bool {
	return c.IncludeManaged == nil || *c.IncludeManaged
}

func initConfig(file string, c config, out io.Writer) error {
	if c.Days == defaultDays {
		c.Days = 0
	}
	if c.Days == 0 && c.IncludeManaged == nil && len(c.Roots)+len(c.Dirs)+len(c.Exclude) == 0 {
		fmt.Fprintln(out, "No overrides specified. No configuration file written.")
		return nil
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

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
	includeManaged := flags.Bool("include-managed", true, "include clean Codex and Claude checkouts")
	order := flags.String("sort", "age", "sort by age (oldest first) or size (largest first)")
	long := flags.Bool("long", false, "show full paths, branches and timestamps")
	quiet := flags.Bool("quiet", false, "hide progress on stderr")
	before := flags.String("before", "", "updated before YYYY-MM-DD, exclusive")
	file := flags.String("config", filepath.Join(home, "worktree-cleaner.yaml"), "YAML settings")
	apply := flags.Bool("apply", false, "remove eligible worktrees, even on unmerged branches (branches are kept)")
	dry := flags.Bool("dry-run", false, "preview only (default)")
	ver := flags.Bool("version", false, "print version")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *ver {
		fmt.Fprintln(out, version)
		return nil
	}
	if *order != "age" && *order != "size" {
		return errors.New("--sort must be age or size")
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
		if !*includeManaged {
			opts.IncludeManaged = includeManaged
		}
		if *dry {
			return errors.New("init writes a config file")
		}
		if explicit["before"] {
			return errors.New("init cannot save --before")
		}
		if explicit["days"] {
			if _, err := cutoff(now, "", opts.Days); err != nil {
				return err
			}
		}
		return initConfig(location, opts, out)
	}
	if command != "run" && command != "list" {
		return fmt.Errorf("unknown command %q", command)
	}
	c, err := load(location, explicit["config"])
	if err != nil {
		return err
	}
	if explicit["include-managed"] {
		c.IncludeManaged = includeManaged
	}
	if len(opts.Roots) > 0 {
		c.Roots = opts.Roots
	}
	if len(opts.Dirs) > 0 {
		c.Dirs = opts.Dirs
	}
	c.Exclude = append(c.Exclude, opts.Exclude...)
	if len(c.Roots) == 0 {
		c.Roots, err = defaultRoots(home, c.Dirs)
		if err != nil {
			return err
		}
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
	progress := io.Writer(io.Discard)
	if !*quiet && out == os.Stdout {
		progress = os.Stderr
	}
	fmt.Fprintf(progress, "Discovering repositories in %d roots...\n", len(c.Roots))
	trees, err := discover(c)
	if err != nil {
		return err
	}
	rows := scan(trees, c, limit, progress)
	return report(out, rows, c, limit, command == "list", *apply, *long, *order)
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
