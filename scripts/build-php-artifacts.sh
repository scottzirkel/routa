#!/usr/bin/env bash
set -euo pipefail

# Build routa's own PHP for Linux or macOS: the CLI, PHP-FPM, and the shared
# extensions routa manages (Xdebug, pcov), all from one static-php-cli compile
# per version.
#
# On Linux, static-php-cli's glibc toolchain (in Docker) links glibc
# dynamically, so both binaries can load shared extensions. That is the
# difference from the old dl.static-php.dev gnu-bulk builds, which linked glibc
# statically and could load nothing. On macOS, static-php-cli builds natively
# with Homebrew's build tools, and the binaries link only macOS's own libraries.
#
# Usage:
#   scripts/build-php-artifacts.sh 8.5            # latest 8.5 patch, per php.net
#   scripts/build-php-artifacts.sh 8.5.13 8.6.0   # exact patches
#
# Set ROUTA_PHP_OPENSSL_VERSION (such as 4.1.1) to build with an older OpenSSL
# 4 release than the newest one.
#
# Writes to dist/, with <os> linux or darwin:
#   php-<ver>-cli-<os>-<arch>.tar.gz     php
#   php-<ver>-fpm-<os>-<arch>.tar.gz     php-fpm
#   php-<ver>-<os>-<arch>.sha256         checksums for the two archives above
#   routa_php_<ext>_<ver>_<os>_<goarch>.tar.gz   one per shared extension
#
# The Linux PHP archive names match the old gnu-bulk channel, so routa reads
# both sources with the same parser.

cd "$(dirname "$0")/.."
repo="$PWD"

if (($# == 0)); then
	echo "usage: $(basename "$0") <php-version>...   # e.g. 8.5 or 8.5.13" >&2
	exit 1
fi

case "$(uname -s)" in
	Linux) os="linux" ;;
	Darwin) os="darwin" ;;
	*)
		echo "unsupported system: $(uname -s)" >&2
		exit 1
		;;
esac

case "$(uname -m)" in
	x86_64)
		arch="x86_64"
		asset_arch="amd64"
		;;
	aarch64 | arm64)
		arch="aarch64"
		asset_arch="arm64"
		;;
	*)
		echo "unsupported architecture: $(uname -m)" >&2
		exit 1
		;;
esac

dist="${ROUTA_PHP_DIST:-$repo/dist}"
work="${RUNNER_TEMP:-/tmp}/routa-php-build-${asset_arch}"
extensions="${ROUTA_PHP_EXTENSIONS:-$(tr -d '[:space:]' < scripts/php-extensions.txt)}"
# Extensions static-php-cli can only build as shared objects. Each becomes its
# own archive, and routa downloads them beside the PHP install.
shared="${ROUTA_PHP_SHARED:-xdebug,pcov}"
spc_repo="${ROUTA_PHP_SPC_REPO:-https://github.com/crazywhalecc/static-php-cli.git}"
# Pin the toolchain: static-php-cli's main branch reorganizes without warning
# (bin/spc-gnu-docker vanished from main in July 2026), and a build that
# silently changes toolchain between runs is not reproducible.
spc_ref="${ROUTA_PHP_SPC_REF:-2.8.5}"
# static-php-cli takes Xdebug's newest GitHub release, which can be an alpha
# (3.6.0alpha1 in November 2026). Take PECL's stable release instead.
xdebug_version="${ROUTA_PHP_XDEBUG_VERSION:-}"
# static-php-cli 2.8.5 only knows OpenSSL 3, and with --prefer-pre-built it
# downloads a ready-made 3.6.2 from April 2026. Build the newest stable OpenSSL
# 4 from source instead. It needs PHP 8.4.28 or 8.5.13 or newer.
openssl_version="${ROUTA_PHP_OPENSSL_VERSION:-}"

IFS=',' read -r -a shared_exts <<< "$shared"

