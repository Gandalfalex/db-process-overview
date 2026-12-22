package server

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"runbook/internal/project"
	"runbook/internal/sqlsafe"
)

//go:embed ui
var uiFS embed.FS

var pageTmpl = template.Must(template.New("").Funcs(template.FuncMap{
	"queryURL": queryURL, "boardURL": boardURL, "pageURL": pageURL, "searchText": searchText, "searchPage": searchPage, "wide": wide,
	"age": age, "json": jsonAttr, "buildURL": buildURL, "layoutURL": layoutURL, "sourcesURL": sourcesURL, "overviewURL": overviewURL, "paramRow": paramRow,
	"newParamRow": func(types []string) paramRowData { return paramRow(buildParam{Type: project.TypeString}, types) }, "markdown": markdown, "isChart": isChart, "nav": navAt, "groupPath": groupPath,
}).ParseFS(uiFS, "ui/*.html"))

func staticFS() http.Handler {
	sub, _ := fs.Sub(uiFS, "ui/static")
	return http.StripPrefix("/static/", http.FileServerFS(sub))
}

type pageData struct {
	Title    string
	Projects []*project.Project
	Root     *project.Folder  // the projects by folder, for the sidebar
	Project  *project.Project // the current one, if any
	Query    *project.Query   // set on a query page
	Board    bool             // the project page with every query, or a defined page
	Page     *project.Page    // a defined page
	Rows     []layoutRow      // its panels, row by row
	Home     bool             // the main page
	Desktop  bool             // shown in the desktop app
	Sections []*homeSection   // main page: the dashboards
	NotFound string

	CanBuild    bool // the builder is on
	Builder     *buildForm
	NewProject  *projectForm
	Connections *connections
	Settings    *settingsPage
	Layout      *layoutForm
	Sources     *sourcesForm
	Doc         *docView
	Unsaved     bool // the form on it is not saved yet
	HasSettings bool // the settings page exists
	HasDocs     bool

	Action      string // where the parameter form goes
	Fields      []field
	Datasources []string // shown as a select when more than one
	Datasource  string

	Panels   []*panel
	HasChart bool
	Cached   bool   // some result on the page came from the cache
	Refresh  string // this page again, fetching every result anew
}

// homeSection is one project's dashboard on the main page.
type homeSection struct {
	Project *project.Project
	Panels  []*panel
}

type field struct {
	Name, Label, Input, Value, Pattern, Step, Error string
	Required                                        bool
	Options                                         []string
}

// panel is one query with its result, on a query page or on the board.
type panel struct {
	Query   *project.Query
	Anchor  string   // element id, the target of board links
	Open    string   // the query page for these params (board only)
	Refresh string   // the page again with fresh results, back at this panel
	Pending string   // still running when the page was sent: where to fetch it
	Missing []string // required params not given; the query did not run
	Ran     bool
	Preview bool     // of the builder: the form around it shows the SQL
	Advice  []string // of a preview: what could make its chart misleading
	Desktop bool     // shown in the desktop app
	Single  bool     // the panel of a query page, not a card among others
	Status  int      // HTTP status of the run, once done
	Result  *runResponse
	View    *resultView
	Error   string
	SQL     []sqlPart

	// drafts (query page, server started with -edit)
	Edit      bool              // show the draft editor
	EditSQL   string            // text in the editor
	BuildURL  string            // the builder, to save a draft; "" without
	EditURL   string            // where the draft form posts
	Draft     bool              // this result came from an edited statement
	DraftYAML string            // the draft as a project file snippet
	Values    map[string]string // current param values, carried by the draft form
	DS        string
}

// resultView is the result laid out for the template.
type resultView struct {
	Kind      string // table, kv, stat, or a chart type
	ChartJSON string // what charts.js draws
	Columns   []string
	Types     []string
	Nums      []bool // numeric columns, right-aligned
	Rows      [][]cell
	Stat      cell
	Label     string
}

type cell struct {
	Text string
	Null bool
	Href string
	Num  bool
}

