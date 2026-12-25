package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"runbook/internal/project"
)

// appResponse is what the frontend needs on every page: what is turned on,
// the chart types, and the projects by folder for the sidebar.
type appResponse struct {
	Desktop  bool        `json:"desktop"`
	Edit     bool        `json:"edit"`  // drafts
	Build    bool        `json:"build"` // the builders
	Settings bool        `json:"settings"`
	Docs     bool        `json:"docs"`
	Charts   []chartJSON `json:"charts"`
	Root     folderJSON  `json:"root"`
}

type chartJSON struct {
	Type  string   `json:"type"`
	Keys  []string `json:"keys"`  // the chart keys it reads
	Drawn bool     `json:"drawn"` // by the chart library; else a table, card or number
	Wide  bool     `json:"wide"`  // takes a whole row on a project page
	Marks []string `json:"marks"` // the axes that can have marks
	Range bool     `json:"range"` // a time range can be picked on it
}

type folderJSON struct {
	Name     string        `json:"name"`
	Projects []projectJSON `json:"projects"`
	Folders  []folderJSON  `json:"folders"`
}

func (s *Server) appInfo(w http.ResponseWriter, _ *http.Request) {
	out := appResponse{Desktop: s.desktop, Edit: s.edit, Build: s.files != nil, Settings: s.settings != nil,
		Docs: s.docs != nil, Root: describeFolder(s.projects().Root)}
	for _, t := range project.ChartTypes() {
		out.Charts = append(out.Charts, chartJSON{Type: t, Keys: project.ChartKeys(t), Drawn: project.Drawn(t), Wide: project.Wide(t),
			Marks: append([]string{}, project.MarkAxes(t)...), Range: project.HasRange(t)})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func describeFolder(f *project.Folder) folderJSON {
	out := folderJSON{Projects: []projectJSON{}, Folders: []folderJSON{}}
	if f == nil {
		return out
	}
	out.Name = f.Name
	for _, p := range f.Projects {
		out.Projects = append(out.Projects, describeProject(p))
	}
	for _, sub := range f.Folders {
		out.Folders = append(out.Folders, describeFolder(sub))
	}
	return out
}

// frontend serves the built files, and index.html for every other address:
// the frontend's router decides what it shows.
func (s *Server) frontend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if strings.HasPrefix(name, "assets/") {
		if fi, err := fs.Stat(s.ui, name); err != nil || fi.IsDir() {
			http.NotFound(w, r)
			return
		}
		// their names hold a hash of the content
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFileFS(w, r, s.ui, name)
		return
	}
	index, err := fs.ReadFile(s.ui, "index.html")
	if err != nil {
		http.Error(w, "The frontend is not built: run \"make ui\" (needs Node), then start runbook again.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(index)
}

// own accepts requests from this site's own pages only.
func (s *Server) own(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "only accepted from runbook's own pages")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

// readJSON decodes the request body into v, or answers 400.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "request body: %v", err)
		return false
	}
	return true
}
