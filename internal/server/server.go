// Package server is the HTTP API: list projects and their queries, run a
// query with parameters.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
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
}

// Option changes a Server; used by tests.
type Option func(*Server)

// WithEnv replaces os.Getenv for looking up DSNs.
func WithEnv(getenv func(string) string) Option { return func(s *Server) { s.getenv = getenv } }

func New(projects func() *project.Set, ex exec.Executor, log *slog.Logger, opts ...Option) *Server {
	s := &Server{projects: projects, exec: ex, getenv: os.Getenv, log: log, mux: http.NewServeMux()}
	for _, o := range opts {
		o(s)
	}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("POST /api/projects/{p}/queries/{q}/run", s.runQuery)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// --- GET /api/projects

type projectJSON struct {
	Name              string      `json:"name"`
	Title             string      `json:"title,omitempty"`
	Datasources       []string    `json:"datasources"`
	DefaultDatasource string      `json:"default_datasource"`
	Queries           []queryJSON `json:"queries"`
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

// --- POST /api/projects/{p}/queries/{q}/run

type runRequest struct {
	Params     map[string]json.RawMessage `json:"params"`
	Datasource string                     `json:"datasource"`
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
		if err := dec.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "request body: %v", err)
			return
		}
	}
	raw, err := paramStrings(req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "params: %v", err)
		return
	}
	args, used, err := q.Bind(raw)
	if perr, ok := errors.AsType[project.ParamError](err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: perr.Error(), Fields: perr})
		return
	}
	dsName, ds, err := p.DatasourceFor(q, req.Datasource)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}
	dsn := s.getenv(ds.DSNEnv)
	if dsn == "" {
		writeError(w, http.StatusServiceUnavailable, "data source %s is not configured: %s is not set", dsName, ds.DSNEnv)
		return
	}

	res, err := s.exec.Run(r.Context(), exec.Request{
		DSN: dsn, SQL: q.SQL, Args: args, MaxRows: ds.MaxRows, Timeout: ds.Timeout,
	})
	logAttrs := []any{"project", p.Name, "query", q.ID, "datasource", dsName}
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, exec.ErrTimeout) {
			status = http.StatusGatewayTimeout
		}
		s.log.Warn("run failed", append(logAttrs, "err", err)...)
		writeError(w, status, "%v", err)
		return
	}
	s.log.Info("run", append(logAttrs, "rows", len(res.Rows), "truncated", res.Truncated, "took", res.Duration.Round(time.Millisecond))...)

	out := runResponse{
		Project: p.Name, Query: q.ID, Datasource: dsName, Params: used,
		URL:     RunURL(p.Name, q.ID, used, dsName, p.DefaultDatasource),
		Columns: res.Columns, Rows: res.Rows, Truncated: res.Truncated,
		DurationMS: res.Duration.Milliseconds(), Link: q.Link,
	}
	if out.Rows == nil {
		out.Rows = [][]any{}
	}
	var warning string
	out.Chart, warning = q.ResolveChart(res.ColumnNames())
	if warning != "" {
		out.Warnings = append(out.Warnings, warning)
	}
	if res.Truncated {
		out.Warnings = append(out.Warnings, fmt.Sprintf("result cut off after %d rows", ds.MaxRows))
	}
	if q.Link != nil && !hasColumn(res.Columns, q.Link.Column) {
		out.Warnings = append(out.Warnings, fmt.Sprintf("link column %s is not in the result", q.Link.Column))
		out.Link = nil
	}
	writeJSON(w, http.StatusOK, out)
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