// sqlPart is a piece of a statement as shown: plain text, or a bind with
// the value it ran with.
type sqlPart struct {
	Text  string
	Bind  bool
	Value string
	Null  bool // ran with NULL
	Known bool // the query ran, so Value/Null are real
}

// home is GET /: the dashboards of every project side by side, grouped by
// folder, so patterns across queries show at a glance. A project lists its
// dashboard queries in its file; they run with their defaults.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	set := s.projects()
	d := &pageData{Title: "runbook", Projects: set.Projects, Root: set.Root, Home: true}
	refresh := r.URL.Query().Has("refresh")
	var jobs []job
	for _, p := range dashboardOrder(set.Root) {
		sec := &homeSection{Project: p}
		link := boardLinks(p, url.Values{}, boardURL(p.Name), p.Queries)
		for _, q := range p.DashboardQueries() {
			own := map[string]string{}
			pn := &panel{Query: q, Anchor: "q-" + p.Name + "-" + q.ID, Open: RunURL(p.Name, q.ID, nil, pickDatasource(p, q, ""), p.DefaultDatasource)}
			sec.Panels = append(sec.Panels, pn)
			jobs = append(jobs, job{p: p, q: q, own: own, opts: runOpts{Refresh: refresh}, link: link, pn: pn})
		}
		d.Sections = append(d.Sections, sec)
	}
	s.runPanels(r.Context(), jobs, refreshURL(r))
	for _, sec := range d.Sections {
		d.Panels = append(d.Panels, sec.Panels...)
	}
	s.finish(d, r)
	s.render(w, http.StatusOK, d)
}

// dashboardOrder lists the projects that have a dashboard in sidebar order:
// a folder's own projects, then its subfolders.
func dashboardOrder(f *project.Folder) []*project.Project {
	if f == nil {
		return nil
	}
	var out []*project.Project
	for _, p := range f.Projects {
		if len(p.Dashboard) > 0 {
			out = append(out, p)
		}
	}
	for _, sub := range f.Folders {
		out = append(out, dashboardOrder(sub)...)
	}
	return out
}

func (s *Server) notFound(w http.ResponseWriter, msg string) {
	set := s.projects()
	s.render(w, http.StatusNotFound, &pageData{Title: "Not found", Projects: set.Projects, Root: set.Root, NotFound: msg})
}

// --- query page

// queryPage is GET /q/{p}/{q}?params: the form, and the result when the URL
// carries every required param. That makes the URL itself the shareable run.
func (s *Server) queryPage(w http.ResponseWriter, r *http.Request) {
	set := s.projects()
	p, q, ok := s.lookup(w, set, r)
	if !ok {
		return
	}
	values := r.URL.Query()
	raw := paramValues(values)
	d := s.queryPageData(set, p, q, values)

	pn := d.Panels[0]
	pn.SQL = sqlParts(q, nil)
	var fieldErrs project.ParamError
	status := http.StatusOK
	if missing(q, raw) == nil {
		fieldErrs = s.runPanels(r.Context(), []job{{p: p, q: q, own: raw, link: queryLinks(p), pn: pn,
			opts: runOpts{Datasource: values.Get("datasource"), Refresh: values.Has("refresh")}}}, refreshURL(r))
		if pn.Pending == "" {
			status = pn.Status
		}
	}
	d.Fields = fields(q.Params, raw, fieldErrs)
	s.finish(d, r)
	s.render(w, status, d)
}

func (s *Server) lookup(w http.ResponseWriter, set *project.Set, r *http.Request) (*project.Project, *project.Query, bool) {
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
		return nil, nil, false
	}
	q := p.Query(r.PathValue("q"))
	if q == nil {
		s.notFound(w, "project "+p.Name+" has no query "+r.PathValue("q"))
		return nil, nil, false
	}
	return p, q, true
}

