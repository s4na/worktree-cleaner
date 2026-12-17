# Contributor instructions

This is a public open-source project. GitHub handles are the only personal identifiers allowed.
Never include email addresses, real names, local account names, absolute home paths, private
repository names, tokens, or other personal or confidential data in files, examples,
test fixtures, logs, issues, pull requests, or commit messages. Use GitHub's private
noreply identity for Git metadata. Review the complete diff before publishing.

Keep cleanup opt-in. Never bypass Git's safety checks or delete branches or chats.
Managed cleanup requires explicit opt-in, at least seven days of inactivity, a clean
checkout and verified inclusion in the remote default branch. Exercise destructive
behavior only in temporary repositories.
Run gofmt, go vet ./..., go test ./..., staticcheck ./..., and zizmor before pushing.
The release workflow owns Formula/worktree-cleaner.rb.
