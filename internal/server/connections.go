package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"runbook/internal/project"
)

// New projects, and the connection strings in the .env file.

func (s *Server) connectionRoutes() {
	s.mux.HandleFunc("GET /api/connections", s.listConnections)
	s.mux.HandleFunc("PUT /api/connections/{key}", s.own(s.saveConnection))
}

// connForm is an Oracle connection. The password is never sent back.
type connForm struct {
	Host    string `json:"host"`
	Port    string `json:"port"`
	Service string `json:"service"`
	User    string `json:"user"`
}

func (c *connForm) trim() {
	for _, v := range []*string{&c.Host, &c.Port, &c.Service, &c.User} {
		*v = strings.TrimSpace(*v)
	}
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

// newEnvKey names the variable of a data source's own connection. Two names
// can come out the same (a-b and a_b); the second must not take over the
// connection of the first.
func (s *Server) newEnvKey(project, datasource string) (string, error) {
	key := envName(project + "_" + datasource + "_DSN")
	if slices.Contains(envKeys(s.projects()), key) {
		return "", fmt.Errorf("the variable %s is in use already: share that connection, or choose another name", key)
	}
	return key, nil
}

type createProjectRequest struct {
	Title      string   `json:"title"`
	Name       string   `json:"name"`
	Datasource string   `json:"datasource"`
	Env        string   `json:"env"` // share this variable; "" for a connection of its own
	Conn       connForm `json:"conn"`
	Password   string   `json:"password"`
}

type createProjectResponse struct {
	Project string `json:"project"`
	Query   string `json:"query"`             // tests the connection
	Warning string `json:"warning,omitempty"` // created, but not all went well
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var f createProjectRequest
	if !readJSON(w, r, &f) {
		return
	}
	f.Conn.trim()
	title, name, datasource := strings.TrimSpace(f.Title), strings.TrimSpace(f.Name), strings.TrimSpace(f.Datasource)
	if name == "" {
		name = slug(title)
	}
	if name == "" {
		writeError(w, http.StatusUnprocessableEntity, "the project needs a title")
		return
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if s.projects().Project(name) != nil {
		writeError(w, http.StatusUnprocessableEntity, "there is a project %s already", name)
		return
	}
	path := filepath.Join(s.files.Dir, name+".yaml")
	key, dsn := f.Env, ""
	var err error
	if key == "" { // a connection of its own
		if key, err = s.newEnvKey(name, datasource); err == nil && !(f.Conn.empty() && f.Password == "") {
			dsn, err = f.Conn.dsn(f.Password)
		}
		if err != nil {
			refuse(w, path, err)
			return
		}
	}
	if title == "" {
		title = name
	}
	src, err := project.NewProjectFile(path, name, title, datasource, key)
	if err == nil {
		err = project.WriteFile(path, src, true)
	}
	if err != nil {
		refuse(w, path, err)
		return
	}
	s.files.Reload()
	s.log.Info("project created", "project", name, "file", path)
	out := createProjectResponse{Project: name, Query: "connection-test"}
	if dsn != "" {
		if err := s.files.SetEnv(key, dsn); err != nil {
			out.Warning = "The project was created, but its connection was not saved: " + err.Error()
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

type connection struct {
	Key      string   `json:"key"`
	Projects []string `json:"projects"` // "project datasource"
	Set      bool     `json:"set"`
	Fixed    bool     `json:"fixed"` // from the real environment
	Conn     connForm `json:"conn"`
}

func (s *Server) listConnections(w http.ResponseWriter, _ *http.Request) {
	set := s.projects()
	out := []connection{}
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
		out = append(out, c)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) saveConnection(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !slices.Contains(envKeys(s.projects()), key) {
		writeError(w, http.StatusUnprocessableEntity, "no project uses %s", key)
		return
	}
	var req struct {
		Conn     connForm `json:"conn"`
		Password string   `json:"password"` // "" leaves it as it is
	}
	if !readJSON(w, r, &req) {
		return
	}
	req.Conn.trim()
	password, options := req.Password, ""
	if u, err := url.Parse(s.getenv(key)); err == nil {
		if password == "" {
			password, _ = u.User.Password()
		}
		if u.RawQuery != "" { // SSL and the like, not in the form
			options = "?" + u.RawQuery
		}
	}
	dsn, err := req.Conn.dsn(password)
	if err == nil {
		err = s.files.SetEnv(key, dsn+options)
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "%s: %v", key, err)
		return
	}
	s.log.Info("connection saved", "variable", key)
	w.WriteHeader(http.StatusNoContent)
}
