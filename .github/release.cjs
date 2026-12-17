const { createHash } = require('node:crypto')

module.exports = async ({ github, context }) => {
  const repo = context.repo
  const api = github.rest.repos
  const tags = await github.paginate(api.listTags, { ...repo, per_page: 100 })
  const versions = tags.filter(t => /^v\d+\.\d+\.\d+$/.test(t.name))
    .sort((a, b) => b.name.localeCompare(a.name, 'en', { numeric: true }))
  const prior = versions.find(t => t.commit.sha === context.sha)
  if (prior && prior !== versions[0]) return // Never roll back a newer release on rerun.
  const parts = (versions[0]?.name ?? 'v0.0.0').split('.')
  parts[2] = String(Number(parts[2]) + 1)
  const tag = prior?.name ?? parts.join('.')
  const homepage = 'https://github.com/' + repo.owner + '/' + repo.repo
  const url = homepage + '/archive/' + context.sha + '.tar.gz'
  const archive = await fetch(url)
  if (!archive.ok) throw Error('Source archive HTTP ' + archive.status)
  const digest = createHash('sha256').update(Buffer.from(await archive.arrayBuffer())).digest('hex')
  const path = 'Formula/worktree-cleaner.rb'
  const content = `class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "${homepage}"
  url "${url}"
  version "${tag.slice(1)}"
  sha256 "${digest}"
  license "MIT"

  depends_on "go" => :build
  depends_on "git"

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=v#{version}")
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
`
  const optional = promise => promise.catch(err => {
    if (err.status !== 404) throw err
    return null
  })
  if (!await optional(api.getReleaseByTag({ ...repo, tag }))) {
    await api.createRelease({ ...repo, tag_name: tag, target_commitish: context.sha,
      name: tag, generate_release_notes: true })
  }
  const branch = context.payload.repository.default_branch
  const current = await optional(api.getContent({ ...repo, path, ref: branch }))
  if (current && Buffer.from(current.data.content, 'base64').toString() === content) return
  // GITHUB_TOKEN commits do not trigger another push workflow.
  await api.createOrUpdateFileContents({ ...repo, path, branch, sha: current?.data.sha,
    content: Buffer.from(content).toString('base64'), message: 'Update Homebrew formula for ' + tag })
}
