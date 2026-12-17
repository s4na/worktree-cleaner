class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.2"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.2/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "d870e1c471bbe0abd330d9c21b70817ead9eef6f06b4751e20fba50eeefac90f"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.2/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "a1bfadd64aea68237b525a3b7d0dc68e18a97978ba79a908d7b7d8d58d503310"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.2/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "5d53f308bc3f7d3b01059dcf4f2671326f54a262f98cdec07a9c9fce4307f53e"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.2/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "ea97e15211b299a3e0fe1d3c7a6f7134f72bcc47a8b5e99a3a70bfe93fa39ffb"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
