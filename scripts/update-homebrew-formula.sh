#!/usr/bin/env bash
set -euo pipefail

# Point the Homebrew tap (github.com/scottzirkel/homebrew-routa) at a
# published release, so `brew upgrade routa` picks it up.
#
# Usage: scripts/update-homebrew-formula.sh 1.17.0 [--dry-run]
#
# Reads the darwin archive's checksum from the release, writes
# Formula/routa.rb in a fresh clone of the tap, then commits and pushes it.
# --dry-run prints the formula and pushes nothing.

cd "$(dirname "$0")/.."

version="${1:?usage: $(basename "$0") <version> [--dry-run]}"
version="${version#v}"
dry_run="${2:-}"
repo="scottzirkel/routa"
tap="scottzirkel/homebrew-routa"
archive="routa_${version}_darwin_arm64.tar.gz"

sums="$(gh release download "v$version" --repo "$repo" --pattern "routa_${version}_checksums.txt" --output -)"
sha="$(awk -v f="$archive" '$2 == f { print $1 }' <<< "$sums")"
if [[ ! "$sha" =~ ^[0-9a-f]{64}$ ]]; then
	echo "release v$version lists no checksum for $archive" >&2
	exit 1
fi

formula="$(
	cat <<EOF
# Written by scripts/update-homebrew-formula.sh in $repo; edits here are
# replaced on the next release.
class Routa < Formula
  desc "Local PHP sites on .test: Caddy, DNS, PHP-FPM and services, no containers"
  homepage "https://github.com/$repo"
  url "https://github.com/$repo/releases/download/v$version/$archive"
  sha256 "$sha"

  depends_on arch: :arm64
  depends_on "caddy"
  depends_on :macos

  def install
    bin.install "routa"
  end

  def caveats
    <<~TEXT
      Set routa up (asks for your password once):
        routa install

      Then, in a project folder:
        routa link
      and open https://<folder>.test.

      Coming from Laravel Sail? Run "sail down" first: Sail's Docker holds
      port 80. Quit Herd or Valet the same way.
    TEXT
  end

  test do
    assert_match "v#{version}", shell_output("#{bin}/routa version")
  end
end
EOF
)"

if [[ "$dry_run" == "--dry-run" ]]; then
	echo "$formula"
	exit 0
fi

checkout="$(mktemp -d)"
gh repo clone "$tap" "$checkout" -- --quiet
mkdir -p "$checkout/Formula"
echo "$formula" > "$checkout/Formula/routa.rb"
cd "$checkout"
if git diff --quiet && [[ -z "$(git status --porcelain)" ]]; then
	echo "the tap already points at v$version"
	exit 0
fi
git add Formula/routa.rb
git commit --quiet -m "routa $version"
git push --quiet
echo "the tap now installs routa v$version"
