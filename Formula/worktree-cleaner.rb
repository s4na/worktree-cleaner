class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.8"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.8/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "01265cacaa6ebf3f1dd9b2d45bf652b365685bd3f55715598a0caba5300f4d03"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.8/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "b5cdfac4d97cbcd32fbb87dcd8b0182b201551d230855183c6fa84b5e52bdd9a"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.8/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "74c9c2739adf4d883592a1bdc184a0eaf8bcb798ab618860162922bc56e39447"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.8/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "f2eec08313216078c2c41c0fe3ec1c1c2668b14acb39955e0e9174efa8207439"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
