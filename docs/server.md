# Server and API

## Commands

| Command | Does |
| --- | --- |
| `runbook app [-folder dir] [-edit=false]` | the desktop app, see [the app](app.md) |
| `runbook serve [-addr 127.0.0.1:8080] [-dir projects] [-env .env] [-edit] [-cache-rows n]` | the pages in a browser |
| `runbook check [-dir projects] [-env .env]` | load every project file, report problems and which connections are set |
| `runbook run [-dir projects] [-env .env] [-ds name] [-rows 10] [-json] project/query [param=value ...]` | run one query in the terminal, see [Checking a chart](charts.md#checking-a-chart) |

```sh
go run . check                              # validate projects/
cp .env.example .env && chmod 600 .env      # fill in the connection strings
go run . serve -dir projects                # add -edit to allow drafts
```

`serve` listens on 127.0.0.1:8080. There is no login: with `-addr :8080`
everyone who can reach the machine can run the queries. Put it behind an
authenticating proxy (oauth2-proxy) before opening it up.

## HTTP API

```sh
curl -s localhost:8080/api/projects
curl -s -X POST localhost:8080/api/projects/shop/queries/stuck/run \
  -d '{"params":{"hours":4}}'
curl -s -X POST localhost:8080/api/projects/shop/queries/transfer-prot/run \
  -d '{"params":{"order_id":"123456"},"datasource":"test","refresh":true}'
```

| Endpoint | Purpose |
| --- | --- |
| `GET /api/projects` | projects with their queries and parameters (no connection strings) |
| `POST /api/projects/{p}/queries/{q}/run` | body `{"params":{…},"datasource":"…","refresh":false}`; returns columns, rows, truncated, duration_ms, cached, fetched_at, chart, link, url, warnings |
| `GET /` | main page |
| `GET /p/{p}?params` | project page |
| `GET /p/{p}/{page}?params` | a page from the project file |
| `GET /q/{p}/{q}?params` | query page; this URL goes into the ticket |
| `POST /q/{p}/{q}/draft` | run edited SQL once (only with `-edit`, same-origin) |
| `GET /panel/{token}` | a panel that was still running when its page was sent |
| `POST /panel/{token}/cancel` | stop that run (same-origin) |
| `GET /healthz` | liveness |

Status codes: 404 unknown project or query, 400 bad body or data source,
422 invalid parameters (`fields` per parameter), 503 connection variable
not set, 502 Oracle error, 504 timeout.

Numbers come back as exact decimal text, so IDs above 2^53 stay intact.
Times come back as `2006-01-02 15:04:05` in Europe/Berlin, with the offset
for zoned types.

## Safety

The real protection is a read-only database user: create one with
`CREATE SESSION` and `SELECT` grants only. On top of that:

- SQL is checked when a file loads and again before each run
  (`internal/sqlsafe`): exactly one SELECT or WITH, no `FOR UPDATE`,
  `INTO`, PL/SQL or several statements.
- Values only ever go in as bind variables.
- Each run is its own `SET TRANSACTION READ ONLY`, with the session time
  zone set, a timeout and the row cap.
- Drafts and every builder action accept only POSTs from runbook's own
  pages; see [Drafts](using.md#drafts).
- The desktop app's server listens on 127.0.0.1 only and refuses requests
  for other host names (DNS rebinding).
