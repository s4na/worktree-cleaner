const { createHash } = require('node:crypto')
const { execFileSync } = require('node:child_process')
const { readFileSync, mkdtempSync } = require('node:fs')
const { tmpdir } = require('node:os')
const { join } = require('node:path')

module.exports = async ({ github, context }) => {
  const repo = context.repo
  const api = github.rest.repos
  const tags = await github.paginate(api.listTags, { ...repo, per_page: 100 })
  const releases = await github.paginate(api.listReleases, { ...repo, per_page: 100 })
  // Reserve a failed draft's patch number without blocking subsequent pushes.
  const drafts = releases.filter(r => r.draft && !tags.some(t => t.name === r.tag_name))
    .map(r => ({ name: r.tag_name, commit: { sha: r.target_commitish } }))
  const versions = [...tags, ...drafts].filter(t => /^v\d+\.\d+\.\d+$/.test(t.name))
    .sort((a, b) => b.name.localeCompare(a.name, 'en', { numeric: true }))
  const prior = versions.find(t => t.commit.sha === context.sha)
  if (prior && prior !== versions[0]) return // Never roll back a newer release on rerun.
  const parts = (versions[0]?.name ?? 'v0.0.0').split('.')
  parts[2] = String(Number(parts[2]) + 1)
  const tag = prior?.name ?? parts.join('.')
  const homepage = 'https://github.com/' + repo.owner + '/' + repo.repo
  const optional = promise => promise.catch(err => {
    if (err.status !== 404) throw err
    return null
  })
  let release = releases.find(r => r.tag_name === tag)
  if (release && release.target_commitish !== context.sha) throw Error('Conflicting release')
  if (!release) {
    const result = await api.createRelease({ ...repo, tag_name: tag, target_commitish: context.sha,
      name: tag, draft: true, generate_release_notes: true })
    release = result.data
  }

  const dir = mkdtempSync(join(tmpdir(), 'release-'))
  const hashes = {}
  for (const os of ['darwin', 'linux']) {
    for (const arch of ['arm64', 'amd64']) {
      const key = os + '-' + arch
      const name = 'worktree-cleaner-' + key + '.tar.gz'
      const asset = release.assets.find(a => a.name === name)
      if (asset) {
        if (!/^sha256:[a-f0-9]{64}$/.test(asset.digest)) throw Error('Missing checksum for ' + name)
        hashes[key] = asset.digest.slice(7)
        continue
      }
      console.log('Building', key)
      const env = { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: '0' }
      execFileSync('go', ['build', '-trimpath', '-ldflags', '-s -w -X main.version=' + tag,
        '-o', join(dir, 'worktree-cleaner'), '.'], { env, stdio: 'inherit' })
      execFileSync('tar', ['-czf', name, 'worktree-cleaner'], { cwd: dir })
      const data = readFileSync(join(dir, name))
      hashes[key] = createHash('sha256').update(data).digest('hex')
      await api.uploadReleaseAsset({ ...repo, release_id: release.id, name, data })
    }
  }
  if (release.draft) await api.updateRelease({ ...repo, release_id: release.id, draft: false })

  const path = 'Formula/worktree-cleaner.rb'
  const content = `class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "${homepage}"
  version "${tag.slice(1)}"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "${homepage}/releases/download/${tag}/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "${hashes['darwin-arm64']}"
    else
      url "${homepage}/releases/download/${tag}/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "${hashes['darwin-amd64']}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "${homepage}/releases/download/${tag}/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "${hashes['linux-arm64']}"
    else
      url "${homepage}/releases/download/${tag}/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "${hashes['linux-amd64']}"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
`
  const branch = context.payload.repository.default_branch
  const current = await optional(api.getContent({ ...repo, path, ref: branch }))
  if (current && Buffer.from(current.data.content, 'base64').toString() === content) return
  // GITHUB_TOKEN commits do not trigger another push workflow.
  await api.createOrUpdateFileContents({ ...repo, path, branch, sha: current?.data.sha,
    content: Buffer.from(content).toString('base64'), message: 'Update Homebrew formula for ' + tag })
}
