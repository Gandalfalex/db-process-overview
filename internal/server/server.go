// Package server is the HTTP API (projects, runs, the builders that write
// project files) and serves the built frontend, which is all in web/.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/sqlsafe"
	"runbook/web"
)

type Server struct {
	projects func() *project.Set
	exec     exec.Executor
	getenv   func(string) string
	log      *slog.Logger
	mux      *http.ServeMux
	edit     bool // draft runs of edited SQL allowed
	desktop  bool // shown in the desktop app, not in a browser

	files  *Files     // what the builder writes to; nil without builder
	fileMu sync.Mutex // one save at a time

	settings *Settings // nil outside the desktop app
	docs     fs.FS     // nil: no docs
	ui       fs.FS     // the built frontend

	runWait time.Duration // how long a started run is waited for before a token is returned
	pendMu  sync.Mutex
	pending map[string]*pendingRun
}

// Option changes a Server; used by tests.
type Option func(*Server)

// WithEnv replaces os.Getenv for looking up DSNs.
func WithEnv(getenv func(string) string) Option { return func(s *Server) { s.getenv = getenv } }

// WithRunWait sets how long an async run is waited for; one that takes
// longer is answered with a token to ask again with.
func WithRunWait(d time.Duration) Option { return func(s *Server) { s.runWait = d } }

// WithEdit allows running edited SQL as drafts.
func WithEdit(on bool) Option { return func(s *Server) { s.edit = on } }

// WithDesktop tells the frontend that it runs in the desktop app: back and
// forward buttons, and results are copied as text since links only work here.
func WithDesktop() Option { return func(s *Server) { s.desktop = true } }

// WithUI replaces the built frontend; used by tests.
func WithUI(ui fs.FS) Option { return func(s *Server) { s.ui = ui } }

func New(projects func() *project.Set, ex exec.Executor, log *slog.Logger, opts ...Option) *Server {
	s := &Server{projects: projects, exec: ex, getenv: os.Getenv, log: log, mux: http.NewServeMux(),
		ui: web.Dist(), runWait: 200 * time.Millisecond, pending: map[string]*pendingRun{}}
	for _, o := range opts {
		o(s)
	}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	s.mux.HandleFunc("GET /api/app", s.appInfo)
	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("GET /api/projects/{p}/queries/{q}/sql", s.querySQL)
	s.mux.HandleFunc("POST /api/projects/{p}/queries/{q}/run", s.runQuery)
	s.mux.HandleFunc("GET /api/runs/{token}", s.runResult)
	s.mux.HandleFunc("POST /api/runs/{token}/cancel", s.own(s.cancelRun))
	if s.edit {
		s.mux.HandleFunc("POST /api/projects/{p}/queries/{q}/draft", s.own(s.draftRun))
	}
	if s.docs != nil {
		s.docsRoutes()
	}
	if s.settings != nil {
		s.settingsRoutes()
	}
	if s.files != nil {
		s.builderRoutes()
		s.layoutRoutes()
		s.sourcesRoutes()
		s.connectionRoutes()
	}
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no endpoint %s %s", r.Method, r.URL.Path)
	})
	s.mux.HandleFunc("/", s.frontend) // not "GET /", which would clash with "/api/"
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// --- GET /api/projects

type projectJSON struct {
	Name              string      `json:"name"`
	Title             string      `json:"title,omitempty"`
	Datasources       []string    `json:"datasources"`
	DefaultDatasource string      `json:"default_datasource"`
	Group             []string    `json:"group,omitempty"`
	Dashboard         []string    `json:"dashboard,omitempty"`
	Queries           []queryJSON `json:"queries"`
	Pages             []pageJSON  `json:"pages,omitempty"`
}

type pageJSON struct {
	ID          string               `json:"id"`
	Title       string               `json:"title"`
	Description string               `json:"description,omitempty"`
	URL         string               `json:"url"`
	Rows        [][]project.PanelRef `json:"rows"`
}

