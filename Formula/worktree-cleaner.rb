class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.3"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.3/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "45229b0c70acf39d5fb76e9dd82b8a618ccd6fbf1ca533da6c6c5d4e7253e38f"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.3/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "0d1bf2181d07d1f05030cc60ea7b31890005d2a291f867f644035388e35b41ac"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.3/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "428672888da7eaa61434943268d66ab3c96b22c085b4c95725db279ced86be4c"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.3/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "c0c744a38ec66e007ff56bdef7a627f4b0e09dd3237d2d395976ea576c7d6cc9"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