func (s *Server) queryPageData(set *project.Set, p *project.Project, q *project.Query, values url.Values) *pageData {
	d := &pageData{
		Title: q.Title + " · " + p.Name, Projects: set.Projects, Root: set.Root, Project: p, Query: q,
		Action: queryURL(p.Name, q.ID), Datasource: pickDatasource(p, q, values.Get("datasource")),
	}
	if len(p.Datasources) > 1 && q.Datasource == "" {
		d.Datasources = p.DatasourceNames()
	}
	pn := &panel{Query: q, Anchor: "result", Single: true, Desktop: s.desktop}
	if s.edit {
		if s.files != nil {
			pn.BuildURL = buildURL(p.Name, q.ID)
		}
		pn.Edit, pn.EditSQL, pn.EditURL = true, q.SQL, queryURL(p.Name, q.ID)+"/draft"
		pn.Values, pn.DS = paramValues(values), values.Get("datasource")
	}
	d.Panels = []*panel{pn}
	return d
}

// fill puts a run's outcome into a panel and returns the page status and
// any per-param errors.
func (s *Server) fill(pn *panel, p *project.Project, q *project.Query, res *runResponse, rerr *runError, link linkFunc) (int, project.ParamError) {
	if rerr != nil {
		pn.Error = rerr.Msg
		if rerr.Fields != nil {
			// shown at the fields; only what has no field stays here (an
			// unknown parameter in the URL)
			rest := project.ParamError{}
			for k, v := range rerr.Fields {
				if q.Param(k) == nil {
					rest[k] = v
				}
			}
			pn.Error = ""
			if len(rest) > 0 {
				pn.Error = rest.Error()
			}
		}
		return rerr.Status, rerr.Fields
	}
	pn.Result, pn.View = res, s.view(p, res, link)
	return http.StatusOK, nil
}

// --- board: every query of a project on one page

// boardPage is GET /p/{p}?params. One form holds the params of all queries
// (same name, same field); every query whose required params are given runs,
// side by side. Links in a result set that param on this page, so following
// an order number fills the panels that need it.
func (s *Server) boardPage(w http.ResponseWriter, r *http.Request) {
	set := s.projects()
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
		return
	}
	s.panelsPage(w, r, set, p, nil)
}

// layoutPage is GET /p/{p}/{page}: a page defined in the project file,
// its queries in rows. It works like the board: one form, links to a query
// on the page stay on the page.
func (s *Server) layoutPage(w http.ResponseWriter, r *http.Request) {
	set := s.projects()
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
		return
	}
	pg := p.Page(r.PathValue("page"))
	if pg == nil {
		s.notFound(w, "project "+p.Name+" has no page "+r.PathValue("page"))
		return
	}
	s.panelsPage(w, r, set, p, pg)
}

// panelsPage renders the board (pg nil: every query) or a defined page.
func (s *Server) panelsPage(w http.ResponseWriter, r *http.Request, set *project.Set, p *project.Project, pg *project.Page) {
	values := r.URL.Query()
	raw := paramValues(values)
	name := p.Title
	if name == "" {
		name = p.Name
	}
	queries, title, action := p.Queries, name+" · all queries", boardURL(p.Name)
	if pg != nil {
		queries, title, action = pg.Queries(p), pg.Title+" · "+name, pageURL(p.Name, pg.ID)
	}
	d := &pageData{
		Title: title, Projects: set.Projects, Root: set.Root,
		Project: p, Board: true, Page: pg, Action: action, Datasource: values.Get("datasource"),
	}
	if d.Datasource == "" {
		d.Datasource = p.DefaultDatasource
	}
	if len(p.Datasources) > 1 {
		d.Datasources = p.DatasourceNames()
	}

	link := boardLinks(p, values, action, queries)
	byID := map[string]*panel{}
	var jobs []job
	for _, q := range queries {
		own := ownValues(q, raw)
		// The board's data source applies to the queries that do not name
		// their own; a pinned query keeps its data source.
		dsReq, dsOpen := values.Get("datasource"), d.Datasource
		if q.Datasource != "" {
			dsReq, dsOpen = "", q.Datasource
		}
		pn := &panel{Query: q, Anchor: "q-" + q.ID, Open: RunURL(p.Name, q.ID, own, dsOpen, p.DefaultDatasource)}
		d.Panels = append(d.Panels, pn)
		byID[q.ID] = pn
		if pn.Missing = missing(q, own); pn.Missing != nil {
			pn.SQL = sqlParts(q, nil)
			continue
		}
		jobs = append(jobs, job{p: p, q: q, own: own, opts: runOpts{Datasource: dsReq, Refresh: values.Has("refresh")}, link: link, pn: pn})
	}
	fieldErrs := s.runPanels(r.Context(), jobs, refreshURL(r))
	if pg != nil {
		for _, row := range pg.Rows {
			lr := layoutRow{Columns: row.Columns()}
			for _, ref := range row {
				lr.Cells = append(lr.Cells, layoutCell{Panel: byID[ref.Query], Width: ref.Width})
			}
			d.Rows = append(d.Rows, lr)
		}
	}
	d.Fields = fields(boardParams(queries), raw, fieldErrs)
	s.finish(d, r)
	s.render(w, http.StatusOK, d)
}

