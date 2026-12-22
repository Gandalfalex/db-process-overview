package server

import (
	"net/http"
)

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

type settingsPage struct {
	Settings
	Error string
	Typed string // the path in the field
}

func (s *Server) settingsRoutes() {
	s.mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) {
		s.renderSettings(w, http.StatusOK, s.settings.Folder, "")
	})
	s.mux.HandleFunc("POST /settings", s.own(func(w http.ResponseWriter, r *http.Request) {
		folder := r.PostForm.Get("folder")
		switch r.PostForm.Get("do") {
		case "show":
			s.settings.Show()
			http.Redirect(w, r, "/settings", http.StatusSeeOther)
			return
		case "choose":
			if folder = s.settings.Choose(); folder == "" {
				http.Redirect(w, r, "/settings", http.StatusSeeOther)
				return
			}
		case "default":
			folder = ""
		default:
			if folder == "" {
				s.renderSettings(w, http.StatusUnprocessableEntity, "", "Enter a folder, or use the default.")
				return
			}
		}
		if s.settings.Fixed {
			s.renderSettings(w, http.StatusConflict, folder, "The folder was given with -folder for this run.")
			return
		}
		if err := s.settings.Change(folder); err != nil {
			s.renderSettings(w, http.StatusUnprocessableEntity, folder, err.Error())
			return
		}
		http.Redirect(w, r, "/settings", http.StatusSeeOther) // served by the new folder's server
	}))
}

func (s *Server) renderSettings(w http.ResponseWriter, status int, typed, msg string) {
	set := s.projects()
	s.render(w, status, &pageData{Title: "Settings", Projects: set.Projects, Root: set.Root,
		Settings: &settingsPage{Settings: *s.settings, Error: msg, Typed: typed}})
}