type queryJSON struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Datasource  string         `json:"datasource,omitempty"`
	Chart       string         `json:"chart"`
	Params      []paramJSON    `json:"params"`
	Link        *project.Link  `json:"link,omitempty"`
	Range       *project.Range `json:"range,omitempty"`
}

type paramJSON struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Label    string   `json:"label,omitempty"`
	Required bool     `json:"required,omitempty"`
	Default  *string  `json:"default,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Options  []string `json:"options,omitempty"`
}

func (s *Server) listProjects(w http.ResponseWriter, _ *http.Request) {
	out := []projectJSON{}
	for _, p := range s.projects().Projects {
		out = append(out, describeProject(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func describeProject(p *project.Project) projectJSON {
	pj := projectJSON{
		Name: p.Name, Title: p.Title, Datasources: p.DatasourceNames(),
		DefaultDatasource: p.DefaultDatasource, Queries: []queryJSON{},
		Group: p.Group, Dashboard: p.Dashboard,
	}
	for _, pg := range p.Pages {
		pj.Pages = append(pj.Pages, pageJSON{ID: pg.ID, Title: pg.Title, Description: pg.Description,
			URL: pageURL(p.Name, pg.ID), Rows: rowsJSON(pg.Rows)})
	}
	for _, q := range p.Queries {
		qj := queryJSON{
			ID: q.ID, Title: q.Title, Description: q.Description, Datasource: q.Datasource,
			Chart: q.Chart, Link: q.Link, Range: q.Range, Params: []paramJSON{},
		}
		for _, par := range q.Params {
			qj.Params = append(qj.Params, paramJSON{
				Name: par.Name, Type: par.Type, Label: par.Label, Required: par.Required,
				Default: par.Default, Pattern: par.Pattern, Options: par.Options,
			})
		}
		pj.Queries = append(pj.Queries, qj)
	}
	return pj
}

func rowsJSON(rows []project.Row) [][]project.PanelRef {
	out := make([][]project.PanelRef, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}

// --- POST /api/projects/{p}/queries/{q}/run

type runRequest struct {
	Params     map[string]json.RawMessage `json:"params"`
	Datasource string                     `json:"datasource"`
	Refresh    bool                       `json:"refresh"` // skip a cached result
	Async      bool                       `json:"async"`   // answer 202 with a token when it takes long
}

type runResponse struct {
	Project    string            `json:"project"`
	Query      string            `json:"query"`
	Datasource string            `json:"datasource"`
	Params     map[string]string `json:"params"`
	URL        string            `json:"url"`
	Columns    []exec.Column     `json:"columns"`
	Rows       [][]any           `json:"rows"`
	Truncated  bool              `json:"truncated"`
	DurationMS int64             `json:"duration_ms"`
	Cached     bool              `json:"cached"` // reused, not fetched for this request
	FetchedAt  time.Time         `json:"fetched_at"`
	Chart      project.Chart     `json:"chart"`
	Link       *project.Link     `json:"link,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`

	// of drafts and previews
	Advice    []string  `json:"advice,omitempty"`     // what could make the chart misleading
	SQL       []sqlPart `json:"sql,omitempty"`        // the statement that ran
	DraftYAML string    `json:"draft_yaml,omitempty"` // as a project file snippet
}

type errorResponse struct {
	Error   string            `json:"error"`
	Fields  map[string]string `json:"fields,omitempty"`
	Rev     string            `json:"rev,omitempty"`     // the file as it is now, after a 409
	Refused bool              `json:"refused,omitempty"` // the SQL was not allowed to run
}

func (s *Server) runQuery(w http.ResponseWriter, r *http.Request) {
	p, q, ok := s.lookup(w, r) // one snapshot for the whole request
	if !ok {
		return
	}
	var req runRequest
	if r.ContentLength != 0 {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !(errors.Is(err, io.EOF) && r.ContentLength < 0) {
			writeError(w, http.StatusBadRequest, "request body: %v", err)
			return
		}
	}
	raw, err := paramStrings(req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "params: %v", err)
		return
	}
	run := func(ctx context.Context) (*runResponse, *runError) {
		return s.execute(ctx, p, q, raw, runOpts{Datasource: req.Datasource, Refresh: req.Refresh})
	}
	if req.Async {
		s.start(w, r, run)
		return
	}
	res, rerr := run(r.Context())
	writeRun(w, res, rerr)
}

