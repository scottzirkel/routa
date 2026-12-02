# Release Process

routa uses SemVer-style tags.

## Version Rules

- Patch: docs-only changes, small bug fixes, or internal fixes with no new user-facing workflow.
- Minor: new commands, new user-facing behavior, config format changes, or workflow improvements.
- Major: start at `v1.0.0` when the CLI and config shape are stable enough to treat breaking changes seriously.

Before `v1.0.0`, minor releases may still include breaking changes, but prefer calling them out in the release notes.

## Checklist

1. Confirm the worktree only contains release-scoped changes:

   ```bash
   git status -sb
   git diff --stat
   ```

2. Run checks:

   ```bash
   GOCACHE=/tmp/routa-go-cache go test ./...
   GOCACHE=/tmp/routa-go-cache go vet ./...
   ```

3. Choose the next version from the version rules.

4. Commit the release:

   ```bash
   git add <files>
   git commit -m "Release vX.Y.Z"
   ```

5. Create an annotated tag on the release commit:

   ```bash
   git tag -a vX.Y.Z -m "routa vX.Y.Z"
   ```

6. Push the branch and tags:

   ```bash
   git push origin main --tags
   ```

7. Create the GitHub release from the pushed tag. The release-artifacts workflow
   attaches Linux `amd64` and `arm64` archives, a macOS `arm64` archive, and a
   checksum file. When it finishes, point the Homebrew tap at the release:

   ```bash
   scripts/update-homebrew-formula.sh X.Y.Z
   gh workflow run tap-check.yml   # installs from the tap on a Mac runner
   ```

8. PHP builds publish themselves. The `php builds` workflow runs every Monday,
   asks php.net for the newest patch of each version in its
   `SCHEDULED_VERSIONS` (Linux) and `MAC_SCHEDULED_VERSIONS` (macOS), and
   builds any that are not in the `php-builds` release yet. It uploads the CLI and PHP-FPM archives there and rebuilds that
   release's `SHA256SUMS`, which is what `routa php install` reads. Xdebug and
   pcov go to the `php-extensions` release, with Xdebug mirrored to the older
   `php-xdebug` release for routa before v1.12. To support a new PHP minor
   version, add it to `SCHEDULED_VERSIONS` or `MAC_SCHEDULED_VERSIONS`. To
   build one now, run the workflow by hand with that version and system.

9. For AUR releases, update `packaging/aur/routa-bin/PKGBUILD` with the new
   `pkgver` and release checksums, regenerate `.SRCINFO`, then publish those
   files to the AUR package repository.

10. Verify locally:

   ```bash
   git status -sb
   git log --oneline --decorate --max-count=5
   git tag --list --sort=version:refname -n
   ```

## Retrospective Tags

The initial release line was reconstructed from the first commits:

