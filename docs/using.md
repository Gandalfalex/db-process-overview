# Using runbook

## The pages

**Main page** (`/`): the dashboards of all projects side by side, grouped
by folder, so patterns across systems show at a glance. Each project picks
its dashboard queries ([`dashboard`](projects.md#dashboard)); they run
with their default parameters. A linked value opens the project page with
it filled in.

**Project page** (`/p/{project}?params`): every query of a project on one
page. One form holds all parameters; a name used by several queries is one
field. Each query whose required parameters are filled runs; the others
say what they need. Up to 4 queries run at once. **Open ↗** on a panel
opens that query on its own page.

**Pages** (`/p/{project}/{page}?params`): queries that belong together,
arranged in rows ([`pages`](projects.md#pages), or **Edit page** in the
app). Like the project page, a page has one form for all its parameters.
Pages are listed in the sidebar above the queries. On narrow windows the
rows stack.

**Query page** (`/q/{project}/{query}?params`): the parameter form on top,
the result below. Opening the URL runs the query when every required
parameter is in it, so a link from a ticket shows the result directly.
**Copy link** copies that URL (in the app: **Copy result**, see
[the app](app.md#window)).

## Following a trail

A column with a [`link`](projects.md#links) is clickable: an order number
in "Not finished" opens that order's steps. On a scatter, timeline, pie or treemap,
clicking a mark does the same. On a project page or page the link sets the
parameter on the same page and jumps to the query that uses it, so the
order's details appear next to the overview it came from. Back and forward
retrace the investigation.

## Finding queries

The sidebar shows the current project's queries and pages; other projects
stay folded, grouped in their folders. Type in the search box (or press
`/`) to search every project by title, id, description or project name.
Enter opens the first hit, Esc clears.

## Results

- **Tables:** click a header to sort, type in the filter box to narrow the
  rows. Under a chart the same rows are in the collapsible **Table**.
- **SQL:** every query shows its statement under **SQL**, each bind
  variable marked and, after a run, the value it ran with.
- **Charts:** hover for the values; see [Charts](charts.md).
- **Time range:** where a chart says so, drag over it to look at that time
  only. Every query on the page that takes a time range follows; **Clear
  range** or Back undoes it.
- **Dark mode:** the switch at the bottom of the sidebar (Auto, Light,
  Dark). Auto follows the system. Charts redraw in the new colours at once.

## Loading

Pages show right away and fill in as their queries finish, up to four at a
time per page; the others show **Running…** and appear when their query is
done. A query keeps running when you leave its page (up to the data
source's timeout), and its result goes to the cache, so coming back does
not run it twice. Drafts and previews are stopped instead. **Cancel** beside "Running…" stops it in the database.

## Row cap

Large production tables without fitting indexes are slow to read in full,
so a run fetches at most **500 rows** unless the data source or query says
otherwise (`max_rows`). The cap goes to Oracle as
`SELECT * FROM (<query>) WHERE ROWNUM <= 501`, Oracle's top-N form: the
query's `ORDER BY` is kept and the optimizer plans for the first rows
only. A cut-off result says so. A query that must sort or group a whole
table still reads all of it before the first row; the cap helps most on
plain filters. If the wrapper cannot be used (two columns with the same
name, ORA-00918), the query runs as written and the fetch stops at the
cap.

## Cache

Results are kept for **2 minutes** per query, parameters and data source,
so moving between the main page, a project page and a query page does not
ask the database again. A cached result shows "cached · 40 s ago" and
**Refresh**, which fetches it anew; a shared link never carries the
refresh. Identical runs that overlap share one database trip. Set `cache`
per data source or query (`5m`, or `0s` for off). Drafts and errors are
never cached. The cache is in memory, at most 200,000 rows in all
(`-cache-rows`).

## Drafts

With drafts on (always in the app; `serve -edit` in the browser), a query
page offers **Edit and run as draft** under the SQL: a one-off run of
edited SQL, for trying a variation during an investigation. A draft is
never saved. To keep it, **Open in builder to save** (app) or **Copy as
YAML** for the project file.

What keeps drafts safe:

- **The same rules as the project files:** exactly one SELECT or WITH
  statement (no DML, DDL, PL/SQL, `FOR UPDATE`, `INTO`), bind variables
  only, and only the query's own parameters; then the same read-only
  transaction, read-only database user, timeout and row cap as every run.
- **POST only, from runbook's own pages.** A draft cannot be put in a
  link, so a URL in a ticket or a chat preview only ever runs reviewed SQL.
  Requests the browser does not mark as same-origin are refused.
- **Visible:** the result carries the banner "Edited — not the saved
  query" and has no "Copy link".
- **Logged:** every draft run is logged with project, query, data source,
  user (from oauth2-proxy's headers when present) and the SQL.
- **Off by default in `serve`.** Without `-edit` the editor is not shown
  and the endpoint answers 404.