if [[ ",$shared," == *",xdebug,"* && -z "$xdebug_version" ]]; then
	xdebug_version="$(curl -fsSL https://pecl.php.net/rest/r/xdebug/stable.txt)"
	if [[ ! "$xdebug_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
		echo "could not read Xdebug's stable version from PECL" >&2
		exit 1
	fi
fi

# github_api reads a GitHub API path, signed in when a token is set, since
# GitHub rate-limits anonymous calls.
github_api() {
	local -a auth=()
	if [[ -n "${GITHUB_TOKEN:-}" ]]; then
		auth=(-H "Authorization: Bearer $GITHUB_TOKEN")
	fi
	curl -fsSL ${auth[@]+"${auth[@]}"} "https://api.github.com/$1"
}

if [[ -z "$openssl_version" ]]; then
	openssl_version="$(github_api 'repos/openssl/openssl/releases?per_page=50' | jq -r '
		[.[] | select((.prerelease or .draft) | not) | .tag_name
			| capture("^openssl-(?<v>4\\.[0-9]+\\.[0-9]+)$").v]
		| sort_by(split(".") | map(tonumber)) | last // empty')"
	if [[ -z "$openssl_version" ]]; then
		echo "could not find OpenSSL 4's newest release on GitHub" >&2
		exit 1
	fi
fi
if [[ ! "$openssl_version" =~ ^4\.[0-9]+\.[0-9]+$ ]]; then
	echo "OpenSSL must be a 4.x release such as 4.1.1, not '$openssl_version'" >&2
	exit 1
fi

# libevent, behind the event extension, links OpenSSL, and the ready-made copy
# static-php-cli downloads was compiled against OpenSSL 3. Build it from source
# too, from its newest stable release.
libevent_url="$(github_api repos/libevent/libevent/releases/latest |
	jq -r '[.assets[] | select(.name | test("^libevent-.*-stable\\.tar\\.gz$")) | .browser_download_url] | first // empty')"
if [[ -z "$libevent_url" ]]; then
	echo "could not find libevent's newest stable release" >&2
	exit 1
fi

# resolve_version turns "8.5" into the newest 8.5 patch php.net has released.
resolve_version() {
	local spec="$1" resolved
	if [[ "$spec" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
		echo "$spec"
		return
	fi
	if [[ ! "$spec" =~ ^[0-9]+\.[0-9]+$ ]]; then
		echo "invalid PHP version: $spec (want 8.5 or 8.5.13)" >&2
		return 1
	fi
	resolved="$(curl -fsSL "https://www.php.net/releases/index.php?json&version=${spec}" | jq -r '.version // empty')"
	if [[ ! "$resolved" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
		echo "php.net lists no release for PHP $spec" >&2
		return 1
	fi
	echo "$resolved"
}

# spc is static-php-cli's command: its glibc Docker wrapper on Linux, or its
# own macOS program, which builds natively.
spc="bin/spc-gnu-docker"
if [[ "$os" == "darwin" ]]; then
	spc="./spc"
fi

# fetch_spc puts static-php-cli at $spc_ref into $1.
fetch_spc() {
	local dir="$1"
	if [[ "$os" == "darwin" ]]; then
		mkdir -p "$dir"
		curl -fsSL "https://github.com/crazywhalecc/static-php-cli/releases/download/${spc_ref}/spc-macos-${arch}.tar.gz" |
			tar -xz -C "$dir" spc
		chmod +x "$dir/spc"
		# Install the Homebrew build tools static-php-cli needs.
		(cd "$dir" && ./spc doctor --auto-fix)
		return
	fi
	git clone --quiet --depth=1 --branch "$spc_ref" "$spc_repo" "$dir"
	chmod +x "$dir/bin/spc-gnu-docker"
}

# spc_build compiles PHP with the given shared extensions (comma separated, may
# be empty). Run from inside a static-php-cli checkout.
spc_build() {
	local shared_list="$1" wanted="$extensions"
	# A custom URL makes static-php-cli build that library from source, even
	# with --prefer-pre-built.
	local -a pins=(
		--custom-url="openssl:https://github.com/openssl/openssl/releases/download/openssl-${openssl_version}/openssl-${openssl_version}.tar.gz"
		--custom-url="libevent:${libevent_url}"
	)
	if [[ -n "$shared_list" ]]; then
		wanted="${extensions},${shared_list}"
	fi
	if [[ ",$shared_list," == *",xdebug,"* ]]; then
		pins+=(--custom-url="xdebug:https://pecl.php.net/get/xdebug-${xdebug_version}.tgz")
	fi
	# ${pins[@]+...} keeps an empty array from tripping set -u in macOS's bash 3.2.
	"$spc" download --with-php="$version" --for-extensions="$wanted" ${pins[@]+"${pins[@]}"} --prefer-pre-built --retry=2 &&
		"$spc" build "$extensions" --build-cli --build-fpm ${shared_list:+--build-shared="$shared_list"} --debug
}

# check_linkage fails when a binary could not load shared extensions or needs
# libraries a user would have to install.
check_linkage() {
	local bin="$1" extra
	if [[ "$os" == "darwin" ]]; then
		# macOS has no static libc, so every binary can load extensions. A
		# self-contained one links only libraries that ship with macOS.
		extra="$(otool -L "buildroot/bin/$bin" | tail -n +2 | awk '{print $1}' | grep -Ev '^(/usr/lib/|/System/Library/)' || true)"
		if [[ -n "$extra" ]]; then
			echo "buildroot/bin/$bin links libraries outside macOS: $extra" >&2
			return 1
		fi
		return 0
	fi
	# No ELF interpreter means libc is linked statically, and such a binary
	# refuses every shared extension. That is the exact failure these builds
	# exist to fix. (Process substitution, not a pipe: grep -q exiting early
	# would fail a pipe under pipefail.)
	if ! LC_ALL=C grep -qa "ld-linux" < <(head -c 4096 "buildroot/bin/$bin"); then
		echo "buildroot/bin/$bin is not dynamically linked; it cannot load shared extensions" >&2
		return 1
	fi
}

sha256() {
	if command -v sha256sum >/dev/null; then
		sha256sum "$@"
	else
		shasum -a 256 "$@"
	fi
}

# package_bins checks the two binaries before archiving them, so a build that
# came out wrong never reaches a release.
package_bins() {
	local bin got
	for bin in php php-fpm; do
		if [[ ! -x "buildroot/bin/$bin" ]]; then
			echo "build produced no buildroot/bin/$bin" >&2
			return 1
		fi
		check_linkage "$bin" || return 1
	done
	got="$(buildroot/bin/php -n -r 'echo PHP_VERSION;')"
	if [[ "$got" != "$version" ]]; then
		echo "built CLI reports PHP $got, expected $version" >&2
		return 1
	fi
	got="$(buildroot/bin/php-fpm -n -v)"
	if [[ "$got" != "PHP $version (fpm-fcgi)"* ]]; then
		echo "built php-fpm does not report PHP $version: ${got%%$'\n'*}" >&2
		return 1
	fi
	# PHP and curl must both use the OpenSSL we built, not a ready-made one.
	got="$(buildroot/bin/php -n -r 'echo OPENSSL_VERSION_TEXT, " / ", curl_version()["ssl_version"];')"
	if [[ "$got" != "OpenSSL $openssl_version "*" / OpenSSL/$openssl_version" ]]; then
		echo "built CLI does not use OpenSSL $openssl_version: $got" >&2
		return 1
	fi
	tar -C buildroot/bin -czf "$dist/php-${version}-cli-${os}-${arch}.tar.gz" php
	tar -C buildroot/bin -czf "$dist/php-${version}-fpm-${os}-${arch}.tar.gz" php-fpm
	(
		cd "$dist"
		sha256 "php-${version}-cli-${os}-${arch}.tar.gz" "php-${version}-fpm-${os}-${arch}.tar.gz" \
			> "php-${version}-${os}-${arch}.sha256"
	)
}

# package_ext archives one shared extension after checking the CLI loads it.
package_ext() {
	local ext="$1" so load_key="extension" modules got
	so="$PWD/buildroot/modules/${ext}.so"
	if [[ ! -f "$so" ]]; then
		echo "  warning: no ${ext}.so after building PHP $version" >&2
		return 1
	fi
	if [[ "$ext" == "xdebug" ]]; then
		load_key="zend_extension"
	fi
	if [[ "$ext" == "xdebug" ]]; then
		got="$(buildroot/bin/php -n -d "zend_extension=${so}" -r 'echo phpversion("xdebug");')"
		if [[ "$got" != "$xdebug_version" ]]; then
			echo "  warning: built Xdebug is $got, expected $xdebug_version" >&2
			return 1
		fi
	fi
	modules="$(buildroot/bin/php -n -d "${load_key}=${so}" -m)"
	if ! grep -qix "$ext" <<< "$modules"; then
		echo "  warning: the built CLI could not load ${ext}.so" >&2
		return 1
	fi
	tar -C buildroot/modules -czf "$dist/routa_php_${ext}_${version}_${os}_${asset_arch}.tar.gz" "${ext}.so"
}

mkdir -p "$dist" "$work"
# Keep macOS's tar from adding ._ resource files to the archives.
export COPYFILE_DISABLE=1

for spec in "$@"; do
	version="$(resolve_version "$spec")"
	build_dir="$work/php-$version"
	if ! rm -rf "$build_dir"; then
		echo "cannot remove $build_dir; an earlier Docker build left root-owned files there. Remove it with sudo." >&2
		exit 1
	fi
	fetch_spc "$build_dir"

	echo "building PHP $version with OpenSSL $openssl_version (shared: ${shared:-none}) for $os/$arch"
	(
		cd "$build_dir"
		if [[ -n "$shared" ]] && spc_build "$shared"; then
			package_bins
			for ext in ${shared_exts[@]+"${shared_exts[@]}"}; do
				package_ext "$ext" || true
			done
			exit 0
		fi

		# One extension with no release for a new PHP (pcov trails PHP majors)
		# must not cost us the others, or PHP itself. Build each alone and keep
		# the binaries from the first compile that works.
		[[ -n "$shared" ]] && echo "  warning: combined build failed for PHP $version; retrying one shared extension at a time" >&2
		have_bins=false
		for ext in ${shared_exts[@]+"${shared_exts[@]}"}; do
			if ! spc_build "$ext"; then
				echo "  warning: ${ext} did not build for PHP $version; skipping it" >&2
				continue
			fi
			if ! $have_bins; then
				package_bins
				have_bins=true
			fi
			package_ext "$ext" || true
		done
		if ! $have_bins; then
			spc_build ""
			package_bins
		fi
	)
done

shopt -s nullglob
echo "wrote to $dist:"
for f in "$dist"/php-*-"$os"-"$arch".* "$dist"/routa_php_*_"$os"_"$asset_arch".tar.gz; do
	echo "  ${f##*/}"
done