func writeRun(w http.ResponseWriter, res *runResponse, rerr *runError) {
	if rerr != nil {
		writeJSON(w, rerr.Status, errorResponse{Error: rerr.Msg, Fields: rerr.Fields})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// lookup finds the project and query of the path, or answers 404.
func (s *Server) lookup(w http.ResponseWriter, r *http.Request) (*project.Project, *project.Query, bool) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return nil, nil, false
	}
	q := p.Query(r.PathValue("q"))
	if q == nil {
		writeError(w, http.StatusNotFound, "project %s has no query %q", p.Name, r.PathValue("q"))
	}
	return p, q, q != nil
}

func (s *Server) lookupProject(w http.ResponseWriter, r *http.Request) (*project.Project, bool) {
	p := s.projects().Project(r.PathValue("p"))
	if p == nil {
		writeError(w, http.StatusNotFound, "unknown project %q", r.PathValue("p"))
	}
	return p, p != nil
}

// --- GET /api/projects/{p}/queries/{q}/sql

// sqlPart is a piece of a statement: plain text, or a bind variable.
type sqlPart struct {
	Text string `json:"text"`
	Bind string `json:"bind,omitempty"` // the variable's name
}

type sqlResponse struct {
	SQL   string    `json:"sql"`
	Parts []sqlPart `json:"parts"`
}

func (s *Server) querySQL(w http.ResponseWriter, r *http.Request) {
	if _, q, ok := s.lookup(w, r); ok {
		writeJSON(w, http.StatusOK, sqlResponse{SQL: q.SQL, Parts: sqlParts(q.SQL)})
	}
}

// sqlParts splits a statement at its bind variables; only the server knows
// strings and comments well enough to find them.
func sqlParts(sql string) []sqlPart {
	var out []sqlPart
	add := func(text, bind string) {
		if text != "" {
			out = append(out, sqlPart{Text: text, Bind: bind})
		}
	}
	at := 0
	for _, b := range sqlsafe.BindSpans(sql, sqlsafe.Oracle) {
		add(sql[at:b.Start], "")
		add(sql[b.Start:b.End], b.Name)
		at = b.End
	}
	add(sql[at:], "")
	return out
}

// runError is a failed run with the HTTP status it maps to.
type runError struct {
	Status int
	Msg    string
	Fields project.ParamError // per-param problems, for 422
}

// runOpts are the per-request choices of a run.
type runOpts struct {
	Datasource string // requested data source; "" for the query's or the default
	Refresh    bool   // fetch again even if a cached result is fresh
	NoCache    bool   // neither use nor keep a cached result (drafts)
}

