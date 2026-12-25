package project

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"runbook/internal/sqlsafe"
)

// The Set functions return the project file src with one thing in it changed.
// Only the lines of that thing change: order, comments and layout of the
// rest stay. The result is checked like any project file.

// edit parses src, lets splice change it, and has check compare the project
// before and after: a guard against a splice that hit the wrong lines.
func edit(path string, src []byte, splice func(before *Project) ([]byte, error), check func(before, after *Project) error) ([]byte, error) {
	before, err := Parse(path, src)
	if err != nil {
		return nil, fmt.Errorf("the file has errors already: %w", err)
	}
	out, err := splice(before)
	if err != nil {
		return nil, err
	}
	after, err := Parse(path, out)
	if err != nil {
		return nil, err
	}
	if err := check(before, after); err != nil {
		return nil, fmt.Errorf("%w; edit %s by hand", err, filepath.Base(path))
	}
	return out, nil
}

// SetQuery adds q, or puts it in place of the query with its id, and takes
// it on the dashboard or off it.
func SetQuery(path string, src []byte, q *Query, dashboard bool) ([]byte, error) {
	var want []string // the dashboard
	return edit(path, src, func(before *Project) ([]byte, error) {
		out, err := putEntry(src, "queries", q.ID, queryNode(q), true)
		if err != nil {
			return nil, err
		}
		want = slices.Clone(before.Dashboard)
		if slices.Contains(want, q.ID) == dashboard {
			return out, nil
		}
		if dashboard {
			want = append(want, q.ID)
		} else {
			want = slices.DeleteFunc(want, func(id string) bool { return id == q.ID })
		}
		return spliceDashboard(out, want)
	}, func(before, after *Project) error {
		got := after.Query(q.ID)
		if got == nil {
			return errors.New("the query did not arrive in the file")
		}
		if st := sqlsafe.Split(strings.TrimSpace(q.SQL), sqlsafe.Oracle); len(st) != 1 || st[0] != got.SQL {
			return errors.New("the SQL would change in the file")
		}
		return sameExcept(before, after, q.ID, "", want)
	})
}

// SetPage adds pg, or puts it in place of the page with its id.
func SetPage(path string, src []byte, pg *Page) ([]byte, error) {
	return edit(path, src, func(*Project) ([]byte, error) { return splicePage(src, pg) },
		func(before, after *Project) error {
			if after.Page(pg.ID) == nil {
				return errors.New("the page did not arrive in the file")
			}
			return sameExcept(before, after, "", pg.ID, before.Dashboard)
		})
}

// DeletePage removes page id.
func DeletePage(path string, src []byte, id string) ([]byte, error) {
	return edit(path, src, func(*Project) ([]byte, error) { return cutPage(src, id) },
		func(before, after *Project) error {
			if after.Page(id) != nil {
				return errors.New("the page is still in the file")
			}
			return sameExcept(before, after, "", id, before.Dashboard)
		})
}

// SetDashboard makes the main page show ids, in this order.
func SetDashboard(path string, src []byte, ids []string) ([]byte, error) {
	return edit(path, src, func(*Project) ([]byte, error) { return spliceDashboard(src, ids) },
		func(before, after *Project) error { return sameExcept(before, after, "", "", ids) })
}

// sameExcept reports an error when after differs from before in more than
// query q, page pg and the dashboard, which must then be dashboard.
func sameExcept(before, after *Project, q, pg string, dashboard []string) error {
	a, b := *before, *after
	a.Queries = slices.DeleteFunc(slices.Clone(a.Queries), func(o *Query) bool { return o.ID == q })
	b.Queries = slices.DeleteFunc(slices.Clone(b.Queries), func(o *Query) bool { return o.ID == q })
	a.Pages = slices.DeleteFunc(slices.Clone(a.Pages), func(o *Page) bool { return o.ID == pg })
	b.Pages = slices.DeleteFunc(slices.Clone(b.Pages), func(o *Page) bool { return o.ID == pg })
	same := slices.Equal(b.Dashboard, dashboard)
	a.Dashboard, b.Dashboard = nil, nil
	if len(a.Pages) == 0 && len(b.Pages) == 0 {
		a.Pages, b.Pages = nil, nil
	}
	if !same || !reflect.DeepEqual(a, b) {
		return errors.New("something else in the file would change")
	}
	return nil
}

func root(src []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the file is not a mapping")
	}
	return doc.Content[0], nil
}

