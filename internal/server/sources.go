package server

import (
	"net/http"
	"slices"
	"strings"

	"runbook/internal/project"
)

// The data sources of a project: add, change and remove its databases.
// Their connection strings are under /api/connections.

func (s *Server) sourcesRoutes() {
	s.mux.HandleFunc("GET /api/projects/{p}/datasources", s.listSources)
	s.mux.HandleFunc("PUT /api/projects/{p}/datasources", s.own(s.saveSources))
}

type sourcesResponse struct {
	File     string                   `json:"file"`
	Rev      string                   `json:"rev"`
	Comments bool                     `json:"comments"` // the section holds comments, which saving drops
	List     []project.DatasourceText `json:"list"`
	Default  string                   `json:"default"`
	Known    []string                 `json:"known"` // variables in use, to share a connection
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	p, src, ok := s.openFile(w, p)
	if !ok {
		return
	}
	list, err := project.Datasources(src)
	if err != nil {
		refuse(w, p.File, err)
		return
	}
	writeJSON(w, http.StatusOK, sourcesResponse{File: p.File, Rev: revision(src), Comments: project.HasComments(src, "datasources"),
		List: list, Default: p.DefaultDatasource, Known: envKeys(s.projects())})
}

type saveSourcesRequest struct {
	Rev     string                   `json:"rev"`
	List    []project.DatasourceText `json:"list"` // those left out are removed
	Default string                   `json:"default"`
	NewName string                   `json:"new_name"` // add one
	NewEnv  string                   `json:"new_env"`  // sharing this variable; "" for its own
}

func (s *Server) saveSources(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	var req saveSourcesRequest
	if !readJSON(w, r, &req) {
		return
	}
	list := req.List
	for i := range list {
		d := &list[i]
		for _, v := range []*string{&d.Name, &d.DSNEnv, &d.Timeout, &d.MaxRows, &d.Cache} {
			*v = strings.TrimSpace(*v)
		}
	}
	newKey := ""
	if name := strings.TrimSpace(req.NewName); name != "" {
		if slices.ContainsFunc(list, func(d project.DatasourceText) bool { return d.Name == name }) {
			writeError(w, http.StatusUnprocessableEntity, "there is a data source %s already", name)
			return
		}
		env := req.NewEnv
		if env == "" {
			var err error
			if env, err = s.newEnvKey(p.Name, name); err != nil {
				refuse(w, p.File, err)
				return
			}
			newKey = env
		}
		list = append(list, project.DatasourceText{Name: name, DSNEnv: env})
	}
	def := req.Default
	if len(list) == 1 {
		def = list[0].Name
	}
	ok = s.changeFile(w, p, req.Rev, func(p *project.Project, src []byte) ([]byte, error) {
		return project.SetDatasources(p.File, src, list, def)
	})
	if !ok {
		return
	}
	s.log.Info("data sources saved", "project", p.Name)
	var out struct {
		MissingConnection string `json:"missing_connection,omitempty"` // the new variable, still to be set
	}
	if newKey != "" && s.getenv(newKey) == "" {
		out.MissingConnection = newKey
	}
	writeJSON(w, http.StatusOK, out)
}
