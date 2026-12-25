package server

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"runbook/internal/project"
	"runbook/internal/sqlsafe"
)

// The builder creates projects and queries from forms and writes them to
// the project files. It exists only in the desktop app: whoever can open
// it can change the files.

// Files is what the builder writes to.
type Files struct {
	Dir     string                      // the projects directory
	Reload  func()                      // take over changed project files now
	SetEnv  func(key, val string) error // store a connection string
	FromEnv func(key string) bool       // set outside the .env file, which then has no effect
}

// WithBuilder turns on the builder.
func WithBuilder(f Files) Option { return func(s *Server) { s.files = &f } }

func (s *Server) builderRoutes() {
	s.mux.HandleFunc("POST /api/projects", s.own(s.createProject))
	s.mux.HandleFunc("GET /api/projects/{p}/builder", s.builderForm)
	s.mux.HandleFunc("GET /api/projects/{p}/queries/{q}/builder", s.builderForm)
	s.mux.HandleFunc("POST /api/projects/{p}/preview", s.own(s.preview))
	s.mux.HandleFunc("POST /api/projects/{p}/queries", s.own(s.saveQuery))
	s.mux.HandleFunc("PUT /api/projects/{p}/queries/{q}", s.own(s.saveQuery))
	s.mux.HandleFunc("POST /api/binds", s.own(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SQL string `json:"sql"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		names := []string{}
		for _, b := range sqlsafe.Binds(req.SQL, sqlsafe.Oracle) {
			names = append(names, strings.ToLower(b))
		}
		writeJSON(w, http.StatusOK, names)
	}))
}

// --- changing a project file

// revision identifies the content of a file. A form carries the one it was
// opened with, so a change made meanwhile is not overwritten unseen.
func revision(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// changeFile applies edit to p's file and takes the result over, or answers
// with the reason why not. rev is the file as the form knew it.
func (s *Server) changeFile(w http.ResponseWriter, p *project.Project, rev string, edit func(src []byte) ([]byte, error)) bool {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	src, err := os.ReadFile(p.File)
	if err != nil {
		s.refuse(w, p, http.StatusInternalServerError, err)
		return false
	}
	if now := revision(src); now != rev {
		writeJSON(w, http.StatusConflict, errorResponse{Rev: now, Error: fmt.Sprintf(
			"%s changed since this form was opened. Nothing was saved. Save again to write this version", filepath.Base(p.File))})
		return false
	}
	out, err := edit(src)
	if err != nil {
		s.refuse(w, p, http.StatusUnprocessableEntity, err)
		return false
	}
	if err := project.WriteFile(p.File, out, false); err != nil {
		s.refuse(w, p, http.StatusInternalServerError, err)
		return false
	}
	s.files.Reload()
	return true
}

// refuse answers with err; the file's path in it says nothing new.
func (s *Server) refuse(w http.ResponseWriter, p *project.Project, status int, err error) {
	writeError(w, status, "%s", strings.ReplaceAll(err.Error(), p.File+": ", ""))
}

// --- query builder

// queryForm is the query form as typed: what is saved is checked on the
// way into the file.
type queryForm struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Datasource  string       `json:"datasource"`
	SQL         string       `json:"sql"`
	Chart       string       `json:"chart"`
	X           string       `json:"x"`
	XEnd        string       `json:"x_end"`
	Y           string       `json:"y"` // comma-separated
	Color       string       `json:"color"`
	Value       string       `json:"value"`
	Line        string       `json:"line"` // comma-separated
	Marks       []buildMark  `json:"marks"`
	RangeFrom   string       `json:"range_from"`
	RangeTo     string       `json:"range_to"`
	LinkColumn  string       `json:"link_column"`
	LinkQuery   string       `json:"link_query"`
	LinkParam   string       `json:"link_param"`
	MaxRows     string       `json:"max_rows"`
	Cache       string       `json:"cache"`
	Dashboard   bool         `json:"dashboard"`
	Params      []buildParam `json:"params"`
}

type buildMark struct {
	Axis  string `json:"axis"` // x or y
	From  string `json:"from"`
	To    string `json:"to"` // "" for a line
	Label string `json:"label"`
}

type buildParam struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	Default  string `json:"default"`
	Pattern  string `json:"pattern"`
	Options  string `json:"options"` // comma-separated
	Test     string `json:"test"`    // for the preview, not saved
	Required bool   `json:"required"`
}

type builderResponse struct {
	Rev        string    `json:"rev"`
	File       string    `json:"file"`
	Comments   bool      `json:"comments"` // the entry holds comments, which saving drops
	ParamTypes []string  `json:"param_types"`
	Form       queryForm `json:"form"`
}

type saveQueryRequest struct {
	Rev  string    `json:"rev"`
	Form queryForm `json:"form"`
}

// saved names what was written, for the page to go to.
type saved struct {
	ID string `json:"id"`
}

// builderForm is the form of a saved query, or an empty one.
func (s *Server) builderForm(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	var q *project.Query
	if r.PathValue("q") != "" {
		if p, q, ok = s.lookup(w, r); !ok {
			return
		}
	}
	src, err := os.ReadFile(p.File)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	out := builderResponse{Rev: revision(src), File: p.File, ParamTypes: project.ParamTypes(),
		Form: queryForm{Chart: project.ChartTable, Params: []buildParam{}, Marks: []buildMark{}}}
	if q != nil {
		out.Form.load(p, q)
		out.Comments = project.QueryHasComments(src, q.ID)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// load fills the form from a saved query.
func (f *queryForm) load(p *project.Project, q *project.Query) {
	f.ID, f.Title, f.Description, f.Datasource, f.SQL = q.ID, q.Title, q.Description, q.Datasource, q.SQL
	f.Chart, f.X, f.XEnd, f.Y, f.Color, f.Value = q.Chart, q.X, q.XEnd, joinCSV(q.Y), q.Color, q.Value
	f.Line = joinCSV(q.Line)
	for _, m := range q.Marks {
		b := buildMark{Axis: "y", Label: m.Label}
		at := m.Y
		if len(m.X) > 0 {
			b.Axis, at = "x", m.X
		}
		b.From = at[0]
		if len(at) > 1 {
			b.To = at[1]
		}
		f.Marks = append(f.Marks, b)
	}
	if q.Range != nil {
		f.RangeFrom, f.RangeTo = q.Range.From, q.Range.To
	}
	if q.Link != nil {
		f.LinkColumn, f.LinkQuery, f.LinkParam = q.Link.Column, q.Link.Query, q.Link.Param
	}
	if q.MaxRows > 0 {
		f.MaxRows = strconv.Itoa(q.MaxRows)
	}
	if q.Cache != nil {
		f.Cache = project.ShortDuration(*q.Cache)
	}
	f.Dashboard = slices.Contains(p.Dashboard, q.ID)
	for _, par := range q.Params {
		b := buildParam{Name: par.Name, Type: par.Type, Label: par.Label, Pattern: par.Pattern, Options: joinCSV(par.Options), Required: par.Required}
		if par.Default != nil {
			b.Default = *par.Default
		}
		f.Params = append(f.Params, b)
	}
}

// clean trims what was typed and makes the params those the SQL uses.
func (f *queryForm) clean() {
	for _, v := range []*string{&f.ID, &f.Title, &f.Description, &f.Datasource, &f.Chart, &f.X, &f.XEnd, &f.Y, &f.Color, &f.Value,
		&f.LinkColumn, &f.LinkQuery, &f.LinkParam, &f.MaxRows, &f.Cache, &f.Line, &f.RangeFrom, &f.RangeTo} {
		*v = strings.TrimSpace(*v)
	}
	for i := range f.Marks {
		m := &f.Marks[i]
		m.From, m.To, m.Label = strings.TrimSpace(m.From), strings.TrimSpace(m.To), strings.TrimSpace(m.Label)
	}
	// rows left empty are not meant
	f.Marks = slices.DeleteFunc(f.Marks, func(m buildMark) bool { return m.From == "" && m.To == "" && m.Label == "" })
	for i := range f.Params {
		b := &f.Params[i]
		for _, v := range []*string{&b.Name, &b.Type, &b.Label, &b.Default, &b.Pattern, &b.Options, &b.Test} {
			*v = strings.TrimSpace(*v)
		}
	}
	f.SQL = strings.ReplaceAll(f.SQL, "\r\n", "\n")
	f.syncParams()
}

// syncParams makes the params those the SQL uses: known ones keep their
// settings and order, new ones are added, others go.
func (f *queryForm) syncParams() {
	binds := sqlsafe.Binds(f.SQL, sqlsafe.Oracle)
	f.Params = slices.DeleteFunc(f.Params, func(p buildParam) bool { return !slices.Contains(binds, strings.ToUpper(p.Name)) })
	for _, b := range binds {
		if !slices.ContainsFunc(f.Params, func(p buildParam) bool { return strings.EqualFold(p.Name, b) }) {
			f.Params = append(f.Params, buildParam{Name: strings.ToLower(b), Type: project.TypeString})
		}
	}
}

// query turns the form into a query; the project file's rules are checked
// when it is put into the file.
func (f *queryForm) query() (*project.Query, error) {
	if len(f.SQL) > project.MaxDraftSQL {
		return nil, fmt.Errorf("sql is longer than %d characters", project.MaxDraftSQL)
	}
	lines := strings.Split(strings.TrimSpace(f.SQL), "\n")
	for i := range lines { // else YAML cannot show it as a block
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	q := &project.Query{ID: f.ID, Title: f.Title, Description: f.Description, Datasource: f.Datasource, Chart: f.Chart, SQL: strings.Join(lines, "\n")}
	for _, k := range project.ChartKeys(f.Chart) { // fields of other charts are hidden: leave them out
		switch k {
		case "x":
			q.X = f.X
		case "x_end":
			q.XEnd = f.XEnd
		case "y":
			q.Y = splitCSV(f.Y)
		case "color":
			q.Color = f.Color
		case "value":
			q.Value = f.Value
		case "line":
			q.Line = splitCSV(f.Line)
		}
	}
	for _, m := range f.Marks {
		if !slices.Contains(project.MarkAxes(f.Chart), m.Axis) {
			continue
		}
		if m.From == "" {
			return nil, fmt.Errorf("the line or band %q needs a value", cmp.Or(m.Label, m.To))
		}
		at := project.StringList{m.From}
		if m.To != "" {
			at = append(at, m.To)
		}
		mark := project.Mark{Label: m.Label}
		if m.Axis == "x" {
			mark.X = at
		} else {
			mark.Y = at
		}
		q.Marks = append(q.Marks, mark)
	}
	if project.HasRange(f.Chart) && (f.RangeFrom != "" || f.RangeTo != "") {
		q.Range = &project.Range{From: f.RangeFrom, To: f.RangeTo}
	}
	if f.LinkQuery != "" || f.LinkColumn != "" {
		q.Link = &project.Link{Column: f.LinkColumn, Query: f.LinkQuery, Param: f.LinkParam}
	}
	if f.MaxRows != "" {
		n, err := strconv.Atoi(f.MaxRows)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("row limit: %q is not a whole number above 0", f.MaxRows)
		}
		q.MaxRows = n
	}
	if f.Cache != "" {
		d, err := time.ParseDuration(f.Cache)
		if err != nil {
			return nil, fmt.Errorf("cache: write it like 5m, 1h or 0s")
		}
		q.Cache = &d
	}
	for _, b := range f.Params {
		par := project.Param{Name: b.Name, Type: b.Type, Label: b.Label, Pattern: b.Pattern, Options: splitCSV(b.Options), Required: b.Required}
		if b.Default != "" {
			par.Default = &b.Default
		}
		q.Params = append(q.Params, par)
	}
	return q, nil
}

// saveQuery adds a query (POST) or replaces one (PUT).
func (s *Server) saveQuery(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	id := r.PathValue("q")
	if id != "" {
		if p, _, ok = s.lookup(w, r); !ok {
			return
		}
	}
	var req saveQueryRequest
	if !readJSON(w, r, &req) {
		return
	}
	f := &req.Form
	f.clean()
	isNew := id == ""
	if !isNew {
		f.ID = id
	} else if f.ID == "" {
		f.ID = slug(f.Title)
	}
	if f.ID == "" {
		writeError(w, http.StatusUnprocessableEntity, "the query needs a title")
		return
	}
	q, err := f.query()
	if err != nil {
		s.refuse(w, p, http.StatusUnprocessableEntity, err)
		return
	}
	ok = s.changeFile(w, p, req.Rev, func(src []byte) ([]byte, error) {
		if isNew && p.Query(q.ID) != nil {
			return nil, fmt.Errorf("there is a query %s already; choose another id", q.ID)
		}
		out, _, err := project.SetQuery(p.File, src, q, f.Dashboard)
		return out, err
	})
	if !ok {
		return
	}
	s.log.Info("query saved", "project", p.Name, "query", q.ID, "file", p.File)
	writeJSON(w, http.StatusOK, saved{ID: q.ID})
}

// preview runs the form's query with the test values, after the same
// checks as saving, on a copy of the file; nothing is written.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	var req struct {
		New  bool      `json:"new"`
		Form queryForm `json:"form"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f := &req.Form
	f.clean()
	if req.New && f.ID == "" {
		f.ID = slug(f.Title)
	}
	fail := func(err error) {
		s.refuse(w, p, http.StatusUnprocessableEntity, err)
	}
	q, err := f.query()
	if err != nil {
		fail(err)
		return
	}
	if q.ID == "" || (req.New && p.Query(q.ID) != nil) {
		q.ID = "preview-of-new-query"
	}
	src, err := os.ReadFile(p.File)
	if err != nil {
		s.refuse(w, p, http.StatusInternalServerError, err)
		return
	}
	_, after, err := project.SetQuery(p.File, src, q, false)
	if f.Dashboard && err == nil {
		_, after, err = project.SetQuery(p.File, src, q, true)
	}
	if err != nil {
		fail(err)
		return
	}
	q = after.Query(q.ID)

	values := map[string]string{}
	for _, b := range f.Params {
		if b.Test != "" {
			values[b.Name] = b.Test
		}
	}
	s.log.Warn("draft run", "project", p.Name, "query", q.ID, "datasource", pickDatasource(after, q, ""), "user", requestUser(r), "sql", q.SQL)
	s.start(w, r, func(ctx context.Context) (*runResponse, *runError) {
		res, rerr := s.execute(ctx, after, q, values, runOpts{NoCache: true})
		if rerr != nil {
			if len(rerr.Fields) > 0 {
				rerr.Msg = "test values: " + strings.TrimPrefix(rerr.Msg, "invalid parameters: ")
			}
			return nil, rerr
		}
		res.URL = "" // not saved: there is no such page
		if res.Chart.Type != project.ChartTable {
			var cols []string
			for _, c := range res.Columns {
				cols = append(cols, c.Name)
			}
			res.Advice = project.Advice(res.Chart, cols, res.Rows)
		}
		if res.Truncated {
			res.Advice = append(res.Advice, "cut off: the chart shows only the rows fetched; aggregate in SQL or raise the row limit")
		}
		return res, nil
	})
}

// --- helpers

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

// slug makes an id of a title: "Aufträge heute" is auftraege-heute.
func slug(title string) string {
	s := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(strings.ToLower(title))
	return strings.Trim(slugRE.ReplaceAllString(s, "-"), "-")
}

func envName(s string) string {
	s = strings.Trim(slugRE.ReplaceAllString(strings.ToLower(s), "_"), "_")
	if s != "" && s[0] >= '0' && s[0] <= '9' {
		s = "p_" + s
	}
	return strings.ToUpper(s)
}

// splitCSV and joinCSV hold a list in one text field; a value with a comma
// is quoted.
func splitCSV(s string) []string {
	r := csv.NewReader(strings.NewReader(s))
	r.LazyQuotes, r.TrimLeadingSpace = true, true
	rec, err := r.Read()
	if err != nil {
		return nil
	}
	var out []string
	for _, v := range rec {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func joinCSV(l []string) string {
	if len(l) == 0 {
		return ""
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write(l)
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}