// find returns the index of key in m.Content, or -1.
func find(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// region is the lines [start, end) of entry i of the block mapping m; next
// is the line (from 1) of what follows m, 0 at the end of the file. Blank
// lines and comments before the next entry belong to that.
func region(lines []string, m *yaml.Node, i, next int) (start, end int) {
	key := m.Content[i]
	if i+2 < len(m.Content) {
		next = m.Content[i+2].Line
	}
	start, end = key.Line-1, len(lines)
	if next > 0 {
		end = next - 1
	}
	for end > start+1 {
		l := lines[end-1]
		t := strings.TrimSpace(l)
		indent := len(l) - len(strings.TrimLeft(l, " "))
		if t != "" && !(strings.HasPrefix(t, "#") && indent < key.Column) {
			break
		}
		end--
	}
	return start, end
}

func splitLines(src []byte) []string {
	return strings.Split(strings.TrimRight(string(src), "\n"), "\n")
}

func joinLines(lines []string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// block is the block mapping of a top-level section, and the line (from 1)
// of what follows it. nil when the file has no such section, or an empty one.
func block(r *yaml.Node, section string) (m *yaml.Node, next int, err error) {
	at := find(r, section)
	if at < 0 || len(r.Content[at+1].Content) == 0 {
		return nil, 0, nil
	}
	m = r.Content[at+1]
	if m.Kind != yaml.MappingNode || m.Style&yaml.FlowStyle != 0 {
		return nil, 0, fmt.Errorf("%s are not written as a block; edit the file by hand", section)
	}
	if at+2 < len(r.Content) {
		next = r.Content[at+2].Line
	}
	return m, next, nil
}

// putEntry writes body as entry id of a section: in place of the one there,
// or after the last, set off by a blank line with gap.
func putEntry(src []byte, section, id string, body *yaml.Node, gap bool) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	m, next, err := block(r, section)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("the file has no %s", section)
	}
	lines := splitLines(src)
	entry, err := entryLines(id, body, m.Content[0].Column-1)
	if err != nil {
		return nil, err
	}
	i := find(m, id)
	if i >= 0 {
		start, end := region(lines, m, i, next)
		return joinLines(slices.Replace(lines, start, end, entry...)), nil
	}
	_, end := region(lines, m, len(m.Content)-2, next)
	if gap {
		entry = append([]string{""}, entry...)
	}
	return joinLines(slices.Insert(lines, end, entry...)), nil
}

// entryLines is "id: body" as lines indented by indent.
func entryLines(id string, body *yaml.Node, indent int) ([]string, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{str(id), body}}); err != nil {
		return nil, err
	}
	lines := splitLines(b.Bytes())
	for i, l := range lines {
		if l != "" {
			lines[i] = strings.Repeat(" ", indent) + l
		}
	}
	return lines, nil
}

// insertBefore puts new lines before the first of the sections that the file
// has, and before the comments above it.
func insertBefore(lines []string, r *yaml.Node, sections []string, new ...string) []byte {
	first := len(lines)
	for _, k := range sections {
		if i := find(r, k); i >= 0 {
			first = min(first, r.Content[i].Line-1)
		}
	}
	for first > 0 && strings.HasPrefix(lines[first-1], "#") {
		first--
	}
	return joinLines(slices.Insert(lines, first, new...))
}

func splicePage(src []byte, pg *Page) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	if m, _, err := block(r, "pages"); err != nil || m != nil {
		return putEntry(src, "pages", pg.ID, pageNode(pg), false)
	}
	entry, err := entryLines(pg.ID, pageNode(pg), 2)
	if err != nil {
		return nil, err
	}
	entry = append([]string{"pages:"}, entry...)
	if out, found, err := replaceSection(src, "pages", entry...); found || err != nil { // "pages:" with nothing under it
		return out, err
	}
	return insertBefore(splitLines(src), r, []string{"queries"}, append(entry, "")...), nil
}

func cutPage(src []byte, id string) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	pages, next, err := block(r, "pages")
	if err != nil {
		return nil, err
	}
	if pages == nil || find(pages, id) < 0 {
		return nil, fmt.Errorf("there is no page %s", id)
	}
	lines := splitLines(src)
	start, end := region(lines, pages, find(pages, id), next)
	if len(pages.Content) == 2 { // the last one: no pages left
		start, end = region(lines, r, find(r, "pages"), 0)
	}
	for end < len(lines) && strings.TrimSpace(lines[end]) == "" && start > 0 && strings.TrimSpace(lines[start-1]) == "" {
		end++ // no double blank line where it was
	}
	return joinLines(slices.Delete(lines, start, end)), nil
}

func spliceDashboard(src []byte, ids []string) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	line := []string{"dashboard: [" + strings.Join(ids, ", ") + "]"}
	if len(ids) == 0 {
		line = nil
	}
	if out, found, err := replaceSection(src, "dashboard", line...); found || err != nil || line == nil {
		return out, err
	}
	return insertBefore(splitLines(src), r, []string{"queries", "pages"}, line[0], ""), nil
}

// --- writing YAML nodes

