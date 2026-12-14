# lazyobs

Terminal UI (Go, Charm Bubble Tea v2 / Bubbles v2 / Lip Gloss v2) for the Centreon
observability platform (formerly Centreon Log Management). Spirit: lazygit / k9s.
Logs are the first signal; traces and metrics must plug in without refactoring.

- Module and repository: `github.com/CentreonLabs/lazyobs` (public)
- License: AGPL-3.0, as the CentreonLabs organization asks (Apache-2.0 up to v1.0.0). A community project: not supported by Centreon, as the README says up front.
- Go: version pinned in `go.mod` (toolchain auto-download)

## Commands

```sh
make build    # ./bin/lazyobs with version ldflags
make test     # go test -race ./...
make lint     # golangci-lint v2 via `go run` (pinned in Makefile)
make integration  # live API tests, needs LAZYOBS_TOKEN + LAZYOBS_ORG
make fmt      # gofumpt + goimports through golangci-lint
make cross    # build all OS/arch into ./dist
make dist VERSION=v1.2.3  # release archives + checksums (what the release workflow publishes)
```

## Architecture

Dependency direction: `ui → app → engine → obs ← source → api`. `internal/obs` imports nothing from the project.

| Package                   | Role                                                                                                                                         |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `cmd/lazyobs`             | Entry point, cobra subcommands, TUI launch                                                                                                   |
| `internal/obs`            | Signal-agnostic domain: `Query`, `TimeRange`, `Cursor`, `Page[T]`, `Series`, `Searcher[T]`, `Histogrammer`                                   |
| `internal/obs/logs`       | Log domain: `Record`, `Severity`, dedup fingerprint                                                                                          |
| `internal/obs/alerts`     | Alerting domain: rules, current status, acks, downtimes (`Reader`)                                                                           |
| `internal/obs/dashboards` | Dashboards domain: dashboards, widgets on a 24-column grid, graph queries (`Reader`)                                                         |
| `internal/obs/resources`  | Infra Monitoring domain: hosts and services, status, soft/hard state, worst-first order (`Reader`)                                           |
| `internal/api`            | Hand-written HTTP client (DTOs, errors, auth); fixtures in `testdata/`                                                                       |
| `internal/api/cim`        | Client of the Centreon Infra Monitoring REST API (`/centreon/api/latest`), for contexts of `kind: infra`                                     |
| `internal/source/remote`  | Adapts `api` to `obs` interfaces                                                                                                             |
| `internal/source/fake`    | Synthetic data source (tests, `--demo`); `cmd/lazyobs-seed` + `internal/seed` replay it to a real org over OTLP                              |
| `internal/engine`         | UI-free logic: pager (offset → time-window), live tail (poll + dedup)                                                                        |
| `internal/config`         | Contexts, env/flag overrides, `Secret` type                                                                                                  |
| `internal/app`            | Root Bubble Tea model, signal registry (`SignalView`)                                                                                        |
| `internal/session`        | Saved sessions (tabs per context) in `$XDG_STATE_HOME/lazyobs/state.json`; tab contents are opaque JSON owned by the view (`logsview.State`) |
| `internal/ui`             | Theme, keymaps, `uitest` headless driver, per-signal views (`ui/views/logsview`, `tracesview`, `alertsview`, `dashview`, `resourcesview`)    |

Adding a signal = domain type in `obs/<signal>`, mapping in `api/`, `remote` searcher, view in `ui/views/<signal>`, register it in `app`.

UI conventions:

- Views implement `app.SignalView`; the root forwards key presses to the active view only, other messages (async results, ticks, `app.ResizeMsg`) to every view.
- Async results carry the ID of the view that asked plus the search ID / live generation they belong to; results of other views and stale ones are dropped. Several instances of a view coexist in tabs (`internal/ui/tabset`).
- Report errors and warnings with `app.Notify` (status bar), never by printing.
- UI tests drive the root model with `internal/ui/uitest` (send keys, run commands, read the plain-text screen). Set `LAZYOBS_SCREENS=1` to print screens in `internal/app` tests. Inject `Options.Now` and `Options.After` to control time and live polling.
- `lazyobs --demo` runs on `source/fake`: use it to try UI changes without an account.

## API facts (verified against the live API, not all in the spec)