// layoutRow is one row of a defined page.
type layoutRow struct {
	Columns int
	Cells   []layoutCell
}

type layoutCell struct {
	Panel *panel
	Width int
}

// job is one panel to fill.
type job struct {
	p    *project.Project
	q    *project.Query
	own  map[string]string
	opts runOpts
	link linkFunc
	pn   *panel
}

// runPanels runs the jobs, at most boardParallel at once, and returns the
// param errors of those that finished in time.
//
// The page does not wait for the database: inlineWait only lets cached
// results through. The panels still running are sent as placeholders, which
// the browser fills from /panel/{token} once their query is done. The query keeps running
// after the page is sent (and lands in the cache), so nothing runs twice.
func (s *Server) runPanels(ctx context.Context, jobs []job, refresh string) project.ParamError {
	fieldErrs := project.ParamError{}
	if len(jobs) == 0 {
		return fieldErrs
	}
	// Runs outlive the request (the page is sent before they end); each
	// can be cancelled from its placeholder. The data source's timeout
	// still applies.
	cancels := make([]context.CancelFunc, len(jobs))
	ctxs := make([]context.Context, len(jobs))
	for i := range jobs {
		ctxs[i], cancels[i] = context.WithCancel(context.WithoutCancel(ctx))
	}
	sem := make(chan struct{}, boardParallel)
	var mu sync.Mutex // guards everything below and, until sealed, the panels
	sealed := false
	done := make([]bool, len(jobs))
	late := make([]*pendingPanel, len(jobs))
	left := len(jobs)
	all := make(chan struct{})
	works := make([]panel, len(jobs)) // filled privately, handed over under mu
	for i, j := range jobs {
		j.pn.Ran = true
		works[i] = *j.pn
	}
	run := func(i int) {
		j, work := jobs[i], &works[i]
		defer cancels[i]()
		res, rerr := s.execute(ctxs[i], j.p, j.q, j.own, j.opts)
		<-sem
		var ferr project.ParamError
		work.Status, ferr = s.fill(work, j.p, j.q, res, rerr, j.link)
		work.SQL = sqlParts(j.q, work.Result)

		mu.Lock()
		defer mu.Unlock()
		if ferr != nil && (sealed || !work.Single) {
			// a query page shows these at its fields, unless it is already sent
			work.Error = ferr.Error()
		}
		if !sealed {
			*j.pn = *work
			for k, v := range ferr {
				fieldErrs[k] = v
			}
			done[i] = true
			if left--; left == 0 {
				close(all)
			}
			return
		}
		if work.Result != nil && work.Result.Cached && refresh != "" {
			work.Refresh = refresh + "#" + work.Anchor
		}
		late[i].pn = work
		close(late[i].ready)
	}
	// Start in page order: the browser fetches only a few panels at a time,
	// from the top, so those must be the ones that run first.
	go func() {
		for i := range jobs {
			sem <- struct{}{}
			go run(i)
		}
	}()

	timer := time.NewTimer(s.inlineWait)
	defer timer.Stop()
	select {
	case <-all:
	case <-timer.C:
	case <-ctx.Done():
	}
	mu.Lock()
	defer mu.Unlock()
	sealed = true
	for i, j := range jobs {
		if !done[i] {
			late[i] = &pendingPanel{ready: make(chan struct{}), cancel: cancels[i]}
			j.pn.Pending = "/panel/" + s.addPending(late[i])
			j.pn.SQL = sqlParts(j.q, nil)
		}
	}
	return fieldErrs
}