func str(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

func num(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: s} }

func flow() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle} }

func put(m *yaml.Node, key string, v *yaml.Node) { m.Content = append(m.Content, str(key), v) }

// putText leaves out empty values.
func putText(m *yaml.Node, key, v string) {
	if v != "" {
		put(m, key, str(v))
	}
}

func list(vals []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, v := range vals {
		n.Content = append(n.Content, str(v))
	}
	return n
}

// putList writes a single value without brackets.
func putList(m *yaml.Node, key string, vals *yaml.Node) {
	switch len(vals.Content) {
	case 0:
	case 1:
		put(m, key, vals.Content[0])
	default:
		put(m, key, vals)
	}
}

// pageNode writes each row as one line.
func pageNode(pg *Page) *yaml.Node {
	body := &yaml.Node{Kind: yaml.MappingNode}
	put(body, "title", str(pg.Title))
	putText(body, "description", pg.Description)
	rows := &yaml.Node{Kind: yaml.SequenceNode}
	for _, row := range pg.Rows {
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, ref := range row {
			if ref.Width <= 1 {
				n.Content = append(n.Content, str(ref.Query))
				continue
			}
			m := flow()
			put(m, "query", str(ref.Query))
			put(m, "width", num(strconv.Itoa(ref.Width)))
			n.Content = append(n.Content, m)
		}
		rows.Content = append(rows.Content, n)
	}
	put(body, "rows", rows)
	return body
}

