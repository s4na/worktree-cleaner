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
- `list` shows all selected worktrees, oldest first. MiB sums regular file sizes,
  including ignored files. Shared storage and filesystem compression affect reclaimable space.
  The update time is the latest modification time of files, directories, Git HEAD,
  its reflog and the index. A checkout or index refresh may advance this time.
- With no subcommand, `worktree-cleaner` runs a preview. Explicit `run` and the
  original `clean` command behave identically. The preview includes worktrees
  updated strictly before local midnight on the specified
  date or N calendar days ago (default 7). Unknown dates remain visible for inspection.
  `--apply` rechecks eligibility and runs `git worktree remove` without force.
  Only run cleanup while the selected worktrees are idle. Close editors and stop
  checkout-specific services first. The CLI cannot see unsaved editor buffers.

### Reading the results

Only rows marked `eligible` can be removed. The main checkout is omitted.
`dirty` includes staged, unstaged and untracked changes. Even `ignored` files alone
protect a checkout. Locked, detached, unreadable, nested, current and default-branch
checkouts are protected. Paths under `.codex/worktrees/` and `.claude/worktrees/`
are listed as managed and must be cleaned through their respective tools.

The branch tip must be an ancestor of the locally recorded `origin/HEAD`.
The CLI does not fetch. Refresh remote tracking refs before cleanup as needed.
A missing remote default branch or a squash merge without matching ancestry
can leave a completed branch protected.

## Configuration

`worktree-cleaner init` creates `~/worktree-cleaner.yaml` without overwriting an
existing file. Customize the paths before use, or select a file with `--config PATH`.

```yaml
roots: ["~/ghq"]
dirs: []
exclude: ["~/ghq/.worktrees/keep"]
days: 7
```

Without configured roots, the CLI searches the current directory and any selected
directories. CLI roots and directories replace their respective lists. Exclusions
are cumulative. An explicit date takes precedence over configured days.
Deletion always requires a command-line flag.

## Development and releases

Run `go test ./...`, `go vet ./...`, `staticcheck ./...`, `gofmt -l .` and
`zizmor .github`. Each passing push to main, including a merged pull request,
publishes a patch release starting at v0.0.1 and updates the Homebrew formula
using the workflow token. The release job needs contents write access to main.
Use `brew update && brew upgrade worktree-cleaner` to upgrade.

MIT licensed.
