# Ledger: notes for Claude Code

Ledger is the Beacon stack's record of what was watched. It reads the
play history from a Plex server into its own database and serves it to
people (the web UI) and to the other apps (Pilot, Prism). It registers
with Pulse as type `watch-tracker`, capability `watch_history`. Port 8787.

The app was called "tracker" while it was being built; the Pulse type
(`watch-tracker`) and the plan file (`../plans/watch-tracker.md`) keep
that word. The app's own name is in `internal/version/version.go`, the
module path, the `LEDGER_` env prefix and the image name.

## Working here

- Work on a branch and merge through a pull request. Never commit to `main`.
- `gh` commands target `Beacon-Stack/ledger`.
- `make check` before pushing: lint, Go tests, frontend type-check and tests.
- Comments say what the code does and why, not how it got that way;
  history belongs in the commit message.
- SQL lives in `internal/db/migrations/` and `internal/db/queries/sqlite/`;
  run `make generate` after changing either and commit
  `internal/db/generated/` with it. Don't edit generated code by hand.
- `web/ui/src/shared/` is a copy of the `web-shared` repo. Change it
  there, not here.
- IDs are UUID strings; timestamps are RFC3339 UTC strings.
- The parent folder may hold a `go.work` that does not list this module:
  run Go with `GOWORK=off` there.

## Layout

```
cmd/ledger/            entry point and wiring
internal/api/           router, middleware (auth), v1 handlers, ws hub
internal/config/        Viper config (LEDGER_* env vars)
internal/db/            SQLite open, goose migrations, sqlc queries
internal/pulse/         Pulse registration
internal/events/        in-process event bus
internal/safedialer/    SSRF-safe HTTP transports
internal/core/plex/     Plex client: history, items, accounts, devices
internal/core/plays/    the play record: server connection, reading the
                        history, listing, coverage, the background collector
internal/appmetrics/    Ledger's own figures for /metrics
internal/core/plextest/ a fake Plex server for tests
web/ui/                 React 19 + Vite + Tailwind v4; built into web/static/
```

## Regression guard: Plex's real answers

Prism once stored no plays for months because its parser expected the
shape of Plex's JSON while asking for XML. The facts, checked against a
real server:

- `/status/sessions/history/all` answers with one `<Video>` element per
  play (not `<Metadata>`), paged with `X-Plex-Container-Start/Size`.
- A history entry has a `ratingKey` and no TMDB id, even with
  `includeGuids=1`. Ids come from `/library/metadata/{ratingKey}`.
- An episode's entry points at the episode. The show's id is on the item
  at the episode's `grandparentRatingKey`, which comes back as a
  `<Directory>`.
- People and players are numbers (`accountID`, `deviceID`); names come
  from `/accounts` and `/devices`.
- An item deleted from Plex answers 404; its history entries remain.

`internal/core/plextest` answers in these shapes. When Plex is found to
behave differently, change the fake first, then the code.
**Run `make test` before touching `internal/core/plex/` or
`internal/core/plays/read.go`.**

## Regression guard: the record must not lie by omission

Other apps will decide what to delete from "this was never played".

- A read that fails is recorded on the server row and makes
  `Coverage().Trusted` false (`TestRead_FailureIsRecordedAndRetried`,
  `TestCoverage`). Never report an empty or failed read as success.
- When an item lookup fails for any reason other than 404, the read fails
  and is retried; the play is not stored without its details.
- A play is stored once however often the history is read
  (`TestRead_TwiceAddsNothing`), and a play of a deleted item is kept
  (`TestRead_KeepsPlaysOfDeletedItems`).

## Regression guard: the Plex token

The token is stored as entered, in the database (file mode 600).

- No endpoint returns it (`TestServer_NeverReturnsTheToken`) and no error
  carries it (`TestRead_NeverStoresOrReportsTheToken`). It travels in the
  `X-Plex-Token` header, never in a URL.
- A rating key goes into a request path, so only digits are accepted
  (`TestItem_RejectsKeysThatAreNotNumbers`).

## Regression guard: pictures

`GET /api/v1/image` fetches from the media server with the stored token.
It accepts only `/library/metadata/<n>/(thumb|art)/<n>` and two fixed
sizes (`plex.ValidImagePath`, `plays.ImageSize`), so it cannot be turned
into a way to read anything else from Plex. `TestImage` holds the list
of paths that must be refused before any request is made. Don't widen
the pattern without adding to that list.

## Metrics

`GET /metrics` serves Ledger's figures for Prometheus, on `protected`
like the API: a scraper on a local address needs nothing, any other sends
`X-Api-Key`. The core every Beacon app has (`beacon_*`, `go_*`,
`process_*`) comes from `pulse/pkg/metrics`; Ledger's own are `ledger_*`.

- What is counted from the database when asked, and what is read from
  memory, is in `internal/appmetrics/`. Its SQL is in
  `internal/db/queries/sqlite/metrics.sql`. There is one database
  connection, so these queries hold up everything else: keep them to
  plain counts.
- What is counted as it happens (reads of the history, requests to Plex,
  the caches) is in `internal/core/plays/metrics.go`. A new kind of Plex
  request goes in `plex.Requests`, a new outcome in `plex.Outcomes`.
- A label's values are a small fixed set. Never a title, a person, a
  player, a path, an address or an error text: who watched what stays in
  the API. `TestMetrics_LedgerFigures` checks that none of them, nor the
  API key or the Plex token, is in the scrape.
- What is not known is left out, not shown as 0
  (`TestMetrics_NothingSetUp`).

## Charts

Episodes and movies keep the same two colours on every chart
(`--chart-episodes`, `--chart-movies`; set per light or dark theme in
`theme.ts`). The pairs were checked for colour-blind separation; don't
swap in theme accent colours. Time watched is the running time of
finished plays, not measured viewing time; keep labels saying so.

## Regression guard: API authentication

The auth middleware is ported from Pilot, where `Sec-Fetch-Site:
same-origin` was once treated as a credential and leaked the API key.
**Run `make test` before touching** `internal/api/middleware/`,
`internal/api/router.go`, `internal/api/ws/hub.go` or
`web/ui/src/lib/auth.ts`.

- Every `/api` route goes on `protected` (or the huma API mounted on it),
  never on `r`. The only unauthenticated routes are `/health`,
  `/api/v1/auth/{status,login,logout}` and the static SPA.
- When you add a protected surface, add it to `protectedEndpoints` in
  `internal/api/router_auth_test.go`. If a test fails, fix the code, not
  the test.

## Regression guard: config from environment

Viper's `AutomaticEnv` silently ignores an env var whose key has neither a
`SetDefault` nor a `BindEnv` in `internal/config/load.go`. When you add a
setting, add it to `Load` **and** to `TestLoadFromEnv_Critical`.
