package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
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
	pname, qname, _ := strings.Cut(fs.Arg(0), "/")
	params := map[string]string{}
	for _, kv := range fs.Args()[1:] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return fmt.Errorf("parameter %q: want name=value", kv)
		}
		params[k] = v
	}

	set, err := project.LoadDir(*dir)
	if err != nil {
		return err
	}
	env, err := loadEnv(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return err
	}
	p := set.Project(pname)
	if p == nil {
		return fmt.Errorf("unknown project %q", pname)
	}
	q := p.Query(qname)
	if q == nil {
		return fmt.Errorf("project %s has no query %q", pname, qname)
	}
	ora := exec.NewOracle()
	defer ora.Close()
	srv := server.New(func() *project.Set { return set }, ora, slog.New(slog.DiscardHandler), server.WithEnv(env.Get))
	res, rerr := srv.Run(context.Background(), p, q, params, server.RunOptions{Datasource: *ds, Advice: true})
	if rerr != nil {
		return errors.New(rerr.Msg)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return err
		}
	} else {
		printRun(res, *show)
	}
	if res.Chart.Type != q.Chart {
		return errors.New("the chart falls back to a table")
	}
	return nil
}

// printRun writes res for reading: what was drawn, and the first show rows.
func printRun(res *server.RunResult, show int) {
	fmt.Printf("%s/%s on %s: %d rows in %d ms\n", res.Project, res.Query, res.Datasource, len(res.Rows), res.DurationMS)
	var names, cols []string
	for _, c := range res.Columns {
		names = append(names, c.Name)
		cols = append(cols, c.Name+" "+c.Type)
	}
	fmt.Printf("columns: %s\n", strings.Join(cols, ", "))
	fmt.Printf("chart:   %s\n", describe(res.Chart))
	for _, w := range res.Warnings {
		fmt.Printf("warning: %s\n", w)
	}
	for _, a := range res.Advice {
		fmt.Printf("advice:  %s\n", a)
	}
	if len(res.Rows) > 0 && show > 0 {
		fmt.Println()
		tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, strings.Join(names, "\t"))
		for i, row := range res.Rows {
			if i == show {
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