- `v0.1.0`: initial routa implementation.
- `v0.2.0`: TUI, proxy command, and CLI polish.
- `v0.3.0`: version command, custom docroot override, and completion docs.
- `v0.3.1`: roadmap documentation.
- `v0.4.0`: PHP ini management, CLI PHP/Composer proxies, safer Caddy rendering, and PHP removal fixes.
- `v0.4.1`: release process documentation.
- `v0.5.0`: 1.0 roadmap organization, `doctor --json`, state file versioning, Caddy log rotation, migration/root coverage, release workflow, and expanded routing/cutover tests.
- `v0.5.1`: proxy target validation, PHP-FPM uninstall cleanup, safer rollback resolver restoration, corrected Phase 1 detection with existing systemd-resolved, and cutover guard for missing systemd-networkd `.network` files.
- `v0.5.2`: purge safety guard and extra routing/migration coverage.
- `v0.6.0`: routing, install, uninstall, cutover, rollback, and Valet migration coverage; documented systemd-networkd requirements, rollback resolver behavior, purge scope, and source/tag-only release policy.
- `v0.7.0`: required dependency diagnostics fail fast in `routa init`, install dependency guidance is distro-neutral, and `routa doctor` preserves service-check failure details.
- `v1.0.0`: stable Linux support contract, clearer doctor diagnostics, certificate trust troubleshooting, and completed DNS/port/certificate documentation.
- `v1.1.0`: bare `routa` launches the interactive dashboard; the TUI gains a split inspector, health strip, log previews, filters, sorting, collapsible groups, help/prompts, and inline site actions.
- `v1.2.0`: project rename from hostr to routa, `track`/`untrack` commands with Valet-compatible aliases, ignored tracked-site support, static `public/` detection, and static SPA fallback routing.
- `v1.3.0`: generic `routa dev` command for process-backed apps, detection for package.json dev scripts, Rails, Phoenix, and Django, port discovery, and WebSocket-friendly proxy forwarding headers.
- `v1.4.0`: site aliases with `routa alias`/`unalias`, tracked-dir root overrides with `routa track --root`, per-site PHP `.env` passthrough through generated PHP-FPM pools, and expanded routing edge coverage.
- `v1.5.0`: versioned optional services for Redis, Mailpit, MariaDB, Postgres, Meilisearch, Typesense, and MinIO with systemd user units and isolated data directories.
- `v1.6.0`: routa-managed MySQL runtime installation, named MySQL database instances, application credentials, runtime dependency diagnostics, and active optional-service restarts.
- `v1.7.0`: optional service dashboard visibility and start/stop/restart actions.
- `v1.8.0`: optional service diagnostics, Linux release artifacts, AUR metadata, PHP Xdebug toggles, optional service proxy helpers, PHP-FPM restart aliases, retrying PHP downloads, and safer PHP-FPM env rendering.
- `v1.8.1`: PHP public front-controller detection no longer requires `composer.json`, so non-Composer apps with `public/index.php` resolve as PHP sites.
- `v1.9.0`: compact database list output with configured ports, clearer doctor cutover wording, safer dev-server port parsing, Mailpit/search status listen-address headers, and expanded routing/rendering coverage.
- `v1.10.0`: current-site PHP Xdebug, extension, and ini inspection workflows; optional service port output polish for Mailpit, search, and storage; stateful service backup guidance; Mailpit tag/plus-address inbox guidance; longer local TLS certificates; and more routing edge coverage.
- `v1.11.0`: managed Xdebug shared-extension installs for PHP versions, glibc static-php-cli PHP builds, current/default-aware `routa php xdebug install`, FPM php.ini rendering for Zend extensions, and Xdebug artifact publishing workflow.
- `v1.12.0`: managed pcov alongside Xdebug from a new `php-extensions` release, detection of PHP builds that cannot load shared extensions, a dynamically-linked PHP CLI build script, a `php` shim so scripts and editors use routa's PHP, `routa status --json`, Valet-compatible drivers and `.routa-env.php`, wildcard subdomain hosts, recovery from stale database socket locks with `routa db repair`, the dashboard on Bubble Tea v2, and release builds on the newest stable Go.
- `v1.13.0`: `routa workspace` (`add`, `list`, `fix`, `rm`, `prune`) for git worktrees with their own databases, test databases, and Redis, never sharing the parent's; worktree subdomains; `routa dev` beside PHP-FPM for PHP sites; atomic PHP and extension downloads; more `--json` output; and a working MySQL 8.0 client on current distros.
- `v1.14.0`: `routa workspace add` puts new worktrees in a `<repo>-worktrees/` folder instead of directly beside the repository, routa does not serve that folder as a site, `rm` deletes it once empty, and `add` refuses a name an existing worktree has.
- `v1.15.0`: workspace setup steps from `.routa.json` in a site's main checkout: routa services that must be running, setup commands run in each new worktree with the site's PHP, `--run`/`--service`/`--no-run`, `routa workspace setup` to finish a failed setup, and `add --json` with each command's exit code and time; plus workspace actions, commands that keep running as systemd user units, managed with `start`, `stop`, `restart`, `actions`, and `logs`, and stopped by `rm` and `prune`.
- `v1.16.0`: routa's own PHP builds (CLI, PHP-FPM, Xdebug, and pcov from static-php-cli, checked against php.net weekly and verified by checksum) with Xdebug working for browser requests; `conf.d` folders for your own extensions and settings; PHP installs that restart a running PHP-FPM; settings and `conf.d` files carried to a new PHP minor version, or copied with `routa php ini copy`; per-site PHP settings with `routa php ini set --site`; Laravel workspaces kept apart in Redis by key prefix, with `rm --drop-database` emptying a workspace's own Redis databases and prefixes; `"testDatabases": "shared"` in `.routa.json`; and one service manager layer behind every systemd call, the first step toward macOS support.
- `v1.17.0`: macOS beta for Apple Silicon: launch agents, cutover through `/etc/resolver/test` with a pf forward of ports 80 and 443 to Caddy, System keychain trust, Homebrew install and services, and routa's own Mac PHP 8.3, 8.4, and 8.5 builds with Xdebug and pcov; macOS release archives, a Homebrew tap, and Linux and macOS CI with a Mac smoke test; built-in service recipes; and `routa mail restart` keeping Mailpit's ports.
- `v1.18.0`: macOS setup is one step: `routa install` asks for the password once and sends `*.test` and ports 80 and 443 to routa, with no cutover. A small root launch daemon relays 127.0.0.1:80 and :443 to Caddy and gives up root once it holds the ports, replacing v1.17.0's pf forward, which macOS skipped when another tool had turned pf on. `routa install` clears that pf forward, `routa uninstall` undoes everything, `routa cutover` on a Mac says it is not needed, and the README has steps for moving from Laravel Sail. Linux is unchanged.
- `v1.19.0`: a `.test` name with no site now shows a page saying so and how to add it with `routa link` or `routa track`, instead of a broken secure connection; Caddy makes certificates on the spot for `.test` names only. `routa link` in a folder of projects asks whether to track it instead. The README's Sail steps cover the whole move, with a table of everyday Sail commands and their routa equivalents.
- `v1.19.1`: `routa db start postgres <version>` finds Postgres from the AUR's versioned packages, such as `postgresql18` in `/opt/postgresql18`, instead of failing with "no candidate binaries found".

## Pending Release Notes

### Next

- None.
