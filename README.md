<h1 align="center">
  <img src="assets/media/logo-full.svg" alt="routa" width="520">
</h1>

routa is a local-development server for PHP, static, and proxied dev-server
projects under `.test` domains with local HTTPS. It runs on Linux, and on
Apple Silicon Macs as a beta.

It gives you a fast terminal workflow for local sites: track a directory, link
a project, ignore stale tracked sites, pin PHP versions per site, proxy
frontend dev servers, and inspect the
whole stack with one doctor command. routa uses Caddy, systemd user services,
systemd-resolved, and its own PHP builds instead of running its own
long-lived daemon.

## What routa manages

- `.test` DNS through a local DNS responder
- HTTPS through Caddy's local CA
- PHP-FPM per installed PHP version
- Per-site PHP isolation for browser requests
- PHP and Composer CLI proxies that use the right project PHP
- Static sites and reverse proxies for frontend dev servers
- Optional Redis and Mailpit user services for local app dependencies
- systemd user services for Caddy, DNS, and PHP-FPM

## Platform Support

routa targets Linux desktops with systemd user services and systemd-resolved.
It serves local sites under `.test`, binds Caddy to localhost, and manages PHP
through its own builds under `~/.local/share/routa/php/`.

On macOS (beta), routa runs on Apple Silicon Macs. See
[macOS (beta)](#macos-beta) for what differs.

Intentionally out of scope: a GUI app, automatic in-place binary updates,
non-systemd init systems, and arbitrary local TLDs. Tagged GitHub
releases include Linux binary archives for package managers, and cloned
checkouts can still build locally with `git pull && bash install.sh`.

## Install

On Arch-based systems, install the binary package after it is published to AUR:

```bash
paru -S routa-bin
```

On an Apple Silicon Mac, install with Homebrew (this also installs Caddy):

```bash
brew install scottzirkel/routa/routa
```

Install from a cloned checkout:

```bash
git clone https://github.com/scottzirkel/routa.git
cd routa
bash install.sh
```

The script builds routa and symlinks `./routa` into `~/.local/bin/`. Run it as
yourself, not with `sudo`. Re-running picks up the latest local build because
the symlink does not move. After the first run, `routa <command>` works from any
directory.

If `~/.local/bin` is not on your `$PATH`, the script tells you and prints the
line to add to your shell rc.

## Quick start

```bash
routa init                      # diagnose host resolver and required binaries
routa install                   # provision services on alt ports (DNS :1053, :8080/:8443)
routa php install 8.5           # fetch a PHP build
routa track ~/code              # any subdir becomes <subdir>.test and *.<subdir>.test
routa track ~/apps --root dist  # every child serves its own dist/ dir
routa link                      # link the current dir as <basename>.test

# When ready:
routa cutover                   # swap onto :80/:443 + route *.test through routa
routa cutover --rollback        # reverse it
```

## Daily commands

```
routa                           # interactive dashboard (see TUI below)
routa status                    # flat table — all sites + resolved settings
routa status --json             # agent-friendly JSON list of resolved sites
routa list                      # alias for routa status
routa open [name]               # xdg-open https://<name>.test (port-aware)
routa logs <name>               # tail Caddy access + PHP errors for one site
routa doctor [--probe] [--json] # health check; --probe also HEADs every site
routa reload                    # re-detect docroots, regen fragments, reload Caddy
routa restart [unit]            # restart all routa services or one named unit
routa restart php [version]     # restart all PHP-FPM units, or one PHP version

routa php -v                    # run selected routa PHP for this directory/site
routa composer install          # run Composer using selected routa PHP
routa which-php                 # print selected routa PHP binary
routa php list / use / rm
routa php ini show [8.4] / path [8.4] / edit [8.4]
routa php ini set 8.4 memory_limit 512M
routa php ini set 8.4 upload_max_filesize 128M
routa php ini set 8.4 post_max_size 128M
routa php ext list [8.4]
routa php xdebug install [8.4] / on [8.4] / off [8.4] / status [8.4]
routa php pcov install [8.4] / on [8.4] / off [8.4] / status [8.4]
routa php shim install / uninstall / status
routa track / untrack / ignore / unignore / link / unlink / alias / unalias / isolate / secure
routa proxy <name> <port>       # reverse-proxy <name>.test → 127.0.0.1:<port>
routa dev [name]                # run a detected dev server and proxy it
routa workspace add <name>      # git worktree of this site at <site>-<name>.test
routa workspace add <name> --run "npm run build" --start   # plus setup and actions
routa workspace list [--json] / rm <name> / fix <name> / prune [--dry-run]
routa workspace setup <name> / start <name> / stop <name> / actions <name> / logs <name> <action>
routa redis start [--port 6380] / stop / restart / status
routa mail start on 8026 --smtp-port 1026 / stop / restart / status / proxy
routa db start mariadb 11.4 on 3307
routa db start mysql 8.0 affiliate-platform on 3309 --user affiliate --password secret
routa db credentials mysql 8.0 affiliate-platform --user affiliate --password new-secret
routa db start postgres 16 on 5433
routa search start meilisearch 1.12 on 7701
routa search start typesense 28 on 8109
routa storage start minio RELEASE.2026-05-01T00-00-00Z on 9002 --console-port 9003
routa version                   # print version, commit, build date
```

Read-only listings take `--json` for scripts and coding agents: `routa status`,
`routa doctor`, `routa php list`, `routa db list`, `routa search list`,
`routa storage list`, `routa workspace list`, `routa workspace actions`, and
`routa version`. An empty list prints `[]`. Saved database passwords are never
included. `routa workspace add --json` and `routa workspace setup --json` print
their progress to stderr and a summary to stdout.

`park` and `unpark` are aliases for `track` and `untrack` for Valet users.

## Health checks

`routa doctor` checks user services, Caddy ports, routa DNS, and the detected
cutover state. Add `--probe` to send a HEAD request to every configured site.

For scripts and bug reports, `routa doctor --json` emits a stable top-level
shape:

```json
{
  "services": [],
  "network": {},
  "dns": {},
  "cutover": {},
  "site_probes": []
}
```

`site_probes` is omitted unless `--probe` is used.

## PHP CLI proxies

routa keeps browser PHP isolation and shell PHP selection separate.
`routa isolate <site> <version>` controls PHP-FPM for browser
requests. For terminal commands, use routa's proxies from inside a project:

```bash
routa which-php
routa php artisan test
routa composer install
```

The proxy resolves the current directory to a routa site, uses that site's
isolated PHP version when present, and otherwise falls back to `routa php use`.
If multiple sites point at the same directory with different PHP versions, routa
fails instead of guessing.

## PHP ini settings

Each installed PHP version can have local ini overrides. Settings are stored in
`~/.config/routa/php/<version>/php.ini`, rendered into that version's PHP-FPM
pool, and applied by restarting only that PHP-FPM service.

routa applies Laravel-friendly FPM defaults before user overrides: larger upload
limits, higher `max_input_vars`, realpath cache tuning, and OPcache sized for
framework apps while still validating timestamps for local development.

```bash
routa php ini set 8.4 memory_limit 512M
routa php ini set 8.4 upload_max_filesize 128M
routa php ini set 8.4 post_max_size 128M
routa php ini show
routa php ini edit
routa php ini unset 8.4 memory_limit
```

`show`, `path`, and `edit` infer the current/default PHP version when no
version is provided. `set` and `unset` keep the version explicit so key/value
arguments stay unambiguous.

### Per-site settings

Add `--site <name>` to change a setting for one project's web requests only:

```bash
routa php ini set --site affiliate upload_max_filesize 200M
routa php ini show --site affiliate
routa php ini unset --site affiliate upload_max_filesize
routa php ini edit --site affiliate
```

The setting belongs to the project folder, not the one name. Every site
served from that folder gets it, such as `affiliate.test` and
`api.affiliate.test`, and so do its workspaces. A workspace can also have
settings of its own, which win over its parent's. The settings go into each
site's PHP-FPM pool on top of the PHP version's, and they stay when the site
moves to another PHP version. They apply to web requests only; `routa php`
uses the PHP version's settings. Extensions are per PHP version, so load
those through [conf.d](#adding-your-own-extensions-and-settings).

### Upgrading to a new PHP version

Settings belong to a PHP version, so 8.6 does not see 8.5's. The first
`routa php install` of a new minor version copies the settings and conf.d
files of the newest older version that has any, and prints what it copied.
Patch upgrades, such as 8.5.8 to 8.5.13, keep everything as it is.

Extension lines come across commented out. A compiled extension only loads in
the PHP version it was built for, so point them at a build for the new
version, then uncomment them.

To copy settings by hand, for example to a version that was installed before
you moved to it:

```bash
routa php ini copy 8.5 8.6
```

## Per-site environment

For PHP sites, routa keeps each site on its own PHP-FPM socket:

```bash
APP_ENV=local
DB_DATABASE=my_app
```

Routa does not copy project `.env` values into PHP-FPM config. Your framework
or application reads its own `.env`, so editing values such as `DB_DATABASE`
does not require `routa reload`.

For frameworks that need explicit server variables, add `.routa-env.php` to
the project root:

```php
<?php

return [
    '*' => [
        'WEBSITE_NAME' => 'Local',
    ],

    'app' => [
        'APP_CONTEXT' => 'primary',
    ],
];
```

Routa reads this file on each PHP request and copies matching entries into
`$_SERVER`. The `*` entry applies to every site served from the project, and
the site-name entry, such as `app` for `app.test`, overrides or extends it.
For Valet migration compatibility, `.valet-env.php` uses the same format when
`.routa-env.php` is absent.

## PHP builds

`routa php install` downloads routa's own PHP builds from the
[`php-builds`](https://github.com/scottzirkel/routa/releases/tag/php-builds)
release and checks each download against the release's `SHA256SUMS`. A GitHub
workflow builds them with [static-php-cli](https://github.com/crazywhalecc/static-php-cli),
checks php.net every week, and publishes new patch releases as they come out.
Today it builds PHP 8.5 for Linux, and 8.4 and 8.5 for Apple Silicon Macs.
Every library in a build is compiled from source at its newest release,
including OpenSSL 4.

Both the CLI and PHP-FPM can load shared extensions, such as Xdebug, pcov, or
one you build yourself. That needs three libraries from the system: glibc,
`libstdc++`, and `libgcc`. Every glibc-based Linux desktop has them. Everything
else is built into the binaries.

The older static-php.dev `gnu-bulk` builds stopped updating in July 2026. routa
still installs the versions that channel has, such as 8.4.20, when routa has no
build of its own for them. Those builds cannot load shared extensions in
PHP-FPM; see [below](#older-static-phpdev-builds-cannot-load-shared-extensions).

## PHP extensions

Most extensions are compiled into the PHP binary: the same set as the
static-php.dev `gnu-bulk` builds, minus IMAP, which PHP itself dropped in 8.4.
The list lives in `scripts/php-extensions.txt`. routa lists what is available:

```bash
routa php ext list
```

When no version is provided, routa uses the PHP version selected for the current
directory or the default PHP version. Pass an explicit version, such as
`routa php ext list 8.5`, to inspect a different installation.

### Adding your own extensions and settings

Put extra `.ini` files in `~/.config/routa/php/<minor>/conf.d/`, for example
`~/.config/routa/php/8.5/conf.d/`. routa adds them, in file name order, after
its own settings for both the CLI and PHP-FPM, so you can load extensions
without touching routa's files:

```ini
; ~/.config/routa/php/8.5/conf.d/20-swoole-extra.ini
extension = /home/me/php-ext/8.5/my_extension.so
```

`extension=` and `zend_extension=` lines add up. Any other setting replaces
routa's value for that key. The folder is per minor version because a compiled
extension works with every patch release of the PHP minor it was built for.
`routa php` picks up changes on its next run; restart PHP-FPM with
`routa restart php 8.5` for sites.

## Xdebug

`routa php install <version>` installs a Routa-managed Xdebug shared extension
next to the exact PHP version when an artifact is published for that PHP
release. Xdebug defaults to off, and toggling later only edits Routa's
per-version ini plus restarts that PHP-FPM service:

```bash
routa php xdebug install
routa php xdebug on
routa php xdebug status
routa php xdebug off
```

`on` defaults to Xdebug 3 settings: `xdebug.mode=debug,develop`,
`xdebug.start_with_request=yes`, `xdebug.client_host=127.0.0.1`, and
`xdebug.client_port=9003`. When no version is provided, routa uses the PHP
version selected for the current directory or the default PHP version. Pass an
explicit version, such as `routa php xdebug on 8.4`, to manage a different
installation. `status` reports the managed `zend_extension` path when Xdebug is
available. `routa php xdebug install [version]` can fetch the extension later
without reinstalling PHP if the artifact was not available during the original
PHP install.

With routa's own builds, Xdebug also loads into PHP-FPM, so step debugging works
for browser requests as well as the CLI.

Note that the default mode deliberately leaves out `coverage` — routa hands code
coverage to pcov instead. See below.

## pcov

`routa php install <version>` also installs a Routa-managed pcov shared
extension, the low-overhead code coverage driver PHPUnit prefers over Xdebug.
Unlike Xdebug it defaults to **on**, because a loaded pcov costs nothing until a
coverage run starts it:

```bash
routa php pcov status
routa php pcov off
routa php pcov on
```

pcov is enabled for the CLI and pinned off for PHP-FPM. Coverage is a test
runner concern, and in FPM pcov would index every request's files for nothing —
so `routa php` and `routa composer` get `pcov.enabled=1` while the FPM pools get
`pcov.enabled=0` from the same per-version ini. Pass `--fpm` to `routa php pcov
on` to enable it everywhere, or set the value by hand with `routa php ini set
8.4 pcov.enabled 1` to override both defaults.

Because PHPUnit selects pcov ahead of Xdebug whenever both are loaded, running
`routa php vendor/bin/phpunit --coverage-text` picks up pcov with no further
configuration. Turning pcov off hands coverage back to Xdebug, which then needs
`coverage` added to `xdebug.mode`. Restrict what pcov scans per project with
`pcov.directory` in `phpunit.xml` rather than routa's ini — routa's is shared by
every site on that PHP version.

### Older static-php.dev builds cannot load shared extensions

routa's own builds load shared extensions in both the CLI and PHP-FPM, so this
section only applies to versions installed from static-php.dev, such as 8.4.20.

The upstream `gnu-bulk` PHP builds link glibc **statically**, and Linux cannot
`dlopen` into such a binary. Those builds therefore cannot load pcov, Xdebug, or
any other shared extension no matter how php.ini is configured — the `.so` is
installed and simply never loads.

`routa php pcov status` reports this directly:

```
loadable   false
cli        ~/.local/share/routa/php/8.4/bin/php
```

To fix it, put a dynamically-linked CLI at `bin/php-dynamic` beside the stock
`bin/php` for that version. routa prefers `php-dynamic` for `routa php` and
`routa composer` whenever it exists, and `routa php install` never overwrites
it, so it survives reinstalls. `php-fpm` is untouched: it keeps serving sites
from the stock static binary, which is also why pcov defaults to CLI-only.

Build one with static-php-cli, matching the extension set in the channel's
`README.txt` so the CLI and FPM binaries agree:

```bash
git clone --depth=1 --branch 2.8.5 https://github.com/crazywhalecc/static-php-cli.git
cd static-php-cli
bin/spc-gnu-docker download --with-php=8.4.20 --for-extensions="<exts>,pcov" --prefer-pre-built
bin/spc-gnu-docker build "<exts>" --build-cli --build-shared=pcov
cp buildroot/bin/php ~/.local/share/routa/php/8.4.20/bin/php-dynamic
```

## Making scripts and editors use routa's PHP

`routa php` and `routa composer` are proxies: they only apply when you type
`routa` first. A shell alias such as `alias php="routa php"` looks like it fixes
that, but aliases exist only inside an interactive shell. Anything with a
`#!/usr/bin/env php` line — `vendor/bin/pest`, `vendor/bin/phpunit`, `composer`,
your editor's test runner — never sees it and silently runs whatever `php` your
`PATH` finds first, usually the system PHP with a different version and
extension set than the one serving your sites.

`routa php shim install` writes a real `php` executable into `~/.local/bin` that
forwards to `routa php`, so those scripts resolve to the same PHP routa runs:

```bash
routa php shim install
routa php shim status
```

Because it is a file rather than an alias, it applies everywhere — scripts,
editors, subprocesses. It still resolves the version per directory, so a site
pinned to 8.3 gets 8.3. Once installed, an `alias php="routa php"` is redundant.

`status` reports which `php` scripts will actually run and warns when something
earlier on your `PATH` shadows the shim. `uninstall` removes it, and neither
command touches a `php` that routa did not create unless you pass `--force`.

## Custom docroot

Auto-detection picks PHP `public/`, PHP at the root, static `public/`, then
`dist/`/`out/`/`build/`/`_site/`, then the dir itself. Override when the
heuristic gets it wrong:

```bash
cd ~/code/some-vite-app
routa link --root dist          # serves dist/ instead of the autodetect's choice
```

Tracked directories can also apply the same root override to every immediate
child:

```bash
routa track ~/apps --root dist  # app.test serves ~/apps/app/dist
```

Routa serves wildcard subdomains for each site. If `app.test` exists,
`api.app.test` and any other `*.app.test` host route to the same site unless
that subdomain is explicitly linked or aliased.

## Site aliases

Use aliases when several `.test` names should serve the same site config:

```bash
routa alias app api             # api.test uses app.test's source/proxy/PHP config
routa unalias api
```

Aliases follow the target site when its root, proxy target, PHP version, or
HTTPS setting changes.

## Valet-compatible drivers

Routa supports Valet-style PHP drivers for unusual project layouts. Put a
project-specific `LocalValetDriver.php` in the project root, or global drivers
named `*ValetDriver.php` in `~/.config/routa/Drivers/`. During migration,
Routa also checks Valet's `~/.config/valet/Drivers/` directory.

Drivers use Valet's method contract:

```php
serves($sitePath, $siteName, $uri)
isStaticFile($sitePath, $siteName, $uri)
frontControllerPath($sitePath, $siteName, $uri)
```

`LocalValetDriver.php` can make a project a PHP site even without a detected
`index.php`. Global drivers are used for sites Routa already detects as PHP.
Routa's built-in detector remains the fallback behavior.

## Shell completion

Cobra ships completion for bash/zsh/fish/powershell. Generate and source:

```bash
# zsh — drop into your fpath
mkdir -p ~/.zsh/completion
routa completion zsh > ~/.zsh/completion/_routa
# add to ~/.zshrc once: fpath+=~/.zsh/completion && autoload -U compinit && compinit

# bash
routa completion bash > ~/.local/share/bash-completion/completions/routa

# fish
routa completion fish > ~/.config/fish/completions/routa.fish
```

## Proxying dev servers

For Vite, Next, Astro, Rails, etc. — anything you'd normally hit at `localhost:<port>`:

```bash
npm run dev                     # Vite on :5173
routa proxy myapp 5173          # myapp.test → 127.0.0.1:5173, with HTTPS + WebSockets
```

Targets accept `5173` (assumed `127.0.0.1:5173`), `:5173`, or `host:5173`. Caddy auto-handles
WebSocket upgrades, so HMR works.

### Vite TLS certificates

Vite integrations that auto-detect local TLS often look in Valet or Herd
certificate directories. routa uses Caddy's local CA instead, so point Vite at
the Caddy-issued certificate for your `.test` host:

```js
import fs from 'node:fs'
import { homedir } from 'node:os'
import { defineConfig } from 'vite'

const host = 'myapp.test'
const certDir = `${homedir()}/.local/share/caddy/certificates/local/${host}`

export default defineConfig({
  server: {
    host,
    hmr: { host },
    https: {
      key: fs.readFileSync(`${certDir}/${host}.key`),
      cert: fs.readFileSync(`${certDir}/${host}.crt`),
    },
  },
})
```

On a Mac, Caddy's folder is `~/Library/Application Support/Caddy` rather than
`~/.local/share/caddy`.

The Caddy root certificate lives at
`~/.local/share/caddy/pki/authorities/local/root.crt` and is installed into the
system trust store by `routa install`. routa asks Caddy's internal issuer for
per-site certificates that are valid for 396 days, with a 730-day local
intermediate certificate.

## Running dev servers

For process-backed apps, `routa dev` starts the app's normal dev server, waits
for the port, and registers the same WebSocket-friendly reverse proxy. When
the dev server stops, routa removes the proxy and puts back whatever the site
was before, such as a tracked static site or a linked site's docroot and PHP
version:

```bash
cd ~/code/myapp
routa dev                       # package.json dev, Rails, Phoenix, or Django
routa dev api                   # serve as api.test instead of the directory name
routa dev reverb --port 8080 -- php artisan reverb:start --host=127.0.0.1 --port=8080
routa dev --name custom --port 3000 -- ./scripts/start-web
```

Detected defaults include package manager `dev` scripts, Rails on :3000,
Phoenix on :4000, and Django on :8000. Pass `--port` for commands that do not
print or bind a predictable port.

### PHP sites

Inside a PHP site, `routa dev` does not proxy anything. PHP-FPM keeps serving
the site, and routa runs the app's dev command beside it with the site's PHP
version on `PATH`:

- Laravel apps that have an `artisan dev` command run `php artisan dev`.
- Anything else with a package.json `dev` script runs it, usually Vite.

Ctrl+C interrupts the dev server rather than killing it, so Laravel's Vite
plugin can delete `public/hot` on the way out. A leftover hot file would point
the site at a Vite server that is no longer running.

## Workspaces

A workspace is a git worktree of a site with its own `.test` domain, so
several branches, or several coding agents, can run the same app side by side.

```bash
cd ~/code/shop
routa workspace add 5194                    # ~/code/shop-worktrees/5194 with its own copy of the database
routa workspace add login --branch fix/login --from HEAD
routa workspace add 5195 --database empty   # fresh database, migrated
routa workspace add 5292 --run "npm run build"   # build once the workspace is ready
routa workspace start 5292                  # start its actions, such as a queue worker
routa workspace list
routa workspace rm 5194 --drop-database
routa workspace fix 4885 --dry-run          # what a hand-made worktree is missing
routa workspace prune --dry-run             # test databases left by removed worktrees
```

Workspace commands act on the site whose git repository holds the current
folder. From anywhere else, name the site with `--site`, as in
`routa workspace rm 5194 --site shop`.

`add` creates the worktree in a folder beside the repository named for it,
such as `~/code/shop-worktrees/5194`, so workspaces stay apart from the other
folders in `~/code`. routa does not serve that folder as a site of its own,
and `rm` deletes it once its last workspace is gone. Worktrees made before
this layout keep working where they are. The workspace is served at
`https://shop-5194.test`, with the parent's docroot, PHP version, and HTTPS
setting. Wildcard hosts cover the app's subdomains, such as
`app.shop-5194.test`. The new branch starts from the remote's main branch,
fetched first, so a workspace never carries whatever unmerged branch the main
checkout has open. Pass `--from HEAD` to start from that branch instead, or
`--from <ref>` for any other. routa then:

- Copies the parent's ignored files that a working copy needs: `.env` and
  `.env.testing`, dependencies (`vendor/` and `node_modules/` at any depth),
  everything ignored under `public/` except `public/hot` (built and published
  assets, and the `public/storage` link), keys in `storage/`, `auth.json`, and
  local agent instructions (`.ai/`, `CLAUDE.local.md`, `AGENTS.local.md`).
  `AGENTS.local.md` and `CLAUDE.local.md` become links to the parent's file
  rather than copies, so an edit in the parent reaches every worktree. Name
  anything else with `--copy <path>`. Caches, logs, backups, lock files,
  local data, and other worktrees stay behind. The copy uses copy-on-write
  (`cp --reflink=auto`), so on btrfs or XFS it takes no extra disk until files
  change.
- Renames the site's hosts in the new `.env`, so `APP_URL=https://shop.test`,
  `SESSION_DOMAIN=.shop.test`, and `API_URL=https://api.shop.test` all move to
  `shop-5194`. Other hosts are left alone.
- Gives the workspace its own database, read from the parent's `.env`, with
  `--database`:
  - `clone` (the default) copies the parent's MySQL, MariaDB, Postgres, or
    SQLite database into a new one named `<database>_<name>`, such as
    `shop_5194`. A name ending in `_main` swaps that ending for the
    workspace name, so `aff_main` becomes `aff_5194`. A SQLite file is copied
    to the same place in the worktree.
  - `empty` creates that database empty and runs `php artisan migrate`.
- Gives the workspace its own test databases in its copy of `.env.testing`,
  unless the site shares them (see
  [Shared test databases](#shared-test-databases)).
  Test databases are created on the fly, so they are only
  renamed: every database name gets the workspace name, so `testing` becomes
  `testing_5194` and `affiliate_testing` becomes `affiliate_testing_5194`.
  Laravel's parallel copies follow as `testing_5194_test_1`. A `.env.testing`
  that git tracks is left alone.
- Gives the workspace Redis keys of its own, in `.env` for the app and in
  `.env.testing` for its tests. See [Redis in workspaces](#redis-in-workspaces).

Workspaces never share the parent's database, so a migration, `migrate:fresh`,
or seeder run in a workspace cannot change the parent's data. When routa
cannot give a workspace its own database, for example because `.env` uses
`DB_URL` or a `DB_CONNECTION` routa does not support, `add` refuses before
creating anything. `routa workspace list` marks any worktree whose `.env`
still points at the parent's database, whose `.env.testing` still names the
parent's test databases, or whose `.env` shares the parent's Redis keys, such
as one an agent created by hand. A Laravel worktree shares them when it uses
the same database numbers and the same `REDIS_PREFIX` (or Laravel's default
for it) as the parent; any other worktree, when it uses the same numbers.
`routa workspace fix <name>` gives it keys of its own.

Cloning uses the credentials in the parent's `.env`. A MySQL or MariaDB copy
never leaves the server: routa creates the tables from a schema-only dump,
copies each table's rows with `INSERT … SELECT`, adds triggers last so they do
not fire on copied rows, and compares row counts. Generated columns are left
out of the copy, since the server computes them. Postgres is copied with
`pg_dump`. For a routa-managed server, routa prefers the tools shipped with
that version.

`rm` removes the worktree and stops serving it. git refuses when the worktree
has changes or untracked files unless you pass `--force`; ignored files such as
`vendor/` do not count. The branch is kept. The workspace's dev database is kept
unless you pass `--drop-database`; routa never drops the parent's, one that
another worktree or routa site still names in its `.env`, or a test database
that another checkout's `.env.testing` names (or one of its `_test_N` copies).
A SQLite file goes with the worktree.

`--drop-database` also clears the workspace's own Redis keys:

- It empties the workspace's own Redis databases: the `REDIS_DB`,
  `REDIS_CACHE_DB` and other `REDIS_*_DB` numbers its `.env` and
  `.env.testing` set, so the next workspace given those numbers starts empty.
  routa keeps a number that the main checkout, another worktree or a routa
  site also sets, Laravel's defaults 0 and 1, and any value that is not a
  plain number.
- For a Laravel app, it deletes the keys under the workspace's own prefixes,
  `REDIS_PREFIX`, `HORIZON_PREFIX` and any other `REDIS_*_PREFIX`, in each
  other database its `.env` and `.env.testing` use, counting the defaults 0
  and 1. It finds them with `SCAN` and removes them with `UNLINK`, so other
  keys in the database stay. routa keeps a prefix when the main checkout,
  another worktree or a routa site uses the same prefix, or one that overlaps
  it, in the same database.

It never clears a Redis on another machine, on the standard port, or set with
`REDIS_URL`. Each database emptied prints a line such as
`→ cleared Redis database 37 on 127.0.0.1:6380`, each prefix cleared a line
such as `→ cleared Redis prefix {shop-5194} in databases 0, 1 on
127.0.0.1:6380 (42 keys)`, and each one kept says why. Without
`--drop-database`, `rm` lists the numbers and prefixes it left alone.

After removing the worktree, `rm` drops the test databases that removed
worktrees left behind, including this one's. `routa workspace prune` does the
same on demand, for worktrees removed another way, such as with
`git worktree remove`; `--dry-run` only lists them. A test database counts as
left behind when it is named after one of the test databases in the main
checkout's `.env.testing` plus a worktree name, such as `testing_4764`, and no
current worktree has that name. Its `_test_N` copies go with it. Several checks
keep cleanup away from anything else:

- It only looks at servers the tests connect to, which routa learns by booting
  the main checkout's app with `APP_ENV=testing`. Read-only and production
  connections are ignored.
- The server must be on this machine, not on a service's standard port, and
  already hold the main checkout's test database or its copies.
- The main checkout's own test databases, any database a routa site's or
  worktree's `.env` or `.env.testing` names, and any database with an open
  connection are never dropped.

### Redis in workspaces

What a workspace gets depends on the app:

- **A Laravel app that uses Redis** gets key prefixes of its own and keeps
  the parent's Redis database numbers. routa counts an app as Laravel when it
  has an `artisan` file and `composer.json` requires `laravel/framework`. It
  uses Redis when the parent's `.env` or `.env.testing` sets any `REDIS_` key.
- **Any other app that uses Redis** gets Redis database numbers of its own,
  since it does not read `REDIS_PREFIX`.
- **An app that does not use Redis** gets no Redis lines at all.

For a Laravel app, each file gets `REDIS_PREFIX`, which every key goes under,
cache, queue, and session keys included. It also gets `HORIZON_PREFIX` when
`composer.json` requires `laravel/horizon` or the parent's file already sets
it, and any other `REDIS_*_PREFIX` the parent's file sets. Each one is made
from the parent's value in the same file:

- A value in braces, a Redis cluster hash tag, gets the workspace name inside
  them: `{shop}` becomes `{shop-5194}`.
- Any other value gets the name in front: `shop-database-` becomes
  `5194_shop-database-`. With the name first, one workspace's keys stay apart
  from the parent's and from every other workspace's.
- A file without the key starts from Laravel's default for its `APP_NAME`,
  such as `shop-database-` for `REDIS_PREFIX` and `shop_horizon:` for
  `HORIZON_PREFIX`. Without `APP_NAME`, Laravel uses `laravel`.

The prefixes keep each checkout's keys apart, but every checkout still shares
the same databases. A flush empties a whole database, so `cache:clear` with a
Redis cache, or a test that flushes Redis, empties every checkout's cache in
that database, the parent's included. Queues and Horizon in two checkouts
stay apart, since their keys carry the prefix.

For any other app, `REDIS_DB`, `REDIS_CACHE_DB`, and any other `REDIS_*_DB`
the parent sets get numbers no other checkout uses, picked from the top down,
one set for `.env` and another for `.env.testing`. This needs routa's Redis,
which has 64 databases (four per workspace); other Redis servers are assumed
to have 16.

Workspaces made by an older routa, with Redis database numbers of their own,
keep working as they are.

### Setup steps

A site can list setup steps that every new workspace gets, in `.routa.json` in
its main checkout, next to `.routa-env.php`:

```json
{
  "workspace": {
    "services": ["redis", "meilisearch:1.12"],
    "run": ["npm run build", "composer test:setup"],
    "actions": {
      "queue": "php artisan queue:work"
    }
  }
}
```

Once the files and the database are ready, `add` runs these steps in order:

1. **Services.** Each routa service in `services` must be running: `redis`,
   `mailpit`, `meilisearch`, `typesense`, or `minio`. The last three take a
   version, such as `meilisearch:1.12`. Without one, routa uses the version
   that is running, or the only one installed. A service that is not running
   starts on the ports it already has. Services start before the worktree is
   created, so one that cannot start stops `add` before anything exists.
   Databases are not listed here: `add` copies the parent's database, so its
   server is already running.
2. **Setup commands.** Each command in `run` runs in the worktree with `sh`,
   with the site's routa PHP first on `PATH`. Node and other tools come from
   your own `PATH`, since routa does not manage Node. Commands get no input,
   so one that asks a question fails instead of waiting.
3. **Actions**, when you pass `--start`. See [Actions](#actions).

Flags add to the file for one workspace: `--service <name>` and
`--run "<command>"` can each be given more than once, and `--run` commands run
after the site's. `--no-run` skips the site's commands.

The first command that fails stops the rest. `add` keeps the workspace, since
everything before the commands worked, and exits non-zero. It names the
command, its exit code, and the end of its output, then prints the
`routa workspace setup` command that runs the failed command and the ones
after it, and the `routa workspace rm` command that removes the workspace.
`routa workspace setup <name>` runs the same steps in any existing worktree,
with the same flags.

`--json` prints progress to stderr and a summary to stdout. The summary lists
each service, each command with its exit code and how long it took (plus the
end of its output when it failed), and each action.

#### Shared test databases

By default each workspace's tests get databases of their own, such as
`testing_5194`. A site can instead have every workspace run its tests against
the parent's test databases:

```json
{
  "workspace": {
    "testDatabases": "shared"
  }
}
```

This suits a project whose test runner makes and drops its own parallel
copies, and holds a lock so only one run uses the test databases at a time.
Workspaces on different branches then share one set of test databases, which
is rebuilt when their migrations differ. The default is `"own"`.

With `"shared"`:

- `add` leaves the database names in the copied `.env.testing` as the parent
  has them. The workspace's Redis settings in that file still get their own
  prefixes or numbers.
- `list` does not warn that a worktree's tests use the parent's test
  databases.
- `fix` does not rename them.
- `rm` and `prune` never drop a database that the parent's `.env.testing`
  names, or its `_test_N` copies. That holds in the default mode too.

### Actions

Actions are commands that keep running for a workspace, such as a queue
worker. The site names them under `workspace.actions` in `.routa.json`.

```bash
routa workspace start 5292            # start all of the site's actions
routa workspace start 5292 queue      # or only the ones named
routa workspace actions 5292 [--json] # which are running
routa workspace logs 5292 queue [-f]  # their output
routa workspace restart 5292 queue    # pick up a changed command
routa workspace stop 5292             # stop them all
```

Each action runs in the worktree as a systemd user unit named
`routa-action-<site>_<action>.service`, with the site's routa PHP first on
`PATH` and the rest of `PATH` from the shell that starts it. systemd keeps its
logs and restarts it after a crash. An action that keeps crashing stops and
shows as failed, with its exit code. Actions start only when asked, with
`start` or with `add --start`, so a workspace an agent creates does not start
background processes unless asked. `rm` stops a workspace's actions before it
removes the worktree, and `prune` stops the actions of worktrees removed
another way.

A command that finishes, such as a build, belongs in `run`, not in actions.
Take care with a Vite action: a running Vite writes `public/hot`, and while
that file exists a Laravel app loads its scripts and styles from Vite instead
of the built files. Stop it before browser tests that should use the build.

### Standard ports

routa runs its own services off the standard ports (Redis on 6380, databases
on 3307 and up), so a server on a standard port, such as 3306 for MySQL,
MariaDB, and SingleStore, 5432 for Postgres, or 6379 for Redis, belongs to a
system service or someone else. Workspaces never change data there:

- `workspace add` refuses when the app's database is on a standard port,
  since it cannot copy the database without writing to that server and
  workspaces never share it. Move the app to a routa database first.
- `rm --drop-database` and test cleanup never drop anything there, and `rm`
  never empties a Redis database or clears a prefix there.
- A Redis on its standard port gets no workspace numbers, since routa cannot
  see which databases other apps use; the workspace keeps the parent's. A
  Laravel app still gets its own prefixes there, since a prefix changes no
  data.

`routa workspace fix <name>` brings a worktree made by hand, or by an older
routa, in line with what `add` sets up, changing only what is wrong. It
replaces a `vendor` or `node_modules` link into another checkout with the
worktree's own copy, copies missing working files, turns an unedited copy of
`AGENTS.local.md` or `CLAUDE.local.md` into a link, renames the parent's or
another worktree's hosts in `.env`, gives the worktree its own dev database
when it shares one or points at one that is gone, renames test databases it
shares, and gives the worktree Redis keys of its own when another checkout
shares them: prefixes for a Laravel app, which keeps its database numbers,
and free numbers for any other app. Test database names that are already the
worktree's own are kept. Run it with `--dry-run` first.

routa also serves git worktrees it did not create, such as the ones coding
agents make inside a repository. A worktree at
`~/code/shop/.claude/worktrees/login` is served at `https://shop-login.test`
after `routa reload`. Worktrees that a tracked directory already serves keep
that site.

## Redis

routa can manage a local Redis instance as a systemd user service:

```bash
routa redis start
routa redis start --port 6380
routa redis start on 6380
routa redis status
routa redis stop
```

`routa redis start` expects `redis-server` to be installed by your system
package manager. It writes `routa-redis.service`, stores Redis data under
`~/.local/share/routa/services/redis/`, and binds Redis to localhost on
`:6379` by default. Pass `--port` or `on <port>` to avoid an existing
Redis-compatible service such as Valkey.

routa's Redis offers 64 databases instead of Redis's default 16, so each
[workspace](#workspaces) of an app that is not Laravel can have its own.
Laravel workspaces share the parent's databases and use key prefixes instead;
see [Redis in workspaces](#redis-in-workspaces). Run `routa redis restart` once
to pick this up on an existing install; data is kept.

## Mailpit

routa can manage Mailpit as a systemd user service:

```bash
routa mail start
routa mail start --port 8026 --smtp-port 1026
routa mail start on 8026 --smtp-port 1026
routa mail proxy        # mail.test -> 127.0.0.1:8025
routa mail proxy inbox  # inbox.test -> configured Mailpit web port
routa mail status
routa mail stop
```

`routa mail start` expects `mailpit` to be installed by your system package
manager. It writes `routa-mailpit.service`, stores Mailpit's persistent
database under `~/.local/share/routa/services/mailpit/`, binds the web UI to
`127.0.0.1:8025`, and binds SMTP to `127.0.0.1:1025` by default. `routa mail
start`, `restart`, and `status` print both configured listen addresses.
`routa mail restart` keeps the ports Mailpit already uses unless you pass new
ones. `routa mail proxy` reads the configured web UI port, so custom `--port`
values are reflected in the generated `.test` proxy.

For project-specific inboxes, use Mailpit tags. Mailpit applies tags from the
`X-Tags` message header and from plus-addresses such as
`app+checkout@example.test`; those tags can be filtered in the Mailpit UI. A
named proxy such as `routa mail proxy checkout-mail` gives the filtered Mailpit
workflow a stable `.test` URL while keeping a single Mailpit service and SMTP
port.

## Databases

routa can manage local MariaDB, MySQL, and Postgres instances as systemd user
services. MySQL installs a routa-owned server runtime on demand:

```bash
routa db install mariadb 11.4
routa db start mariadb 11.4 --port 3307
routa db start mariadb 11.4 on 3307
routa db status mariadb 11.4
routa db stop mariadb 11.4

routa db install mysql 8.0
routa db start mysql 8.0 on 3309
routa db start mysql 8.0 affiliate-platform on 3310 --user affiliate --password secret
routa db credentials mysql 8.0 affiliate-platform --user affiliate --password new-secret

routa db install postgres 16
routa db start postgres 16 on 5433
routa db start postgres 16 reporting on 5434
routa db list
routa db repair mysql 8.0 affiliate-platform
```

Database services are version-isolated and run as systemd user services, so
they do not start, stop, or write into system database services such as
`mysql.service` or `/var/lib/mysql`. For MySQL, routa downloads Oracle's generic
Linux server archive into `~/.local/share/routa/binaries/mysql/` and uses that
routa-owned `mysqld` before considering anything from the system. If the MySQL
runtime needs OS shared libraries, routa prints the package command to install
them. The `mysql` client in MySQL 8.0's archive is linked against ncurses 5,
which current distros no longer ship. When that client cannot start, routa
links the system's ncurses 6 into the archive's own `lib/private` directory,
which only that install uses, during `routa db install` or `routa db start`.
For other engines, routa searches common versioned binary names and paths
first (`postgres-16`, `/usr/lib/postgresql/16/bin/postgres`,
`/opt/postgresql16/bin/postgres` from the AUR's versioned packages,
`mariadbd-11.4`, and similar), then falls back to the unversioned binary only when its
`--version` output matches the requested version. MySQL must resolve to an
Oracle MySQL-compatible server; a MariaDB `mysqld` binary is rejected for
`routa db ... mysql`.

By default, each database service is isolated by engine and version:
`routa-mysql@8.0.service` stores data under
`~/.local/share/routa/services/mysql/8.0/`. Add an instance name before
`on <port>` to run separate databases for separate projects on the same engine
and version, such as `routa-mysql@8.0_affiliate-platform.service` with data
under `~/.local/share/routa/services/mysql/8.0/instances/affiliate-platform/`.
routa initializes missing data directories with the distro-provided init tools
and does not delete database data.

### Stale socket locks

A database server killed without a clean shutdown leaves its socket lock, pid
file, and socket behind. The lock names the pid of the server that wrote it, and
mysqld and mariadbd refuse to start while that pid is alive — so once the kernel
recycles the pid onto an unrelated process, the lock looks live forever and the
service fails on every start.

routa checks those files before each start, both from `routa db start` and from
an `ExecStartPre=` line in the unit, so a systemd restart recovers on its own. A
file is only cleared when its pid is gone or belongs to a process that is not
this instance's server; files held by a live server are always left alone. Each
database unit also carries `StartLimitIntervalSec=60` and `StartLimitBurst=5`,
so a server that cannot start lands in `failed` after a few attempts instead of
restarting indefinitely.

`routa doctor` reports stale runtime files on an inactive database service and
flags any unit systemd has restarted repeatedly. To clear them by hand:

```bash
routa db repair mysql 8.0 affiliate-platform
```

Units written before this check gain it the next time `routa db start` runs for
that instance.

MySQL starts with an empty local `root` password for routa management. Pass
`--user` and `--password` to `install` or `start` to save application
credentials for an instance; when the service is running routa creates or
updates that local app user and grants it privileges. Use
`routa db credentials mysql <version> [instance] --user <user> --password <password>`
to rotate credentials later. Saved credentials are stored with file mode `0600`
under the instance config directory and are applied on the next start if the
service is currently stopped. routa does not manage the MySQL `root` account as
an application user.

Common MySQL paths:

| | |
|---|---|
| Runtime | `~/.local/share/routa/binaries/mysql/<version>/` |
| Default instance data | `~/.local/share/routa/services/mysql/<version>/` |
| Named instance data | `~/.local/share/routa/services/mysql/<version>/instances/<name>/` |
| Named instance config | `~/.config/routa/services/mysql/<version>/instances/<name>/my.cnf` |
| Named instance credentials | `~/.config/routa/services/mysql/<version>/instances/<name>/credentials.json` |

## Search

routa can manage Meilisearch and Typesense as version-isolated search services:

```bash
routa search install meilisearch 1.12
routa search start meilisearch 1.12 on 7701
routa search proxy meilisearch 1.12 search
routa search status meilisearch 1.12

routa search install typesense 28
routa search start typesense 28 on 8109
routa search proxy typesense 28 typesense
routa search list
```

Search services expect a matching system binary. Data is stored under
`~/.local/share/routa/services/meilisearch/<version>/` or
`~/.local/share/routa/services/typesense/<version>/`. `routa search install`,
`start`, `status`, and `list` include the configured listen port in their
output.

## Object storage

routa can manage MinIO as a version-isolated S3-compatible local service:

```bash
routa storage install minio RELEASE.2026-05-01T00-00-00Z
routa storage start minio RELEASE.2026-05-01T00-00-00Z on 9002 --console-port 9003
routa storage proxy minio RELEASE.2026-05-01T00-00-00Z minio
routa storage status minio RELEASE.2026-05-01T00-00-00Z
routa storage list
```

MinIO data is stored under `~/.local/share/routa/services/minio/<version>/`.
`routa storage install`, `start`, and `status` print the configured API and
console listen addresses, and `routa storage list` includes the configured ports
for each installed MinIO version.
The generated environment file sets local development credentials
`MINIO_ROOT_USER=routa` and `MINIO_ROOT_PASSWORD=routa-local-dev`.

## Backing up stateful services

Stateful optional services keep data under `~/.local/share/routa/services/`.
Configuration needed to recreate ports, credentials, and service settings lives
under `~/.config/routa/services/` and
`~/.config/systemd/user/routa-*.service`.

For file-level backups, stop the target service first, then copy its data and
matching config directories. Use `routa db list`, `routa search list`, and
`routa storage list` to confirm installed versions, instance names, ports, and
data paths before archiving. For live database exports, prefer the engine's
native dump tools (`mysqldump`, `mariadb-dump`, or `pg_dump`) against the
configured localhost port instead of copying a running data directory.

Important paths:

| Service | Data | Config |
|---|---|---|
| Redis | `~/.local/share/routa/services/redis/` | `~/.config/routa/services/redis/` |
| Mailpit | `~/.local/share/routa/services/mailpit/` | systemd unit only |
| MariaDB | `~/.local/share/routa/services/mariadb/<version>/[instances/<name>/]` | `~/.config/routa/services/mariadb/<version>/[instances/<name>/]` |
| MySQL | `~/.local/share/routa/services/mysql/<version>/[instances/<name>/]` | `~/.config/routa/services/mysql/<version>/[instances/<name>/]` |
| Postgres | `~/.local/share/routa/services/postgres/<version>/[instances/<name>/]` | `~/.config/routa/services/postgres/<version>/[instances/<name>/]` |
| Meilisearch | `~/.local/share/routa/services/meilisearch/<version>/` | systemd unit only |
| Typesense | `~/.local/share/routa/services/typesense/<version>/` | systemd unit only |
| MinIO | `~/.local/share/routa/services/minio/<version>/` | `~/.config/routa/services/minio/<version>/` |

## TUI

`routa` opens a Bubble Tea dashboard with subdomain grouping, live HTTP probes,
health status, optional service status, log previews, filters, sorting,
collapsible groups, and per-site actions. `routa tui` remains as a hidden
compatibility alias.

| key | action |
|---|---|
| `j`/`k` or ↑/↓ | navigate |
| `g` / `G` | top / bottom |
| `pgup` / `pgdn` | page |
| `o` / Enter | open the highlighted site in the browser |
| `l` | tail logs for the highlighted site (Caddy access + PHP errors) |
| `r` | reload state and re-probe all sites |
| `a` | toggle auto-refresh |
| `z` | cycle sort: name → problems → latency → kind |
| Space | collapse / expand the selected parent group |
| `[` / `]` | select an optional service in the inspector |
| `v` | start or stop the selected optional service after confirmation |
| `V` | restart the selected optional service after confirmation |
| `/` | name search; type, Enter to lock, Esc to clear |
| `s` | cycle HTTPS filter: all → secure → insecure |
| `t` | cycle kind filter: all → php → static → proxy |
| `c` | cycle status filter: all → 2xx → 3xx → 4xx → 5xx → err → pending |
| `m` | toggle missing-docroot only |
| `!` | toggle problems-only view |
| `u` | unlink the highlighted explicit link after confirmation |
| `S` | toggle HTTPS for the highlighted explicit link after confirmation |
| `R` | change or clear the highlighted site's root override |
| `?` | show the full keymap |
| `x` | clear all filters |
| `q` / Ctrl-C | quit |

Layout reflows with the terminal — narrow widths drop KIND, LAT, DOCROOT in
priority order. Wide terminals split into a site table and selected-site
inspector.

Subdomains (`api.affiliate`, `app.affiliate`, …) group under their parent
(`affiliate.test`) with tree-style indentation. Missing docroots get a red `✗`
prefix.

## Layout

| | |
|---|---|
| `~/.local/share/routa/` | PHP builds, routa-managed service runtimes, optional service data, Caddyfile, site fragments, CA stash |
| `~/.local/state/routa/` | sockets, logs, fpm runtime config |
| `~/.config/routa/` | `state.json` (versioned tracked dirs, tracked roots, ignored sites, links, aliases, default PHP), PHP ini overrides, optional service config and saved credentials |
| `~/.config/systemd/user/routa-*.service` | `routa-dns`, `routa-caddy`, `routa-php@<spec>`, optional service units |

## State file compatibility

`~/.config/routa/state.json` is versioned. Current routa writes `version: 4`.
Pre-version state files are treated as the legacy v1 shape and migrated on the
next save. If a future routa writes a newer state version, older binaries fail
instead of guessing how to interpret it.

## Stack

- **DNS:** tiny Go responder for `*.test` on `127.0.0.1:1053` (`miekg/dns`). Zero upstream config — answers `127.0.0.1` for `*.test`, NXDOMAIN otherwise.
- **TLS:** Caddy issues from its built-in local CA. Root cert installed into the system trust store via p11-kit's `trust anchor` (so `curl` and Chromium-family browsers trust it).
- **PHP:** routa's own static-php-cli builds from the `php-builds` release — Laravel-ready extension set, able to load shared extensions, plus routa's Laravel-friendly FPM ini defaults. Older versions fall back to [dl.static-php.dev](https://dl.static-php.dev/static-php-cli/gnu-bulk). Per-version socket via templated systemd unit `routa-php@<spec>.service`.
- **Optional services:** Redis, Mailpit, MariaDB, MySQL, Postgres, Meilisearch, Typesense, and MinIO run as systemd user services. MySQL uses routa-managed runtimes under `~/.local/share/routa/binaries/mysql/`; the remaining services currently use matching system binaries. Stateful services keep data under `~/.local/share/routa/services/`.
- **Routing:** Caddy's `php_fastcgi` for PHP sites (Caddy default `try_files` handles Laravel routing). `file_server` for static.
- **Process management:** systemd user units. routa itself is a stateless CLI — no daemon.

## How it routes `*.test` after cutover

`browser → systemd-resolved (127.0.0.53) → per-link routing for ~test → 127.0.0.1:1053 (routa-dns) → 127.0.0.1 → routa-caddy → site fragment`

The per-link config goes in `/etc/systemd/network/<file>.d/routa.conf` (one per existing `.network` file). Global routing via `/etc/systemd/resolved.conf.d/` doesn't pin queries to a specific server, so per-link is the only way to reliably route a single domain.

Cutover requires at least one `/etc/systemd/network/*.network` file. `routa
cutover` refuses to run its sudo block if no `.network` files exist, before
changing resolver or port settings. If your machine uses NetworkManager without
systemd-networkd `.network` files, keep routa on alternate ports or add a
networkd-managed link before running cutover.

## macOS (beta)

routa works the same way on a Mac, with these differences:

- Install routa with Homebrew: `brew install scottzirkel/routa/routa`. Services
  come from Homebrew too, for example `brew install redis mailpit
  postgresql@17 mysql@8.4`. routa finds them on your `PATH` or under
  `/opt/homebrew/opt`.
- routa's services run as launch agents (`dev.routa.*`) in
  `~/Library/LaunchAgents`, not systemd user services. Their output goes to
  `~/.local/state/routa/log/`; `routa logs` shows Caddy and DNS.
- `routa install` does the whole setup, and there is no separate cutover. It
  asks for your password once, then:
  - trusts Caddy's root certificate in the System keychain, which Safari and
    Chrome read;
  - writes `/etc/resolver/test`, which sends `*.test` lookups to routa's DNS
    on port 1053;
  - installs a small launch daemon, `dev.routa.forward`, that relays
    127.0.0.1 ports 80 and 443 to Caddy on 8080 and 8443. macOS lets a normal
    user bind ports 80 and 443 only on all network interfaces, and routa keeps
    Caddy on 127.0.0.1. The daemon runs a root-owned copy of routa from
    `/Library/PrivilegedHelperTools` and gives up root once it holds the
    ports. Its log is `/Library/Logs/dev.routa.forward.log`.
- After install, `routa track ~/code` serves every project in that folder as
  `https://<folder>.test`, and `routa link` serves just the folder you are in.
  `routa uninstall` undoes everything above.
- If another program holds ports 80 and 443 (Docker running Sail, Herd or
  Valet), install says so. Stop it and routa takes the ports over within a
  few seconds. If Valet or Herd wrote its own `/etc/resolver/test`, install
  sets it aside and uninstall puts it back.
- MySQL comes from Homebrew (`brew install mysql@8.4`), not routa's download.
- PHP comes from routa's own Mac builds of 8.4 and 8.5, with Xdebug and
  pcov. They need nothing beyond macOS itself.

### Coming from Laravel Sail

Once, on your Mac:

1. In each project, save any database you want to keep (skip this if you
   re-seed), then stop Sail. Sail's Docker holds port 80 while it runs. Use
   your `DB_DATABASE` in place of `myapp`.

   ```bash
   sail exec -T mysql mysqldump -u sail -ppassword myapp > dump.sql
   sail down
   ```

2. Install routa and set it up. It asks for your password once.

   ```bash
   brew install scottzirkel/routa/routa
   routa install
   ```

3. Serve every project in your projects folder. Each folder becomes
   `https://<folder>.test`. For a single project elsewhere, run `routa link`
   inside it instead.

   ```bash
   routa track ~/code
   ```

4. Install PHP, and make `php`, `artisan` and Composer use it. The last line
   puts routa's `php` ahead of any other on your `PATH`; open a new terminal
   afterwards. `routa php shim status` confirms which `php` runs.

   ```bash
   routa php install 8.4
   routa php shim install
   echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
   ```

5. Install the tools and services Sail ran for you, and start them. The
   database keeps Sail's login, `sail` / `password`. They start again at
   login.

   ```bash
   brew install mysql@8.4 redis mailpit composer node
   routa db start mysql 8.4 --user sail --password password
   routa redis start
   routa mail start
   ```

Then in each project:

6. In `.env`, point at this Mac instead of Sail's containers:
   `DB_HOST=127.0.0.1`, `REDIS_HOST=127.0.0.1`, `MAIL_HOST=127.0.0.1`
   (Mailpit's port stays 1025), and `APP_URL=https://<folder>.test`.
7. Create the project's database, plus the `testing` database Sail made for
   tests. Use your `DB_DATABASE` in place of `myapp`:

   ```bash
   $(brew --prefix mysql@8.4)/bin/mysql -h 127.0.0.1 -u sail -ppassword \
     -e 'CREATE DATABASE IF NOT EXISTS myapp; CREATE DATABASE IF NOT EXISTS testing'
   ```

   Then load the dump from step 1, or run `php artisan migrate --seed`:

   ```bash
   $(brew --prefix mysql@8.4)/bin/mysql -h 127.0.0.1 -u sail -ppassword myapp < dump.sql
   ```

Everyday commands:

| With Sail | With routa |
| --- | --- |
| `sail up` / `sail down` | Nothing; routa's services run all the time |
| `sail artisan …` | `php artisan …` |
| `sail composer …` | `composer …` |
| `sail npm run dev` | `npm run dev`, or `routa dev` |
| `sail test` | `php artisan test` |
| `http://localhost` | `https://<folder>.test` |

Known gaps in the beta: launchd has no limit on restarts, so a service that
fails on every start keeps retrying (`routa doctor` reports it), and services
start in no fixed order.

## Troubleshooting

- **The browser says routa has no site with that name:** routa answers every
  `.test` name, and this page means no site claims this one. Run `routa
  status` to see the names routa serves. To add one, run `routa link` in the
  project's folder, or `routa track <folder>` for a folder of projects.
- **A site does not resolve:** run `routa doctor`. Before cutover, query routa
  DNS directly with `routa query app.test`; system-wide `.test` routing only
  happens after `routa cutover`. `routa doctor` shows the DNS answer, expected
  answer, and any raw query output when routa-dns does not return an A record.
- **Caddy is not on the expected port:** run `routa restart caddy` and then
  `routa doctor`. If the cutover state is partial, re-run `routa cutover` or
  `routa cutover --rollback` to converge. If HTTPS ports are bound while
  `routa-caddy` is inactive, `routa doctor` calls that out as a likely port
  ownership conflict.
- **Rollback resolver behavior:** `routa cutover --rollback` removes routa's
  per-link routing. The sudo rollback block restores `/etc/resolv.conf` to a
  detected legacy local-dev resolver when one exists; otherwise it restores
  systemd-resolved's stub resolver.
- **A PHP site returns 503:** install or select a PHP version with
  `routa php install <ver>` and `routa php use <ver>`, or isolate the site with
  `routa isolate <site> <ver>`.
- **Certificates are not trusted:** re-run `routa install` to reinstall the
  local CA. If it fails, the error names the Caddy root path and the failed
  `trust anchor` action. Confirm p11-kit is installed and restart browsers that
  cache trust state.
## Uninstall

```bash
routa cutover --rollback        # Linux, if cutover was done
routa uninstall --purge         # remove services, untrust CA, wipe routa state/data/config
```

`--purge` deletes routa-owned XDG directories named `routa`
(`~/.local/share/routa`, `~/.local/state/routa`, and `~/.config/routa`). It does
not delete your website/project directories referenced by tracked dirs or links.

## Logo

The routa logo and brand marks were designed by
**[Scott Zirkel](https://github.com/scottzirkel)**, by hand — no AI involved.

No, it's not a turnip. It's a rutabaga. Get it? Routa... ruta... Shut up, it works.