func queryNode(q *Query) *yaml.Node {
	body := &yaml.Node{Kind: yaml.MappingNode}
	putText(body, "title", q.Title)
	putText(body, "description", q.Description)
	putText(body, "datasource", q.Datasource)
	if len(q.Params) > 0 {
		params := &yaml.Node{Kind: yaml.MappingNode}
		for _, p := range q.Params {
			n := flow()
			putText(n, "type", p.Type)
			putText(n, "label", p.Label)
			if p.Required {
				put(n, "required", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
			}
			if p.Default != nil {
				d := str(*p.Default)
				if _, err := strconv.ParseInt(*p.Default, 10, 64); err == nil && p.Type == TypeInt {
					d.Tag = "!!int"
				}
				put(n, "default", d)
			}
			putText(n, "pattern", p.Pattern)
			if len(p.Options) > 0 {
				put(n, "options", list(p.Options))
			}
			put(params, p.Name, n)
		}
		put(body, "params", params)
	}
	if q.MaxRows != 0 {
		put(body, "max_rows", num(strconv.Itoa(q.MaxRows)))
	}
	if q.Cache != nil {
		putText(body, "cache", ShortDuration(*q.Cache))
	}
	putText(body, "chart", q.Chart)
	putText(body, "x", q.X)
	putText(body, "x_end", q.XEnd)
	putList(body, "y", list(q.Y))
	putText(body, "color", q.Color)
	putText(body, "value", q.Value)
	putList(body, "line", list(q.Line))
	if len(q.Marks) > 0 {
		marks := &yaml.Node{Kind: yaml.SequenceNode}
		for _, m := range q.Marks {
			n := flow()
			for _, axis := range []struct {
				key string
				at  []string
			}{{"x", m.X}, {"y", m.Y}} {
				at := list(axis.at)
				for _, v := range at.Content {
					if isNumber(v.Value) {
						v.Tag = "" // written without quotes
					}
				}
				putList(n, axis.key, at)
			}
			putText(n, "label", m.Label)
			marks.Content = append(marks.Content, n)
		}
		put(body, "marks", marks)
	}
	if q.Range != nil {
		n := flow()
		putText(n, "from", q.Range.From)
		putText(n, "to", q.Range.To)
		put(body, "range", n)
	}
	if q.Link != nil {
		n := flow()
		putText(n, "column", q.Link.Column)
		putText(n, "query", q.Link.Query)
		putText(n, "param", q.Link.Param)
		put(body, "link", n)
	}
	sql := str(strings.TrimSpace(q.SQL) + "\n")
	sql.Style = yaml.LiteralStyle
	put(body, "sql", sql)
	return body
}

// ShortDuration writes 5m0s as 5m.
func ShortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

// NewProjectFile is a first project file: one data source and a query that
// shows whether its connection works.
func NewProjectFile(path, name, title, datasource, dsnEnv string) ([]byte, error) {
	quoted, err := yaml.Marshal(title)
	if err != nil {
		return nil, err
	}
	b := fmt.Appendf(nil, `project: %s
title: %s
datasources:
  %s: { dsn_env: %s }
default_datasource: %s

queries:
  connection-test:
    title: Connection test
    description: Shows which database and user this project runs on.
    chart: kv
    sql: |
      SELECT SYS_CONTEXT('USERENV', 'DB_NAME') AS database_name,
             SYS_CONTEXT('USERENV', 'SERVICE_NAME') AS service_name,
             USER AS user_name,
             TO_CHAR(SYSDATE, 'YYYY-MM-DD HH24:MI:SS') AS database_time
      FROM dual
`, name, strings.TrimSpace(string(quoted)), datasource, dsnEnv, datasource)
	_, err = Parse(path, b)
	return b, err
}

// WriteFile replaces path in one step, so no reader sees half a file. With
// create, path must not exist.
func WriteFile(path string, b []byte, create bool) error {
	mode := os.FileMode(0o644)
	if create {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("%s exists already", path)
		}
	} else {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		path = real
		if fi, err := os.Stat(path); err == nil {
			mode = fi.Mode().Perm()
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".runbook-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err := errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// HasComments reports whether what is at path (a section, an entry in it)
// holds YAML comments, which saving it drops.
func HasComments(src []byte, path ...string) bool {
	n, err := root(src)
	if err != nil {
		return false
	}
	var key *yaml.Node
	for _, k := range path {
		i := find(n, k)
		if i < 0 {
			return false
		}
		key, n = n.Content[i], n.Content[i+1]
	}
	var any func(n *yaml.Node) bool
	any = func(n *yaml.Node) bool {
		return n.HeadComment+n.LineComment+n.FootComment != "" || slices.ContainsFunc(n.Content, any)
	}
	return key.LineComment != "" || any(n)
}

// DatasourceText is a data source as written in the file: settings left
// out stay empty, so saving does not write the defaults into it.
type DatasourceText struct {
	Name    string `json:"name" yaml:"-"`
	DSNEnv  string `json:"dsn_env" yaml:"dsn_env"`
	Timeout string `json:"timeout" yaml:"timeout"`
	MaxRows string `json:"max_rows" yaml:"max_rows"`
	Cache   string `json:"cache" yaml:"cache"`
}

// Datasources reads the data sources of src as written, sorted by name.
func Datasources(src []byte) ([]DatasourceText, error) {
	var file struct {
		Datasources map[string]DatasourceText `yaml:"datasources"`
	}
	if err := yaml.Unmarshal(src, &file); err != nil {
		return nil, err
	}
	var out []DatasourceText
	for _, name := range slices.Sorted(maps.Keys(file.Datasources)) {
		d := file.Datasources[name]
		d.Name = name
		out = append(out, d)
	}
	return out, nil
}

// SetDatasources makes list the data sources and def the default.
func SetDatasources(path string, src []byte, list []DatasourceText, def string) ([]byte, error) {
	return edit(path, src, func(*Project) ([]byte, error) { return spliceDatasources(src, list, def) },
		func(before, after *Project) error {
			for _, d := range list {
				if ds := after.Datasources[d.Name]; ds == nil || ds.DSNEnv != d.DSNEnv {
					return fmt.Errorf("datasource %s did not arrive in the file", d.Name)
				}
			}
			a := *before
			a.Datasources, a.DefaultDatasource = after.Datasources, after.DefaultDatasource
			return sameExcept(&a, after, "", "", before.Dashboard)
		})
}

func spliceDatasources(src []byte, list []DatasourceText, def string) ([]byte, error) {
	lines := []string{"datasources:"}
	for _, d := range list {
		if _, err := strconv.Atoi(d.MaxRows); err != nil && d.MaxRows != "" {
			return nil, fmt.Errorf("datasource %s: row limit %q is not a whole number", d.Name, d.MaxRows)
		}
		m := flow()
		putText(m, "dsn_env", d.DSNEnv)
		putText(m, "timeout", d.Timeout)
		if d.MaxRows != "" {
			put(m, "max_rows", num(d.MaxRows))
		}
		putText(m, "cache", d.Cache)
		entry, err := entryLines(d.Name, m, 2)
		if err != nil {
			return nil, err
		}
		lines = append(lines, entry...)
	}
	out, found, err := replaceSection(src, "default_datasource", "default_datasource: "+def)
	if err != nil {
		return nil, err
	}
	if !found {
		lines = append(lines, "default_datasource: "+def)
	}
	out, found, err = replaceSection(out, "datasources", lines...)
	if err == nil && !found {
		err = errors.New("the file has no datasources")
	}
	return out, err
}

// replaceSection puts lines in place of a top-level section.
func replaceSection(src []byte, section string, lines ...string) (out []byte, found bool, err error) {
	r, err := root(src)
	if err != nil {
		return nil, false, err
	}
	i := find(r, section)
	if i < 0 {
		return src, false, nil
	}
	all := splitLines(src)
	start, end := region(all, r, i, 0)
	return joinLines(slices.Replace(all, start, end, lines...)), true, nil
}
