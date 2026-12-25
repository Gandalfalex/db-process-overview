# The desktop app

The macOS app shows the same pages as `runbook serve` in a window of its
own, with native tabs and menus. The server inside listens on 127.0.0.1
only, and only answers its own window.

## Install

```sh
make app                          # builds runbook.app (needs Go, Node.js and the Xcode command line tools)
cp -R runbook.app /Applications/
```

The app is signed ad hoc. On first start from a download macOS may ask
for confirmation; a build from source opens directly.

## The folder

Its files are in `~/Library/Application Support/runbook`, created on first
start:

| Path | Holds |
| --- | --- |
| `projects/` | the [project files](projects.md); may be a link, and may have subfolders |
| `.env` | the connection strings, see [Connections](projects.md#connections-env) |
| `settings.json` | the folder chosen in Settings |

**Settings** (Cmd+,) points the app to another folder, a Git checkout of
your team's projects for example. The choice is remembered.
**File > Show Folder in Finder** (Cmd+Shift+O) opens it. Changed files are
picked up within 2 seconds, so editing YAML in an editor next to the app
works too.

`runbook app -folder dir` uses a folder for one run without changing the
setting.

## Building without editing YAML

Everything below writes to the project files. Each change touches only the
lines it is about; the rest of the file, comments included, stays as it
was. If the file was changed meanwhile (by an editor, by Git), nothing is
overwritten: the form says so and saving again writes your version.
Anything the loader would reject is refused with the reason, before it
reaches the file.

### Projects

**+ New project** in the sidebar asks for a title and the database
connection (host, port, service, user, password). The connection is tested
with a small query before anything is written. The project file gets one
data source (`prod` unless you name it otherwise) and a first query showing
the connection; the
connection string goes to `.env`.

### Queries

**+ New query** on a project page, or **Edit** on a query, opens the query
builder:

- **Query:** title, description, SQL. Parameters are found from the
  `:binds` in the SQL as you type; each gets a type, a label, a default,
  options or a pattern.
- **Show as:** the [chart](charts.md) and its columns. Only the fields the
  chart uses are shown; the column names of the last preview are offered.
  **Lines and bands** mark limits and outages.
- **Link and limits:** a column whose values open another query, the
  parameters that dragging over a time chart sets, the row
  limit and how long results are kept.
- **Preview** (Cmd+Enter) runs the query with the test values and shows
  the result as it will look. Under it, **Chart check** notes what could
  make the chart misleading: rows that should be grouped, text where a
  number belongs, too many slices, a cycle in a sankey. See
  [Checking a chart](charts.md#checking-a-chart).
- **Save** writes the query and opens it.

YAML comments inside an edited query are dropped. Renaming and deleting
queries are still done in the file.

A draft (see [Drafts](using.md#drafts)) has **Open in builder to save**,
which takes its SQL along.

### Pages

**+ New page** on a project page, or **Edit page** on a page, arranges
queries in rows:

- **+ Panel** adds a query to a row; **+ Row** adds a row.
- **Width** is a panel's share of its row; a row holds up to 6 shares.
- Drag a panel by its grip (⠿) onto another panel to put it before that
  one, onto the free part of a row to put it at the end, or onto "Drop
  here for a new row". The arrow buttons do the same without dragging.
- **+ New query or chart** opens the query builder; after saving, the new
  query is on the page in a row of its own, and the rest of your unsaved
  layout is kept.
- **Delete page** removes the page, not its queries.

### Main page

**Arrange** beside a project on the main page chooses which of its queries
show there and in which order (the project's `dashboard`).

### Data sources

**Data sources** on a project page lists the databases its queries can run
on: the connection variable, timeout, row limit, how long results are
kept, and the default. Add one by name: it either shares an existing
connection or gets its own, which the app then asks for under
Connections. A data source that a query still uses cannot be removed;
when only one is left it becomes the default.

### Connections

**Connections** in the sidebar edits the connection strings in `.env`, one
form per variable. Passwords are never shown; left empty, the old one
stays.

### Unsaved changes

The forms above ask before their changes are lost: on links, Back and
Forward, reload, closing a tab and quitting.

## Window

| Keys | Does |
| --- | --- |
| Cmd+T, + in the tab bar | new tab |
| Cmd+click | open a link in a background tab |
| Ctrl+Tab, Ctrl+Shift+Tab | next, previous tab |
| Cmd+W | close the tab; the last one quits |
| Cmd+[, Cmd+], swipe | back, forward (also the buttons beside the name) |
| Cmd+R | reload |
| Cmd+plus, Cmd+minus, Cmd+0 | zoom |
| Cmd+Shift+H | main page |
| Cmd+, | settings |
| Cmd+Shift+O | show the folder in Finder |
| `/` | search queries |
| Cmd+Enter | preview, in the query builder |

**Copy result** takes the place of "Copy link", since a link would only
open on this Mac: it copies the query, its parameters and up to 100 rows
as Markdown, ready for a ticket.

## Good to know

- Drafts and the builders are on in the app. `runbook app -edit=false`
  turns both off; `runbook serve` never has the builders.
- An app started from Finder does not see variables exported in a shell:
  the connection strings belong in `.env`.
- The log is `~/Library/Logs/runbook.log`.
- `make run-app` starts the app against the local dev database (see
  [Development](development.md)).
