#!/usr/bin/env bash
set -euo pipefail

# Smoke-test routa on a Mac from install to uninstall: launch agents, DNS,
# HTTPS trust, *.test on ports 80 and 443 with no extra step, a static site,
# a PHP site with Xdebug, Redis, and uninstall.
#
# Meant for a throwaway CI runner, not your own Mac: it trusts a CA, writes
# /etc/resolver/test, and installs a root launch daemon.
#
# Usage: scripts/macos-smoke.sh [path-to-routa]   (default: ./routa)
# Needs: caddy and redis from Homebrew; passwordless sudo.
# SMOKE_PHP picks the PHP version to test (default 8.4); empty skips PHP.

routa="$(cd "$(dirname "${1:-./routa}")" && pwd)/$(basename "${1:-./routa}")"
php_version="${SMOKE_PHP-8.4}"
work="$(mktemp -d)"
root="$HOME/Library/Application Support/Caddy/pki/authorities/local/root.crt"

step() { printf '\n== %s\n' "$*"; }

# On failure, show what a person would look at first, then stop.
report() {
	printf '\n== failed; diagnostics\n'
	"$routa" doctor || true
	agents || true
	ls -la ~/Library/LaunchAgents 2>/dev/null | grep dev.routa || true
	sudo launchctl print system/dev.routa.forward 2>&1 | head -n 30 || true
	sudo tail -n 40 /Library/Logs/dev.routa.forward.log 2>&1 || true
	for f in ~/.local/state/routa/log/*.log; do
		printf '\n--- %s\n' "$f"
		tail -n 40 "$f" || true
	done
}
trap 'report; exit 1' ERR

# expect_page fetches a page, retrying while services come up, and checks it
# contains text. (Output is captured first: grep -q exiting early would fail
# a pipe under pipefail.)
expect_page() {
	local text="$1" page
	shift
	page="$(curl -fsS --retry 15 --retry-delay 1 --retry-all-errors --cacert "$root" "$@")"
	if ! grep -q "$text" <<< "$page"; then
		echo "expected '$text' from $*, got: $page" >&2
		return 1
	fi
}

# with_deadline runs a command and stops it after $1 seconds, returning 124.
with_deadline() {
	local secs="$1" pid i
	shift
	"$@" &
	pid=$!
	for ((i = 0; i < secs; i++)); do
		if ! kill -0 "$pid" 2>/dev/null; then
			wait "$pid"
			return
		fi
		sleep 1
	done
	echo "still running after ${secs}s: $*; waiting on:" >&2
	ps -ax -o pid,ppid,command | grep -E '[s]ecurity|[s]udo' >&2 || true
	pkill -P "$pid" 2>/dev/null || true
	kill "$pid" 2>/dev/null || true
	sudo pkill -f 'security remove-trusted-cert' 2>/dev/null || true
	return 124
}

# agents lists routa's loaded launch agents.
agents() { launchctl list | awk '$3 ~ /^dev\.routa\./ { print $3 }'; }

# relay_user prints the user routa's port relay runs as.
relay_user() { ps -axo user=,command= | awk '$2 == "/Library/PrivilegedHelperTools/dev.routa.forward" { print $1 }'; }

step "leftovers from routa v1.17.0's pf forward"
# install must clear these.
sudo mkdir -p /etc/pf.anchors
sudo touch /etc/pf.anchors/dev.routa /Library/LaunchDaemons/dev.routa.pf.plist

step "install"
"$routa" install
agents | grep -qx dev.routa.caddy
agents | grep -qx dev.routa.dns
for f in /etc/pf.anchors/dev.routa /Library/LaunchDaemons/dev.routa.pf.plist; do
	[[ ! -e "$f" ]] || { echo "install left $f from v1.17.0" >&2; false; }
done

step "port relay runs without root"
user="$(relay_user)"
[[ "$user" == "nobody" ]] || { echo "port relay runs as '$user', want nobody" >&2; false; }

step "DNS on port 1053 and through the system resolver"
answer="$(dig +short @127.0.0.1 -p 1053 smoke.test)"
[[ "$answer" == "127.0.0.1" ]] || { echo "routa DNS answered '$answer' for smoke.test" >&2; false; }
grep -q 'port 1053' /etc/resolver/test

step "CA is trusted in the System keychain"
security verify-cert -c "$root"

step "port 80 reaches Caddy before any site exists"
location="$(curl -fsS -o /dev/null -w '%{redirect_url}' -H 'Host: fresh.test' http://127.0.0.1/)"
[[ "$location" == "https://fresh.test/" ]] || { echo "http://127.0.0.1/ redirected to '$location'" >&2; false; }

step "a name with no site explains itself"
page="$(curl -sS --cacert "$root" https://nosuch.test/)"
grep -q 'routa has no site named nosuch.test' <<< "$page" || { echo "https://nosuch.test/ answered: $page" >&2; false; }

step "cutover is not needed"
out="$("$routa" cutover)"
echo "$out"
grep -q 'Nothing to do' <<< "$out"

step "static site on https://smoke.test/"
mkdir -p "$work/static"
echo "routa static ok" > "$work/static/index.html"
(cd "$work/static" && "$routa" link smoke)
# No --resolve or port: the system resolver sends *.test to routa through
# /etc/resolver/test, and the relay passes port 443 to Caddy on 8443.
expect_page "routa static ok" https://smoke.test/
# The same over IPv6 loopback, which routa's DNS also answers.
expect_page "routa static ok" --resolve 'smoke.test:443:[::1]' https://smoke.test/
# Caddy's own port still answers.
expect_page "routa static ok" --resolve smoke.test:8443:127.0.0.1 https://smoke.test:8443/
# Plain HTTP on port 80 redirects to HTTPS without a port.
location="$(curl -fsS -o /dev/null -w '%{redirect_url}' http://smoke.test/)"
[[ "$location" == "https://smoke.test/" ]] || { echo "http://smoke.test/ redirected to '$location'" >&2; false; }

step "doctor calls it set up"
"$routa" doctor > "$work/doctor.txt" || true
cat "$work/doctor.txt"
grep -q 'Set up — ' "$work/doctor.txt"

step "install again, as after brew upgrade"
# Replaces the running relay's binary and reloads it; sites keep working.
"$routa" install
[[ "$(relay_user)" == "nobody" ]] || { echo "port relay is not running as nobody after a second install" >&2; false; }
expect_page "routa static ok" https://smoke.test/

step "Redis"
"$routa" redis start
for _ in $(seq 1 20); do
	redis-cli -p 6379 ping 2>/dev/null | grep -q PONG && break
	sleep 0.5
done
redis-cli -p 6379 ping | grep -q PONG
"$routa" redis stop

if [[ -n "$php_version" ]]; then
	step "PHP $php_version site"
	"$routa" php install "$php_version"
	mkdir -p "$work/phpsite"
	echo '<?php echo "routa php " . PHP_VERSION;' > "$work/phpsite/index.php"
	(cd "$work/phpsite" && "$routa" link phpsmoke)
	"$routa" isolate phpsmoke "$php_version"
	expect_page "routa php $php_version" https://phpsmoke.test/

	step "Xdebug loads"
	"$routa" php xdebug on "$php_version"
	modules="$(cd "$work/phpsite" && "$routa" php -m)"
	grep -qix xdebug <<< "$modules"
	"$routa" php xdebug off "$php_version"
fi

step "uninstall"
# Removing a trust setting can wait on a macOS authorization prompt, which a
# CI runner cannot answer. A person sees the prompt; here, note it and check
# the rest.
status=0
with_deadline 90 "$routa" uninstall || status=$?
left="$(agents)"
if [[ -n "$left" ]]; then
	echo "launch agents left after uninstall: $left" >&2
	false
fi
for f in /etc/resolver/test /Library/LaunchDaemons/dev.routa.forward.plist /Library/PrivilegedHelperTools/dev.routa.forward; do
	[[ ! -e "$f" ]] || { echo "uninstall left $f" >&2; false; }
done
if sudo launchctl print system/dev.routa.forward >/dev/null 2>&1; then
	echo "the port relay is still loaded after uninstall" >&2
	false
fi
if ((status == 124)); then
	echo "note: uninstall waited on macOS to approve removing the CA's trust; check this step on a real Mac"
elif ((status != 0)); then
	echo "uninstall failed with status $status" >&2
	false
elif security verify-cert -c "$root" >/dev/null 2>&1; then
	echo "the CA is still trusted after uninstall" >&2
	false
fi

trap - ERR
step "all checks passed"
