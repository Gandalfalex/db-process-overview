package server

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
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
	s.mux.HandleFunc("GET /new", s.newProjectPage)
	s.mux.HandleFunc("POST /new", s.own(s.createProject))
	s.mux.HandleFunc("GET /connections", s.connectionsPage)
	s.mux.HandleFunc("POST /connections", s.own(s.saveConnection))
	s.mux.HandleFunc("GET /build/{p}", s.builderPage)
	s.mux.HandleFunc("GET /build/{p}/{q}", s.builderPage)
	s.mux.HandleFunc("POST /build/{p}", s.own(s.builderPost))
	s.mux.HandleFunc("POST /build/{p}/{q}", s.own(s.builderPost))
	s.mux.HandleFunc("POST /binds", s.own(func(w http.ResponseWriter, r *http.Request) {
		names := []string{}
		for _, b := range sqlsafe.Binds(r.PostForm.Get("sql"), sqlsafe.Oracle) {
			names = append(names, strings.ToLower(b))
		}
		writeJSON(w, http.StatusOK, names)
	}))
}

// own accepts form posts from this site's own pages only.
func (s *Server) own(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "only accepted from runbook's own pages", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form: "+err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(posted{w}, r)
	}
}

// posted marks a response to a form: a page rendered into it (a preview,
// a refused save) still holds what was typed and is not saved yet.
type posted struct{ http.ResponseWriter }

// --- query builder

// buildForm is the query form as typed, so nothing is lost on an error.
type buildForm struct {
	Project *project.Project
	New     bool
	Action  string
	Error   string
	Rev     string // the file as it was when the form was opened
	Then    string // the layout editor that opened it; saving returns there

	ID, Title, Description, Datasource, SQL     string
	Chart, X, XEnd, Y, Color, Value             string
	LinkColumn, LinkQuery, LinkParam            string
	MaxRows, Cache                              string
	Dashboard                                   bool
	Params                                      []buildParam
	Columns                                     string // of the last preview, comma-separated
	Comments                                    bool   // the entry holds comments, which saving drops
	ChartTypes, ParamTypes, Datasources, Others []string
}

type buildParam struct {
	Name, Type, Label, Default, Pattern, Options, Test string
	Required                                           bool
}

// ColumnList are the result columns to suggest.
func (f *buildForm) ColumnList() []string { return splitCSV(f.Columns) }

// Uses is the chart types that read a key, for showing its field.
func (f *buildForm) Uses(key string) string {
	var out []string
	for _, t := range f.ChartTypes {
		if slices.Contains(project.ChartKeys(t), key) {
			out = append(out, t)
		}
	}
	return strings.Join(out, " ")
}

func (s *Server) newForm(p *project.Project, id string) *buildForm {
	f := &buildForm{Project: p, New: id == "", ID: id, Action: buildURL(p.Name, id), Chart: project.ChartTable,
		ChartTypes: project.ChartTypes(), ParamTypes: project.ParamTypes(), Datasources: p.DatasourceNames()}
	for _, q := range p.Queries {
		f.Others = append(f.Others, q.ID)
	}
	return f
}

func buildURL(p, q string) string {
	u := "/build/" + url.PathEscape(p)
	if q != "" {
		u += "/" + url.PathEscape(q)
	}
	return u
}

