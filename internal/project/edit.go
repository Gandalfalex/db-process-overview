package project

import (
	"bytes"
	"errors"
	"fmt"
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

// SetQuery returns the project file src with q added, or put in place of
// the query with the same id, and q on the dashboard or not. Only the lines
// of that query (and of the dashboard list) change: order, comments and
// layout of the rest stay. The result is checked like any project file.
func SetQuery(path string, src []byte, q *Query, dashboard bool) ([]byte, *Project, error) {
	before, err := Parse(path, src)
	if err != nil {
		return nil, nil, fmt.Errorf("the file has errors already: %w", err)
	}
	out, err := spliceQuery(src, q)
	if err != nil {
		return nil, nil, err
	}
	want := slices.Clone(before.Dashboard)
	if on := slices.Contains(want, q.ID); on != dashboard {
		if dashboard {
			want = append(want, q.ID)
		} else {
			want = slices.DeleteFunc(want, func(id string) bool { return id == q.ID })
		}
		if out, err = spliceDashboard(out, want); err != nil {
			return nil, nil, err
		}
	}
	after, err := Parse(path, out)
	if err != nil {
		return nil, nil, err
	}
	if err := onlyChanged(before, after, q, want); err != nil {
		return nil, nil, fmt.Errorf("%w; edit %s by hand", err, filepath.Base(path))
	}
	return out, after, nil
}

// onlyChanged guards against a splice that hit the wrong lines.
func onlyChanged(before, after *Project, q *Query, dashboard []string) error {
	got := after.Query(q.ID)
	if got == nil {
		return errors.New("the query did not arrive in the file")
	}
	if st := sqlsafe.Split(strings.TrimSpace(q.SQL), sqlsafe.Oracle); len(st) != 1 || st[0] != got.SQL {
		return errors.New("the SQL would change in the file")
	}
	return sameExcept(before, after, q.ID, "", dashboard)
}

// sameExcept reports an error when after differs from before in more than
// query q, page pg and the dashboard, which must then be dashboard.
func sameExcept(before, after *Project, q, pg string, dashboard []string) error {
	a, b := *before, *after
	a.Queries = slices.DeleteFunc(slices.Clone(a.Queries), func(o *Query) bool { return o.ID == q })
	b.Queries = slices.DeleteFunc(slices.Clone(b.Queries), func(o *Query) bool { return o.ID == q })
	a.Pages = slices.DeleteFunc(slices.Clone(a.Pages), func(o *Page) bool { return o.ID == pg })
	b.Pages = slices.DeleteFunc(slices.Clone(b.Pages), func(o *Page) bool { return o.ID == pg })
	if !slices.Equal(b.Dashboard, dashboard) {
		return errors.New("something else in the file would change")
	}
	a.Dashboard, b.Dashboard = nil, nil
	if len(a.Pages) == 0 && len(b.Pages) == 0 {
		a.Pages, b.Pages = nil, nil
	}
	if !reflect.DeepEqual(a, b) {
		return errors.New("something else in the file would change")
	}
	return nil
}

// SetPage returns src with pg added, or put in place of the page with its
// id; like SetQuery, only that page's lines change.
func SetPage(path string, src []byte, pg *Page) ([]byte, *Project, error) {
	return editPage(path, src, pg.ID, pg)
}

// DeletePage returns src without page id.
func DeletePage(path string, src []byte, id string) ([]byte, *Project, error) {
	return editPage(path, src, id, nil)
}

func editPage(path string, src []byte, id string, pg *Page) ([]byte, *Project, error) {
	before, err := Parse(path, src)
	if err != nil {
		return nil, nil, fmt.Errorf("the file has errors already: %w", err)
	}
	out, err := splicePage(src, id, pg)
	if err != nil {
		return nil, nil, err
	}
	after, err := Parse(path, out)
	if err != nil {
		return nil, nil, err
	}
	err = sameExcept(before, after, "", id, before.Dashboard)
	if err == nil && pg != nil && after.Page(id) == nil {
		err = errors.New("the page did not arrive in the file")
	}
	if err == nil && pg == nil && after.Page(id) != nil {
		err = errors.New("the page is still in the file")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%w; edit %s by hand", err, filepath.Base(path))
	}
	return out, after, nil
}

// SetDashboard returns src with the main page showing ids, in this order.
func SetDashboard(path string, src []byte, ids []string) ([]byte, *Project, error) {
	before, err := Parse(path, src)
	if err != nil {
		return nil, nil, fmt.Errorf("the file has errors already: %w", err)
	}
	out, err := spliceDashboard(src, ids)
	if err != nil {
		return nil, nil, err
	}
	after, err := Parse(path, out)
	if err != nil {
		return nil, nil, err
	}
	if err := sameExcept(before, after, "", "", ids); err != nil {
		return nil, nil, fmt.Errorf("%w; edit %s by hand", err, filepath.Base(path))
	}
	return out, after, nil
}

func splicePage(src []byte, id string, pg *Page) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	lines := splitLines(src)
	at := find(r, "pages")
	if at < 0 || len(r.Content[at+1].Content) == 0 {
		if pg == nil {
			return nil, fmt.Errorf("there is no page %s", id)
		}
		block, err := pageLines(pg, 2)
		if err != nil {
			return nil, err
		}
		block = append([]string{"pages:"}, append(block, "")...)
		if at >= 0 { // "pages:" with nothing under it
			start, end := region(lines, r, at, 0)
			return joinLines(slices.Replace(lines, start, end, block[:len(block)-1]...)), nil
		}
		first := len(lines)
		if i := find(r, "queries"); i >= 0 {
			first = r.Content[i].Line - 1
		}
		for first > 0 && strings.HasPrefix(lines[first-1], "#") {
			first--
		}
		return joinLines(slices.Insert(lines, first, block...)), nil
	}
	pages := r.Content[at+1]
	if pages.Kind != yaml.MappingNode || pages.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("pages are not written as a block; edit the file by hand")
	}
	next := 0
	if at+2 < len(r.Content) {
		next = r.Content[at+2].Line
	}
	i := find(pages, id)
	if pg == nil {
		if i < 0 {
			return nil, fmt.Errorf("there is no page %s", id)
		}
		start, end := region(lines, pages, i, next)
		if len(pages.Content) == 2 { // the last one: no pages left
			start, end = region(lines, r, at, 0)
		}
		for end < len(lines) && strings.TrimSpace(lines[end]) == "" && start > 0 && strings.TrimSpace(lines[start-1]) == "" {
			end++ // no double blank line where it was
		}
		return joinLines(slices.Delete(lines, start, end)), nil
	}
	block, err := pageLines(pg, pages.Content[0].Column-1)
	if err != nil {
		return nil, err
	}
	var start, end int
	if i >= 0 {
		start, end = region(lines, pages, i, next)
	} else {
		_, end = region(lines, pages, len(pages.Content)-2, next)
		start = end
	}
	return joinLines(slices.Replace(lines, start, end, block...)), nil
}