// pendingPanel is a panel whose query was still running when its page was
// sent.
type pendingPanel struct {
	ready   chan struct{} // closed when pn is set
	cancel  context.CancelFunc
	pn      *panel
	expires time.Time
}

// pendingTTL is how long a finished-late panel waits to be fetched.
const pendingTTL = 15 * time.Minute

func (s *Server) addPending(p *pendingPanel) string {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	now := time.Now()
	p.expires = now.Add(pendingTTL)
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	for k, v := range s.pending {
		if now.After(v.expires) {
			delete(s.pending, k)
		}
	}
	s.pending[token] = p
	return token
}

// panelFragment is GET /panel/{token}: a panel that was still running when
// its page was sent, as HTML, or 202 while its query still runs. It can be
// fetched once.
func (s *Server) panelFragment(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	s.pendMu.Lock()
	p := s.pending[token]
	s.pendMu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	if p == nil {
		http.Error(w, "this result is no longer available; reload the page", http.StatusNotFound)
		return
	}
	select {
	case <-p.ready:
	case <-time.After(fragmentWait):
		// ask again. Browsers open only about six connections to a server,
		// over all tabs: waiting for minutes would block every other page.
		w.Header().Set("Refresh", "1") // for a browser without JavaScript
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprintln(w, "Still running…")
		return
	case <-r.Context().Done():
		return // the token stays: a reload of the fragment may still come
	}
	s.pendMu.Lock()
	delete(s.pending, token)
	s.pendMu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	name := "card"
	if p.pn.Single {
		name = "single"
	}
	if err := pageTmpl.ExecuteTemplate(w, name, p.pn); err != nil {
		s.log.Error("render panel", "err", err)
	}
}

// cancelPanel is POST /panel/{token}/cancel: stop a run that is still
// going. Its placeholder then gets the panel with "Cancelled".
func (s *Server) cancelPanel(w http.ResponseWriter, r *http.Request) {
	s.pendMu.Lock()
	p := s.pending[r.PathValue("token")]
	s.pendMu.Unlock()
	if p == nil {
		http.Error(w, "this run is over", http.StatusNotFound)
		return
	}
	p.cancel()
	w.WriteHeader(http.StatusNoContent)
}

// fragmentWait is how long one request for a late panel is held; the page
// pauses before it asks again, so most connections are free at any time.
const fragmentWait = 200 * time.Millisecond

// boardParallel caps how many queries of one board run at once.
const boardParallel = 4

// boardParams is the union of the params of all queries, by name, in the
// order they first appear.
func boardParams(queries []*project.Query) []project.Param {
	var out []project.Param
	for _, q := range queries {
		for _, par := range q.Params {
			if !slices.ContainsFunc(out, func(o project.Param) bool { return strings.EqualFold(o.Name, par.Name) }) {
				par.Required = false // required per query, not for the board
				out = append(out, par)
			}
		}
	}
	return out
}

// ownValues picks the values of q's params out of the board's values.
func ownValues(q *project.Query, raw map[string]string) map[string]string {
	out := map[string]string{}
	for _, par := range q.Params {
		for k, v := range raw {
			if strings.EqualFold(k, par.Name) && v != "" {
				out[par.Name] = v
			}
		}
	}
	return out
}

// --- drafts

