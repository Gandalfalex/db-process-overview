// Package project reads the project files: one YAML file per project with
// its data sources and its saved queries.
package project

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Project is one projects/<name>.yaml file.
type Project struct {
	Name              string                 `yaml:"project"`
	Title             string                 `yaml:"title"`
	Datasources       map[string]*Datasource `yaml:"datasources"`
	DefaultDatasource string                 `yaml:"default_datasource"`
	// Dashboard lists the queries shown on the main page, in this order.
	// Each must run without input: every required param needs a default.
	Dashboard []string `yaml:"dashboard"`
	Queries   Queries  `yaml:"queries"`
	// Pages put queries that belong together on one page, in rows.
	Pages Pages `yaml:"pages"`

	File  string   `yaml:"-"`
	Group []string `yaml:"-"` // folders between the projects directory and the file
}

// Datasource is a named Oracle connection. The DSN itself never sits in the
// file; DSNEnv names the environment variable that holds it.
type Datasource struct {
	DSNEnv  string        `yaml:"dsn_env"`
	Timeout time.Duration `yaml:"timeout"`
	MaxRows int           `yaml:"max_rows"`
	// Cache is how long a result is reused for the same query and params;
	// 0s turns caching off. Unset means DefaultCache.
	Cache *time.Duration `yaml:"cache"`
}

const (
	DefaultTimeout = 30 * time.Second
	// DefaultMaxRows is small on purpose: on large production tables
	// without fitting indexes, fetching everything is what makes a query
	// slow. Oracle is told to stop after this many rows.
	DefaultMaxRows = 500
	MaxMaxRows     = 100000
	DefaultCache   = 2 * time.Minute
)

// Query is one saved SELECT with its parameters and how to show the result.
type Query struct {
	ID          string `yaml:"-"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Datasource  string `yaml:"datasource"`
	Params      Params `yaml:"params"`

	MaxRows int            `yaml:"max_rows"` // overrides the data source's
	Cache   *time.Duration `yaml:"cache"`    // overrides the data source's

	Chart string     `yaml:"chart"`
	X     string     `yaml:"x"`
	XEnd  string     `yaml:"x_end"` // timeline: end time column; else the next row's x
	Y     StringList `yaml:"y"`
	Color string     `yaml:"color"` // series / colour per value of this column
	Value string     `yaml:"value"` // heatmap: the number in each cell
	Line  StringList `yaml:"line"`  // bar: columns drawn as lines over the bars
	Marks []Mark     `yaml:"marks"`
	Range *Range     `yaml:"range"`
	Link  *Link      `yaml:"link"`

	SQL string `yaml:"sql"`
}

// Link turns a result column into a link to another query of the same
// project, with the cell value as that query's parameter.
type Link struct {
	Column string `yaml:"column" json:"column"`
	Query  string `yaml:"query" json:"query"`
	Param  string `yaml:"param" json:"param"`
}

// Mark is a line at one value of an axis, or a band between two: a limit,
// an outage.
type Mark struct {
	X     StringList `yaml:"x" json:"x,omitempty"`
	Y     StringList `yaml:"y" json:"y,omitempty"`
	Label string     `yaml:"label" json:"label,omitempty"`
}

// Range names the date params that dragging over the chart's time axis
// sets, for every query on the page that has them.
type Range struct {
	From string `yaml:"from" json:"from"`
	To   string `yaml:"to" json:"to"`
}

// Param is one typed input of a query. It is always passed as a bind
// variable of the same name.
type Param struct {
	Name     string   `yaml:"-"`
	Type     string   `yaml:"type"`
	Label    string   `yaml:"label"`
	Required bool     `yaml:"required"`
	Default  *string  `yaml:"default"`
	Pattern  string   `yaml:"pattern"`
	Options  []string `yaml:"options"`
}

// Page is a named layout of queries: rows of panels side by side.
type Page struct {
	ID          string `yaml:"-"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Rows        []Row  `yaml:"rows"`
}

// Row is the panels shown side by side.
type Row []PanelRef

// PanelRef places a query on a page. In the file it is the query id, or
// {query: id, width: n} to make it n times as wide as a width-1 panel.
type PanelRef struct {
	Query string `yaml:"query" json:"query"`
	Width int    `yaml:"width" json:"width"`
}

func (r *PanelRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Query = n.Value
		return nil
	}
	type plain PanelRef
	return strictDecode(n, (*plain)(r))
}

// Columns is the number of grid columns of the row: its widths added up.
func (r Row) Columns() int {
	n := 0
	for _, p := range r {
		n += p.Width
	}
	return n
}

// MaxRowWidth caps the widths of one row added up.
const MaxRowWidth = 6

