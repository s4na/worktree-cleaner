class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.7"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.7/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "9e3b372c037378521e410cd18fd812ab147b3e747d4ce72202fab4d34a545210"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.7/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "9fb2e0fc4d9715eb7ca639766bfdec54dae938d4cc2814ba15865bfb34f547a8"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.7/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "7493138561a3ab546ea7b97cd666f2934465249b2eedae1a1ca9515602d3900f"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.7/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "4894b61d05b825b8986eca60906ec6e3ead3665ea01ceb8b719eb7d91121706e"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