// execute validates the params, picks the data source and runs q. Every run
// goes through here.
func (s *Server) execute(ctx context.Context, p *project.Project, q *project.Query, raw map[string]string, o runOpts) (*runResponse, *runError) {
	args, used, err := q.Bind(raw)
	if perr, ok := errors.AsType[project.ParamError](err); ok {
		return nil, &runError{Status: http.StatusUnprocessableEntity, Msg: perr.Error(), Fields: perr}
	}
	dsName, ds, err := p.DatasourceFor(q, o.Datasource)
	if err != nil {
		return nil, &runError{Status: http.StatusBadRequest, Msg: err.Error()}
	}
	dsn := s.getenv(ds.DSNEnv)
	if dsn == "" {
		return nil, &runError{Status: http.StatusServiceUnavailable,
			Msg: fmt.Sprintf("data source %s is not configured: %s is not set", dsName, ds.DSNEnv)}
	}

	maxRows, ttl := q.Limits(ds)
	if o.NoCache {
		ttl = 0
	}
	res, err := s.exec.Run(ctx, exec.Request{
		DSN: dsn, SQL: q.SQL, Args: args, MaxRows: maxRows, Timeout: ds.Timeout,
		CacheTTL: ttl, Refresh: o.Refresh,
	})
	logAttrs := []any{"project", p.Name, "query", q.ID, "datasource", dsName}
	if err != nil {
		status := http.StatusBadGateway
		// the driver has its own error for a cancelled query (ORA-01013)
		if errors.Is(ctx.Err(), context.Canceled) {
			s.log.Info("run cancelled", logAttrs...)
			return nil, &runError{Status: http.StatusConflict, Msg: "Cancelled. Run it again to get a result."}
		}
		if errors.Is(err, exec.ErrTimeout) {
			status = http.StatusGatewayTimeout
		}
		s.log.Warn("run failed", append(logAttrs, "err", err)...)
		return nil, &runError{Status: status, Msg: err.Error()}
	}
	if !res.Cached {
		s.log.Info("run", append(logAttrs, "rows", len(res.Rows), "truncated", res.Truncated, "took", res.Duration.Round(time.Millisecond))...)
	}

	out := &runResponse{
		Project: p.Name, Query: q.ID, Datasource: dsName, Params: used,
		URL:     RunURL(p.Name, q.ID, used, dsName, p.DefaultDatasource),
		Columns: res.Columns, Rows: res.Rows, Truncated: res.Truncated,
		DurationMS: res.Duration.Milliseconds(), Link: q.Link,
		Cached: res.Cached, FetchedAt: res.FetchedAt,
	}
	if out.Rows == nil {
		out.Rows = [][]any{}
	}
	var warning string
	out.Chart, warning = q.ResolveChart(res.ColumnNames())
	if warning == "" && out.Chart.Type == project.ChartTimeline {
		for _, col := range []string{out.Chart.X, out.Chart.XEnd} {
			if t := columnType(res.Columns, col); col != "" && !isTime(t) {
				out.Chart, warning = project.Chart{Type: project.ChartTable},
					fmt.Sprintf("shown as table: timeline needs a DATE or TIMESTAMP column, %s is %s", col, t)
				break
			}
		}
	}
	if warning != "" {
		out.Warnings = append(out.Warnings, warning)
	}
	if res.Truncated {
		out.Warnings = append(out.Warnings, fmt.Sprintf("only the first %d rows were fetched: narrow the parameters to see the rest", maxRows))
	}
	if q.Link != nil && !hasColumn(res.Columns, q.Link.Column) {
		out.Warnings = append(out.Warnings, fmt.Sprintf("link column %s is not in the result", q.Link.Column))
		out.Link = nil
	}
	return out, nil
}

// pageURL is the address of a page defined in a project file.
func pageURL(p, page string) string { return "/p/" + url.PathEscape(p) + "/" + url.PathEscape(page) }

// RunURL is the shareable page URL of a run: /q/{project}/{query}?params.
// The data source is only added when it differs from the default.
func RunURL(proj, query string, params map[string]string, ds, defaultDS string) string {
	v := url.Values{}
	for k, val := range params {
		v.Set(k, val)
	}
	if ds != defaultDS {
		v.Set("datasource", ds)
	}
	u := "/q/" + url.PathEscape(proj) + "/" + url.PathEscape(query)
	if len(v) > 0 {
		u += "?" + v.Encode() // Encode sorts keys, so the URL is stable
	}
	return u
}

// paramStrings accepts strings, numbers and null as param values, so
// {"hours": 4} works as well as {"hours": "4"}.
func paramStrings(in map[string]json.RawMessage) (map[string]string, error) {
	out := map[string]string{}
	for k, raw := range in {
		var v any
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		switch v := v.(type) {
		case nil:
		case string:
			out[k] = v
		case json.Number:
			out[k] = v.String()
		default:
			return nil, fmt.Errorf("%s: must be a string or number", k)
		}
	}
	return out, nil
}

func columnType(cols []exec.Column, name string) string {
	for _, c := range cols {
		if c.Name == name {
			return c.Type
		}
	}
	return ""
}

func isTime(typ string) bool { return typ == "DATE" || strings.HasPrefix(typ, "TIMESTAMP") }

func hasColumn(cols []exec.Column, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, errorResponse{Error: fmt.Sprintf(format, args...)})
}
