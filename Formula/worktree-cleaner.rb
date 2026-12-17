class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.5"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.5/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "2fe33750da12280c975785c30097ec662b39a8767de842a580866ddf81f5c418"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.5/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "591e4afd713020f7b5e024dee131112642571c24590f41404edaa12c77a67701"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.5/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "b5cdc3367666a9b7b0bf52eeb2eeb8372f124c6fc77cfac0a015f3f59353b81b"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.5/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "59da83fcf294f127ff49d7821fa85185e428f5304d509269a36b1e517d96843e"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