// pageLines writes pg as an entry of pages, indented by indent; each row is
// one line.
func pageLines(pg *Page, indent int) ([]string, error) {
	body := &yaml.Node{Kind: yaml.MappingNode}
	put := func(m *yaml.Node, key string, v *yaml.Node) { m.Content = append(m.Content, str(key), v) }
	put(body, "title", str(pg.Title))
	if pg.Description != "" {
		put(body, "description", str(pg.Description))
	}
	rows := &yaml.Node{Kind: yaml.SequenceNode}
	for _, row := range pg.Rows {
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, ref := range row {
			if ref.Width <= 1 {
				n.Content = append(n.Content, str(ref.Query))
				continue
			}
			m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
			put(m, "query", str(ref.Query))
			put(m, "width", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(ref.Width)})
			n.Content = append(n.Content, m)
		}
		rows.Content = append(rows.Content, n)
	}
	put(body, "rows", rows)
	entry := &yaml.Node{Kind: yaml.MappingNode}
	put(entry, pg.ID, body)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(entry); err != nil {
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

func spliceQuery(src []byte, q *Query) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	at := find(r, "queries")
	if at < 0 || r.Content[at+1].Kind != yaml.MappingNode || r.Content[at+1].Style&yaml.FlowStyle != 0 || len(r.Content[at+1].Content) == 0 {
		return nil, errors.New("queries are not written as a block; edit the file by hand")
	}
	queries, next := r.Content[at+1], 0
	if at+2 < len(r.Content) {
		next = r.Content[at+2].Line
	}
	lines := splitLines(src)
	block, err := queryLines(q, queries.Content[0].Column-1)
	if err != nil {
		return nil, err
	}
	var start, end int
	if i := find(queries, q.ID); i >= 0 {
		start, end = region(lines, queries, i, next)
	} else {
		_, end = region(lines, queries, len(queries.Content)-2, next)
		start = end
		block = append([]string{""}, block...)
	}
	return joinLines(slices.Replace(lines, start, end, block...)), nil
}

