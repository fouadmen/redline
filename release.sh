#!/bin/sh
# Builds the downloads for a release from the last commit, on macOS or Linux.
#   ./release.sh v0.1.0             test, build and check them in dist/
#   ./release.sh v0.1.0 --publish   then release them and update the Homebrew formula
set -eu
cd "$(dirname "$0")"

fail() { echo "release: $*" >&2; exit 1; }

version="${1:-}"
echo "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "usage: ./release.sh v1.2.3 [--publish]"
case "${2:-}" in "" | --publish) ;; *) fail "usage: ./release.sh v1.2.3 [--publish]" ;; esac

commit=$(git rev-parse HEAD)
if [ "${2:-}" = --publish ]; then
  [ "$(git branch --show-current)" = master ] || fail "switch to master first"
  git diff --quiet HEAD || fail "commit your changes first"
  git fetch --quiet origin master --tags
  git merge-base --is-ancestor origin/master HEAD || fail "pull from origin first"
  if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then fail "$version is already released"; fi
fi

# Build a clean copy of the commit, so files that aren't committed can't get in.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/src"
git archive "$commit" | tar -x -C "$tmp/src"
dist="$PWD/dist"
rm -rf "$dist"
mkdir "$dist"

cd "$tmp/src"
go vet ./... & vet=$!
go test ./...
wait "$vet"

# The licenses of Go and the libraries ask to travel with the program.
root=$(go env GOROOT)
license="$root/LICENSE"
[ -f "$license" ] || license="$root/../LICENSE" # where Homebrew puts it
[ -f "$license" ] || fail "can't find Go's license in $root"
{
  echo "Redline includes the Go standard library and these Go modules."
  printf '\n== Go\n\n'
  cat "$license"
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' . | sort -u |
    while read -r module number dir; do
      printf '\n== %s %s\n\n' "$module" "$number"
      cat "$dir"/LICENSE*
    done
} > "$tmp/THIRD-PARTY-LICENSES.txt"

export COPYFILE_DISABLE=1 # keep macOS file attributes out of the archives
for target in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64; do
  out="$tmp/$target"
  mkdir "$out"
  CGO_ENABLED=0 GOOS=${target%-*} GOARCH=${target#*-} \
    go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/redline" .
  cp rex/redline.lua "$tmp/THIRD-PARTY-LICENSES.txt" "$out/"
  tar --numeric-owner --no-xattrs -C "$out" -czf "$dist/redline-$target.tar.gz" \
    redline redline.lua THIRD-PARTY-LICENSES.txt
done

cd "$dist"
if command -v sha256sum >/dev/null; then sha256sum ./*.tar.gz; else shasum -a 256 ./*.tar.gz; fi |
  sed 's| \./| |' > checksums.txt
sum() { awk -v f="redline-$1.tar.gz" '$2 == f { print $1 }' checksums.txt; }
from="https://github.com/fouadmen/redline/releases/download/$version"
cat > redline.rb <<RUBY
# release.sh writes this file.
class Redline < Formula
  desc "Read and review Markdown in the terminal"
  homepage "https://github.com/fouadmen/redline"
  version "${version#v}"

  on_macos do
    on_arm do
      url "$from/redline-darwin-arm64.tar.gz"
      sha256 "$(sum darwin-arm64)"
    end
    on_intel do
      url "$from/redline-darwin-amd64.tar.gz"
      sha256 "$(sum darwin-amd64)"
    end
  end

  on_linux do
    on_arm do
      url "$from/redline-linux-arm64.tar.gz"
      sha256 "$(sum linux-arm64)"
    end
    on_intel do
      url "$from/redline-linux-amd64.tar.gz"
      sha256 "$(sum linux-amd64)"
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
RUBY

# Install the download for this machine the way a user would.
mkdir "$tmp/home"
HOME="$tmp/home" PATH=/usr/bin:/bin REDLINE_DOWNLOAD="file://$dist" sh < "$tmp/src/install.sh"
got=$("$tmp/home/.local/bin/redline" --version)
[ "$got" = "redline $version" ] || fail "the program says it is \"$got\""
ls -l "$dist"

if [ "${2:-}" != --publish ]; then
  echo "Built $version from $(git rev-parse --short "$commit"). Nothing was published."
  exit 0
fi

cd ..
git push origin "$commit:refs/heads/master"
gh release create "$version" dist/*.tar.gz dist/checksums.txt --target "$commit" --title "$version" --generate-notes
mkdir -p Formula
cp dist/redline.rb Formula/redline.rb
git add Formula/redline.rb
git commit -m "Point the Homebrew formula at $version" -- Formula/redline.rb
git push origin master
git fetch --quiet origin --tags
echo "Released $version."