- Spec: https://docs-api.centreon.com/api/centreon-log-management/openapi.json
- Base URL: `https://api.euwest1.obs.mycentreon.com`; only region for now.
- Auth: header `X-Api-Key` (M2M token). Org in path: `/v1/orgs/{org}/...`, pattern `^[a-zA-Z0-9-_]{1,50}$`.
- A wrong organization code also returns **401** (not 403/404).
- M2M tokens get **401** on `/v1/orgs`, `/v1/orgs/{org}`, `/bookmarks`. Validate a profile with a `max_hits=0` search instead.
- `GET|POST /v1/orgs/{org}/logs/search`: Quickwit query syntax; `start`/`end` are Unix **seconds** (negative `start` is relative to `end`); `max_hits` ≤ 1000 (default 20); `start_offset` ≤ **10 000**.
- Response: `{hits: [...], num_hits, elapsed_time_micros, errors: []}`. The spec types `hits` as a bare object; it is an array of flat OTel-like records: `timestamp_nanos`, `observed_timestamp_nanos`, `severity_text`, `severity_number`, `service_name`, `scope_name`, `scope_version`, `trace_flags`, `body` (object, e.g. `{message}`), `resource_attributes` (object). Treat other fields (`attributes`, `trace_id`, `span_id`) as optional.
- Hits are sorted newest first; there is no sort parameter (`sort_by` is ignored) and **no unique document ID**.
- POST with `aggregation: {aggregationType: count|severity|service_name|{custom:{field}}, targetResolution, interval}` adds `curves[]`; curve `times` are **milliseconds**.
- `/logs/fields/capabilities` and `/logs/fields/{field}/terms` work (autocomplete, facets). Only fields listed by capabilities can be searched: `scope_name`/`scope_version` are stored but give "not full-text searchable", `trace_flags` a 500. Terms only work on `aggregatable` fields (`body.message` gives 400).
- Fields with a `text` type have no word positions: a quoted multi-word value fails ("phrase query on field which does not have positions indexed"); search them word by word (`(f:a AND f:b)`).
- Errors: `{"message": "..."}` with 400/401/402/403/413/422. The platform **rate-limits**: `429 {"message":"rate limit exceeded, retry after 1s"}`; the client retries up to 3 times after the delay (Retry-After header or message).
- No streaming endpoint: live mode polls every **10 s** with an overlap window and dedups on a fingerprint.
- `POST /log-analysis/nlquery/translate` (**Editor** role) takes `{prompt, available_services?}` and returns `{query, time_range, warning}`; `time_range` is a look-back in **milliseconds**, `{start, end}` in epoch ms, or null. We ground it with the top `service_name` terms of the last 7 days.
- Alerts (readable with an M2M token): `GET /alerts?status=all` lists rules without their `params` (`GET /alerts/{id}` has them: `alertConditions[{operator,threshold,status}]` and `query` for `count_logs`, `queryDividend`/`queryDivisor` for `ratio_logs`). `GET /alerts/events` returns **the current event of each enabled rule** (status `unknown|ok|warning|error|critical`); a failed evaluation keeps the last status and sets `centreon.obs.alert.event.eval_error.details`. `GET /alerts/{rule}/events/{id}?runId=` gives the evaluated value (`{type: count|ratio, intermediateValues}`). Active downtimes (`/alerts/downtimes?status=active`) list rule IDs only in `GET /alerts/downtimes/{id}`; `/alerts/acknowledgements` lists active acks. Status history: `POST /datasources/alert-events/query/metrics` `{version:"1", eventId, period:{start,end}, interval}` returns one curve ("event count") whose value is the **worst status of each interval** (1 ok, 3 error, 4 critical, 2 warning by deduction, 0 unknown); intervals without evaluation are left out; the event ID of a rule does not change with its status. Listings paginate with `page` (from 1) and `limit` ≤ **100**.
- Dashboards (readable with an M2M token): `GET /dashboards` (paginated, `parent` is the folder) and `GET /dashboards/{id}` with `content.widgets[]`: `startX/startY/width/height` on a 24-column grid and `widgetOptions.{common: {title, widgetType}, options, queries}`. Types seen: `metrics-graph` (`queries[]` of `{name, datasource: {id: centreon-log, options: {op, field, query, group_by}}}`, `options.displayType` line|bar), `log-viewer` (`queries` is an **object** `{query}`), `generic-text` (`options.text` is a Lexical editor JSON document, as a string). `period` is seconds (sometimes a numeric string) or `{start, end}`. Graph data: `POST /datasources/centreon-log/query/metrics` `{version:"1", op, field?, query, group_by?, period: seconds | {start, end}, interval? | targetResolution?}` returns `curves[{metric, times (ms), data, attributes: [[field, value]]}]`, buckets aligned on the interval. Only `count-doc`, `sum`, `avg`, `min`, `max` work (the spec's `p50/p95/p99` give 400); `datasources/centreon-trace/query/metrics` is 404.
- Traces (beta, enabled per org, 404 otherwise). `POST /traces/search` matches **root spans only** (one hit per trace; inner services are not searchable), hits are spans: `trace_id`, `span_id`, `parent_span_id`, `service_name`, `span_name`, `span_kind` (OTel int), `span_start/end_timestamp_nanos`, `span_duration_millis`, `span_status {code: ok|error|unset, message}`, `span_attributes`, `resource_attributes`. **`sort_direction` is reversed** (desc returns ascending, the default is oldest first): `remote.Traces` detects it from the results and flips. Aggregation needs `interval` and only counts traces (curve `attributes` is an array, not the documented object). `GET /traces/{id}` returns `{traceId, rootSpanId, rootSpanStatus, services, traceName, totalDuration (ms, root only), spans}` with spans unordered; async children may end after the root. `/traces/topology` gives per-service p50/p95/p99, errors and call edges. Synthetic traces (`lazyobs-demo-*`) were ingested once into mbe-org on 2026-11-25 through `https://otlp.euwest1.obs.mycentreon.com/v1/ingress/otlp/v1/traces` (OTLP JSON, org from the token).

## Centreon Infra Monitoring API facts (26.10, verified on a local Docker lab)

- Lab: `docker.centreon.com/centreon/centreon-web-alma9:26.10-latest` (amd64, private Harbor registry) with MariaDB, in `~/centreon-docker` (compose project `centreon-cim`, port 4000). On Apple Silicon the x86_64 translator must be QEMU 10.2.3, not Rosetta (Gorgone hangs) nor Colima's QEMU 7.0 (checks fail): see the Confluence page "Run the Centreon central (amd64 image) on an Apple Silicon Mac with Colima". Colima restarts bring Rosetta back.
- Spec: `centreon/doc/API/centreon-api.yaml` in `centreon/centreon` (branch `release-26.10-next`), paths under `/centreon/api/latest`. `GET /platform/versions` needs no auth (`{"web":{"version":"26.10.0",...}}`).
- Auth: header `X-AUTH-TOKEN`, either an API token (`POST /administration/tokens {name, user_id, type:"api", expiration_date}` returns it once) or the session token of `POST /login {"security":{"credentials":{login,password}}}`. Bad token: **401** `{"message":"Invalid credentials."}`. Errors are `{"code", "message"}`.
- `GET /monitoring/resources`: hosts and services together. Filters are JSON arrays in the query: `types=["host","service"]`, `states=["unhandled_problems"|"resources_problems"|"in_downtime"|"acknowledged"]`, `statuses=["OK","UP","WARNING","DOWN","CRITICAL","UNREACHABLE","UNKNOWN","PENDING"]`, plus host/service group, category, severity and monitoring server names. `search` is JSON with `$or`/`$and` and `$eq`, `$neq`, `$lt`..., `$rg` (regex) on `h.name`, `s.description`, `name`, `information`... `page` (from 1), `limit` (default 10, 5000 accepted). `meta.total` is capped at 1 000 when `is_approximate`. `sort_by` on `status` does nothing and unknown keys are ignored silently; the default order is worst first.
- A resource: `type`, `id`, `parent` (the host of a service: `{id, name, status...}`), `status {code, name, severity_code}` (severity 1 = DOWN/CRITICAL ... 5 = OK/UP), `information` (output), `tries` (`"1/5 (S)"`, S soft / H hard), `is_acknowledged`, `is_in_downtime`, `has_active/passive_checks_enabled`, `last_status_change` (ISO date). In the list, `last_check` and `duration` are **relative strings** (`"25s"`, `"3m 36s"`); `performance_data` is empty there.
- **`unhandled_problems` only counts hard states**: a host DOWN at try 1/5 (soft) is not in it. Show soft problems too.
- Details: `GET /monitoring/resources/hosts/{h}` and `.../hosts/{h}/services/{s}`: full `information`, raw `performance_data` (`'label'=v%;warn;crit;min;max`), ISO `last_check`/`next_check`, `command_line`, `latency`, `execution_time`, `acknowledgement {author_name, comment, entry_time, is_sticky}`, `downtimes`, groups, categories.
- Graphs: `GET /monitoring/hosts/{h}/services/{s}/metrics/performance?start=&end=` (ISO dates) returns `{times: [ISO...], metrics: [{metric, legend, unit, warn, crit, min, max, data: [...], last_value, average_value, ds_data: {ds_color_line...}}]}`, one point per 5 minutes (RRD), `null` where no data.
- Timeline: `GET /monitoring/hosts/{h}/timeline` and `.../services/{s}/timeline`: events `{type: event|..., date, status {code, name, severity_code}, content, tries}`, paginated like the resources.
- Actions (**204** `Command Sent`, also when they do nothing): `POST /monitoring/resources/acknowledge {acknowledgement: {comment, with_services, is_notify_contacts, is_persistent_comment, is_sticky}, resources: [{type, id, parent: {id}|null}]}` (an OK resource is not acknowledged); `.../downtime {downtime: {comment, with_services, is_fixed, duration, start_time, end_time}, resources}`; `.../check {check: {is_forced}, resources}`; `.../submit {resources: [{type, id, parent, status, output, performance_data}]}` is ignored without passive checks (none in the demo dataset).
- Configuration (lab setup): `POST /configuration/hosts {monitoring_server_id, name, alias, address, templates: [id]}`, `PATCH /configuration/hosts/{id}`, then **GET** `/configuration/monitoring-servers/{id}/generate-and-reload` (POST is 405). Colima's network answers pings for any IP: a host meant to be DOWN needs an unresolvable address (`nonexistent.invalid`). The lab has `lazyobs-unreachable` (host 15, DOWN, acknowledged) and Memory in downtime.

## Conventions

- All code, comments, docs and commits in English; inclusive terminology.
- Tokens entered in the interface go to the system keychain (`internal/keychain`): macOS Keychain or Linux Secret Service through their CLI tools, fed on **stdin** (never argv), read back by a `token-command`; the Windows Credential Manager through advapi32, read back by lazyobs (`token-keychain`), tested for real by the `test-windows` CI job. Without a keychain: a 0600 file, in clear; the form says so.
- **Never print, log or embed the token.** It lives in `config.Secret` whose `String`/`GoString`/`LogValue`/`MarshalJSON` redact it; only the HTTP transport reads the raw value. Tests assert the token never leaks into errors or output.
- The API client must stay mockable: consumers depend on `obs` interfaces, never on `*api.Client` directly. Client tests use `httptest` with anonymized fixtures.
- No logging to stdout/stderr while the TUI runs; use `log/slog` to a file behind `--debug`.
- Inject clocks (`func() time.Time`) in time-dependent code so the engine is testable.
- Small, tested steps; `make lint test` must pass before committing.
- Git: `CentreonLabs` is a Centreon product org → feature branches and PRs, never push to `main`.
- Releases: pushing a tag `vX.Y.Z` runs `.github/workflows/release.yml` (tests, `scripts/dist.sh`, `gh release create`). `install.sh` installs/updates from the releases and must stay POSIX `sh` (piped to `sh`).
- Header logo: `assets/fonts/CentreonSymbolsColor.ttf` (built by `scripts/build-logo-font.py`, needs fontTools and Pillow) draws the Centreon logo in color over two cells at U+F8E2 U+F8E3. It has sbix images only, no outlines (CoreText misplaces images of glyphs with outlines). Apple's Terminal finds it through font fallback once installed (`install.sh` puts it in `~/Library/Fonts`); a program cannot detect that, so `internal/cli/logo.go` guesses (macOS, font file present, not SSH; `LAZYOBS_LOGO_FONT` overrides). Glyphs use 0.6 em cells, Menlo's width.
