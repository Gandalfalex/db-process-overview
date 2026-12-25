# Charts

A query's `chart` says how its result is shown. Chart keys (`x`, `y`, …)
name result columns. Oracle returns column names in upper case; the keys
may be written either way. Keys left out are filled with the result's
columns in order, but naming them makes a query easier to read and keeps
working when the SQL gets another column.

If the columns don't fit the chart (a column missing, a timeline without a
time column), the result is shown as a table with a warning. The page
never fails because of a chart.

Every example below runs on the demo data of the dev database; all of them
are in [`projects/examples/gallery.yaml`](../projects/examples/gallery.yaml)
(the "Chart gallery" project in the app).

## Choosing a chart

| You want to show | Chart |
| --- | --- |
| raw rows to read or click through | `table` |
| one record, field by field | `kv` |
| one number | `stat` |
| one number against a target or limit | `gauge` |
| a count or amount per category | `bar` |
| how something changes over time | `line` |
| what happened when, per item | `timeline` |
| how two numbers relate, outliers | `scatter` |
| a number per pair of categories (day × hour) | `heatmap` |
| shares of a whole, few categories | `pie` |
| shares of a whole, many or grouped | `treemap` |
| how items move between states | `sankey` |
| what connects to what, with ways back | `graph` |
| how spread out a number is, per group | `boxplot` |
| how a number is distributed | `histogram` |
| one number per day over weeks or months | `calendar` |
| first, highest, lowest and last value per period | `candlestick` |

