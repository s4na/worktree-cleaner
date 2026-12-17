class WorktreeCleaner < Formula
  desc "Inspect and safely remove old Git worktrees"
  homepage "https://github.com/s4na/worktree-cleaner"
  url "https://github.com/s4na/worktree-cleaner/archive/bf1a8435c2677be6da1bebddc6bd8c9a58e64bb9.tar.gz"
  version "0.0.1"
  sha256 "7afc89d3b33923d01bcb99a415a9e0b36f97bf9e4b57d9f960a717bb76ce7f40"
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
