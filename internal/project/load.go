package project

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"runbook/internal/sqlsafe"
)

// Set is every project of a directory, sorted by name.
type Set struct {
	Projects []*Project
}

// Project finds a project by name.
func (s *Set) Project(name string) *Project {
	for _, p := range s.Projects {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// LoadDir reads and validates every *.yaml / *.yml file in dir. Any error
// in any file fails the whole load, so a broken file never half-applies.
func LoadDir(dir string) (*Set, error) {
	var files []string
	for _, pat := range []string{"*.yaml", "*.yml"} {
		m, err := filepath.Glob(filepath.Join(dir, pat))
		if err != nil {
			return nil, err
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no project files (*.yaml) in %s", dir)
	}
	set := &Set{}
	var errs []error
	for _, f := range files {
		p, err := LoadFile(f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if other := set.Project(p.Name); other != nil {
			errs = append(errs, fmt.Errorf("%s: project %q already defined in %s", f, p.Name, other.File))
			continue
		}
		set.Projects = append(set.Projects, p)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	sort.Slice(set.Projects, func(i, j int) bool { return set.Projects[i].Name < set.Projects[j].Name })
	return set, nil
}

// LoadFile reads and validates one project file. Unknown keys are errors,
// so a typo does not silently drop a setting.
func LoadFile(path string) (*Project, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	p := &Project{File: path}
	if err := dec.Decode(p); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if p.Name == "" {
		p.Name = stem
	}
	if errs := p.validate(stem); len(errs) > 0 {
		for i, e := range errs {
			errs[i] = fmt.Errorf("%s: %w", path, e)
		}
		return nil, errors.Join(errs...)
	}
	return p, nil
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// validate checks the project and fills in defaults. It returns every
// problem it finds, not only the first.
func (p *Project) validate(stem string) []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if !idRE.MatchString(p.Name) {
		bad("project name %q: use lower case letters, digits, - and _", p.Name)
	}
	if p.Name != stem {
		bad("project name %q does not match the file name %q", p.Name, stem)
	}

	if len(p.Datasources) == 0 {
		bad("no datasources")
	}
	for name, ds := range p.Datasources {
		if ds == nil {
			bad("datasource %s: empty", name)
			continue
		}
		if ds.DSNEnv == "" {
			bad("datasource %s: dsn_env is required", name)
		}
		if ds.Timeout == 0 {
			ds.Timeout = DefaultTimeout
		}
		if ds.Timeout < 0 {
			bad("datasource %s: negative timeout", name)
		}
		if ds.MaxRows == 0 {
			ds.MaxRows = DefaultMaxRows
		}
		if ds.MaxRows < 0 || ds.MaxRows > MaxMaxRows {
			bad("datasource %s: max_rows must be between 1 and %d", name, MaxMaxRows)
		}
	}
	if p.DefaultDatasource == "" && len(p.Datasources) == 1 {
		p.DefaultDatasource = p.DatasourceNames()[0]
	}
	if p.DefaultDatasource == "" && len(p.Datasources) > 1 {
		bad("default_datasource is required with more than one datasource")
	} else if _, ok := p.Datasources[p.DefaultDatasource]; !ok && len(p.Datasources) > 0 {
		bad("default_datasource %q is not a datasource", p.DefaultDatasource)
	}

	if len(p.Queries) == 0 {
		bad("no queries")
	}
	for _, q := range p.Queries {
		for _, e := range p.validateQuery(q) {
			bad("query %s: %w", q.ID, e)
		}
	}
	// links last: they need every target query validated (bind names known)
	for _, q := range p.Queries {
		if q.Link != nil {
			if err := p.validateLink(q); err != nil {
				bad("query %s: link: %w", q.ID, err)
			}
		}
	}
	return errs
}

func (p *Project) validateQuery(q *Query) []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if !idRE.MatchString(q.ID) {
		bad("id: use lower case letters, digits, - and _")
	}
	if q.Title == "" {
		q.Title = q.ID
	}
	if q.Datasource != "" {
		if _, ok := p.Datasources[q.Datasource]; !ok {
			bad("datasource %q is not defined", q.Datasource)
		}
	}

	// SQL: exactly one read statement; a trailing ; is dropped because the
	// Oracle driver rejects it.
	sql := strings.TrimSpace(q.SQL)
	stmts := sqlsafe.Split(sql, sqlsafe.Oracle)
	switch len(stmts) {
	case 0:
		bad("sql is empty")
	case 1:
		st := sqlsafe.Classify(stmts[0], sqlsafe.Oracle)
		if st.Kind != sqlsafe.Read {
			bad("sql must be a single SELECT or WITH statement: %s", st.Reason)
		}
		q.SQL = stmts[0]
	default:
		bad("sql holds %d statements, only one is allowed", len(stmts))
	}

	// parameters
	names := map[string]bool{}
	for i := range q.Params {
		par := &q.Params[i]
		if !idRE.MatchString(par.Name) {
			bad("param %s: use lower case letters, digits, - and _", par.Name)
		}
		if strings.Contains(par.Name, "-") {
			bad("param %s: - is not allowed in a bind variable name", par.Name)
		}
		up := strings.ToUpper(par.Name)
		if names[up] {
			bad("param %s: defined twice (names ignore case)", par.Name)
		}
		names[up] = true
		for _, e := range par.validate() {
			bad("param %s: %w", par.Name, e)
		}
	}
	if len(errs) == 0 && len(stmts) == 1 {
		binds := sqlsafe.Binds(q.SQL, sqlsafe.Oracle)
		for _, b := range binds {
			if !names[b] {
				bad("sql uses :%s, which is not a param", strings.ToLower(b))
			}
		}
		for _, par := range q.Params {
			if !slices.Contains(binds, strings.ToUpper(par.Name)) {
				bad("param %s is not used in sql", par.Name)
			}
		}
	}

	if err := q.validateChart(); err != nil {
		bad("%w", err)
	}
	return errs
}

func (p *Project) validateLink(q *Query) error {
	l := q.Link
	if l.Column == "" {
		return errors.New("column is required")
	}
	l.Column = strings.ToUpper(l.Column)
	target := p.Query(l.Query)
	if target == nil {
		return fmt.Errorf("query %q does not exist in project %s", l.Query, p.Name)
	}
	if l.Param == "" {
		l.Param = target.onlyParam()
		if l.Param == "" {
			return fmt.Errorf("param is required: query %s has no single required param", target.ID)
		}
	}
	if target.Param(l.Param) == nil {
		return fmt.Errorf("query %s has no param %q", target.ID, l.Param)
	}
	return nil
}

// onlyParam is the param a link fills when it names none: the only param,
// or else the only required one; "" when that is ambiguous.
func (q *Query) onlyParam() string {
	if len(q.Params) == 1 {
		return q.Params[0].Name
	}
	var req []string
	for _, p := range q.Params {
		if p.Required {
			req = append(req, p.Name)
		}
	}
	if len(req) == 1 {
		return req[0]
	}
	return ""
}