Any chart with axes can also have [lines and bands](#marks-lines-and-bands)
for limits and outages, and time charts can
[set the time range](#range-picking-a-time-range) of the other panels.

## Overview

| Chart | Keys | Rows the SQL returns |
| --- | --- | --- |
| `table` | – | anything |
| `kv` | – | one row |
| `stat` | `y` | one row; `y` a number |
| `bar` | `x`, `y` (one or more), `color`, `line` | one row per `x` (per `x` and `color` with color) |
| `line` | `x`, `y` (one or more), `color` | one row per `x` (and `color`), ordered by `x` |
| `timeline` | `x`, `y`, `x_end`, `color` | one row per event; `x` (and `x_end`) DATE or TIMESTAMP |
| `scatter` | `x`, `y`, `color` | one row per point; `x` number or time, `y` number |
| `heatmap` | `x`, `y`, `value` | one row per cell |
| `pie` | `x`, `y` | one row per slice, at most 8 |
| `sankey` | `x`, `y`, `value` | one row per transition from `x` to `y` |
| `boxplot` | `x`, `y` | one row per measurement (raw, not aggregated) |
| `histogram` | `x`, `color` | one row per item; `x` a number |
| `calendar` | `x`, `value` | one row per day; `x` a DATE |
| `treemap` | `x`, `y`, `color` | one row per box (per `x` and `color` with color) |
| `gauge` | `y`, `value` | one row; `y` a number, `value` the end of the scale |
| `graph` | `x`, `y`, `value` | one row per connection from `x` to `y` |
| `candlestick` | `x`, `y` (four) | one row per period, ordered by `x` |

## table

```yaml
chart: table
link: { column: REF_ID, query: order-steps, param: order_id }
```

Sortable, filterable. The default when `chart` is left out. Wide tables
take a whole row on a project page.

## kv

The first row as a two-column card: column name, value. For the header of
one record. Return one row.

## stat

```yaml
chart: stat
y: OPEN_ORDERS
sql: SELECT COUNT(*) AS open_orders, ... FROM ...
```

One big number from the first row. Other columns stay in the API result.

## bar

```yaml
chart: bar
x: NEXT_STATE
y: [AVG_MIN, P90_MIN, MAX_MIN]      # one bar per column, side by side
```

```yaml
chart: bar
x: DAY
y: ORDERS
color: OUTCOME                      # stacked: one segment per OUTCOME value
```

Categories in the order the SQL returns them, so `ORDER BY` decides. With
`color`, return long rows (`DAY, OUTCOME, ORDERS`) and group by both; the
chart turns them into stacked segments. Several `y` columns and `color`
don't mix.

```yaml
chart: bar
x: HOUR
y: STARTED
line: AVG_6H                        # one or more columns as lines over the bars
```

`line` suits an average, a total or a target next to the amounts. It shares
the bars' scale, so it must be the same kind of number: two scales on one
chart suggest connections that are not there. With `color`, the rows of one
`x` repeat the line's value (`SUM(COUNT(*)) OVER (PARTITION BY day)`).

Pitfalls: `x` repeating without `color` (forgot `GROUP BY`); `y` as text
(`TO_CHAR` or a unit in the value); more than about 60 bars.

## line

```yaml
chart: line
x: HOUR
y: [STARTED, FINISHED, FAILED]
```

A time axis when `x` holds DATE or TIMESTAMP values (points are spaced by
time), else categories. With more than 60 points a zoom bar appears.
`color` draws one line per value, like bar. Times are drawn
in order, whatever order the rows have; order other `x` values in SQL.

Use DATE values for `x`, not `TO_CHAR(...)`: text gives evenly spaced
categories, which hides missing hours. To bucket by hour: `TRUNC(timeean, 'HH24')`.

## timeline

```yaml
chart: timeline
x: TIMEEAN          # start
x_end: TIMENEU      # end; without it, a row ends where the next begins
y: NEXT_STATE       # one lane per value
color: STATUS
link: { column: REF_ID, query: order-steps }
```

Gantt lanes: one lane per `y` value, a bar per row from `x` to `x_end`. A
last row without an end is a diamond. Good for the history of one order,
or many orders with one lane each. Keep it under about 40 lanes.

## scatter

```yaml
chart: scatter
x: STARTED
y: MINUTES
color: OUTCOME
link: { column: REF_ID, query: order-steps }
```

One point per row. `x` a number or a time, `y` a number. With a link,
clicking a point opens it.

## heatmap

```yaml
chart: heatmap
x: HOUR_OF_DAY
y: NEXT_STATE
value: AVG_MIN
```

A grid of `x` × `y`, each cell shaded by `value`. Return one row per
cell: `GROUP BY` both. Repeated pairs show only one of their values.
Bucket fine values (`TO_CHAR(t, 'HH24')`) to keep it under about 60
columns.

## pie

```yaml
chart: pie
x: STATE
y: ORDERS
sql: |
  SELECT state, COUNT(*) AS orders FROM ... GROUP BY state
```

A donut with the total in the middle; names and shares in the legend.
Slices keep the colour of their value across charts. Use it for few
categories (up to 8; small slices vanish past that). For more, keep the largest
seven and sum the rest:

```sql
SELECT CASE WHEN rn <= 7 THEN state ELSE 'other' END AS state, SUM(orders) AS orders
FROM (SELECT state, COUNT(*) AS orders, ROW_NUMBER() OVER (ORDER BY COUNT(*) DESC) AS rn
      FROM ... GROUP BY state)
GROUP BY CASE WHEN rn <= 7 THEN state ELSE 'other' END
```

Sizes must not be negative. To compare amounts rather than shares, a bar
reads better.

## sankey

```yaml
chart: sankey
x: FROM_STATE
y: TO_STATE
value: ORDERS
sql: |
  WITH s AS (
    SELECT ref_id, next_state,
           LAG(next_state) OVER (PARTITION BY ref_id ORDER BY timeean) AS prev_state
    FROM transfer_prot WHERE timeean >= SYSDATE - :days
  )
  SELECT NVL(prev_state, 'START') AS from_state, next_state AS to_state,
         COUNT(DISTINCT ref_id) AS orders
  FROM s GROUP BY NVL(prev_state, 'START'), next_state
```

Bands from state to state, as wide as `value`. `LAG` over each item's
history gives the transitions; `NVL(..., 'START')` gives where they begin.

A sankey cannot draw cycles. Transitions back to an earlier state
(SENT → RECEIVED → SENT) are left out, the weakest first, and the chart
says how many. If retries matter, number the repeats in SQL
(`next_state || '_' || ROW_NUMBER() OVER (PARTITION BY ref_id, next_state ORDER BY timeean)`).
Rows from a state to itself are not drawn either.

## boxplot

```yaml
chart: boxplot
x: NEXT_STATE
y: MINUTES
max_rows: 5000
sql: |
  SELECT next_state, ROUND((timeneu - timeean) * 1440, 1) AS minutes
  FROM transfer_prot WHERE timeean >= SYSDATE - :days
```

Per group, the spread of `y`: the box runs from the 25th to the 75th
percentile with a line at the median, whiskers reach the farthest values
within 1.5 box lengths, values beyond are dots. Hover for the numbers.

Return the **raw values**, one row per measurement; the chart computes the
quartiles. An aggregated row per group is a mistake. That usually means
more rows than the default cap of 500: raise `max_rows`. Groups keep the
order of the SQL (order with a `CASE` in `ORDER BY`).

## histogram

```yaml
chart: histogram
x: MINUTES
color: OUTCOME
max_rows: 5000
```

How many rows fall in each range of `x`. Bins are picked from the data
(round widths like 5, 10, 20). With `color`, counts stack per value.
Return one row per item, unaggregated; fewer than about 20 rows say little.

## calendar

```yaml
chart: calendar
x: DAY
value: ERRORS
sql: |
  SELECT TRUNC(timeean) AS day, COUNT(*) AS steps,
         SUM(CASE WHEN status = 900 THEN 1 ELSE 0 END) AS errors
  FROM transfer_prot WHERE timeean >= TRUNC(SYSDATE) - :days
  GROUP BY TRUNC(timeean)
```

One cell per day, Monday on top, weeks left to right, shaded by `value`.
Shows at least 12 weeks and at most the last year of the data. `x` must be
a DATE (`TRUNC(t)`), not text. Several rows on one day are summed.

## treemap

```yaml
chart: treemap
x: DURATION
y: STEPS
color: NEXT_STATE                   # optional: groups the boxes
```

A box per `x` value, as large as `y`. With `color`, the boxes of one value
sit together under its name. It shows more shares than a pie; names of small
boxes are in the tooltip. Sizes must not be negative.

## gauge

```yaml
chart: gauge
y: PERCENT
value: CAPACITY                     # optional column: end of the scale, else 100
marks:
  - { y: [0, 60], label: too low }
  - { y: 90, label: target }
```

One number from the first row on a scale from 0. Marks run along the
outside. Without a target or limit, `stat` says the same in less space.

## graph

```yaml
chart: graph
x: FROM_STATE
y: TO_STATE
value: ORDERS                       # optional; without a third column each row counts once
```

Nodes and arrows, thicker for a larger `value`. Unlike a sankey it shows
cycles, so it suits retries and calls between systems. Keep it under about
60 nodes.

## candlestick

```yaml
chart: candlestick
x: BUCKET
y: [FIRST_MIN, MAX_MIN, MIN_MIN, LAST_MIN]    # open, high, low, close
```

Per period, a box from the first to the last value and a thin line from the
lowest to the highest. Blue rose, orange fell. The order of the four columns
matters. In SQL: `MIN(v) KEEP (DENSE_RANK FIRST ORDER BY t)` is the first
value, `... LAST ...` the last.

## Marks: lines and bands

```yaml
marks:
  - { y: 60, label: SLA }                                          # a line
  - { y: [30, 60], label: watch }                                  # a band
  - { x: '2026-01-31 14:00', label: deploy }
  - { x: ['2026-01-31 14:00', '2026-01-31 15:30'], label: outage }
```

One value draws a line, two draw a band. A `y` mark beyond the data makes
the axis longer; an `x` mark outside the shown time is left out.

| Chart | Marks on |
| --- | --- |
| `bar`, `line`, `scatter`, `candlestick` | `x`, `y` |
| `timeline` | `x` |
| `boxplot`, `gauge` | `y` |

On bars and candlesticks over time, an `x` mark goes to the bucket its time
falls in. On other categories, name the category (`x: SENT`). Limits that
change over time belong in the SQL: select them as another column and draw
it as a line.

## Range: picking a time range

```yaml
queries:
  starts-per-hour:                  # the overview
    chart: bar
    x: HOUR
    range: { from: t_from, to: t_to }
    ...
  orders-in-window:                 # follows the picked range
    params:
      t_from: { type: datetime }
      t_to: { type: datetime }
    sql: |
      SELECT ... FROM transfer_prot
      WHERE timeean >= SYSDATE - 5
        AND (:t_from IS NULL OR timeean >= :t_from)
        AND (:t_to IS NULL OR timeean < :t_to)
```

Dragging over the chart sets the two parameters on the page, and every query
there that has them runs again with the new range. It works like a link: the
range is in the URL, Back undoes it, **Clear range** removes it. If no query
on the page has the parameters, the project page opens.

The query with `range` need not have the parameters. Without them it stays
as it is and shows the picked range as a band; with them it zooms in.

- Works on `bar`, `line`, `scatter`, `timeline` and `candlestick` when `x`
  holds dates or times.
- Both parameters are `datetime` or both are `date`. With `datetime`, the
  end is exclusive (`< :t_to`), to the minute. With `date`, the end is the
  last day picked (`< :t_to + 1`).
- Keep a fixed limit such as `SYSDATE - 5` in the SQL, so the query stays
  small while no range is picked.

The gallery's page "Pick a time window" shows it.

## Colours

Colours come from a fixed 32-slot palette with separate light and dark
steps. The colour follows the **value**, not its rank: a hash of the value
picks the slot, so status 300 keeps its colour across reloads and charts.
When two values on one chart pick the same slot, one of them moves to the
next free slot, so its colour can depend on which other values are there.
Past 32 values, the rest share a grey. With that many colours some look
alike: the legend and the tooltip tell them apart.
Heatmaps and calendars use one blue ramp.

## Checking a chart

A chart that draws is not always right: an ungrouped bar shows one bar per
row stacked on the same category, a boxplot over averages shows nothing,
a pie with 20 slices is unreadable. runbook checks a result against its
chart:

- in the app, **Preview** in the query builder shows them as **Chart
  check** under the result;
- in a terminal, `runbook run` prints them as `advice:`.

```console
$ runbook run gallery/state-flow days=3
gallery/state-flow on prod: 6 rows in 38 ms
columns: FROM_STATE VARCHAR2, TO_STATE VARCHAR2, ORDERS NUMBER
chart:   sankey x=FROM_STATE y=TO_STATE value=ORDERS

FROM_STATE  TO_STATE  ORDERS
START       RECEIVED  303
...
```

`runbook run project/query [param=value ...]` runs one query the way the
pages do (same parameter checks, row cap and chart fitting) and prints the
columns with their types, the chart as it will be drawn, `warning:` lines
(the chart falls back to a table, rows were cut off at the row cap, or the
link column is missing) and `advice:` lines (it draws, but likely
misleads). The exit status is 1 when the run fails or the chart falls back
to a table. Flags: `-dir` (projects folder), `-env`
(`.env` file), `-ds` (data source), `-rows` (rows to print), `-json` (the
API result with an `advice` list).

For the app's folder:

```sh
F=~/Library/Application\ Support/runbook
runbook run -dir "$F/projects" -env "$F/.env" shop/stuck hours=4
```

The checks:

| Chart | Advice when |
| --- | --- |
| all | no rows; more than 32 `color` values |
| `stat`, `kv` | more than one row |
| `bar`, `line` | `y` not a number; `x` repeats without `color`; more than 60 bars |
| `timeline` | `x` or `x_end` not a date or time; more than 40 lanes |
| `scatter` | `x` mixed or neither numbers nor times; `y` not a number |
| `heatmap` | `value` not a number; repeated cells; more than 60 columns |
| `pie` | more than 8 slices; negative or non-number sizes |
| `sankey` | `value` not a number; rows to the same state; transitions that close a cycle |
| `boxplot` | one row per group (aggregated); fewer than about 5 values per group |
| `histogram` | `x` not a number; fewer than 20 rows |
| `calendar` | `x` not a date; `value` not a number; repeated days |
| `treemap` | negative or non-number sizes; more than 100 boxes |
| `gauge` | more than one row; number outside the scale |
| `graph` | `value` not a number; more than 60 nodes |
| `candlestick` | columns not in the order open, high, low, close; `x` repeats |
| `line` columns, `marks` | line not a number; `x` mark whose category or time is not on the axis |

The gallery queries pass all checks; the integration tests keep it so.

## Letting Claude write a chart

The repository has a Claude Code agent for this,
`.claude/agents/chart-builder.md`. Ask Claude Code something like "add a
chart of errors per day to shop" or "why does the outcome chart look
wrong?". The agent picks the chart with the table above, writes the query
into the project file, and runs `runbook check` and `runbook run` against
the database until there are no warnings and no advice. It works on the
project files only and never runs SQL other than through runbook, so the
read-only rules hold for it too.