func (f *buildForm) load(p *project.Project, q *project.Query) {
	f.Title, f.Description, f.Datasource, f.SQL = q.Title, q.Description, q.Datasource, q.SQL
	f.Chart, f.X, f.XEnd, f.Y, f.Color, f.Value = q.Chart, q.X, q.XEnd, joinCSV(q.Y), q.Color, q.Value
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

func (f *buildForm) read(v url.Values) {
	get := func(k string) string { return strings.TrimSpace(v.Get(k)) }
	if f.New {
		f.ID = get("id")
	}
	f.Title, f.Description, f.Datasource = get("title"), get("description"), get("datasource")
	f.SQL = strings.ReplaceAll(v.Get("sql"), "\r\n", "\n")
	f.Chart, f.X, f.XEnd, f.Y, f.Color, f.Value = get("chart"), get("x"), get("x_end"), get("y"), get("color"), get("value")
	f.LinkColumn, f.LinkQuery, f.LinkParam = get("link_column"), get("link_query"), get("link_param")
	f.MaxRows, f.Cache, f.Rev, f.Columns = get("max_rows"), get("cache"), v.Get("rev"), get("columns")
	f.Then = returnTo(v.Get("then"))
	f.Dashboard, f.Comments = v.Has("dashboard"), v.Has("comments")
	at := func(k string, i int) string {
		if l := v[k]; i < len(l) {
			return strings.TrimSpace(l[i])
		}
		return ""
	}
	f.Params = nil
	for i := range v["p_name"] {
		f.Params = append(f.Params, buildParam{Name: at("p_name", i), Type: at("p_type", i), Label: at("p_label", i),
			Default: at("p_default", i), Pattern: at("p_pattern", i), Options: at("p_options", i), Test: at("p_test", i),
			Required: at("p_required", i) == "yes"})
	}
	f.syncParams()
}

// syncParams makes the params those the SQL uses: known ones keep their
// settings and order, new ones are added, others go.
func (f *buildForm) syncParams() {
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
func (f *buildForm) query() (*project.Query, error) {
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
		}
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

func (s *Server) builderTarget(w http.ResponseWriter, r *http.Request) (*project.Set, *project.Project, *project.Query, bool) {
	set := s.projects()
	if r.PathValue("q") != "" {
		p, q, ok := s.lookup(w, set, r)
		return set, p, q, ok
	}
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
	}
	return set, p, nil, p != nil
}

func (s *Server) builderPage(w http.ResponseWriter, r *http.Request) {
	set, p, q, ok := s.builderTarget(w, r)
	if !ok {
		return
	}
	f := s.openForm(p, q)
	f.Then = returnTo(r.URL.Query().Get("then"))
	s.renderBuilder(w, r, http.StatusOK, set, f, nil)
}

// openForm is the form of a saved query, or an empty one.
func (s *Server) openForm(p *project.Project, q *project.Query) *buildForm {
	id := ""
	if q != nil {
		id = q.ID
	}
	f := s.newForm(p, id)
	src, err := os.ReadFile(p.File)
	if err != nil {
		f.Error = err.Error()
		return f
	}
	f.Rev = revision(src)
	if q != nil {
		f.load(p, q)
		f.Comments = project.QueryHasComments(src, q.ID)
	}
	return f
}

func revision(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func (s *Server) renderBuilder(w http.ResponseWriter, r *http.Request, status int, set *project.Set, f *buildForm, pn *panel) {
	title := "New query"
	if !f.New {
		title = "Edit " + f.ID
	}
	d := &pageData{Title: title + " · " + f.Project.Name, Projects: set.Projects, Root: set.Root, Project: f.Project, Builder: f}
	if pn != nil {
		d.Panels = []*panel{pn}
	}
	s.finish(d, r)
	s.render(w, status, d)
}

// builderPost handles the form's buttons: preview, save, and open (from the
// draft editor: continue here with the edited SQL).
func (s *Server) builderPost(w http.ResponseWriter, r *http.Request) {
	set, p, old, ok := s.builderTarget(w, r)
	if !ok {
		return
	}
	do := r.PostForm.Get("do")
	if do == "open" && old != nil {
		f := s.openForm(p, old)
		f.SQL = strings.ReplaceAll(r.PostForm.Get("sql"), "\r\n", "\n")
		f.syncParams()
		s.renderBuilder(w, r, http.StatusOK, set, f, nil)
		return
	}
	id := ""
	if old != nil {
		id = old.ID
	}
	f := s.newForm(p, id)
	f.read(r.PostForm)
	fail := func(status int, err error) {
		f.Error = strings.ReplaceAll(err.Error(), p.File+": ", "")
		s.renderBuilder(w, r, status, set, f, nil)
	}
	if do != "save" && do != "preview" {
		fail(http.StatusBadRequest, fmt.Errorf("unknown action"))
		return
	}
	if f.New && f.ID == "" {
		if f.ID = slug(f.Title); f.ID == "" {
			if do == "save" {
				fail(http.StatusUnprocessableEntity, fmt.Errorf("the query needs a title"))
				return
			}
		}
	}
	q, err := f.query()
	if err != nil {
		fail(http.StatusUnprocessableEntity, err)
		return
	}

	if do == "preview" {
		// the same checks as saving, on a copy; nothing is written
		if q.ID == "" || (f.New && p.Query(q.ID) != nil) {
			q.ID = "preview-of-new-query"
		}
		src, err := os.ReadFile(p.File)
		if err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
		_, after, err := project.SetQuery(p.File, src, q, false)
		if f.Dashboard && err == nil {
			_, after, err = project.SetQuery(p.File, src, q, true)
		}
		if err != nil {
			fail(http.StatusUnprocessableEntity, err)
			return
		}
		s.preview(w, r, set, f, after, after.Query(q.ID))
		return
	}

	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	src, err := os.ReadFile(p.File)
	if err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	if rev := revision(src); rev != f.Rev {
		f.Rev = rev
		fail(http.StatusConflict, fmt.Errorf("%s changed since this form was opened. Nothing was saved. Save again to put this version of the query into the changed file", filepath.Base(p.File)))
		return
	}
	if f.New && p.Query(q.ID) != nil {
		fail(http.StatusUnprocessableEntity, fmt.Errorf("there is a query %s already; choose another id", q.ID))
		return
	}
	out, _, err := project.SetQuery(p.File, src, q, f.Dashboard)
	if err != nil {
		fail(http.StatusUnprocessableEntity, err)
		return
	}
	if err := project.WriteFile(p.File, out, false); err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	s.log.Info("query saved", "project", p.Name, "query", q.ID, "file", p.File)
	s.files.Reload()
	next := queryURL(p.Name, q.ID)
	if f.Then != "" {
		next = f.Then + "?add=" + url.QueryEscape(q.ID)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request, set *project.Set, f *buildForm, p *project.Project, q *project.Query) {
	values := map[string]string{}
	for _, b := range f.Params {
		if b.Test != "" {
			values[b.Name] = b.Test
		}
	}
	s.log.Warn("draft run", "project", p.Name, "query", q.ID, "datasource", pickDatasource(p, q, ""), "user", requestUser(r), "sql", q.SQL)
	pn := &panel{Query: q, Anchor: "result", Single: true, Draft: true, Preview: true}
	errs := s.runPanels(r.Context(), []job{{p: p, q: q, own: values, link: queryLinks(p), pn: pn, opts: runOpts{NoCache: true}}}, "")
	if len(errs) > 0 {
		pn.Error = "test values: " + strings.TrimPrefix(errs.Error(), "invalid parameters: ")
	}
	if pn.Result != nil {
		var cols []string
		for _, c := range pn.Result.Columns {
			cols = append(cols, c.Name)
		}
		f.Columns = joinCSV(cols)
		if res := pn.Result; res.Chart.Type != project.ChartTable {
			pn.Advice = project.Advice(res.Chart, cols, res.Rows)
		}
		if pn.Result.Truncated {
			pn.Advice = append(pn.Advice, "cut off: the chart shows only the rows fetched; aggregate in SQL or raise the row limit")
		}
	}
	s.renderBuilder(w, r, http.StatusOK, set, f, pn)
}

// --- projects and connections

type projectForm struct {
	Error, Name, Title, Datasource, EnvKey string
	Conn                                   connForm
	Known                                  []string // variables other projects use
}

// connForm is an Oracle connection. The password is never sent back.
type connForm struct {
	Host, Port, Service, User string
}

func readConn(v url.Values) connForm {
	get := func(k string) string { return strings.TrimSpace(v.Get(k)) }
	return connForm{Host: get("host"), Port: get("port"), Service: get("service"), User: get("user")}
}

func (c connForm) empty() bool { return c.Host == "" && c.Service == "" && c.User == "" }

func (c connForm) dsn(password string) (string, error) {
	for _, f := range [][2]string{{c.Host, "host"}, {c.Service, "service"}, {c.User, "user"}, {password, "password"}} {
		if f[0] == "" {
			return "", fmt.Errorf("the connection needs a %s", f[1])
		}
	}
	port := c.Port
	if port == "" {
		port = "1521"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("port %q is not a port number", port)
	}
	if strings.ContainsAny(c.Host, "/@?# ") {
		return "", fmt.Errorf("host %q is not a host name", c.Host)
	}
	u := url.URL{Scheme: "oracle", User: url.UserPassword(c.User, password), Host: net.JoinHostPort(c.Host, port), Path: "/" + c.Service}
	return strings.ReplaceAll(u.String(), "'", "%27"), nil
}

// parseConn reads a connection string for the form, without its password.
func parseConn(dsn string) connForm {
	u, err := url.Parse(dsn)
	if err != nil {
		return connForm{}
	}
	return connForm{Host: u.Hostname(), Port: u.Port(), Service: strings.TrimPrefix(u.Path, "/"), User: u.User.Username()}
}

func envKeys(set *project.Set) []string {
	var out []string
	for _, p := range set.Projects {
		for _, ds := range p.Datasources {
			if !slices.Contains(out, ds.DSNEnv) {
				out = append(out, ds.DSNEnv)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (s *Server) newProjectPage(w http.ResponseWriter, r *http.Request) {
	s.renderNewProject(w, http.StatusOK, &projectForm{Datasource: "prod", Conn: connForm{Port: "1521"}})
}

func (s *Server) renderNewProject(w http.ResponseWriter, status int, f *projectForm) {
	set := s.projects()
	f.Known = envKeys(set)
	s.render(w, status, &pageData{Title: "New project", Projects: set.Projects, Root: set.Root, NewProject: f})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	v := r.PostForm
	get := func(k string) string { return strings.TrimSpace(v.Get(k)) }
	f := &projectForm{Title: get("title"), Name: get("name"), Datasource: get("datasource"), EnvKey: get("env"), Conn: readConn(v)}
	fail := func(err error) {
		f.Error = err.Error()
		s.renderNewProject(w, http.StatusUnprocessableEntity, f)
	}
	if f.Name == "" {
		f.Name = slug(f.Title)
	}
	if f.Name == "" {
		fail(fmt.Errorf("the project needs a title"))
		return
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if s.projects().Project(f.Name) != nil {
		fail(fmt.Errorf("there is a project %s already", f.Name))
		return
	}
	key := f.EnvKey
	if key == "" { // a connection of its own
		key = envName(f.Name + "_" + f.Datasource + "_DSN")
	}
	path := filepath.Join(s.files.Dir, f.Name+".yaml")
	title := f.Title
	if title == "" {
		title = f.Name
	}
	src, err := project.NewProjectFile(path, f.Name, title, f.Datasource, key)
	if err != nil {
		fail(fmt.Errorf("%s", strings.ReplaceAll(err.Error(), path+": ", "")))
		return
	}
	dsn := ""
	if f.EnvKey == "" && !(f.Conn.empty() && v.Get("password") == "") {
		if dsn, err = f.Conn.dsn(v.Get("password")); err != nil {
			fail(err)
			return
		}
	}
	if err := project.WriteFile(path, src, true); err != nil {
		fail(err)
		return
	}
	s.files.Reload()
	s.log.Info("project created", "project", f.Name, "file", path)
	if dsn != "" {
		if err := s.files.SetEnv(key, dsn); err != nil {
			s.renderConnections(w, http.StatusInternalServerError, "The project was created, but its connection was not saved: "+err.Error(), "")
			return
		}
	}
	http.Redirect(w, r, queryURL(f.Name, "connection-test"), http.StatusSeeOther)
}

type connection struct {
	Key      string
	Projects []string
	Set      bool
	Fixed    bool // from the real environment
	Conn     connForm
}

func (s *Server) connectionsPage(w http.ResponseWriter, r *http.Request) {
	s.renderConnections(w, http.StatusOK, "", r.URL.Query().Get("saved"))
}

func (s *Server) renderConnections(w http.ResponseWriter, status int, msg, saved string) {
	set := s.projects()
	d := &pageData{Title: "Connections", Projects: set.Projects, Root: set.Root, Connections: &connections{Error: msg, Saved: saved}}
	for _, k := range envKeys(set) {
		dsn := s.getenv(k)
		c := connection{Key: k, Set: dsn != "", Fixed: s.files.FromEnv(k), Conn: parseConn(dsn)}
		for _, p := range set.Projects {
			for _, name := range p.DatasourceNames() {
				if p.Datasources[name].DSNEnv == k {
					c.Projects = append(c.Projects, p.Name+" "+name)
				}
			}
		}
		d.Connections.List = append(d.Connections.List, c)
	}
	s.render(w, status, d)
}

type connections struct {
	Error, Saved string
	List         []connection
}

func (s *Server) saveConnection(w http.ResponseWriter, r *http.Request) {
	key := r.PostForm.Get("key")
	if !slices.Contains(envKeys(s.projects()), key) {
		s.renderConnections(w, http.StatusUnprocessableEntity, "no project uses "+key, "")
		return
	}
	password, options := r.PostForm.Get("password"), ""
	if u, err := url.Parse(s.getenv(key)); err == nil {
		if password == "" {
			password, _ = u.User.Password() // left empty: unchanged
		}
		if u.RawQuery != "" { // SSL and the like, not in the form
			options = "?" + u.RawQuery
		}
	}
	dsn, err := readConn(r.PostForm).dsn(password)
	dsn += options
	if err == nil {
		err = s.files.SetEnv(key, dsn)
	}
	if err != nil {
		s.renderConnections(w, http.StatusUnprocessableEntity, key+": "+err.Error(), "")
		return
	}
	s.log.Info("connection saved", "variable", key)
	http.Redirect(w, r, "/connections?saved="+url.QueryEscape(key), http.StatusSeeOther)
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

// paramRowData is one row of the param table with the types to choose from.
type paramRowData struct {
	P     buildParam
	Types []string
}

func paramRow(p buildParam, types []string) paramRowData { return paramRowData{p, types} }
