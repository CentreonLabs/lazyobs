# lazyobs

A terminal UI for the Centreon observability platform (formerly Centreon Log Management), in the
spirit of lazygit, lazydocker and k9s: search, follow and investigate your logs, traces, alerts and
dashboards without leaving the terminal.

> **A community project, not a Centreon product.** lazyobs is a [CentreonLabs](https://github.com/CentreonLabs)
> project, made available to the community as is. It is not officially supported by Centreon: no
> support, no service level, no warranty. Questions, ideas and fixes are welcome in the
> [issues](https://github.com/CentreonLabs/lazyobs/issues); report vulnerabilities to
> [security@centreon.com](mailto:security@centreon.com). For the Centreon observability platform
> itself, use the official Centreon support channels.

![Logs with their timeline and top values](docs/screenshots/logs.svg)

| Trace waterfall                                                 | Service map                                          |
| --------------------------------------------------------------- | ---------------------------------------------------- |
| ![Trace waterfall](docs/screenshots/waterfall.svg)              | ![Service map](docs/screenshots/service-map.svg)     |
| **Query autocompletion**                                        | **Log details and filters**                          |
| ![Query autocompletion](docs/screenshots/logs-autocomplete.svg) | ![Log details](docs/screenshots/logs-detail.svg)     |
| **Alert rules**                                                 | **Dashboards**                                       |
| ![Alert rules](docs/screenshots/alerts.svg)                     | ![Dashboards](docs/screenshots/dashboards.svg)       |
| **First start**                                                 | **Organizations**                                    |
| ![First start](docs/screenshots/first-start.svg)                | ![Organizations](docs/screenshots/organizations.svg) |
| **Settings**                                                    | **Startup**                                          |
| ![Settings](docs/screenshots/settings.svg)                      | ![Startup animation](docs/screenshots/startup.svg)   |

Screenshots use the demo data (`lazyobs --demo`); `make screenshots` regenerates them.

## Getting started

```sh
curl -fsSL https://raw.githubusercontent.com/CentreonLabs/lazyobs/main/install.sh | sh
lazyobs
```

At the first start, lazyobs asks for the code of your organization and an API token, checks them
against the platform and keeps the token in the system keychain. No account at hand?
`lazyobs --demo` (or `ctrl+d` on that screen) explores synthetic data. Press `?` anywhere for
every shortcut.

## Features

**Logs**

- Search with the Quickwit query syntax over a relative or absolute time range, with
  autocompletion of field names and of their most frequent values
- Ask in plain words ("errors from checkout in the last hour"), translated to a query by the
  platform
- A Grafana-style chart of the log rate per level (braille lines, grid, legend) above the list:
  hover it, click a bucket, drag to zoom on a time span
- An endless list (past the API's 10 000 results) with a detail panel: attributes, resource,
  trace IDs and raw JSON; filter on a field (`+`) or exclude it (`-`)
- Top values of any field next to the chart (`b`), following the query
- Logs around a log: the same service ±30 s, in a new tab (`c`)
- Live mode, like `tail -f`, with pause and resume (`L`)

**Traces** (beta on the platform)

- Traces sorted by time or duration, their volume and errors over time
- The waterfall of a trace's spans with their details, and the logs of a trace (`l`); a log's
  trace is one key away (`T`)
- The service map: services and their calls, with p50/p95/p99 latencies and errors (`m`)

**Alerts**

- Every alert rule with its status, worst first, refreshed every 30 s, and a timeline of its
  status over the last hours or days
- Failing evaluations, downtimes and acknowledgements; a rule's queries, thresholds, last value
  and status changes, and the logs it watches (`l`)

**Dashboards**

- The organization's dashboards with their graphs, log lists and text, laid out like in the web
  interface when the terminal is wide enough, and wrapped onto more lines when it is not

**Everywhere**

- Keyboard first, with vim and lazygit-style shortcuts, and the mouse
- Tabs: several searches side by side, each with its own query, time range and live mode
- Sessions: lazyobs reopens where you left it
- Several organizations, switched in a keystroke (`o`), and settings in the interface (`,`)
- API tokens kept in the system keychain
- A short animation at startup, the Centreon logo in the header (macOS), and a word when a new
  release is out

## Installation

### macOS and Linux

```sh
curl -fsSL https://raw.githubusercontent.com/CentreonLabs/lazyobs/main/install.sh | sh
```

The script downloads the latest release for your system, checks it against the release's SHA-256
checksums and installs the `lazyobs` binary into `~/.local/bin` (it tells you if that directory is
not in your `PATH`). It needs `curl`, `tar` and `sha256sum` or `shasum`. Options, as environment
variables:

```sh
# a given version, elsewhere
curl -fsSL https://raw.githubusercontent.com/CentreonLabs/lazyobs/main/install.sh |
  LAZYOBS_VERSION=v1.0.0 LAZYOBS_INSTALL_DIR=/usr/local/bin sh
```

On macOS, the script also installs a tiny font, `CentreonSymbolsColor.ttf`, into `~/Library/Fonts`
(`LAZYOBS_NO_FONT=1` to skip it): the terminal finds the Centreon logo in it through font
fallback, with no setting to change, and lazyobs draws the logo in color before its name in the
header and in the window title. Restart the terminal (⌘Q) after the first install. The font is
built from the logo by `scripts/build-logo-font.py`.

**Update:** run the same command again; it does nothing when the latest version is already
installed. `lazyobs --version` shows the installed one. lazyobs looks for a new release once a day
(one request to GitHub, nothing sent but the request) and says so in the status bar and the header
(`↑ v1.2.3`). Installing updates from lazyobs itself is planned
([#8](https://github.com/CentreonLabs/lazyobs/issues/8)).

**Uninstall:** `rm ~/.local/bin/lazyobs` (and `~/Library/Fonts/CentreonSymbolsColor.ttf`). Settings
and sessions live in `~/.config/lazyobs` and `~/.local/state/lazyobs`; tokens saved by lazyobs are
in the system keychain, under `lazyobs`.

### Windows

Download `lazyobs_<version>_windows_amd64.zip` (or `arm64`) from the
[releases](https://github.com/CentreonLabs/lazyobs/releases), check it against `checksums.txt`
(`Get-FileHash <file>`), extract `lazyobs.exe` and put it in a folder of your `PATH`. Update the
same way.

### With Go

```sh
go install github.com/CentreonLabs/lazyobs/cmd/lazyobs@latest
```

The binary then reports the version `dev`.

## Usage

```sh
lazyobs                                          # the current organization, as you left it
lazyobs --fresh                                  # start over: one tab, last 15 minutes
lazyobs --range 24h --query 'severity_text:ERROR'
lazyobs --range '2026-11-03 13:00 .. 2026-11-03 14:00'
lazyobs --context staging                        # another saved organization
lazyobs --demo                                   # synthetic data, no account needed
lazyobs --demo-infra                             # a synthetic Centreon Infra Monitoring platform
lazyobs --splash matrix                          # a given startup animation (--no-splash: none)
```

### Everywhere

| Keys                                    | Action                                                 |
| --------------------------------------- | ------------------------------------------------------ |
| `1` `2` `3` `4`, click a header tab     | Logs, traces, alerts, dashboards (`5`: metrics, later) |
| `o`, click the organization (top right) | Organizations: switch, add one, or the demo            |
| `,`                                     | Settings                                               |
| `ctrl+t` / `ctrl+w` (logs, traces)      | New tab (from the current search) / close the tab      |
| `<` / `>`, click a tab (logs, traces)   | Previous / next tab                                    |
| `y`                                     | Copy (a log as JSON, a span, a trace ID, a query...)   |
| `z`                                     | Local time / UTC                                       |
| `?`                                     | Help: every shortcut of the screen                     |
| `q`, `ctrl+c`                           | Quit                                                   |

An error opens a window with the whole message: `y` copies it, any other key closes it.

### Logs (`1`)

| Keys                                            | Action                                                                        |
| ----------------------------------------------- | ----------------------------------------------------------------------------- |
| `j`/`k`, `g`/`G`, `ctrl+d/u`                    | Move in the list (or the focused panel)                                       |
| `/`                                             | Edit the query                                                                |
| `enter` or `tab`, `↑`/`↓` while typing a query  | Insert / choose a suggested field or value (`enter` again searches)           |
| `⌥⌫` `⇧⌫` `ctrl+w` / `⌘⌫` `ctrl+u` while typing | Delete the previous word / everything before the cursor                       |
| `a`                                             | Ask in plain words (natural-language query)                                   |
| `t`                                             | Time range (`tab` cycles presets)                                             |
| hover the chart                                 | Tooltip with the values of each level in that bucket                          |
| click on the chart                              | Go to the newest log of that bucket in the list (`r` back to the latest)      |
| drag on the chart / `-`                         | Zoom in on a time span / zoom out                                             |
| `shift+←` / `shift+→` (or `[` / `]`)            | Move the time range back / forward by a quarter of its span                   |
| `enter` / `esc`                                 | Open / close the detail panel                                                 |
| `tab`                                           | Switch focus between the list and the detail panel                            |
| `tab` then `j`/`k`, `+` / `-`                   | In the detail panel: choose a field, filter on it / exclude it                |
| `b`                                             | Top values of a field next to the chart (`tab` to it, then `+` / `-` / `esc`) |
| `c`                                             | Logs around the selected one (same service, ±30 s, new tab)                   |
| `T`                                             | Open the trace of the selected log                                            |
| `L` / `space`                                   | Live mode on/off / pause and resume it                                        |
| `r`                                             | Refresh                                                                       |
| `v`                                             | Split chart / compact sparkline                                               |
| click a level in the legend                     | Show / hide that level in the chart                                           |
| right-click a level                             | Show only that level (again: show all)                                        |
| click a row, wheel                              | Select a log, scroll                                                          |

Natural-language queries use the platform's translation service, which requires the Editor role.
The time span mentioned in the question, if any, replaces the current range. Live mode polls every
10 seconds and reads the last minute again to catch logs indexed late.

### Traces (`2`)

`/` searches root spans (the platform matches the root span of each trace), `s` sorts by start
time or duration, `enter` opens the waterfall, where `j`/`k` select a span and `ctrl+d`/`ctrl+u`
scroll its details, `l` shows the logs of the trace and `y` copies the span; `esc` goes back to
the list. Time range, zoom and moves work as for logs. `m` shows the service map of the time
range: `j`/`k` (or a click) select a service and show its latencies and calls, `enter` lists the
traces starting in it, `l` shows its logs and `v` switches to a table.

### Alerts (`3`)

Rules are listed worst first (critical, error, warning, then ok and disabled), with a note when an
evaluation fails, a downtime mutes the rule or someone acknowledged it; the header tab counts the
critical and warning rules nobody handles. `enter` shows a rule's details (queries, thresholds,
last measured value, notification channels, links), `l` opens the logs its query matches, `/`
filters by name and `p` shows only the rules in trouble. Each rule has a status timeline (the
higher and redder, the worse: each cell shows the worst status of its time span, `·` when the rule
was not evaluated); `t` switches it between the last 1h, 6h, 24h and 7d, and the details list the
latest status changes. Statuses are read again every 30 seconds (`r` to refresh now); rules
themselves are evaluated by the platform, every 5 minutes by default. Alerts are read-only:
acknowledgements and downtimes are managed in the web interface.

### Dashboards (`4`)

`enter` opens a dashboard of the list (`/` filters it by name or folder). Widgets keep the layout
of the web interface: a row of the dashboard stays a row while each widget gets at least 40
columns, and wraps onto more lines otherwise, down to one widget per line on a narrow terminal.
`tab`/`j` and `shift+tab`/`k` move between widgets (the dashboard scrolls to show them,
`ctrl+d`/`ctrl+u` scroll by half a screen), `enter` opens the logs behind the selected graph or log
list, `y` copies its query and `t` switches the time range (the dashboard's period by default; 15m,
1h, 3h, 6h, 12h, 24h, 7d). An open dashboard is read again every minute (`r` to refresh now), and
`esc` goes back to the list. Graphs, log lists and text are supported; other widgets show as
unsupported, graphs are drawn as lines, and dashboards are read-only.

### Centreon Infra Monitoring (preview)

lazyobs can also show the hosts and services of a Centreon Infra Monitoring platform (on-premises
or cloud, tested on 26.10). Add it as a context of kind `infra`, with the address of its web
interface and an API token (Administration › API tokens):

```sh
lazyobs config set-context lab --kind infra --url https://centreon.example.com/centreon \
  --token-file ~/.config/lazyobs/lab-token        # --ca-file for a private certificate authority
lazyobs config check --context lab
lazyobs --context lab
```

The **Resources** screen lists the problems worst first: unhandled ones (down hosts, critical,
warning and unknown services) before acknowledged ones and those in downtime. Soft states, not
confirmed by the platform yet, are listed too, with their check count (`1/3~`). `p` switches to
all resources, `u` hides the handled problems and `/` filters by host, service or output.
`enter` shows the details of a resource: full output, metrics and their thresholds, last and next
check, acknowledgement, downtimes, groups and command line. The list is read again every 30
seconds (`r` to refresh now). This first version is read-only; graphs, the status history and
actions (acknowledge, downtime, check) come next ([#24](https://github.com/CentreonLabs/lazyobs/issues/24)).

### Terminal notes

`⇧⌫`, `⌘⌫` and `⌘←/→` need a terminal with enhanced keyboard reporting (Ghostty, kitty, WezTerm,
iTerm2 with "CSI u"); the other shortcuts work everywhere.

lazyobs captures the mouse, so terminals keep shift+click for themselves: select text with
shift+drag (option+drag in iTerm2), or copy with `y`. Shift/alt/ctrl+click on a level also shows
only that level when the terminal forwards it.

## Organizations and settings

**First start:** without any configuration, lazyobs asks for the code of your organization and an
API token (masked as you type, or pasted), checks them against the platform and saves them. The
token goes to the system keychain, never into the configuration:

- **macOS:** the Keychain; the configuration holds the `token-command` that reads it back. The
  token is handed to the `security` tool on its standard input, so it never shows on a command
  line.
- **Windows:** the Credential Manager (encrypted by Windows for your session, listed in Control
  Panel › Credential Manager); the configuration holds its name, `token-keychain`.
- **Linux:** the Secret Service through `secret-tool`, when installed (GNOME Keyring, KWallet...).
- **Otherwise** (Linux without a keychain, such as a server): a file only you can read, in
  `~/.config/lazyobs/tokens`, **in clear**. The form says where the token will go before you save
  it.

**Several organizations:** `o` (or a click on the organization, top right) lists the saved ones.
`enter` opens another one: lazyobs saves the tabs of the current organization, reopens on the
other one with its own tabs, and makes it the current context, so the next start opens it too.
`a` adds an organization with the first start form, and the demo is there as well.

**Settings:** `,` opens them; every change is saved at once. For the open organization: its API
URL, a new API token (the same form; it replaces the one in the keychain), or its removal (with
its token, when lazyobs saved it; once no organization is left, lazyobs asks for one). For
lazyobs: the startup animation and the logo in the header.

## Configuration

lazyobs reads `~/.config/lazyobs/config.yaml` (or `$XDG_CONFIG_HOME/lazyobs/config.yaml`;
`%AppData%\lazyobs\config.yaml` on Windows). The interface writes it for you; it reads:

```yaml
current-context: prod
contexts:
  prod:
    url: https://api.euwest1.obs.mycentreon.com # optional, this is the default
    org: my-org
    token-command: security find-generic-password -s lazyobs -a prod -w # or token-keychain:, token-file:, token:
splash: rotate # startup animation: rotate (each in turn), invaders, logo, matrix or off
logo-font: auto # Centreon logo in the header: auto (when its font is installed), on or off
update-check: true # say when a new release is out
```

It can also be set up from the command line, kubectl-style:

```sh
lazyobs config set-context prod --org my-org --token-file ~/.config/lazyobs/token
lazyobs config set-context staging --org my-org-staging --token-command "op read op://vault/lazyobs/token"
lazyobs config get-contexts
lazyobs config use-context staging
lazyobs config view    # effective settings and where each one comes from
lazyobs config check   # verify the platform is reachable
```

The token is never accepted as a command-line flag, so it cannot end up in your shell history.
Keep a token file readable only by you (`chmod 600`); lazyobs warns otherwise. It never prints or
logs the token.

Precedence: command-line flags (`--context`, `--org`, `--url`, `--config`), then environment
variables, then the context. An organization set by `LAZYOBS_ORG` and `LAZYOBS_TOKEN` keeps the
upper hand over the one picked in the interface.

| Variable                  | Meaning                                                     |
| ------------------------- | ----------------------------------------------------------- |
| `LAZYOBS_CONFIG`          | Configuration file path                                     |
| `LAZYOBS_CONTEXT`         | Context to use                                              |
| `LAZYOBS_URL`             | API base URL                                                |
| `LAZYOBS_ORG`             | Organization code                                           |
| `LAZYOBS_TOKEN`           | API token (`X-Api-Key`)                                     |
| `LAZYOBS_LOGO_FONT`       | `1` or `0`: draw the logo or not, whatever `logo-font` says |
| `LAZYOBS_NO_UPDATE_CHECK` | Set: never look for new releases                            |

## Sessions

lazyobs reopens where you left it: on exit, the tabs of the current organization (query, time
range, live mode, hidden levels, detail panel, top values field, display preferences) and the
state of the other screens are saved to `~/.local/state/lazyobs/state.json` (`$XDG_STATE_HOME`;
`%LocalAppData%` on Windows) and restored on the next start. Relative ranges ("last 15m") follow
the clock, absolute ones stay where they were. Each organization, and the demo, has its own
session.

`lazyobs --fresh` starts a new session instead; `--query` and `--range` do too, with those values.

## Development

Requires Go (the exact toolchain is pinned in `go.mod` and downloaded automatically).

```sh
make build   # build ./bin/lazyobs
make test    # unit tests with the race detector
make lint    # golangci-lint (pinned version, no install needed)
make help    # list all targets
```

Ideas and plans are tracked as [issues](https://github.com/CentreonLabs/lazyobs/issues).

### Releasing

Push a tag `vX.Y.Z` on `main`: the release workflow runs the tests, builds the archives of every
platform with `scripts/dist.sh` and publishes them on GitHub with their checksums, the logo font and
notes generated from the merged pull requests (a tag with a suffix, such as `v1.2.0-rc.1`, makes a
pre-release). `make dist VERSION=vX.Y.Z` builds the same archives locally.

### Demo data

To fill a test organization with the demo data (linked logs and traces), `make seed SINCE=2h`
sends it through the OTLP ingestion endpoint with the token of the current context.
`go run ./cmd/lazyobs-seed --since 24h --follow --until 18:00` sends the last 24 hours, then keeps
sending new data every 10 seconds, so that recent ranges and live mode have something to show
during a demo. When it stops on a network error, it says from which second: restart it with
`--from` that time, and nothing is missing or sent twice. Ingested data cannot be deleted: it stays
until the end of the retention period.

## License

[GNU Affero General Public License v3.0](LICENSE), like the other CentreonLabs projects. Versions
up to v1.0.0 were released under the Apache License 2.0.

Centreon, its name and its logo (including the logo font in `assets/fonts`) are trademarks of
Centreon: the license covers the code, not the trademarks.
