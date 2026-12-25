# Development

Go 1.27 and Node.js 22.12 or later. The desktop app also needs the Xcode
command line tools (cgo, Objective-C).

- **Backend:** Go, a JSON API under `/api/`. Dependencies: go-ora (Oracle
  without Instant Client), yaml.v3, and goldmark for these docs in the app.
- **Frontend:** a Vue 3 single-page app in `web/` (TypeScript, Vite,
  vue-router, ECharts). `make ui` builds it into `web/dist`, which the Go
  binary embeds. Node.js is needed to build, not to run.

`make build`, `make app`, `make serve` and `make run-app` build the
frontend when its sources changed. A plain `go build` works too, but
embeds whatever is in `web/dist`; if that is empty, the pages say so.

To work on the frontend with hot reload, run `make serve` and, in a second
terminal, `make ui-dev`; then open http://localhost:5173. Vite passes
`/api/` on to the server on port 8080. The builders are only on in the
desktop app.

## Layout

| Path | Holds |
| --- | --- |
| `main.go`, `app.go`, `run.go` | the commands; the app's folder and settings |
| `workspace.go` | what `serve` and the app share: a served folder that follows its files |
| `internal/project` | loading and checking project files, charts, the YAML edits of the builders, chart advice |
| `internal/exec` | running SQL on Oracle, the cache |
| `internal/sqlsafe` | the SQL classifier (read or not), bind names |
| `internal/server` | the JSON API: runs, builders, settings, docs; serves the frontend |
| `web/src/views` | one component per page |
| `web/src/components` | what pages share: panels, results, tables, charts, forms, sidebar |
| `web/src/lib` | logic without components, with its unit tests: palette, addresses, parameters, runs, failing steps |
| `web/src/lib/charts` | result rows to ECharts options, one function per chart type; `index.ts` lists them |
| `web/src/api.ts`, `types.ts` | the API as the frontend sees it; keep in step with `internal/server` |
| `internal/desktop` | the macOS window (Objective-C in `window_darwin.m`) |
| `internal/dotenv` | `.env` reading and writing |
| `docs/` | these pages, also served in the app |
| `projects/examples/gallery.yaml` | one query per chart variant |
| `dev/oracle` | the dev database's seed |
| `packaging/` | Info.plist and icon of the app |

## Make targets

```sh
make build              # ./runbook
make test               # unit tests, backend and frontend, and the type check
make ui                 # the frontend only, into web/dist
make ui-dev             # the frontend with hot reload, next to make serve
make app                # runbook.app, signed ad hoc
make run-app            # the app on this folder and the dev database
make serve              # the browser version against the dev database
make dev-db-up          # create or start the dev database; first start seeds (~5 GB)
make dev-db-refresh     # move the demo data forward to now
make test-integration   # unit and integration tests against the dev database
make dev-db-reset       # remove it; the next dev-db-up seeds again
```

## The dev database

An Oracle Free container (`runbook-oracle`, port 1522, so it can run next to
dbreader's on 1521), seeded from `dev/oracle`:

- `SHOP.TRANSFER_PROT`, the table of the shop project, with a few fixed
  orders (one finished, one stuck, one with an ID above 2^53);
- 300 demo orders over three days for the charts, each walking
  RECEIVED → SENT → ACKED → FINISHED, some stopping early or failing;
- `RUNBOOK_RO`, a read-only user with `CREATE SESSION`, a `SELECT` grant and
  a synonym, as in production.

The demo data is relative to the day the container was created;
`make dev-db-refresh` (also part of `dev-db-up` and `test-integration`)
moves it forward. The connection string is
`oracle://runbook_ro:runbook_ro@127.0.0.1:1522/FREEPDB1`. Right after a
start, Oracle may answer ORA-12514 for half a minute until the database is
open.

## Tests

`make test` needs no database. `make test-integration` adds, against the
dev database: named binds (repeated, NULL, int, date), NUMBER above 2^53,
DATE, TIMESTAMP WITH TIME ZONE and CLOB decoding, the session time zone,
truncation, timeouts (and that the pool recovers), the read-only
transaction stopping `FOR UPDATE`, and every query of the chart gallery
end to end: it must draw its chart without warnings or chart advice.

A unit test keeps the gallery complete: every chart type and variant needs
an example there. When adding a chart type: `internal/project/chart.go`
(keys, defaults), `internal/project/advice.go` (checks),
`web/src/lib/charts/` (drawing, and an example in `charts.test.ts`; a new
ECharts part also goes into `web/src/lib/echarts.ts`), a gallery query,
and [Charts](charts.md).

## Relation to dbreader

dbreader's packages are `internal/`, so they can't be imported from here.
`internal/sqlsafe` is copied verbatim, plus the Oracle dialect and `Binds`;
`internal/exec` ports dbreader's read path, type names and value decoding.
If both should share code long-term, move those packages in dbreader out of
`internal/` and import them here.

## Not done yet

- Readable names for status codes (`labels`) and `expect_rows` badges.
- Audit log, `sensitive` masking, OpenShift deployment.
- Renaming and deleting queries in the builder, fixing the links, pages and
  dashboards that use them.
- Passwords in the macOS Keychain instead of `.env`.
- The desktop app is macOS only; elsewhere use `runbook serve`.
- Copy to Jira is out of scope.
