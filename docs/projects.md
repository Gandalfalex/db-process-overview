# Project files

One YAML file per project in `projects/`, or in a subfolder of it
(`projects/logistics/transfers/shop.yaml`). Folders only group: the sidebar
shows them as a tree, but the project name is the URL (`/p/shop`) and must
be unique across all folders. Folders starting with `.` are skipped (`.git`,
ConfigMap internals). [`projects/examples/gallery.yaml`](../projects/examples/gallery.yaml)
is a complete example with every chart type.

In the desktop app the [builders](app.md#building-without-editing-yaml)
write these files for you; this page is the reference for both.

## A whole file

```yaml
project: shop                     # the name in URLs: lower case, digits, - and _
title: Shop transfers             # shown in the sidebar

datasources:
  prod: { dsn_env: SHOP_PROD_DSN, timeout: 30s }
  test: { dsn_env: SHOP_TEST_DSN, max_rows: 2000, cache: 0s }
default_datasource: prod

dashboard: [errors-today, stuck]  # queries on the main page, in order

pages:
  order:
    title: One order
    rows:
      - [order-header, { query: order-steps, width: 2 }]

queries:
  stuck:
    title: Not finished
    description: Orders whose last step is older than some hours.
    params:
      hours: { type: int, default: 4, label: older than (hours) }
    chart: table
    link: { column: REF_ID, query: order-steps, param: order_id }
    sql: |
      SELECT ref_id, status, MAX(timeneu) AS last_change
      FROM transfer_prot
      GROUP BY ref_id, status
      HAVING MAX(timeneu) < SYSDATE - :hours / 24
```

## Data sources

| Key | Meaning | Default |
| --- | --- | --- |
| `dsn_env` | the environment variable with the connection string | required |
| `timeout` | how long a run may take (`30s`, `2m`) | `30s` |
| `max_rows` | rows fetched at most, see [Row cap](using.md#row-cap) | `500` |
| `cache` | how long a result is reused (`0s`: never) | `2m` |

`default_datasource` names the one used unless a query or the form above
the results picks another. A query pinned to one with
`datasource: test` always runs on that one.

## Queries

| Key | Meaning |
| --- | --- |
| `title`, `description` | shown above the result and in search |
| `sql` | exactly one SELECT or WITH statement; a trailing `;` is dropped |
| `params` | the parameters, one per `:bind` in the SQL |
| `chart` | how the result is shown; see [Charts](charts.md). Default `table` |
| `x`, `x_end`, `y`, `color`, `value`, `line` | the result columns the chart uses; see [Charts](charts.md) |
| `marks` | lines and bands for limits or outages; see [Marks](charts.md#marks-lines-and-bands) |
| `range` | date parameters that dragging over the chart sets; see [Range](charts.md#range-picking-a-time-range) |
| `link` | a column whose values open another query |
| `datasource` | pin the query to one data source |
| `max_rows`, `cache` | override the data source's |

The query id (the key under `queries`) is its URL: lower case letters,
digits, `-` and `_`.

### Parameters

```yaml
params:
  order_id: { type: string, required: true, pattern: '[0-9]+' }
  days:     { type: int, default: 1 }
  status:   { type: int, label: last status, options: ['100', '300', '900'] }
  since:    { type: datetime }
```

| Key | Meaning |
| --- | --- |
| `type` | `string`, `int`, `number`, `date` (YYYY-MM-DD), `datetime` (YYYY-MM-DD HH:MM, also the `T` form and RFC 3339) |
| `required` | the query does not run without it; excludes `default` |
| `default` | filled in when the form opens; dashboards run with it |
| `label` | the field's label instead of its name |
| `options` | a drop-down instead of a text field |
| `pattern` | a regular expression the whole value must match |

`datasource` and `refresh` cannot be parameter names: the addresses use
them.

Dates and times are Europe/Berlin; the database session runs in that zone
too. An empty optional parameter binds NULL, so
`(:status IS NULL OR status = :status)` makes a filter optional.

### Links

```yaml
link: { column: REF_ID, query: order-steps, param: order_id }
```

Each value of `REF_ID` opens `order-steps` with `order_id` set to it.
`param` can be left out when the target query has only one parameter.

## Pages

```yaml
pages:
  order:
    title: One order
    description: Pick an order; its header and steps fill in next to it.
    rows:
      - [order-header, { query: order-steps, width: 2 }]
      - [orders]
```

Each row holds the panels that sit side by side. A panel is a query id, or
`{ query: id, width: n }` to make it n shares wide; a row holds at most 6
shares. A link to a query on the same page stays on the page.

## Dashboard

```yaml
dashboard: [open-orders, avg-lead-time, outcome-per-day]
```

The queries shown for this project on the main page, in this order. They
run with their default parameters, so none may have a `required` one (the
loader checks).

## What the loader checks

A file with problems is refused with every problem listed; the last good
version stays active, and the log says what is wrong. It checks:

- unknown keys (typos), names that don't fit in a URL
- SQL that is not exactly one SELECT or WITH: `FOR UPDATE`, `INTO`, PL/SQL
  blocks, several statements
- `:binds` without a parameter, parameters the SQL does not use
- defaults and options that don't parse as the parameter's type or don't
  match its pattern
- dashboard queries that don't exist, are listed twice or have a
  `required` parameter
- pages with unknown or repeated queries, empty rows, more than 6 shares
  in a row
- unknown chart types, chart keys the chart does not use (`value` on a
  bar), several `y` columns where one fits, links to missing queries or
  parameters
- marks on an axis the chart does not have, a `range` whose parameters no
  query has

`runbook check` loads every file and reports the same, plus which
connection variables are set.

## Connections (.env)

Connection strings never sit in project files: a data source names an
environment variable (`dsn_env: SHOP_PROD_DSN`). The value has the form

```
oracle://user:password@host:1521/service
```

The variables come from the real environment or from `.env` (in the app:
in its folder; with `serve`: the working directory, or `-env path`). The
real environment wins, so on a server the secrets stay where they are.

`.env` holds `KEY=VALUE` lines, `#` comments, an optional `export`,
`'literal'` or `"escaped"` values, no `$` expansion. Changes are picked up
within 2 seconds. Keep it readable only by you (`chmod 600 .env`); a
warning is logged otherwise. It is git-ignored; `.env.example` shows the
format.

Use a **read-only database user**. It is the real protection; everything
else runbook does is a second line.
