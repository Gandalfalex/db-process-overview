package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"runbook/internal/sqlsafe"
)

// Set is every project of a directory tree, sorted by name.
type Set struct {
	Projects []*Project
	Root     *Folder // the same projects by folder
}

// Folder is one directory of the projects tree: subfolders and the
// projects whose files sit directly in it, each sorted by name.
type Folder struct {
	Name     string
	Path     string // slash-separated from the projects directory; "" at the root
	Folders  []*Folder
	Projects []*Project
}

// Has reports whether p is in f or below it.
func (f *Folder) Has(p *Project) bool {
	if p == nil {
		return false
	}
	return slices.Contains(f.Projects, p) || slices.ContainsFunc(f.Folders, func(sub *Folder) bool { return sub.Has(p) })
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

// ProjectFiles lists the *.yaml / *.yml files in dir and its subfolders.
// Folders starting with "." are skipped: .git, and the ..data and
// timestamped folders behind a Kubernetes ConfigMap volume, whose files
// are already reachable through the top-level symlinks.
func ProjectFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext == ".yaml" || ext == ".yml" {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

// ErrNoFiles is what LoadDir returns for a directory without projects.
var ErrNoFiles = errors.New("no project files (*.yaml)")

// LoadDir reads and validates every project file in dir and its
// subfolders. Folders group projects in the UI; project names stay unique
// across all of them, since they are the URLs. Any error in any file fails
// the whole load, so a broken file never half-applies.
func LoadDir(dir string) (*Set, error) {
	files, err := ProjectFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w in %s", ErrNoFiles, dir)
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
		if rel, err := filepath.Rel(dir, filepath.Dir(f)); err == nil && rel != "." {
			p.Group = strings.Split(filepath.ToSlash(rel), "/")
		}
		set.Projects = append(set.Projects, p)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	sort.Slice(set.Projects, func(i, j int) bool { return set.Projects[i].Name < set.Projects[j].Name })
	set.Root = tree(set.Projects)
	return set, nil
}

// tree sorts projects (already sorted by name) into folders.
func tree(projects []*Project) *Folder {
	root := &Folder{}
	for _, p := range projects {
		f := root
		for _, name := range p.Group {
			i := slices.IndexFunc(f.Folders, func(sub *Folder) bool { return sub.Name == name })
			if i < 0 {
				path := name
				if f.Path != "" {
					path = f.Path + "/" + name
				}
				f.Folders = append(f.Folders, &Folder{Name: name, Path: path})
				i = len(f.Folders) - 1
			}
			f = f.Folders[i]
		}
		f.Projects = append(f.Projects, p)
	}
	var sortFolders func(f *Folder)
	sortFolders = func(f *Folder) {
		sort.Slice(f.Folders, func(i, j int) bool { return f.Folders[i].Name < f.Folders[j].Name })
		for _, sub := range f.Folders {
			sortFolders(sub)
		}
	}
	sortFolders(root)
	return root
}

// LoadFile reads and validates one project file. Unknown keys are errors,
// so a typo does not silently drop a setting.
func LoadFile(path string) (*Project, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, b)
}

// Parse is LoadFile for content that is not (yet) in the file.
func Parse(path string, b []byte) (*Project, error) {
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
		if ds.Cache != nil && *ds.Cache < 0 {
			bad("datasource %s: negative cache", name)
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

	for _, q := range p.Queries {
		if q.Range != nil {
			if err := p.validateRange(q.Range); err != nil {
				bad("query %s: range: %w", q.ID, err)
			}
		}
	}

	for _, pg := range p.Pages {
		for _, e := range p.validatePage(pg) {
			bad("page %s: %w", pg.ID, e)
		}
	}

	// the main page runs these without any input
	seen := map[string]bool{}
	for _, id := range p.Dashboard {
		q := p.Query(id)
		switch {
		case q == nil:
			bad("dashboard: query %q does not exist", id)
		case seen[id]:
			bad("dashboard: query %s listed twice", id)
		default:
			for _, par := range q.Params {
				if par.Required && par.Default == nil {
					bad("dashboard: query %s needs %s, which has no default", id, par.Name)
				}
			}
		}
		seen[id] = true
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
	if q.MaxRows < 0 || q.MaxRows > MaxMaxRows {
		bad("max_rows must be between 1 and %d", MaxMaxRows)
	}
	if q.Cache != nil && *q.Cache < 0 {
		bad("negative cache")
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
	par := target.Param(l.Param)
	if par == nil {
		return fmt.Errorf("query %s has no param %q", target.ID, l.Param)
	}
	l.Param = par.Name // the target's spelling: links put it in the URL as is
	return nil
}

// validateRange checks that some query takes the range. It need not be the
// one the range is picked on: that can be an overview of the whole time.
func (p *Project) validateRange(r *Range) error {
	if r.From == "" || r.To == "" || strings.EqualFold(r.From, r.To) {
		return errors.New("from and to must name two params")
	}
	isDate := func(par *Param) bool { return par.Type == TypeDate || par.Type == TypeDatetime }
	for _, q := range p.Queries {
		from, to := q.Param(r.From), q.Param(r.To)
		if from != nil && to != nil && isDate(from) && from.Type == to.Type {
			r.From, r.To = from.Name, to.Name // their spelling: they go into the URL as is
			return nil
		}
	}
	return fmt.Errorf("no query has the params %s and %s, both date or both datetime", r.From, r.To)
}

func (p *Project) validatePage(pg *Page) []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idRE.MatchString(pg.ID) {
		bad("id: use lower case letters, digits, - and _")
	}
	if pg.Title == "" {
		pg.Title = pg.ID
	}
	if len(pg.Rows) == 0 {
		bad("no rows")
	}
	seen := map[string]bool{}
	for i, row := range pg.Rows {
		if len(row) == 0 {
			bad("row %d is empty", i+1)
		}
		for j := range row {
			ref := &row[j]
			switch {
			case p.Query(ref.Query) == nil:
				bad("row %d: query %q does not exist", i+1, ref.Query)
			case seen[ref.Query]:
				bad("row %d: query %s is on the page twice", i+1, ref.Query)
			}
			seen[ref.Query] = true
			if ref.Width == 0 {
				ref.Width = 1
			}
			if ref.Width < 1 || ref.Width > MaxRowWidth {
				bad("row %d: %s: width must be between 1 and %d", i+1, ref.Query, MaxRowWidth)
			}
		}
		if row.Columns() > MaxRowWidth {
			bad("row %d: widths add up to %d, at most %d fit side by side", i+1, row.Columns(), MaxRowWidth)
		}
	}
	return errs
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

// MaxDraftSQL caps the size of an edited statement.
const MaxDraftSQL = 20000

// DraftQuery checks an edited statement for q and returns a copy of q that
// runs it. The rules are those of the project file: one SELECT/WITH
// statement, and every bind must be one of q's params. Params the draft no
// longer uses are dropped from the copy. Nothing is saved.
func (p *Project) DraftQuery(q *Query, sql string) (*Query, error) {
	if len(sql) > MaxDraftSQL {
		return nil, fmt.Errorf("sql is longer than %d characters", MaxDraftSQL)
	}
	stmts := sqlsafe.Split(strings.TrimSpace(sql), sqlsafe.Oracle)
	switch {
	case len(stmts) == 0:
		return nil, errors.New("sql is empty")
	case len(stmts) > 1:
		return nil, fmt.Errorf("sql holds %d statements, only one is allowed", len(stmts))
	}
	if st := sqlsafe.Classify(stmts[0], sqlsafe.Oracle); st.Kind != sqlsafe.Read {
		return nil, fmt.Errorf("only a single SELECT or WITH statement can run: %s", st.Reason)
	}
	binds := sqlsafe.Binds(stmts[0], sqlsafe.Oracle)
	d := *q
	d.SQL = stmts[0]
	d.Params = nil
	for _, b := range binds {
		par := q.Param(b)
		if par == nil {
			return nil, fmt.Errorf("sql uses :%s, which is not a param of this query", strings.ToLower(b))
		}
		d.Params = append(d.Params, *par)
	}
	return &d, nil
}
