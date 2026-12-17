class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.4"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.4/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "c790f8ad1c9fcc792d423b95f88c07302389f7ca2d2897f2c310323bc309eb4a"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.4/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "73812956fa6fccff5c1d92d9e82a497f1c70193a8b57d5344cfa4e6960267e90"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.4/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "d2dcfd7821ebeaec490ea39c9988225aeb6fc92bb7426adbc99dcade5cdd92dd"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.4/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "9695d509bf6c8cf90824491e453486f9238bcd1f63f6998af4f0449bc1189541"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