// Pages keeps the pages in file order, which is the order of the sidebar.
type Pages []*Page

func (ps *Pages) UnmarshalYAML(n *yaml.Node) error {
	return orderedMap(n, "pages", func(key string, v *yaml.Node) error {
		pg := &Page{ID: key}
		if err := strictDecode(v, pg); err != nil {
			return fmt.Errorf("page %s (line %d): %w", key, v.Line, err)
		}
		*ps = append(*ps, pg)
		return nil
	})
}

// Page finds a page by id.
func (p *Project) Page(id string) *Page {
	for _, pg := range p.Pages {
		if pg.ID == id {
			return pg
		}
	}
	return nil
}

// Queries lists the page's queries, row by row.
func (pg *Page) Queries(p *Project) []*Query {
	var out []*Query
	for _, row := range pg.Rows {
		for _, ref := range row {
			if q := p.Query(ref.Query); q != nil {
				out = append(out, q)
			}
		}
	}
	return out
}

// Query finds a query by id.
func (p *Project) Query(id string) *Query {
	for _, q := range p.Queries {
		if q.ID == id {
			return q
		}
	}
	return nil
}

// DatasourceFor picks the data source for a run of q: the requested one,
// else the query's, else the project default.
func (p *Project) DatasourceFor(q *Query, requested string) (string, *Datasource, error) {
	name := requested
	if name == "" {
		name = q.Datasource
	}
	if name == "" {
		name = p.DefaultDatasource
	}
	ds, ok := p.Datasources[name]
	if !ok {
		return "", nil, fmt.Errorf("unknown data source %q (%s)", name, strings.Join(p.DatasourceNames(), ", "))
	}
	return name, ds, nil
}

// Limits are the row cap and cache lifetime of a run of q on ds: the
// query's own settings, else the data source's.
func (q *Query) Limits(ds *Datasource) (maxRows int, cache time.Duration) {
	maxRows, cache = ds.MaxRows, DefaultCache
	if q.MaxRows > 0 {
		maxRows = q.MaxRows
	}
	if ds.Cache != nil {
		cache = *ds.Cache
	}
	if q.Cache != nil {
		cache = *q.Cache
	}
	return maxRows, cache
}

// DashboardQueries are the queries of the main page, in the listed order.
func (p *Project) DashboardQueries() []*Query {
	var out []*Query
	for _, id := range p.Dashboard {
		if q := p.Query(id); q != nil {
			out = append(out, q)
		}
	}
	return out
}

// DatasourceNames lists the data source names, sorted.
func (p *Project) DatasourceNames() []string { return sortedKeys(p.Datasources) }

// Param finds a parameter by name, ignoring case.
func (q *Query) Param(name string) *Param {
	for i := range q.Params {
		if strings.EqualFold(q.Params[i].Name, name) {
			return &q.Params[i]
		}
	}
	return nil
}

// Queries keeps the queries in file order, which is the order the UI lists
// them in.
type Queries []*Query

func (qs *Queries) UnmarshalYAML(n *yaml.Node) error {
	return orderedMap(n, "queries", func(key string, v *yaml.Node) error {
		q := &Query{ID: key}
		if err := strictDecode(v, q); err != nil {
			return fmt.Errorf("query %s (line %d): %w", key, v.Line, err)
		}
		*qs = append(*qs, q)
		return nil
	})
}

// Params keeps the parameters in file order, which is the order of the form.
type Params []Param

func (ps *Params) UnmarshalYAML(n *yaml.Node) error {
	return orderedMap(n, "params", func(key string, v *yaml.Node) error {
		p := Param{Name: key}
		if err := strictDecode(v, &p); err != nil {
			return fmt.Errorf("param %s (line %d): %w", key, v.Line, err)
		}
		*ps = append(*ps, p)
		return nil
	})
}

// StringList accepts a single string or a list of them.
type StringList []string

func (s *StringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*s = StringList{n.Value}
		return nil
	}
	var l []string
	if err := n.Decode(&l); err != nil {
		return err
	}
	*s = l
	return nil
}

// strictDecode decodes n rejecting unknown keys. Node.Decode ignores the
// decoder's KnownFields, so the node is re-encoded and decoded strictly.
func strictDecode(n *yaml.Node, out any) error {
	b, err := yaml.Marshal(n)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(out)
}

func orderedMap(n *yaml.Node, what string, each func(key string, v *yaml.Node) error) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: %s must be a mapping", n.Line, what)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i].Value
		if seen[key] {
			return fmt.Errorf("line %d: %s: %q defined twice", n.Content[i].Line, what, key)
		}
		seen[key] = true
		if err := each(key, n.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}
