# release.sh writes this file.
class Redline < Formula
  desc "Read and review Markdown in the terminal"
  homepage "https://github.com/fouadmen/redline"
  version "0.1.0"

  on_macos do
    on_arm do
      url "https://github.com/fouadmen/redline/releases/download/v0.1.0/redline-darwin-arm64.tar.gz"
      sha256 "f8c4ddcdf8dd1f41f5ff1983f65fceca8869f2a54cb4f6357c66758e6a8691e1"
    end
    on_intel do
      url "https://github.com/fouadmen/redline/releases/download/v0.1.0/redline-darwin-amd64.tar.gz"
      sha256 "5cd8cec7d417b916882b8ff4d96f5969920f4d51b44002ad98c458718373dd3c"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/fouadmen/redline/releases/download/v0.1.0/redline-linux-arm64.tar.gz"
      sha256 "a51672548daada64d540309782e9174c2f1f9678b51020e2c9c92f184eae5ca9"
    end
    on_intel do
      url "https://github.com/fouadmen/redline/releases/download/v0.1.0/redline-linux-amd64.tar.gz"
      sha256 "912856e13e944c4bab3c349284cef8e15695ce6e7c9941d852590f4073f3ffba"
    end
  end

  def install
    bin.install "redline"
    prefix.install "THIRD-PARTY-LICENSES.txt"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/redline --version")
  end
end
