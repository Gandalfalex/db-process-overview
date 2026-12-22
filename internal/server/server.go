// Package server is the HTTP API: list projects and their queries, run a
// query with parameters.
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
	docs     fs.FS     // nil: no /docs

	inlineWait time.Duration // how long a page waits for its panels
	pendMu     sync.Mutex
	pending    map[string]*pendingPanel
}

// Option changes a Server; used by tests.
type Option func(*Server)

// WithEnv replaces os.Getenv for looking up DSNs.
func WithEnv(getenv func(string) string) Option { return func(s *Server) { s.getenv = getenv } }

// WithInlineWait sets how long pages wait for their queries; panels still running then are loaded by the browser.
func WithInlineWait(d time.Duration) Option { return func(s *Server) { s.inlineWait = d } }

// WithEdit allows running edited SQL as drafts from the query page.
func WithEdit(on bool) Option { return func(s *Server) { s.edit = on } }

// WithDesktop adapts the pages to the desktop app: back and forward
// buttons, and results are copied as text since links only work here.
func WithDesktop() Option { return func(s *Server) { s.desktop = true } }

func New(projects func() *project.Set, ex exec.Executor, log *slog.Logger, opts ...Option) *Server {
	s := &Server{projects: projects, exec: ex, getenv: os.Getenv, log: log, mux: http.NewServeMux(),
		inlineWait: 50 * time.Millisecond, pending: map[string]*pendingPanel{}}
	for _, o := range opts {
		o(s)
	}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("POST /api/projects/{p}/queries/{q}/run", s.runQuery)
	s.mux.HandleFunc("GET /{$}", s.home)
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { s.notFound(w, "no page at "+r.URL.Path) })
	s.mux.HandleFunc("GET /q/{p}/{q}", s.queryPage)
	s.mux.HandleFunc("POST /q/{p}/{q}/draft", s.draftRun)
	s.mux.HandleFunc("GET /p/{p}", s.boardPage)
	s.mux.HandleFunc("GET /p/{p}/{page}", s.layoutPage)
	if s.docs != nil {
		s.docsRoutes()
	}
	s.mux.HandleFunc("GET /panel/{token}", s.panelFragment)
	s.mux.HandleFunc("POST /panel/{token}/cancel", s.own(s.cancelPanel))
	if s.settings != nil {
		s.settingsRoutes()
	}
	if s.files != nil {
		s.builderRoutes()
		s.layoutRoutes()
		s.sourcesRoutes()
	}
	s.mux.Handle("GET /static/", staticFS())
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
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	Datasource  string        `json:"datasource,omitempty"`
	Chart       string        `json:"chart"`
	Params      []paramJSON   `json:"params"`
	Link        *project.Link `json:"link,omitempty"`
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
				Chart: q.Chart, Link: q.Link, Params: []paramJSON{},
			}
			for _, par := range q.Params {
				qj.Params = append(qj.Params, paramJSON{
					Name: par.Name, Type: par.Type, Label: par.Label, Required: par.Required,
					Default: par.Default, Pattern: par.Pattern, Options: par.Options,
				})
			}
			pj.Queries = append(pj.Queries, qj)
		}
		out = append(out, pj)
	}
	writeJSON(w, http.StatusOK, out)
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
}

type errorResponse struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func (s *Server) runQuery(w http.ResponseWriter, r *http.Request) {
	set := s.projects() // one snapshot for the whole request
	p := set.Project(r.PathValue("p"))
	if p == nil {
		writeError(w, http.StatusNotFound, "unknown project %q", r.PathValue("p"))
		return
	}
	q := p.Query(r.PathValue("q"))
	if q == nil {
		writeError(w, http.StatusNotFound, "project %s has no query %q", p.Name, r.PathValue("q"))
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
	out, rerr := s.execute(r.Context(), p, q, raw, runOpts{Datasource: req.Datasource, Refresh: req.Refresh})
	if rerr != nil {
		writeJSON(w, rerr.Status, errorResponse{Error: rerr.Msg, Fields: rerr.Fields})
		return
	}
	writeJSON(w, http.StatusOK, out)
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

// execute validates the params, picks the data source and runs q. The API
// and the pages all go through here.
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
		if errors.Is(err, context.Canceled) {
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
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, errorResponse{Error: fmt.Sprintf(format, args...)})
}
