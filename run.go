package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/server"
)

// run is `runbook run project/query [name=value ...]`: one query, run the
// way the pages run it (same parameter checks, row cap and chart fitting),
// printed for a person or an agent checking a chart: the columns, the chart
// as it will be drawn, warnings, advice and the first rows. It fails when
// the query fails or its chart falls back to a table; advice alone does not.
func run(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dir := fs.String("dir", "projects", "directory with the project files (subfolders group them)")
	ds := fs.String("ds", "", "data source (default: the project's default)")
	show := fs.Int("rows", 10, "rows to print")
	asJSON := fs.Bool("json", false, "print the API result with an \"advice\" list instead")
	loadEnv := envFlag(fs)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: runbook run [flags] project/query [param=value ...]")
		fs.PrintDefaults()
	}
	fs.Parse(args)
	if fs.NArg() < 1 || !strings.Contains(fs.Arg(0), "/") {
		fs.Usage()
		os.Exit(2)
	}
	p, q, _ := strings.Cut(fs.Arg(0), "/")
	params := map[string]string{}
	for _, kv := range fs.Args()[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return fmt.Errorf("parameter %q: want name=value", kv)
		}
		params[k] = v
	}

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	set, err := project.LoadDir(*dir)
	if err != nil {
		return err
	}
	env, err := loadEnv(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return err
	}
	ora := exec.NewOracle()
	defer ora.Close()
	h := server.New(func() *project.Set { return set }, ora, quiet, server.WithEnv(env.Get))

	body, _ := json.Marshal(map[string]any{"params": params, "datasource": *ds})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/projects/"+url.PathEscape(p)+"/queries/"+url.PathEscape(q)+"/run", bytes.NewReader(body)))
	var res struct {
		Datasource string          `json:"datasource"`
		Columns    []exec.Column   `json:"columns"`
		Rows       [][]any         `json:"rows"`
		Truncated  bool            `json:"truncated"`
		DurationMS int64           `json:"duration_ms"`
		Chart      project.Chart   `json:"chart"`
		Warnings   []string        `json:"warnings"`
		Error      string          `json:"error"`
		Fields     json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		return fmt.Errorf("%d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if rec.Code != 200 {
		if len(res.Fields) > 0 {
			return fmt.Errorf("%s %s", res.Error, res.Fields)
		}
		return errors.New(res.Error)
	}
	names := make([]string, len(res.Columns))
	for i, c := range res.Columns {
		names[i] = c.Name
	}
	var advice []string
	if res.Chart.Type != project.ChartTable {
		advice = project.Advice(res.Chart, names, res.Rows)
	}
	if res.Truncated {
		advice = append(advice, fmt.Sprintf("cut off at %d rows: the chart shows only these; aggregate in SQL or raise max_rows", len(res.Rows)))
	}

	if *asJSON {
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		out["advice"] = advice
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(out)
	} else {
		fmt.Printf("%s/%s on %s: %d rows in %d ms\n", p, q, res.Datasource, len(res.Rows), res.DurationMS)
		var cols []string
		for _, c := range res.Columns {
			cols = append(cols, c.Name+" "+c.Type)
		}
		fmt.Printf("columns: %s\n", strings.Join(cols, ", "))
		fmt.Printf("chart:   %s\n", describe(res.Chart))
		for _, w := range res.Warnings {
			fmt.Printf("warning: %s\n", w)
		}
		for _, a := range advice {
			fmt.Printf("advice:  %s\n", a)
		}
		if len(res.Rows) > 0 && *show > 0 {
			fmt.Println()
			tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, strings.Join(names, "\t"))
			for i, row := range res.Rows {
				if i == *show {
					fmt.Fprintf(tw, "… %d more\n", len(res.Rows)-i)
					break
				}
				cells := make([]string, len(row))
				for j, v := range row {
					cells[j] = "NULL"
					if v != nil {
						cells[j] = fmt.Sprint(v)
						if len(cells[j]) > 40 {
							cells[j] = cells[j][:39] + "…"
						}
					}
				}
				fmt.Fprintln(tw, strings.Join(cells, "\t"))
			}
			tw.Flush()
		}
	}
	if len(res.Warnings) > 0 {
		return errors.New("the chart falls back to a table")
	}
	return nil
}

// describe is the chart with the columns it uses, as resolved.
func describe(c project.Chart) string {
	parts := []string{c.Type}
	add := func(k, v string) {
		if v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	add("x", c.X)
	add("x_end", c.XEnd)
	add("y", strings.Join(c.Y, ","))
	add("color", c.Color)
	add("value", c.Value)
	add("line", strings.Join(c.Line, ","))
	if len(c.Marks) > 0 {
		add("marks", strconv.Itoa(len(c.Marks)))
	}
	return strings.Join(parts, " ")
}
