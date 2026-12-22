package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"runbook/internal/project"
)

// The layout editor arranges a project's queries on a page (rows of panels
// with widths) or on the main page (the dashboard list).

type layoutForm struct {
	Project  *project.Project
	Overview bool   // the main page's list, not a page
	New      bool   // a page not saved yet
	Action   string // where the form posts, and where "+ New query" returns
	Error    string
	Rev      string

	ID, Title, Description string
	Rows                   string // one line per row: "id:width id …"
	Queries                []layoutQuery
}

type layoutQuery struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Chart string `json:"chart"`
	Needs bool   `json:"needs"` // has a required param without default
}

func overviewURL(p string) string { return "/overview/" + url.PathEscape(p) }

func layoutURL(p, page string) string {
	u := "/layout/" + url.PathEscape(p)
	if page != "" {
		u += "/" + url.PathEscape(page)
	}
	return u
}

func (s *Server) layoutRoutes() {
	s.mux.HandleFunc("GET /layout/{p}", s.layoutEditor)
	s.mux.HandleFunc("GET /layout/{p}/{page}", s.layoutEditor)
	s.mux.HandleFunc("GET /overview/{p}", s.layoutEditor)
	s.mux.HandleFunc("POST /layout/{p}", s.own(s.layoutSave))
	s.mux.HandleFunc("POST /layout/{p}/{page}", s.own(s.layoutSave))
	s.mux.HandleFunc("POST /overview/{p}", s.own(s.layoutSave))
}

// layoutTarget is the project, and the page when one is edited.
func (s *Server) layoutTarget(w http.ResponseWriter, r *http.Request) (*project.Set, *project.Project, *project.Page, bool) {
	set := s.projects()
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
		return nil, nil, nil, false
	}
	var pg *project.Page
	if id := r.PathValue("page"); id != "" {
		if pg = p.Page(id); pg == nil {
			s.notFound(w, "project "+p.Name+" has no page "+id)
			return nil, nil, nil, false
		}
	}
	return set, p, pg, true
}

func (s *Server) newLayoutForm(r *http.Request, p *project.Project, pg *project.Page) *layoutForm {
	f := &layoutForm{Project: p, Overview: strings.HasPrefix(r.URL.Path, "/overview/"), New: pg == nil}
	switch {
	case f.Overview:
		f.Action, f.New = overviewURL(p.Name), false
	case pg != nil:
		f.Action, f.ID = layoutURL(p.Name, pg.ID), pg.ID
	default:
		f.Action = layoutURL(p.Name, "")
	}
	for _, q := range p.Queries {
		needs := false
		for _, par := range q.Params {
			needs = needs || (par.Required && par.Default == nil)
		}
		f.Queries = append(f.Queries, layoutQuery{ID: q.ID, Title: q.Title, Chart: q.Chart, Needs: needs})
	}
	return f
}

func (s *Server) layoutEditor(w http.ResponseWriter, r *http.Request) {
	set, p, pg, ok := s.layoutTarget(w, r)
	if !ok {
		return
	}
	f := s.newLayoutForm(r, p, pg)
	src, err := os.ReadFile(p.File)
	if err != nil {
		f.Error = err.Error()
	}
	f.Rev = revision(src)
	switch {
	case f.Overview:
		f.Rows = strings.Join(p.Dashboard, " ")
	case pg != nil:
		f.Title, f.Description, f.Rows = pg.Title, pg.Description, rowsText(pg.Rows)
	}
	s.renderLayout(w, r, http.StatusOK, set, f)
}

func rowsText(rows []project.Row) string {
	var lines []string
	for _, row := range rows {
		var refs []string
		for _, ref := range row {
			refs = append(refs, ref.Query+":"+strconv.Itoa(max(ref.Width, 1)))
		}
		lines = append(lines, strings.Join(refs, " "))
	}
	return strings.Join(lines, "\n")
}

func parseRows(text string) ([]project.Row, error) {
	var rows []project.Row
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		var row project.Row
		for _, f := range strings.Fields(line) {
			id, w, _ := strings.Cut(f, ":")
			width := 1
			if w != "" {
				n, err := strconv.Atoi(w)
				if err != nil {
					return nil, fmt.Errorf("width of %s: %q is not a number", id, w)
				}
				width = n
			}
			row = append(row, project.PanelRef{Query: id, Width: width})
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (s *Server) renderLayout(w http.ResponseWriter, r *http.Request, status int, set *project.Set, f *layoutForm) {
	title := "Arrange the overview"
	switch {
	case f.New:
		title = "New page"
	case !f.Overview:
		title = "Edit page " + f.ID
	}
	s.render(w, status, &pageData{Title: title + " · " + f.Project.Name, Projects: set.Projects, Root: set.Root, Project: f.Project, Layout: f})
}

func (s *Server) layoutSave(w http.ResponseWriter, r *http.Request) {
	set, p, pg, ok := s.layoutTarget(w, r)
	if !ok {
		return
	}
	f := s.newLayoutForm(r, p, pg)
	v := r.PostForm
	f.Title, f.Description = strings.TrimSpace(v.Get("title")), strings.TrimSpace(v.Get("description"))
	f.Rows, f.Rev = v.Get("rows"), v.Get("rev")
	if f.New {
		f.ID = strings.TrimSpace(v.Get("id"))
	}
	fail := func(status int, err error) {
		f.Error = strings.ReplaceAll(err.Error(), p.File+": ", "")
		s.renderLayout(w, r, status, set, f)
	}
	rows, err := parseRows(f.Rows)
	if err != nil {
		fail(http.StatusUnprocessableEntity, err)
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
		fail(http.StatusConflict, fmt.Errorf("%s changed since this form was opened. Nothing was saved. Save again to write this version", filepath.Base(p.File)))
		return
	}
	var out []byte
	next := "/"
	switch {
	case f.Overview:
		var ids []string
		for _, row := range rows {
			for _, ref := range row {
				ids = append(ids, ref.Query)
			}
		}
		out, _, err = project.SetDashboard(p.File, src, ids)
	case v.Get("do") == "delete" && pg != nil:
		out, _, err = project.DeletePage(p.File, src, pg.ID)
		next = boardURL(p.Name)
	default:
		if f.ID == "" {
			f.ID = slug(f.Title)
		}
		if f.ID == "" {
			fail(http.StatusUnprocessableEntity, fmt.Errorf("the page needs a title"))
			return
		}
		if f.New && p.Page(f.ID) != nil {
			fail(http.StatusUnprocessableEntity, fmt.Errorf("there is a page %s already; choose another id", f.ID))
			return
		}
		title := f.Title
		if title == "" {
			title = f.ID
		}
		out, _, err = project.SetPage(p.File, src, &project.Page{ID: f.ID, Title: title, Description: f.Description, Rows: rows})
		next = pageURL(p.Name, f.ID)
	}
	if err != nil {
		fail(http.StatusUnprocessableEntity, err)
		return
	}
	if err := project.WriteFile(p.File, out, false); err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	s.log.Info("layout saved", "project", p.Name, "page", f.ID, "overview", f.Overview)
	s.files.Reload()
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// returnTo is where the query builder goes after saving, when it was
// opened from the layout editor: only there.
func returnTo(then string) string {
	if (strings.HasPrefix(then, "/layout/") || strings.HasPrefix(then, "/overview/")) && !strings.ContainsAny(then, "?#\\") {
		return then
	}
	return ""
}

// jsonAttr is v as JSON, for a data attribute.
func jsonAttr(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
