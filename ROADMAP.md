# Roadmap

Tracking release status and future work. Order within sections is rough
priority, not commitment.

## Pending release

- **OpenSSL 4 in PHP builds** — routa's PHP builds compile the newest
  OpenSSL 4 release from source. Before, static-php-cli downloaded a
  ready-made OpenSSL 3.6.2 from April 2026, and OpenSSL 3.6 no longer gets
  fixes. The build fails if PHP or curl reports any other OpenSSL version.
- **Newest libraries in PHP builds** — every library in routa's PHP builds
  is compiled from source at its newest release. Before, 18 of them came
  ready-made from static-php-cli and had stopped updating in February 2026.
  SQLite goes from 3.45.2 to 3.55.0, ICU from 77.1 to 79.1, zlib from 1.3.2
  to 1.4, and libsodium from 1.0.20 to 1.0.22. The build fails if PHP reports
  a different SQLite or ICU version from the one it picked.
- **Weekly Mac PHP builds paused** — the Mac build fails a readline check
  since every library is compiled from source, so the weekly run builds
  only Linux for now (see "Mac PHP builds with libraries from source"
  below). The published Mac builds of 8.4.28 and 8.5.13, with OpenSSL 4,
  stay installable. Mac builds no longer include 8.3; the 8.3 builds already
  published stay installable too.

## Released

### v1.19.1 — Postgres from the AUR

- **AUR Postgres** — `routa db start postgres <version>` finds the AUR's
  versioned packages, such as `postgresql18`, which install to
  `/opt/postgresql18`. Before, it failed with "no candidate binaries found".

### v1.19.0 — clearer first steps

- **Unknown names explain themselves** — Caddy answers any `.test` name no
  site claims with a page naming it and showing `routa link`, `routa track`
  and `routa status`, using a certificate made on the spot. An ask check on
  Caddy's own HTTP port limits those certificates to `.test` names. Before,
  the browser showed ERR_SSL_PROTOCOL_ERROR.
- **Link or track** — `routa link` in a folder whose subfolders are
  projects asks whether to track it instead.
- **Sail guide** — the README walks a Sail user through the whole move.

### v1.18.0 — one-step macOS setup

- **One-step macOS setup** — `routa install` does the whole Mac setup with
  one password prompt: HTTPS trust, `/etc/resolver/test`, and a root launch
  daemon, `dev.routa.forward`, that relays 127.0.0.1:80 and :443 to Caddy and
  then runs as `nobody`. It replaces v1.17.0's pf forward, which did nothing
  on a Mac where another tool had turned pf on (pf then skips loopback).
  There is no Mac cutover; `routa uninstall` undoes it all. README steps for
  people coming from Laravel Sail.

### v1.17.0 — macOS beta

- **routa on Apple Silicon Macs (beta)** — `brew install
  scottzirkel/routa/routa`. routa's programs run as launch agents, with a
  hidden `routa supervise` wrapper for steps that run before a program
  starts. `routa cutover` writes `/etc/resolver/test` and adds a pf forward
  from 127.0.0.1:80 and :443 to Caddy on 8080 and 8443, since macOS lets a
  user bind those ports only on all interfaces; Caddy stays a user process.
  `routa install` trusts Caddy's root in the System keychain. Cutover refuses
  while Valet or Herd holds ports 80 and 443, and rollback restores their
  resolver file. Caddy, MySQL, and other services come from Homebrew.
- **Mac PHP builds** — the `php builds` workflow also builds PHP 8.3, 8.4,
  and 8.5 with Xdebug and pcov on a macOS runner. They link only libraries
  that ship with macOS.
- **Releases and CI** — releases include a macOS archive and update the
  Homebrew tap. Every push runs the tests on Linux and macOS, and a Mac
  smoke test covers install, DNS, keychain trust, sites, PHP with Xdebug,
  Redis, cutover, rollback, and uninstall.
- **Service recipes** — the eight services are described by built-in TOML
  recipes. Their units, config files, ports, and folders come from the
  recipes, and uninstall, doctor, the TUI, and the `db`, `search`, `mail`,
  `storage`, and workspace `--service` commands find services through them.
  Units and output are unchanged.
- **Mailpit ports kept** — `routa mail restart` keeps Mailpit's current web
  and SMTP ports unless new ones are given. Before, it reset any port you did
  not pass to its default.

### v1.16.0 — routa's own PHP builds and a service manager layer

