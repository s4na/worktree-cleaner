# worktree-cleaner

Find linked Git worktrees across repositories, see when they changed and how much
space they use, then preview a date-based cleanup. The CLI keeps branches intact.

## Install

Use Git 2.35+ on macOS or Linux. Homebrew installs a prebuilt binary for arm64 or amd64.

```sh
brew tap s4na/worktree-cleaner https://github.com/s4na/worktree-cleaner.git
# On Homebrew versions that require tap trust, review the formula first.
brew trust --formula s4na/worktree-cleaner/worktree-cleaner
brew install s4na/worktree-cleaner/worktree-cleaner
worktree-cleaner --version
```

Alternatively, run `go install github.com/s4na/worktree-cleaner@latest` with Go 1.26+
and use Git 2.35+ on macOS or Linux.

## Inspect and clean

```sh
worktree-cleaner                  # Preview older worktrees in the configured scope
worktree-cleaner list --sort size # Largest checkouts first, regardless of age
worktree-cleaner --long           # All matching rows, full paths and timestamps
worktree-cleaner list --root ~/ghq --root ~/projects
worktree-cleaner --root ~/ghq --days 21 --dry-run
worktree-cleaner --root ~/ghq --dir ~/ghq/.worktrees --exclude ~/ghq/.worktrees/keep --before 2026-01-01
# After reviewing the preview, repeat with --apply to remove eligible checkouts.
worktree-cleaner --root ~/ghq --dir ~/ghq/.worktrees --exclude ~/ghq/.worktrees/keep --before 2026-01-01 --apply
```

- `--root` finds repositories by walking directories until a checkout is found.
  Each repository's Git registry also identifies linked worktrees outside the search root.
  Use trusted roots. Nested repositories need a separate root.
- `--dir` restricts the actual worktree paths. Use the full worktree path to select one.
  `--exclude` skips a subtree and protects a worktree containing that subtree.
  All three flags accept repeated paths. Paths are literal, relative to the current directory
  or absolute, with a leading `~/` supported.
- With no subcommand, `worktree-cleaner` runs a preview. Explicit `run` and
  `clean` behave identically. The cutoff is local midnight on the specified
  date or N calendar days ago (default 2). Only older worktrees qualify.
- `--apply` rechecks eligibility and runs `git worktree remove` without force.
  Only run cleanup while the selected worktrees are idle. Close editors and stop
  checkout-specific services first. The CLI cannot see unsaved editor buffers.

### Reading the results

The overview counts inspected worktrees by owner, estimates disk use and shows
the five largest checkouts across all dates. Sizes use allocated filesystem blocks,
including ignored files. Hard links and shared blocks can make the sum larger
than the space you would actually recover. The main checkout is omitted.

The preview lists eligible and review rows. Use `--long` to include protected
and unknown rows with exact paths, branches and timestamps. Use `list` to
include all dates. Sorting defaults to oldest first. `--sort size` orders by
decreasing size. Up to six worktrees are inspected concurrently. Progress
goes to standard error unless you pass `--quiet`.

- **GIT** is the time of the last recorded HEAD reflog event, falling back
  to HEAD's modification time if the reflog is empty. Rewriting the reflog
  file or refreshing the index alone does not count as activity.
- **FILES** is the newest modification time of files and directories in
  the checkout, including ignored data. The later of GIT and FILES sets the age.

| Status | Meaning |
| --- | --- |
| `eligible` | The only state that allows removal with `--apply`. |
| `protected` | Staged, unstaged or untracked changes (`dirty`), or other ignored files (`ignored`). |
| `review` | Only recognized ignored output such as node_modules, test logs, TypeScript build metadata or tmp/cache was found. Verify the files and branch before cleanup. |
| `managed-review` | Old Codex or Claude checkout with clean or generated-only contents. Check work status and local commits in the owning tool. |
| `managed` | Other worktrees under .codex/worktrees or .claude/worktrees. |
| `prunable` | Git marks a missing checkout as stale. Its registration is left intact. |
| `unreadable` | Inspection failed. No cleanup is attempted. |

Review rows are suggestions for manual inspection. They do not establish that
work was merged or that ignored files can be discarded. The CLI always protects
ignored data and locked, nested, current or default-branch checkouts. Detached manual checkouts stay protected.

### Opting in to managed cleanup

Codex and Claude checkouts are protected by default. Use `--include-managed` for
one run or set `include_managed: true` in your config. Preview first, then repeat
with `--apply`. Use `--include-managed=false` to override the config for one run.

Managed checkouts, including detached ones, must be inactive for at least seven
calendar days, even with a shorter requested cutoff. Only clean checkouts without
ignored files qualify. The preview checks local ancestry. Before removal the CLI
also queries the current default branch with `git ls-remote --symref origin HEAD`
and verifies that it contains the exact checkout commit. If the remote is
unavailable or its tip is missing locally, the checkout stays in place. Fetch
in the repository and retry. The CLI leaves branches and chats intact and does
not run project-specific shutdown scripts. Stop services before using `--apply`.

The branch tip must be an ancestor of the locally recorded `origin/HEAD`.
The CLI does not fetch. Refresh remote tracking refs before cleanup as needed.
A missing remote default branch or a squash merge without matching ancestry
can leave a completed branch protected.

## Configuration

No configuration file is needed to use the defaults. With no overrides,
`worktree-cleaner init` leaves the filesystem unchanged.

To save overrides, pass them to `init`. For example,
`worktree-cleaner init --days 5 --exclude ~/ghq/.worktrees/keep` creates
`~/worktree-cleaner.yaml` with just those settings. Use `--config PATH` to
select another file. Existing files are never overwritten.

```yaml
exclude: ["~/ghq/.worktrees/keep"]
days: 5
```

You can also set `roots`, `dirs`, and `include_managed` with `--root`, `--dir`,
and `--include-managed`. Omitted settings follow the CLI defaults.

With empty roots, running from home or any of the following workspace roots
searches all existing directories in this list, even if home is a Git repository.

- `~/ghq` and `~/projects`
- `~/.worktrees`, `~/.codex/worktrees` and `~/.claude/worktrees`

Elsewhere the default root is the current directory. Explicitly selected directories
are also searched when roots are empty. Use `--root .` to keep discovery local.
CLI roots and directories replace their respective lists. Exclusions
are cumulative. An explicit date takes precedence over configured days.
Deletion always requires a command-line flag.

## Development and releases

Run `go test ./...`, `go vet ./...`, `staticcheck ./...`, `gofmt -l .` and
`zizmor .github`. Each passing push to main, including a merged pull request,
publishes a patch release starting at v0.0.1 and updates the Homebrew formula
using the workflow token. The release job needs contents write access to main.
Use `brew update && brew upgrade worktree-cleaner` to upgrade.

MIT licensed.
