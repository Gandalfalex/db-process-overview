package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"runbook/internal/project"
)

// The layout editor arranges a project's queries on a page (rows of panels
// with widths) or on the main page (the dashboard list). What there is to
// arrange is in /api/app; here is the file it is saved to.

func (s *Server) layoutRoutes() {
	s.mux.HandleFunc("GET /api/projects/{p}/file", s.projectFile)
	s.mux.HandleFunc("POST /api/projects/{p}/pages", s.own(s.savePage))
	s.mux.HandleFunc("PUT /api/projects/{p}/pages/{page}", s.own(s.savePage))
	s.mux.HandleFunc("DELETE /api/projects/{p}/pages/{page}", s.own(s.deletePage))
	s.mux.HandleFunc("PUT /api/projects/{p}/dashboard", s.own(s.saveDashboard))
}

type fileResponse struct {
	File    string      `json:"file"`
	Rev     string      `json:"rev"`
	Project projectJSON `json:"project"` // as in this revision
}

// projectFile is a project with the revision of its file, for an editor.
func (s *Server) projectFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	src, err := os.ReadFile(p.File)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, fileResponse{File: p.File, Rev: revision(src), Project: describeProject(p)})
}

// lookupPage is the page of the path; nil when it names none.
func (s *Server) lookupPage(w http.ResponseWriter, r *http.Request) (*project.Project, *project.Page, bool) {
	p, ok := s.lookupProject(w, r)
	id := r.PathValue("page")
	if !ok || id == "" {
		return p, nil, ok
	}
	pg := p.Page(id)
	if pg == nil {
		writeError(w, http.StatusNotFound, "project %s has no page %q", p.Name, id)
	}
	return p, pg, pg != nil
}

type savePageRequest struct {
	Rev         string               `json:"rev"`
	ID          string               `json:"id"` // of a new page; "" for one made from the title
	Title       string               `json:"title"`
	Description string               `json:"description"`
	Rows        [][]project.PanelRef `json:"rows"`
}

// savePage adds a page (POST) or replaces one (PUT).
func (s *Server) savePage(w http.ResponseWriter, r *http.Request) {
	p, old, ok := s.lookupPage(w, r)
	if !ok {
		return
	}
	var req savePageRequest
	if !readJSON(w, r, &req) {
		return
	}
	pg := &project.Page{ID: strings.TrimSpace(req.ID), Title: strings.TrimSpace(req.Title), Description: strings.TrimSpace(req.Description)}
	if old != nil {
		pg.ID = old.ID
	} else if pg.ID == "" {
		pg.ID = slug(pg.Title)
	}
	if pg.ID == "" {
		writeError(w, http.StatusUnprocessableEntity, "the page needs a title")
		return
	}
	if pg.Title == "" {
		pg.Title = pg.ID
	}
	for _, row := range req.Rows {
		if len(row) > 0 {
			pg.Rows = append(pg.Rows, row)
		}
	}
	ok = s.changeFile(w, p, req.Rev, func(src []byte) ([]byte, error) {
		if old == nil && p.Page(pg.ID) != nil {
			return nil, fmt.Errorf("there is a page %s already; choose another id", pg.ID)
		}
		out, _, err := project.SetPage(p.File, src, pg)
		return out, err
	})
	if ok {
		s.log.Info("page saved", "project", p.Name, "page", pg.ID)
		writeJSON(w, http.StatusOK, saved{ID: pg.ID})
	}
}

// deletePage removes a page; its queries stay. The revision is in the
// query string: a DELETE has no body.
func (s *Server) deletePage(w http.ResponseWriter, r *http.Request) {
	p, pg, ok := s.lookupPage(w, r)
	if !ok {
		return
	}
	ok = s.changeFile(w, p, r.URL.Query().Get("rev"), func(src []byte) ([]byte, error) {
		out, _, err := project.DeletePage(p.File, src, pg.ID)
		return out, err
	})
	if ok {
		s.log.Info("page deleted", "project", p.Name, "page", pg.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) saveDashboard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.lookupProject(w, r)
	if !ok {
		return
	}
	var req struct {
		Rev     string   `json:"rev"`
		Queries []string `json:"queries"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ok = s.changeFile(w, p, req.Rev, func(src []byte) ([]byte, error) {
		out, _, err := project.SetDashboard(p.File, src, req.Queries)
		return out, err
	})
	if ok {
		s.log.Info("dashboard saved", "project", p.Name)
		w.WriteHeader(http.StatusNoContent)
	}
}
