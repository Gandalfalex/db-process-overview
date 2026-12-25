package server

import "net/http"

// Settings is the desktop app's settings page.
type Settings struct {
	Folder  string                    // in use, with projects/ and .env
	Default string                    // what "Use default" returns to
	Fixed   bool                      // given on the command line for this run
	Change  func(folder string) error // switch and remember; "" is the default
	Choose  func() string             // ask with a dialog; "" when cancelled
	Show    func()                    // open it in Finder
}

// WithSettings adds the settings page.
func WithSettings(v Settings) Option { return func(s *Server) { s.settings = &v } }

type settingsResponse struct {
	Folder  string `json:"folder"`
	Default string `json:"default"`
	Fixed   bool   `json:"fixed"`
}

func (s *Server) settingsRoutes() {
	s.mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, settingsResponse{Folder: s.settings.Folder, Default: s.settings.Default, Fixed: s.settings.Fixed})
	})
	s.mux.HandleFunc("POST /api/settings/show", s.own(func(w http.ResponseWriter, _ *http.Request) {
		s.settings.Show()
		w.WriteHeader(http.StatusNoContent)
	}))
	// asks with a dialog; "" when it was cancelled
	s.mux.HandleFunc("POST /api/settings/choose", s.own(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"folder": s.settings.Choose()})
	}))
	// After a change the new folder's server answers: the frontend loads
	// everything again.
	s.mux.HandleFunc("PUT /api/settings", s.own(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Folder  string `json:"folder"`
			Default bool   `json:"default"` // use the default folder
		}
		if !readJSON(w, r, &req) {
			return
		}
		switch {
		case s.settings.Fixed:
			writeError(w, http.StatusConflict, "The folder was given with -folder for this run.")
			return
		case req.Default:
			req.Folder = ""
		case req.Folder == "":
			writeError(w, http.StatusUnprocessableEntity, "Enter a folder, or use the default.")
			return
		}
		if err := s.settings.Change(req.Folder); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "%v", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
