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
	Queries           Queries                `yaml:"queries"`

	File string `yaml:"-"`
}

// Datasource is a named Oracle connection. The DSN itself never sits in the
// file; DSNEnv names the environment variable that holds it.
type Datasource struct {
	DSNEnv  string        `yaml:"dsn_env"`
	Timeout time.Duration `yaml:"timeout"`
	MaxRows int           `yaml:"max_rows"`
}

const (
	DefaultTimeout = 30 * time.Second
	DefaultMaxRows = 5000
	MaxMaxRows     = 100000
)

// Query is one saved SELECT with its parameters and how to show the result.
type Query struct {
	ID          string `yaml:"-"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Datasource  string `yaml:"datasource"`
	Params      Params `yaml:"params"`

	Chart string     `yaml:"chart"`
	X     string     `yaml:"x"`
	Y     StringList `yaml:"y"`
	Color string     `yaml:"color"`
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
