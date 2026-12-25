# runbook

Saved, parameterized Oracle queries for investigating support tickets, as a
macOS app or a small web server.

The same handful of queries tends to get rewritten for every ticket, and
the results pasted in by hand. runbook keeps them in one YAML file per
project, reviewed in Git like code. Pick a query, fill in its parameters,
and get the result as a table, a card, a number or a chart. Click an order
number in one result and the next query opens with it filled in, so an
investigation becomes a trail of links. Pages put related queries side by
side, and the main page shows every project's dashboard.

runbook only reads: a read-only database user, a read-only transaction per
run, bind variables, a timeout and a row cap. It is one Go binary with
everything built in.

## Getting started

**Desktop app (macOS):**

```sh
make app                                  # needs Go, Node.js and the Xcode command line tools
cp -R runbook.app /Applications/
```

On first start it creates `~/Library/Application Support/runbook`. Use
"+ New project" in the sidebar to connect a database and build queries,
charts and pages there. Or point Settings (Cmd+,) at a folder that already
has project files.

**In a browser:**

```sh
cp .env.example .env && chmod 600 .env    # connection strings
make build                                # needs Go and Node.js
./runbook check                           # validate projects/
./runbook serve                           # http://localhost:8080
```

A project file looks like this:

```yaml
project: shop
title: Shop transfers
datasources:
  prod: { dsn_env: SHOP_PROD_DSN }
default_datasource: prod

queries:
  errors-per-day:
    title: Errors per day
    params:
      days: { type: int, default: 30 }
    chart: bar
    x: DAY
    y: ERRORS
    sql: |
      SELECT TRUNC(timeean) AS day, COUNT(*) AS errors
      FROM transfer_prot
      WHERE status = 900 AND timeean >= SYSDATE - :days
      GROUP BY TRUNC(timeean)
      ORDER BY day
```

`projects/examples/gallery.yaml` has a working example of every chart.

## Documentation

- [The desktop app](docs/app.md)
- [Using runbook](docs/using.md)
- [Project files](docs/projects.md)
- [Charts](docs/charts.md)
- [Server and API](docs/server.md)
- [Development](docs/development.md)

The same pages are under "Docs" in the app.

To have Claude Code write a chart into a project, use the
`chart-builder` agent in `.claude/agents/`
([how it works](docs/charts.md#letting-claude-write-a-chart)).