// draftRun is POST /q/{p}/{q}/draft: run an edited statement once. Only
// with -edit, only from this site's own pages, only by POST (so no link or
// link preview can run edited SQL), under the same rules and guards as the
// saved queries. Nothing is saved; every run is logged with its SQL.
func (s *Server) draftRun(w http.ResponseWriter, r *http.Request) {
	if !s.edit {
		s.notFound(w, "editing is off (start the server with -edit)")
		return
	}
	if !sameOrigin(r) {
		http.Error(w, "draft runs are only accepted from runbook's own pages", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
		return
	}
	set := s.projects()
	p, q, ok := s.lookup(w, set, r)
	if !ok {
		return
	}
	text := strings.ReplaceAll(r.PostForm.Get("sql"), "\r\n", "\n") // textareas send CRLF
	values := url.Values{}
	for k, v := range r.PostForm {
		if k != "sql" {
			values[k] = v
		}
	}
	raw := paramValues(values)
	d := s.queryPageData(set, p, q, values)
	pn := d.Panels[0]
	pn.EditSQL, pn.Draft = text, true
	w.Header().Set("Cache-Control", "no-store")

	status := http.StatusOK
	var fieldErrs project.ParamError
	dq, err := p.DraftQuery(q, text)
	if err != nil {
		pn.Error, status = err.Error(), http.StatusUnprocessableEntity
		pn.SQL = []sqlPart{{Text: text}}
	} else {
		pn.Ran = true
		s.log.Warn("draft run", "project", p.Name, "query", q.ID, "datasource", pickDatasource(p, q, values.Get("datasource")),
			"user", requestUser(r), "sql", dq.SQL)
		res, rerr := s.execute(r.Context(), p, dq, ownValues(dq, raw), runOpts{Datasource: values.Get("datasource"), NoCache: true})
		status, fieldErrs = s.fill(pn, p, dq, res, rerr, queryLinks(p))
		pn.SQL = sqlParts(dq, pn.Result)
		pn.DraftYAML = draftYAML(dq.SQL)
	}
	d.Fields = fields(q.Params, raw, fieldErrs)
	s.finish(d, r)
	s.render(w, status, d)
}

// sameOrigin accepts requests the browser marks as coming from this site.
// Requests with neither Sec-Fetch-Site nor Origin are refused.
func sameOrigin(r *http.Request) bool {
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		return sfs == "same-origin"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	return false
}

// requestUser is who ran a draft: the user oauth2-proxy passes on, else the
// client address.
func requestUser(r *http.Request) string {
	for _, h := range []string{"X-Forwarded-Email", "X-Forwarded-User", "X-Auth-Request-Email"} {
		if v := r.Header.Get(h); v != "" {
			return v
		}
	}
	return r.RemoteAddr
}

func draftYAML(sql string) string {
	var b strings.Builder
	b.WriteString("sql: |\n")
	for _, line := range strings.Split(sql, "\n") {
		b.WriteString("  " + strings.TrimRight(line, " \t") + "\n")
	}
	return b.String()
}

// --- shared pieces

// paramValues are the query-string values minus the data source and the
// refresh switch.
func paramValues(values url.Values) map[string]string {
	raw := map[string]string{}
	for k := range values {
		if k != "datasource" && k != "refresh" {
			raw[k] = values.Get(k)
		}
	}
	return raw
}

func pickDatasource(p *project.Project, q *project.Query, requested string) string {
	switch {
	case requested != "":
		return requested
	case q.Datasource != "":
		return q.Datasource
	}
	return p.DefaultDatasource
}

// lookup finds a param value by name, ignoring case like Query.Bind does.
func lookup(raw map[string]string, name string) string {
	if v, ok := raw[name]; ok {
		return v
	}
	for k, v := range raw {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// missing lists q's required params that raw does not hold.
func missing(q *project.Query, raw map[string]string) []string {
	var out []string
	for _, p := range q.Params {
		if p.Required && strings.TrimSpace(lookup(raw, p.Name)) == "" {
			out = append(out, p.Name)
		}
	}
	return out
}

var inputTypes = map[string]string{
	project.TypeString: "text", project.TypeInt: "number", project.TypeNumber: "number",
	project.TypeDate: "date", project.TypeDatetime: "datetime-local",
}

func fields(params []project.Param, raw map[string]string, errs project.ParamError) []field {
	var out []field
	for _, p := range params {
		f := field{
			Name: p.Name, Label: p.Label, Input: inputTypes[p.Type], Pattern: p.Pattern,
			Required: p.Required, Options: p.Options, Error: errs[p.Name], Value: lookup(raw, p.Name),
		}
		if f.Label == "" {
			f.Label = p.Name
		}
		if f.Value == "" && p.Default != nil {
			f.Value = *p.Default
		}
		switch p.Type {
		case project.TypeInt:
			f.Step = "1"
		case project.TypeNumber:
			f.Step = "any"
		}
		out = append(out, f)
	}
	return out
}

// linkFunc builds the href of a linked value.
type linkFunc func(res *runResponse, value string) string

// queryLinks open the linked query's own page.
func queryLinks(p *project.Project) linkFunc {
	return func(res *runResponse, value string) string {
		return RunURL(p.Name, res.Link.Query, map[string]string{res.Link.Param: value}, res.Datasource, p.DefaultDatasource)
	}
}

// boardLinks set the linked param on the board and jump to the linked
// query's panel; the other params stay.
//
// On a defined page (base is the page, queries its queries) a link whose
// query is on the page stays there; otherwise it goes to the board, which
// has every query.
func boardLinks(p *project.Project, values url.Values, base string, queries []*project.Query) linkFunc {
	return func(res *runResponse, value string) string {
		v := url.Values{}
		for k, vs := range values {
			if !strings.EqualFold(k, res.Link.Param) && k != "refresh" {
				v[k] = vs
			}
		}
		v.Set(res.Link.Param, value)
		target := base
		if !slices.ContainsFunc(queries, func(q *project.Query) bool { return q.ID == res.Link.Query }) {
			target = boardURL(p.Name)
		}
		return target + "?" + v.Encode() + "#q-" + res.Link.Query
	}
}

func (s *Server) view(p *project.Project, res *runResponse, link linkFunc) *resultView {
	v := &resultView{Kind: project.ChartTable}
	for _, c := range res.Columns {
		v.Columns = append(v.Columns, c.Name)
		v.Types = append(v.Types, c.Type)
		v.Nums = append(v.Nums, isNumeric(c.Type))
	}
	linkCol := -1
	if res.Link != nil {
		linkCol = slices.Index(v.Columns, res.Link.Column)
	}
	for _, row := range res.Rows {
		cells := make([]cell, len(row))
		for i, val := range row {
			c := cell{Num: isNumeric(v.Types[i])}
			if val == nil {
				c.Null = true
			} else {
				c.Text = val.(string)
			}
			if i == linkCol && !c.Null {
				c.Href = link(res, c.Text)
			}
			cells[i] = c
		}
		v.Rows = append(v.Rows, cells)
	}

	switch res.Chart.Type {
	case project.ChartKV:
		if len(v.Rows) > 0 {
			v.Kind = project.ChartKV
		}
	case project.ChartStat:
		if col := slices.Index(v.Columns, res.Chart.Y[0]); col >= 0 && len(v.Rows) > 0 {
			v.Kind, v.Stat, v.Label = project.ChartStat, v.Rows[0][col], res.Chart.Y[0]
		}
	default:
		if project.Drawn(res.Chart.Type) && len(v.Rows) > 0 {
			cd := chartData{Chart: res.Chart, Columns: v.Columns, Rows: res.Rows}
			if linkCol >= 0 {
				// clicking a mark opens the linked query, like the table cell
				for _, row := range v.Rows {
					cd.Links = append(cd.Links, row[linkCol].Href)
				}
			}
			b, err := json.Marshal(cd)
			if err == nil {
				v.Kind, v.ChartJSON = res.Chart.Type, string(b)
			}
		}
	}
	return v
}

// sqlParts splits q's statement into text and binds; after a run each bind
// carries the value it ran with.
func sqlParts(q *project.Query, res *runResponse) []sqlPart {
	var out []sqlPart
	at := 0
	for _, b := range sqlsafe.BindSpans(q.SQL, sqlsafe.Oracle) {
		out = append(out, sqlPart{Text: q.SQL[at:b.Start]})
		part := sqlPart{Text: q.SQL[b.Start:b.End], Bind: true, Known: res != nil}
		if res != nil {
			for k, v := range res.Params {
				if strings.EqualFold(k, b.Name) {
					part.Value = v
				}
			}
			part.Null = part.Value == ""
		}
		out = append(out, part)
		at = b.End
	}
	return append(out, sqlPart{Text: q.SQL[at:]})
}

// chartData is the payload of a chart: the resolved chart and the rows.
type chartData struct {
	project.Chart
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Links   []string `json:"links,omitempty"` // per row, from the query's link
}

func isNumeric(typ string) bool {
	switch typ {
	case "NUMBER", "FLOAT", "INTEGER", "BINARY_DOUBLE", "BINARY_FLOAT":
		return true
	}
	return false
}

// finish sets what the layout needs from the panels.
func (s *Server) finish(d *pageData, r *http.Request) {
	d.Refresh = refreshURL(r)
	for _, pn := range d.Panels {
		if (pn.View != nil && pn.View.ChartJSON != "") || (pn.Pending != "" && isChart(pn.Query.Chart)) {
			d.HasChart = true
		}
		if pn.Result != nil && pn.Result.Cached {
			d.Cached = true
			if d.Refresh != "" {
				pn.Refresh = d.Refresh + "#" + pn.Anchor
			}
		}
	}
}

// refreshURL is the page of r again, fetching every result anew; "" for
// a POST (a draft is not fetched again by a link).
func refreshURL(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	v := r.URL.Query()
	v.Set("refresh", "1")
	return r.URL.Path + "?" + v.Encode()
}

func isChart(t string) bool { return project.Drawn(t) }

// age says how long ago t was, roughly.
func age(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return t.In(project.Zone).Format("15:04")
}

// navCtx is one folder of the sidebar with the page it is drawn on.
type navCtx struct {
	F    *project.Folder
	Page *pageData
}

func navAt(f *project.Folder, d *pageData) navCtx { return navCtx{F: f, Page: d} }

// groupPath is how a project's folder is shown: "ops / transfers".
func groupPath(p *project.Project) string { return strings.Join(p.Group, " / ") }

func (s *Server) render(w http.ResponseWriter, status int, d *pageData) {
	d.Desktop, d.CanBuild, d.HasSettings, d.HasDocs = s.desktop, s.files != nil, s.settings != nil, s.docs != nil
	_, d.Unsaved = w.(posted)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if slices.ContainsFunc(d.Panels, func(pn *panel) bool { return pn.Pending != "" }) {
		// its placeholders can be fetched once: going back must ask again
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	if err := pageTmpl.ExecuteTemplate(w, "page", d); err != nil {
		s.log.Error("render", "err", err)
	}
}

// queryURL is the page of a query without params.
func queryURL(p, q string) string { return "/q/" + url.PathEscape(p) + "/" + url.PathEscape(q) }

// boardURL is the page of a project with all its queries.
func boardURL(p string) string { return "/p/" + url.PathEscape(p) }

// pageURL is a page defined in a project file.
func pageURL(p, page string) string { return boardURL(p) + "/" + url.PathEscape(page) }

// wide reports whether a board panel takes the full row: charts that read
// along a long axis, and wide tables.
func wide(pn *panel) bool {
	if pn.View == nil {
		// not run yet: go by the chart the query asks for
		return project.Wide(pn.Query.Chart)
	}
	if project.Wide(pn.View.Kind) {
		return true
	}
	switch pn.View.Kind {
	case project.ChartTable:
		return len(pn.View.Columns) > 4
	}
	return false
}

// searchPage is what the sidebar search matches a page against.
func searchPage(p *project.Project, pg *project.Page) string {
	return strings.ToLower(strings.Join([]string{p.Name, p.Title, pg.ID, pg.Title, pg.Description, "page"}, " "))
}

// searchText is what the sidebar search matches a query against.
func searchText(p *project.Project, q *project.Query) string {
	return strings.ToLower(strings.Join([]string{p.Name, p.Title, q.ID, q.Title, q.Description}, " "))
}