- **routa's own PHP builds** — static-php.dev stopped publishing in July 2026,
  so routa now builds PHP itself. The `php builds` workflow compiles the CLI,
  PHP-FPM, Xdebug, and pcov with static-php-cli, checks php.net weekly, and
  publishes to the `php-builds` release with a `SHA256SUMS` file.
  `routa php install` prefers these builds, verifies each download's checksum,
  and falls back to static-php.dev for versions only it has. The builds load
  shared extensions in both the CLI and PHP-FPM, so Xdebug works for browser
  requests, and they drop IMAP, which PHP removed in 8.4 and which breaks the
  8.5.13 build. Xdebug comes from PECL's stable release rather than an alpha.
  The old `php extension artifacts` workflow is gone.
- **conf.d for your own extensions** — `.ini` files in
  `~/.config/routa/php/<minor>/conf.d/` are added after routa's settings for
  the CLI and PHP-FPM, so more than one extension can be loaded without editing
  routa's per-version php.ini.
- **PHP upgrades take effect** — `routa php install` restarts a running PHP-FPM
  instance instead of leaving it on the binary the install replaced.
- **Settings survive a new PHP version** — the first install of a new minor
  version copies the newest older version's settings and conf.d files, with
  extension lines turned off until they are rebuilt for it.
  `routa php ini copy <from> <to>` does the same by hand.
- **Per-site PHP settings** — `routa php ini set --site <name> <key> <value>`
  sets a value for web requests to one project. It reaches every site served
  from that folder and its workspaces, and moves with them between PHP
  versions.
- **Laravel workspaces apart in Redis by key prefix** — `routa workspace add`
  and `fix` give a Laravel workspace its own `REDIS_PREFIX`, `HORIZON_PREFIX`,
  and other `REDIS_*_PREFIX` values instead of new database numbers, so `add`
  no longer runs out of Redis databases. `rm --drop-database` empties the
  workspace's own Redis databases and deletes the keys under its own
  prefixes, never ones another checkout uses.
- **Shared test databases** — `"workspace": {"testDatabases": "shared"}` in
  `.routa.json` keeps the parent's test database names in each workspace.
- **One service manager layer** — routa starts, stops, and checks every
  background program, and reads its logs, through one layer instead of
  calling `systemctl`, `systemd-run`, and `journalctl` from many places. The
  unit files it writes are byte-for-byte the same. A failed restart or reload
  now reports systemctl's message as the error. The same layer can already
  write launchd plists, the first step toward macOS support.

### v1.15.0 — Workspace setup steps and actions

- **Workspace setup steps** — a site can list setup steps in `.routa.json`
  in its main checkout. `routa workspace add` makes sure the listed routa
  services are running, then runs the setup commands in the new worktree with
  the site's PHP on `PATH`, such as `npm run build`, so a workspace never tests
  against the parent's build. `--run` and `--service` add steps for one
  workspace and `--no-run` skips the site's commands. The first failing
  command stops the rest and keeps the workspace, and `add` prints the
  `routa workspace setup` command that finishes it. `add --json` reports each
  command's exit code and time. (#1)
