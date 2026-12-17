class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  version "0.0.6"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.6/worktree-cleaner-darwin-arm64.tar.gz"
      sha256 "324a13a9e3f495f40dd6a8404c04434ff262ce53b2d51090f7242eefa6118c7e"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.6/worktree-cleaner-darwin-amd64.tar.gz"
      sha256 "0df9f9056cf167fb6aa1998fe2074d3284a7514c7afd785a6bd12ade81e05a22"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.6/worktree-cleaner-linux-arm64.tar.gz"
      sha256 "3bfca709b820d2c205fc68e453ec1c74006c83297d91f08498af36dd25246011"
    else
      url "https://github.com/s4na/worktree-cleaner/releases/download/v0.0.6/worktree-cleaner-linux-amd64.tar.gz"
      sha256 "6f20cf93e2f52e60b63b575f74a1e99a571a6a1dfd40da48799ed924a22476fb"
    end
  end

  def install
    bin.install "worktree-cleaner"
  end

  test do
    assert_equal "v#{version}", shell_output("#{bin}/worktree-cleaner --version").strip
  end
end
