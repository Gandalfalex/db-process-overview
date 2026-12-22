package server

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"runbook/internal/project"
)

// The data sources page adds, changes and removes a project's databases.
// Their connection strings are on the connections page.

type sourcesForm struct {
	Project *project.Project
	Error   string
	Rev     string
	List    []project.DatasourceText
	Default string
	Known   []string // variables in use, to share a connection
	NewName string
	NewEnv  string
}

func sourcesURL(p string) string { return "/sources/" + url.PathEscape(p) }

func (s *Server) sourcesRoutes() {
	s.mux.HandleFunc("GET /sources/{p}", s.sourcesPage)
	s.mux.HandleFunc("POST /sources/{p}", s.own(s.sourcesSave))
}

func (s *Server) sourcesTarget(w http.ResponseWriter, r *http.Request) (*project.Set, *project.Project, bool) {
	set := s.projects()
	p := set.Project(r.PathValue("p"))
	if p == nil {
		s.notFound(w, "unknown project "+r.PathValue("p"))
	}
	return set, p, p != nil
}

func (s *Server) sourcesPage(w http.ResponseWriter, r *http.Request) {
	set, p, ok := s.sourcesTarget(w, r)
	if !ok {
		return
	}
	f := &sourcesForm{Project: p, Default: p.DefaultDatasource}
	src, err := os.ReadFile(p.File)
	if err == nil {
		f.Rev = revision(src)
		f.List, err = project.Datasources(src)
	}
	if err != nil {
		f.Error = err.Error()
	}
	s.renderSources(w, http.StatusOK, set, f)
}

func (s *Server) renderSources(w http.ResponseWriter, status int, set *project.Set, f *sourcesForm) {
	f.Known = envKeys(set)
	s.render(w, status, &pageData{Title: "Data sources · " + f.Project.Name, Projects: set.Projects, Root: set.Root, Project: f.Project, Sources: f})
}

func (s *Server) sourcesSave(w http.ResponseWriter, r *http.Request) {
	set, p, ok := s.sourcesTarget(w, r)
	if !ok {
		return
	}
	v := r.PostForm
	f := &sourcesForm{Project: p, Rev: v.Get("rev"), Default: v.Get("default"),
		NewName: strings.TrimSpace(v.Get("new_name")), NewEnv: v.Get("new_env")}
	at := func(k string, i int) string {
		if l := v[k]; i < len(l) {
			return strings.TrimSpace(l[i])
		}
		return ""
	}
	remove := v["ds_remove"]
	var keep []project.DatasourceText
	for i := range v["ds_name"] {
		d := project.DatasourceText{Name: at("ds_name", i), DSNEnv: at("ds_env", i), Timeout: at("ds_timeout", i), MaxRows: at("ds_max", i), Cache: at("ds_cache", i)}
		f.List = append(f.List, d)
		if !slices.Contains(remove, d.Name) {
			keep = append(keep, d)
		}
	}
	fail := func(status int, err error) {
		f.Error = strings.ReplaceAll(err.Error(), p.File+": ", "")
		s.renderSources(w, status, set, f)
	}
	newKey := ""
	if f.NewName != "" {
		if slices.ContainsFunc(keep, func(d project.DatasourceText) bool { return d.Name == f.NewName }) {
			fail(http.StatusUnprocessableEntity, fmt.Errorf("there is a data source %s already", f.NewName))
			return
		}
		env := f.NewEnv
		if env == "" {
			env = envName(p.Name + "_" + f.NewName + "_DSN")
			newKey = env
		}
		keep = append(keep, project.DatasourceText{Name: f.NewName, DSNEnv: env})
	}
	if len(keep) == 1 {
		f.Default = keep[0].Name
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
	out, _, err := project.SetDatasources(p.File, src, keep, f.Default)
	if err != nil {
		fail(http.StatusUnprocessableEntity, err)
		return
	}
	if err := project.WriteFile(p.File, out, false); err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	s.log.Info("data sources saved", "project", p.Name)
	s.files.Reload()
	next := boardURL(p.Name)
	if newKey != "" && s.getenv(newKey) == "" {
		next = "/connections#" + newKey // its connection is still missing
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}
