# runbook

Saved, parameterized Oracle queries per project, served over HTTP. Spec:
"Ticket query runbook tool: rough spec" (Claude doc).

Status: **M1 backend** — YAML loader, param validation, read-only Oracle
executor, JSON API. Usable from curl. No UI yet (M2).

## Run

```sh
go run . check                       # validate projects/*.yaml
export LINX_PROD_DSN='oracle://user:pass@host:1521/SERVICE'
go run . serve -addr :8080 -dir projects
```

```sh
curl -s localhost:8080/api/projects
curl -s -X POST localhost:8080/api/projects/linx/queries/stuck/run \
  -d '{"params":{"hours":4}}'
curl -s -X POST localhost:8080/api/projects/linx/queries/transfer-prot/run \
  -d '{"params":{"order_id":"123456"},"datasource":"test"}'
```

| Endpoint | Purpose |
| --- | --- |
| `GET /api/projects` | Projects with their queries and params (no DSNs) |
| `POST /api/projects/{p}/queries/{q}/run` | Body `{"params":{…},"datasource":"…"}`; returns columns, rows, truncated, duration_ms, chart, link, url, warnings |
| `GET /healthz` | Liveness |

Status codes: 404 unknown project/query, 400 bad body or data source,
422 invalid params (`fields` per param), 503 DSN env var not set,
502 Oracle error, 504 timeout.

## Project files

One `projects/<name>.yaml` per project; see `projects/linx.yaml`. The loader
rejects, with every problem listed:

- unknown keys (typos), names that don't fit in a URL
- SQL that is not exactly one SELECT/WITH (FOR UPDATE, INTO, PL/SQL blocks,
  several statements); a trailing `;` is dropped
- `:binds` without a param, params not used in the SQL
- defaults/options that don't parse as the param type
- unknown chart types, chart keys the chart ignores, links to missing
  queries/params

Changed files are picked up within 2 s; a broken file is logged and the last
good set stays active.

Param types: `string`, `int`, `number`, `date` (YYYY-MM-DD), `datetime`
(YYYY-MM-DD HH:MM, `T` form, RFC 3339). Dates/times are Europe/Berlin. Empty
optional params bind NULL, so `(:x IS NULL OR col = :x)` works.

## Safety

The real protection is a read-only DB user. In code: SQL checked at load and
again before each run (`internal/sqlsafe`), bind variables only, each run in
`SET TRANSACTION READ ONLY`, session time zone set, context timeout, row cap
with `truncated` flag. NUMBER comes back as exact decimal text.

## Relation to dbreader

dbreader's packages are `internal/`, so they can't be imported from here.
Copied/ported instead:

- `internal/sqlsafe` — copied verbatim, plus the Oracle dialect and `Binds`.
- `internal/exec` — read path, type names and value decoding ported from
  dbreader's Oracle driver (go-ora, no Instant Client).

If both should share code long-term, move those packages in dbreader out of
`internal/` (e.g. `dbreader/sqlsafe`) and import them here.

## Local Oracle and integration tests

`dev/oracle/01-seed.sql` seeds an Oracle Free container (`runbook-oracle`,
port 1522, so it can run next to dbreader's on 1521): table owner `LINX` with
`TRANSFER_PROT`, and `RUNBOOK_RO`, a read-only user with CREATE SESSION,
a SELECT grant and a synonym, as in production.

```sh
make dev-db-up          # create or start; first start seeds (needs ~5 GB)
make test-integration   # unit + integration tests against it
make serve              # server against the dev DB
make dev-db-reset       # remove the container; next dev-db-up seeds again
```

The integration tests cover named binds (repeated, NULL, int, date),
NUMBER above 2^53, DATE / TIMESTAMP WITH TIME ZONE / CLOB decoding, session
time zone, truncation, timeout (and that the pool recovers from it), the
read-only transaction stopping `FOR UPDATE` on the server, and the example
project end to end through the HTTP API.

## Not done yet

M2+: query pages, charts, audit log, `sensitive` masking. Copy to Jira is
out of scope.