func spliceDashboard(src []byte, ids []string) ([]byte, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	lines := splitLines(src)
	line := []string{"dashboard: [" + strings.Join(ids, ", ") + "]"}
	if i := find(r, "dashboard"); i >= 0 {
		start, end := region(lines, r, i, 0)
		if len(ids) == 0 {
			line = nil
		}
		return joinLines(slices.Replace(lines, start, end, line...)), nil
	}
	// before the first of the long parts, and before its comments
	first := len(lines)
	for _, k := range []string{"queries", "pages"} {
		if i := find(r, k); i >= 0 {
			first = min(first, r.Content[i].Line-1)
		}
	}
	for first > 0 && strings.HasPrefix(lines[first-1], "#") {
		first--
	}
	return joinLines(slices.Insert(lines, first, line[0], "")), nil
}

func str(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

// queryLines writes q as an entry of queries, indented by indent.
func queryLines(q *Query, indent int) ([]string, error) {
	body := &yaml.Node{Kind: yaml.MappingNode}
	put := func(m *yaml.Node, key string, v *yaml.Node) { m.Content = append(m.Content, str(key), v) }
	text := func(m *yaml.Node, key, v string) {
		if v != "" {
			put(m, key, str(v))
		}
	}
	list := func(vals []string) *yaml.Node {
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, v := range vals {
			n.Content = append(n.Content, str(v))
		}
		return n
	}
	text(body, "title", q.Title)
	text(body, "description", q.Description)
	text(body, "datasource", q.Datasource)
	if len(q.Params) > 0 {
		params := &yaml.Node{Kind: yaml.MappingNode}
		for _, p := range q.Params {
			n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
			text(n, "type", p.Type)
			text(n, "label", p.Label)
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
			text(n, "pattern", p.Pattern)
			if len(p.Options) > 0 {
				put(n, "options", list(p.Options))
			}
			put(params, p.Name, n)
		}
		put(body, "params", params)
	}
	if q.MaxRows != 0 {
		put(body, "max_rows", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(q.MaxRows)})
	}
	if q.Cache != nil {
		text(body, "cache", ShortDuration(*q.Cache))
	}
	text(body, "chart", q.Chart)
	text(body, "x", q.X)
	text(body, "x_end", q.XEnd)
	if len(q.Y) == 1 {
		text(body, "y", q.Y[0])
	} else if len(q.Y) > 1 {
		put(body, "y", list(q.Y))
	}
	text(body, "color", q.Color)
	text(body, "value", q.Value)
	if len(q.Line) == 1 {
		text(body, "line", q.Line[0])
	} else if len(q.Line) > 1 {
		put(body, "line", list(q.Line))
	}
	if len(q.Marks) > 0 {
		marks := &yaml.Node{Kind: yaml.SequenceNode}
		for _, m := range q.Marks {
			n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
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
				if len(axis.at) == 1 {
					put(n, axis.key, at.Content[0])
				} else if len(axis.at) > 1 {
					put(n, axis.key, at)
				}
			}
			text(n, "label", m.Label)
			marks.Content = append(marks.Content, n)
		}
		put(body, "marks", marks)
	}
	if q.Range != nil {
		n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		text(n, "from", q.Range.From)
		text(n, "to", q.Range.To)
		put(body, "range", n)
	}
	if q.Link != nil {
		n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		text(n, "column", q.Link.Column)
		text(n, "query", q.Link.Query)
		text(n, "param", q.Link.Param)
		put(body, "link", n)
	}
	sql := str(strings.TrimSpace(q.SQL) + "\n")
	sql.Style = yaml.LiteralStyle
	put(body, "sql", sql)

	entry := &yaml.Node{Kind: yaml.MappingNode}
	put(entry, q.ID, body)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(entry); err != nil {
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

// QueryHasComments reports whether the lines of query id hold YAML
// comments, which SetQuery drops.
func QueryHasComments(src []byte, id string) bool {
	r, err := root(src)
	if err != nil {
		return false
	}
	i := find(r, "queries")
	if i < 0 {
		return false
	}
	qs := r.Content[i+1]
	if i = find(qs, id); i < 0 {
		return false
	}
	var any func(n *yaml.Node) bool
	any = func(n *yaml.Node) bool {
		return n.HeadComment+n.LineComment+n.FootComment != "" || slices.ContainsFunc(n.Content, any)
	}
	return qs.Content[i].LineComment != "" || any(qs.Content[i+1])
}

// DatasourceText is a data source as written in the file: settings left
// out stay empty, so saving does not write the defaults into it.
type DatasourceText struct {
	Name    string `json:"name"`
	DSNEnv  string `json:"dsn_env"`
	Timeout string `json:"timeout"`
	MaxRows string `json:"max_rows"`
	Cache   string `json:"cache"`
}

// Datasources reads the data sources of src as written, sorted by name.
func Datasources(src []byte) ([]DatasourceText, error) {
	r, err := root(src)
	if err != nil {
		return nil, err
	}
	i := find(r, "datasources")
	if i < 0 {
		return nil, nil
	}
	m := r.Content[i+1]
	var out []DatasourceText
	for j := 0; j+1 < len(m.Content); j += 2 {
		d := DatasourceText{Name: m.Content[j].Value}
		v := m.Content[j+1]
		for k := 0; k+1 < len(v.Content); k += 2 {
			val := v.Content[k+1].Value
			switch v.Content[k].Value {
			case "dsn_env":
				d.DSNEnv = val
			case "timeout":
				d.Timeout = val
			case "max_rows":
				d.MaxRows = val
			case "cache":
				d.Cache = val
			}
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b DatasourceText) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// SetDatasources returns src with these data sources and default; the rest
// of the file stays.
func SetDatasources(path string, src []byte, list []DatasourceText, def string) ([]byte, *Project, error) {
	before, err := Parse(path, src)
	if err != nil {
		return nil, nil, fmt.Errorf("the file has errors already: %w", err)
	}
	r, err := root(src)
	if err != nil {
		return nil, nil, err
	}
	block := []string{"datasources:"}
	for _, d := range list {
		m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		add := func(k, v string, tag string) {
			if v != "" {
				n := str(v)
				if tag != "" {
					n.Tag = tag
				}
				m.Content = append(m.Content, str(k), n)
			}
		}
		add("dsn_env", d.DSNEnv, "")
		add("timeout", d.Timeout, "")
		if d.MaxRows != "" {
			if _, err := strconv.Atoi(d.MaxRows); err != nil {
				return nil, nil, fmt.Errorf("datasource %s: row limit %q is not a whole number", d.Name, d.MaxRows)
			}
		}
		add("max_rows", d.MaxRows, "!!int")
		add("cache", d.Cache, "")
		entry := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{str(d.Name), m}}
		b, err := yaml.Marshal(entry)
		if err != nil {
			return nil, nil, err
		}
		block = append(block, "  "+strings.TrimRight(string(b), "\n"))
	}
	lines := splitLines(src)
	defLine := "default_datasource: " + def
	// default first: it may sit below datasources and move with it
	if i := find(r, "default_datasource"); i >= 0 {
		start, end := region(lines, r, i, 0)
		lines = slices.Replace(lines, start, end, defLine)
	}
	out := joinLines(lines)
	if r, err = root(out); err != nil {
		return nil, nil, err
	}
	lines = splitLines(out)
	if i := find(r, "datasources"); i >= 0 {
		start, end := region(lines, r, i, 0)
		if find(r, "default_datasource") < 0 {
			block = append(block, defLine)
		}
		lines = slices.Replace(lines, start, end, block...)
	} else {
		return nil, nil, errors.New("the file has no datasources")
	}
	out = joinLines(lines)
	after, err := Parse(path, out)
	if err != nil {
		return nil, nil, err
	}
	a := *before
	a.Datasources, a.DefaultDatasource = after.Datasources, after.DefaultDatasource
	if err := sameExcept(&a, after, "", "", before.Dashboard); err != nil {
		return nil, nil, fmt.Errorf("%w; edit %s by hand", err, filepath.Base(path))
	}
	for _, d := range list {
		if ds := after.Datasources[d.Name]; ds == nil || ds.DSNEnv != d.DSNEnv {
			return nil, nil, fmt.Errorf("datasource %s did not arrive in the file; edit %s by hand", d.Name, filepath.Base(path))
		}
	}
	return out, after, nil
}