- **Workspace actions** — commands that keep running for a workspace, such as
  a queue worker, listed under `workspace.actions` in `.routa.json`. They run
  as systemd user units with logs and restart after a crash, and start with
  `routa workspace start` or `add --start`. `stop`, `restart`, `actions`, and
  `logs` manage them, and `rm` and `prune` stop them with the worktree. (#2)

### v1.14.0 — Workspaces in their own folder

- **Workspaces get their own folder** — `routa workspace add 5194` in
  `~/code/shop` now creates `~/code/shop-worktrees/5194` instead of
  `~/code/shop-5194`, so workspaces no longer mix with the other folders in
  `~/code`. The URL is still `https://shop-5194.test`. routa does not serve
  `shop-worktrees` as a site, `rm` deletes it once it is empty, and `add`
  refuses a name an existing worktree already has. Worktrees in the old
  layout keep working.
- **Quieter secret scans** — test fixtures no longer use values that secret
  scanners mistake for passwords.

### v1.13.0 — Workspaces and Herd 2 parity

Herd 2.0 (October 2026, macOS and Windows) added workspaces for running
several branches, or coding agents, side by side. This release brings them
to Linux, with other Herd 2 parity work.

- **Workspaces** — `routa workspace add <name>` creates a git worktree beside
  the site's repository, on a new branch from a freshly fetched
  `origin/main`, served at `<site>-<name>.test` with the parent's docroot,
  PHP version, and HTTPS setting. It copies what a working copy needs (`.env`
  files, dependencies, built and published assets, keys, and `.ai/`) with
  copy-on-write, links `AGENTS.local.md` and `CLAUDE.local.md` to the
  parent's, and renames the site's hosts in the new `.env`.
- **Workspaces never share a database** — each gets its own MySQL, MariaDB,
  Postgres, or SQLite database, cloned by default or empty; MySQL and
  MariaDB copies stay on the server, and `aff_main` copies are named
  `aff_<name>`. The copied `.env.testing` gets the workspace name on every
  test database, and the app and its tests each get their own Redis database
  numbers; routa's Redis now has 64 databases. `add` refuses what it cannot
  isolate, and workspaces never change data on a server running on a
  service's standard port.
- **Workspace upkeep** — `routa workspace list [--json]` flags worktrees that
  share a database, test databases, or Redis. `fix <name>` brings a
  hand-made worktree in line, `rm` removes one, and `rm` and `prune` drop the
  test databases removed worktrees left behind, on the app's own test
  servers only. `--site <name>` works from any folder.
- **Git worktree subdomains** — worktrees routa did not create, such as the
  ones coding agents keep inside a repository, are served at
  `<site>-<folder>.test`. Worktrees a tracked directory already serves keep
  their site.
- **`routa dev` for PHP sites** — inside a PHP site, `routa dev` runs
  `php artisan dev` (when the app has it) or the package.json dev script
  beside PHP-FPM instead of replacing the site with a proxy to Vite. Proxied
  dev servers now put the previous site config back when they stop, and
  Ctrl+C interrupts the dev server instead of killing it, so Laravel's Vite
  plugin cleans up `public/hot`.
- **Safe PHP reinstalls** — PHP binaries and managed extensions download to a
  temporary file and replace the installed one only when complete. A failed
  or missing download no longer deletes a working `php-fpm` or extension, and
  a failed install of a new version leaves no half-installed directory.
- **More `--json` output** — `routa php list`, `db list`, `search list`,
  `storage list`, `workspace list`, and `version` take `--json`, and service
  listings include whether each unit is running.
- **MySQL 8.0 client on current distros** — the `mysql` client in MySQL
  8.0's generic archive is linked against ncurses 5, which current distros no
  longer ship, so it could not start. `routa db install` and `db start` now
  link the system's ncurses 6 into the archive's own `lib/private` directory
  when the client fails, and remove the links again if that does not help.

### v1.12.0 — pcov, a php shim, and Valet parity

- **Bundled pcov coverage** — `routa php install` now installs a Routa-managed
  `pcov.so` alongside `xdebug.so`, and `routa php pcov install/on/off/status`
  toggles it. pcov defaults to on, enabled for the CLI and pinned off for
  PHP-FPM, so PHPUnit picks the fast coverage driver without FPM paying for it.
  Xdebug keeps `debug,develop` and hands coverage over; enabling both for
  coverage now warns.
- **Generalized extension pipeline** — the Xdebug build script and workflow are
  now extension-agnostic, publishing every managed shared extension to the
  `php-extensions` release while mirroring Xdebug to the legacy `php-xdebug`
  tag for older installs. Published and verified for PHP 8.2.32, 8.3.32,
  8.4.23, and 8.5.8 on `amd64` and `arm64`.
- **Wildcard subdomains** — site fragments include wildcard hosts such as
  `*.app.test`, while explicit subdomain links and aliases keep their own exact
  host fragments.
- **Stable PHP env behavior** — PHP sites use per-site FPM sockets without
  copying project `.env` values into generated FPM config.
- **Valet-compatible drivers** — project-local `LocalValetDriver.php` and
  global `*ValetDriver.php` files can serve unusual PHP layouts through Valet's
  `serves`, `isStaticFile`, and `frontControllerPath` method contract.
- **Site-specific server variables** — `.routa-env.php` injects request-time
  `$_SERVER` values using Valet's site-name and `*` map convention, with
  `.valet-env.php` supported as a migration fallback.
- **Shared-extension load detection** — routa detects PHP CLI builds that link
  glibc statically and so can never load a shared extension, reports it in
  `routa php pcov status`, and prefers a `bin/php-dynamic` CLI when one exists.
  `scripts/build-php-dynamic-cli.sh` builds that CLI.
- **php shim** — `routa php shim install` writes a real `php` executable into
  `~/.local/bin` that forwards to `routa php`, so shebang scripts, Composer,
  and editor test runners use routa's PHP. `routa php` and `routa composer`
  also put the selected CLI first on `PATH`.
- **JSON site listing** — `routa status --json` lists resolved sites for
  scripts and agents.
- **Database crash recovery** — MySQL, MariaDB, and Postgres units clear stale
  socket, lock, and pid files before each start and stop after repeated
  failures instead of restarting forever. `routa doctor` reports both, and
  `routa db repair` clears the files by hand.
- **Dashboard on Bubble Tea v2** — the dashboard moves to Bubble Tea v2 and
  Lip Gloss v2, and help and dialog headings are no longer cut short.
- **Current release toolchain** — release builds use the newest stable Go and
  run the tests first, with current Go dependencies and GitHub Actions.

### v1.11.0 — Managed Xdebug-capable PHP installs

- **Xdebug-capable PHP installs** — PHP downloads now use the upstream
  static-php-cli `gnu-bulk` channel so shared extensions can load on glibc
  systems, `routa php install <version>` attempts to install a matching
  Routa-managed `xdebug.so`, and `routa php xdebug install/on/off/status`
  can add, toggle, and inspect Xdebug later without reinstalling PHP.
- **Xdebug artifact pipeline** — added and verified a GitHub Actions workflow
  and build script for publishing per-PHP-version Linux `amd64`/`arm64`
  Xdebug shared-extension archives to the `php-xdebug` release used by the
  installer.

### v1.10.0 — PHP workflow and optional service polish

- **Current-site PHP tooling** — `routa php xdebug on/off/status`,
  `routa php ext list`, and `routa php ini show/path/edit` can now infer the
  PHP version from the current site or default PHP when no version is provided.
- **Optional service port output** — Redis, Mailpit, databases, search, and
  storage expose configured ports in the relevant lifecycle, status, or list
  output, including MinIO API/console ports and Mailpit web/SMTP ports.
- **Mailpit proxy polish** — `routa mail proxy` now points at the configured
  Mailpit web port instead of assuming the default `8025`.
- **Stateful service guidance** — README now documents routa-owned service data
  and config paths, safer live database export options, and Mailpit tag and
  plus-address workflows for project-specific inboxes.
- **Routing and TLS polish** — added focused coverage for dotted tracked,
  linked, and aliased site names, cleaned link-path matching, and configured
  Caddy-issued `.test` leaf certificates for a 396-day lifetime backed by a
  730-day local intermediate CA.

### v1.9.0 — optional service list/status polish

- **Database list ports** — `routa db list` now exposes each database
  instance's configured port in a compact table.
- **Doctor cutover wording** — `routa doctor` now reports cutover state using
  user-facing descriptions instead of internal phase labels.
- **Dev-server port parsing** — `routa dev` now avoids mistaking URL scheme
  prefixes for ports, with coverage for common localhost URLs, wildcard bind
  addresses, and ignored out-of-range ports.
- **Optional service status output** — `routa mail status` and
  `routa search status` now print configured listen addresses before the
  underlying systemd status.
- **Routing and rendering coverage** — focused tests now cover linked-path
  precedence, absolute link roots, proxy overrides, proxy target normalization,
  proxy aliases, alias chains, static docroot priority, build-output priority,
  PHP public docroot priority, and mixed dev-server detection.

### v1.8.1 — PHP public docroot detection

- **PHP public front controllers** — site auto-detection now treats
  `public/index.php` as a PHP docroot without requiring `composer.json`,
  covering non-Composer PHP apps and custom front-controller layouts.

### v1.8.0 — diagnostics, PHP tooling, and Arch packaging

- **Optional service diagnostics** — `routa doctor` adds detail for optional
  services with missing binaries, occupied ports, failed units, runtime library
  failures, and mismatched database runtimes.
- **Arch packaging path** — release builds can produce Linux `amd64`/`arm64`
  archives, GitHub releases can attach those artifacts, and AUR metadata for
  `routa-bin` lives under `packaging/aur/routa-bin/`.
- **PHP debugging toggle** — `routa php xdebug on/off/status <version>` manages
  per-version Xdebug ini settings when the installed PHP build includes Xdebug,
  and Xdebug-capable installs default to off.
- **Optional service proxy helpers** — search services and MinIO console can be
  registered as `.test` proxies with service-aware default ports.
- **PHP-FPM reliability** — PHP downloads retry interrupted transfers,
  `routa restart php [version]` targets PHP-FPM directly, generated FPM env
  values are quoted safely, and `.env` references such as
  `${FORWARD_REDIS_PORT}` expand before pool config rendering.

### v1.7.0 — optional service dashboard actions

- **TUI service visibility** — the dashboard inspector shows installed optional
  services with configured ports, data directories, and active/inactive state.
- **TUI service actions** — optional services can be selected in the dashboard
  and started/stopped or restarted after confirmation.

### v1.6.0 — managed MySQL services and DB instances

- **Managed MySQL runtime** — MySQL uses routa-owned Oracle MySQL archives under
  `~/.local/share/routa/binaries/mysql/` and rejects MariaDB-compatible
  `mysqld` binaries for `routa db ... mysql`.
- **Named MySQL instances** — MySQL instances are isolated by version and
  optional project name with their own data, config, sockets, and ports.
- **Database credentials** — MySQL application credentials can be saved and
  applied for installed or running instances.
- **Service restart coverage** — `routa restart` includes active optional
  services alongside DNS, Caddy, and PHP-FPM.

### v1.5.0 — versioned optional services

- **Versioned databases** — MariaDB and Postgres can be installed, started,
  stopped, listed, and inspected as systemd user services.
- **Search services** — Meilisearch and Typesense run as version-isolated
  systemd user services with install/start/stop/status/list commands.
- **Object storage** — MinIO runs as a version-isolated local S3-compatible
  service with configurable API and console ports.
- **Redis and Mailpit** — Redis and Mailpit user services remain the simple
  single-instance service slices, with Mailpit optionally proxied as `.test`.

### v1.4.0 — aliases, tracked roots, and PHP env pools

- **`routa alias <existing> <new>`** — registers additional `.test` hostnames
  that resolve through the target site's source, proxy, PHP, root, and HTTPS
  config. `routa unalias <name>` removes them.
- **Tracked-dir default root** — `routa track --root <path>` applies a shared
  docroot override to every immediate child of a tracked dir.
- **Per-site env file passthrough** — PHP sites with a project `.env` get a
  generated PHP-FPM pool and per-site socket with `env[FOO] = bar` entries.
- **Routing edge coverage** — added focused coverage for tracked-root overrides,
  explicit-link precedence, and alias chains.

### v1.3.0 — process-backed dev apps

- **`routa dev`** — starts a detected project dev server, waits for the port,
  and registers a reverse proxy under `.test`.
- **Dev-server detection** — supports package manager `dev` scripts, Rails,
  Phoenix, and Django defaults.
- **Manual process support** — accepts explicit command, name, and port options
  for apps that do not fit a built-in detector.
- **Proxy behavior** — reverse proxy rendering now includes WebSocket-friendly
  forwarding headers for HMR and other upgraded connections.

### v1.2.0 — routa rename and site tracking polish

- **Project rename** — completed the hostr-to-routa command, path, service, and
  documentation rename.
- **Track/untrack language** — `routa track` and `routa untrack` are now the
  primary commands, with `park` and `unpark` kept as Valet-compatible aliases.
- **Ignored tracked sites** — `routa ignore` and `routa unignore` hide or
  restore auto-discovered tracked subdirectories.
- **Static site detection** — static `public/` directories are detected, and
  static SPA routing falls back to `index.html`.

### v1.1.0 — interactive dashboard

- **Bare `routa` opens the TUI** — the dashboard is now the default entrypoint.
- **Site inspection** — the TUI has a split inspector, health strip, live probe
  status, and log previews.
- **Navigation controls** — filters, sorting, collapsible subdomain groups,
  help prompts, and selected-site actions are available inline.
- **Compatibility** — `routa tui` remains available as a hidden alias.

### v1.0.0 — stable Linux local dev server

Goal: make the Linux-focused workflow stable, recoverable, and supportable enough
to treat the CLI and config shape as a real contract. This milestone was not
trying to become a full-stack desktop dev suite.

- **Installation and rollback confidence**
  - `routa install` now checks required commands before side effects and has
    pure unit-rendering coverage.
  - `routa uninstall --purge` has helper coverage for purge scope and PHP-FPM
    unit discovery.
  - Cutover/rollback now has partial-state helper coverage and sudo block
    ordering checks.
  - `routa init` now treats missing required dependencies as blocking
    diagnostics instead of reporting a pass before `routa install` fails.
  - `v0.7.0` tightened prerequisite diagnostics and `routa doctor` service
    failure output.
  - `v0.5.1` added baseline hardening for proxy target validation,
    PHP-FPM cleanup during uninstall, safer rollback resolver restoration,
    existing systemd-resolved detection, and cutover refusal when no
    systemd-networkd `.network` files are available.
  - Document the required host assumptions: systemd user services,
    systemd-resolved, systemd-networkd `.network` files for per-link routing,
    Caddy, and p11-kit trust store behavior.
- **Config/schema stability**
  - Treat `~/.config/routa/state.json` as a stable contract.
  - Current state files are versioned; future shape changes
    require explicit migrations instead of silent guessing.
- **Core routing correctness**
  - Custom roots, linked-site overrides, secure toggle rendering, and
    missing-docroot status output now have focused coverage.
  - Proxy targets now validate before state is saved or Caddy fragments render.
  - Site detection, parked directory resolution, proxy target validation, and
    Caddy fragment rendering have focused coverage for the v1 contract.
- **Migration reliability**
  - Missing/malformed config, relative symlinks, quoted Nginx roots, whitespace,
    custom roots, and isolated PHP versions now have focused coverage.
- **Supportability**
  - Service failure diagnostics now preserve `systemctl` error details in
    `routa doctor`.
  - DNS failures now preserve raw query details in `routa doctor`.
  - Cert trust errors now name the missing Caddy root or failed `trust anchor`
    action with a p11-kit/system trust store hint.
  - Port diagnostics now call out likely ownership conflicts when HTTPS ports
    are bound while `routa-caddy` is not active.
- **Distribution**
  - Current policy: GitHub releases are source/tag-only until a binary artifact
    policy is chosen.
  - Tagged releases with proper semver; `routa version` already prints
    `git describe`.
- **Docs pass**
  - README troubleshooting covers install, migration, rollback, DNS, port,
    certificate, and source/tag-only release behavior.
  - Command help covers the v1 workflows that should be usable without reading
    implementation details.

## Future Work Triage

### P0 — release and packaging

- **Release pending work** — cut the next release so wildcard subdomains,
  stable PHP env behavior, Linux release artifacts, and matching PHP Xdebug
  artifacts are attached.
- **AUR package publication** — publish and maintain `routa-bin` after release
  artifacts exist, then keep package metadata aligned with the release process.

### P1 — macOS and service recipes

lerd (lerd.sh) runs on Linux, macOS, and Windows and offers about 40
services, but it runs PHP and every service in Podman containers, inside a
virtual machine on macOS. The goal here is the same reach without
containers: everything routa does today on macOS, then a catalog of
services anyone can add to.

Containers stay optional. A recipe may offer one, but routa never requires
one and never picks one by default. Running natively, without the CPU,
memory, and energy a container runtime costs, is a routa feature.

The first two items were built on Linux without changing Linux behavior.
The macOS beta for co-workers, with the eight services routa has, shipped in
v1.17.0. The community catalog and framework recipes come next (see P2
below).

- **Service manager layer** — one layer that starts, stops, and checks
  routa's services, with a systemd version for Linux and a launchd version
  for macOS. About 36 Go files depend on systemd today, many calling
  `systemctl`, `systemd-run`, or `journalctl` directly. Three parts have no
  direct launchd match:
  - Workspace actions start transient units with `systemd-run`. On macOS,
    write a launchd plist per action.
  - `routa logs` and `routa workspace logs` read journald. On macOS, read
    the services' log files.
  - `routa doctor` spots crash loops from `systemctl show`. On macOS, read
    `launchctl print`.
- **Service recipes** — describe each service in a recipe file instead of
  hand-written Go: the program, its arguments and ports, its data folder, a
  health check, and the `.env` values it gives an app. routa turns a recipe
  into a systemd unit or a launchd plist. A recipe says where the program
  comes from: a download for each OS and CPU with a SHA-256 checksum, or a
  system package from pacman, apt, or Homebrew. Start by turning the eight
  current services into recipes (Redis, Mailpit, MariaDB, MySQL, Postgres,
  Meilisearch, Typesense, MinIO) to prove the format. Recipes describe what
  to run. They hold no free-form scripts for now.
  - Done in v1.17.0: the eight built-in recipes in
    `internal/recipe/builtin/`, one registry that finds them, and one setup
    path for the five services with no first-run code. Databases keep Go
    hooks for first-run setup, MySQL downloads, and credentials.
  - Still to do: moved to P2, after the macOS beta.
- **macOS port (beta in v1.17.0)** — everything else that is Linux-specific.
  Beta scope: Apple Silicon only; routa's own PHP 8.3, 8.4, and 8.5 builds;
  services from Homebrew, including MySQL (`mysql@8.4`, `mysql@8.0`) instead
  of Oracle downloads; a Homebrew tap; released as a "macOS beta". routa
  refuses to cut over while Valet or Herd owns `.test` or ports 80 and 443,
  and rollback restores their resolver file. Work items:
  - Service manager: a launchd version of the supervisor, with a hidden
    `routa supervise` wrapper for pre-start steps, plists per PHP version,
    workspace actions as plists, and logs read from files.
  - DNS: write `/etc/resolver/test` with `nameserver 127.0.0.1` and
    `port 1053` instead of the systemd-resolved cutover.
  - Ports 80 and 443: macOS has no unprivileged-port setting. First check
    whether a user process may bind them on 127.0.0.1. If not, prefer a pf
    redirect from 80/443 to 8080/8443, so Caddy stays a user process, over
    running Caddy as root.
  - HTTPS trust: add Caddy's root to the System keychain with
    `security add-trusted-cert` instead of `trust anchor`. On macOS, Caddy
    keeps its root under `~/Library/Application Support/Caddy`, but
    `internal/ca` looks in `~/.local/share/caddy`.
  - PHP builds: add macOS runners to the `php builds` workflow, build the
    CLI, PHP-FPM, Xdebug, and pcov with static-php-cli without its Linux
    Docker builder, and accept macOS archive names in the release index.
    static-php.dev has no macOS fallback, so macOS gets routa's own builds
    only.
  - Programs: find Caddy and services on `PATH` or in Homebrew's folders,
    such as `/opt/homebrew/opt/postgresql@16/bin`, instead of
    `/usr/bin/caddy`. No `ldd` check on macOS; Oracle's macOS MySQL archives
    come after the beta.
  - Small fixes: `open` instead of `xdg-open`; `cp -c`, which clones on
    APFS, instead of `cp --reflink=auto`; PHP-FPM socket paths under macOS's
    104-byte limit; and the Valet import reading Mac Valet's
    `~/.config/valet` as well as valet-linux's `~/.valet`.
  - Release: macOS binaries in the release artifacts, a Homebrew tap, and a
    macOS CI job. Test DNS, ports, and certificate trust on a real Mac.
  - Done in v1.17.0: all of the above. macOS lets a user bind 80
    and 443 only on all interfaces, not on 127.0.0.1, so cutover adds the pf
    redirect from 80/443 to 8080/8443 and a launch daemon that reloads it at
    startup; Caddy stays a user process. A CI smoke test runs install, sites,
    PHP with Xdebug, Redis, cutover, rollback, and uninstall on a macOS
    runner. Still to do: run the checklist on a real Mac, with and without
    Valet or Herd, before telling co-workers.
- **Mac PHP builds with libraries from source** — since every library is
  compiled from source, the Mac PHP build fails static-php-cli's readline
  check: `php -a` says "Interactive shell (-a) requires the readline
  extension", though readline is built in. On macOS, readline finds the
  shell by looking up `php_cli_get_shell_callbacks` in the PHP binary with
  `dlsym`, and that lookup comes back empty. Linux builds pass. The last
  Mac build that passed, on 8 December 2026, used static-php-cli's
  ready-made libraries, with the same runner image, flags, link command and
  libedit. So a library compiled from source is the likely cause, most
  likely ncurses. Weekly Mac builds are paused (`MAC_SCHEDULED_VERSIONS` is
  empty) until this is fixed. To narrow it down on a Mac:
  1. Build a PHP with only readline, every library from source:

     ```
     mkdir -p ~/spc-test && cd ~/spc-test
     curl -fsSL https://github.com/crazywhalecc/static-php-cli/releases/download/2.8.5/spc-macos-aarch64.tar.gz | tar -xz spc
     ./spc doctor --auto-fix
     ./spc download --with-php=8.5.13 --for-extensions=readline
     ./spc build readline --build-cli
     printf 'exit\n' | buildroot/bin/php -a
     ```

  2. Delete `buildroot`, `source` and `downloads`, add `--prefer-pre-built`
     to the `download` line, and run the last three lines again.
  3. If only the first build fails, a library compiled from source is the
     cause. Compare `nm -gU buildroot/bin/php | grep shell_callbacks` between
     the two builds. If both fail, look elsewhere.
  4. Once it is fixed, run `scripts/build-php-artifacts.sh 8.5` on the Mac,
     put `8.4 8.5` back in `MAC_SCHEDULED_VERSIONS`, and run the
     `php builds` workflow for darwin with rebuild on.

  Also: after a failed build, `scripts/build-php-artifacts.sh` retries once
  per shared extension. That cannot help when the failure is elsewhere, and
  on the Mac it added 25 minutes. Retry only when a shared extension failed.

### P1 — Herd 2 parity

- **Request profiler** — Herd 2 made its PHP profiler free. No longer blocked:
  routa's own PHP builds (8.5.13 and later) load shared extensions in
  `php-fpm`, so a profiler extension can be published beside Xdebug and pcov.
  Versions still on the static-php.dev builds cannot load one.
- **Dev server on first request** — Herd starts a site's dev server when the
  site is opened and holds the first request until Vite is ready. routa has
  no long-lived daemon, so this would need systemd socket activation or
  similar. Revisit if `routa dev` alone proves too manual.

### P2 — service catalog and framework recipes

Moved down on 2026-11-30 so the macOS beta ships first.

- **Finish service recipes** — where the program comes from (downloads with
  checksums, or system packages), health checks, the `.env` values a service
  gives an app, and loading recipes from outside the binary.
- **Community recipe catalog** — a separate git repo of recipe files, added
  by reviewed pull request. Core recipes ship inside routa. routa reads the
  catalog at a pinned commit and checks every download against its checksum.
  Users can add their own folder or repo for private recipes.
  `routa service search` and `routa service add` find and install them.
  Start with services that run well natively, such as Valkey, Memcached,
  ClickHouse, and MongoDB.
- **Framework recipes** — the same format describes frameworks: how to
  detect one, its docroot, and its background workers, such as a queue,
  Horizon, the scheduler, Reverb, and Vite. This extends workspace actions to
  every site.

### P2 — local workflow polish

- **PHP 8.6 builds** — PHP 8.6.0 came out on 19 November 2026, but the
  `php builds` workflow only builds 8.5. When it is time to move:
  1. In `scripts/build-php-artifacts.sh`, pass `--enable-pic` instead of
     `--with-pic` for 8.6 and later. PHP 8.6's configure uses libtool 2.5,
     which rejects `--with-pic`, and static-php-cli 2.8.5 passes it by
     default. NativePHP's `php-bin` overrides `SPC_CMD_PREFIX_PHP_CONFIGURE`
     for this; check that `bin/spc-gnu-docker` passes that variable into its
     container.
  2. Check that Xdebug's stable release supports 8.6. In November 2026 it was
     3.5.3, and 3.6 was still an alpha. Without support, the build ships PHP
     and pcov and leaves Xdebug out. pcov may lag a new PHP version too.
  3. Watch for stray folders in the php.net source package, like the empty
     `ext/imap` in 8.5.13 that made static-php-cli skip an extension.
  4. Test with `scripts/build-php-artifacts.sh 8.6`, then add `8.6` to
     `SCHEDULED_VERSIONS` in `.github/workflows/php-builds.yml` and run the
     workflow by hand.
  5. `routa php install 8.6` copies 8.5's settings and conf.d files, with
     extension lines turned off. Rebuild any custom extensions for 8.6, try
     one site with `routa isolate <site> 8.6`, then switch the default with
     `routa php use 8.6`.
- **FrankenPHP runtime option** — investigate FrankenPHP as a viable alternative
  or optional runtime alongside PHP-FPM. Evaluate compatibility with Routa's
  Caddy-based routing, per-site PHP versions, `.routa-env.php` server-variable
  injection, Valet-compatible drivers, Xdebug expectations, and static PHP
  distribution model before deciding whether to prototype.
- **Directory listing toggle** — expose a site/global setting for directory
  listing behavior, defaulting to off.
- **More routing edge coverage** — keep adding unusual tracked-dir, linked-site,
  proxy, dev-server, wildcard-host, and path-combination cases as they appear.
- **More TLD support** — `.test` is currently hardcoded. Allow `.localhost` or
  an arbitrary local TLD without weakening the Linux resolver assumptions.
- **Multi-host LAN sharing** — optionally bind `routa-caddy` to a LAN address
  and document how other devices can resolve local sites against the dev
  machine. Useful for phone/tablet testing.

### P3 — extensibility and larger UX work

- **PHP extension variants** — `routa php ext list <ver>` exists today for the
  compiled-in extension set. Add finer-grained variant selection for users who
  need a different set, or publish more shared extensions beside Xdebug and
  pcov.
- **Caddy admin API integration** — drive site changes via the admin API instead
  of file fragments plus reloads for faster, more atomic updates.
- **Web dashboard** — add a small local web UI in addition to the TUI for users
  who prefer browser-based inspection and actions.

### Not planned

- **Nginx config compatibility** — Routa should not try to execute or translate
  arbitrary Valet/Herd Nginx snippets. A migration diagnostic can point out
  unsupported custom Nginx config, but Caddy remains the routing layer.
- **Herd manifest compatibility** — `herd.yml`, Forge integration, Expose
  sharing, and Herd Pro service workflows are Herd-specific product surfaces,
  not Routa compatibility targets.
- **Node version management** — Herd's `isolate-node`/NVM behavior is outside
  Routa's current site-serving scope. Dev-server proxying remains the supported
  Node workflow.
- **GUI app** — explicit project rejection from day one.
- **Auto-updating the binary in place** — leave to OS package managers
  (`routa-bin`, future packages) and `git pull && bash install.sh`.
