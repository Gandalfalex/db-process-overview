// Command runbook serves saved, parameterized Oracle queries per project.
//
//	runbook app [-folder dir] [-edit=false]                           open the desktop app (macOS)
//	runbook serve [-addr 127.0.0.1:8080] [-dir projects] [-env .env] [-edit]   run the HTTP server
//	runbook check [-dir projects] [-env .env]                         validate the project files
//
// Connection strings come from the environment or from the -env file
// (KEY=VALUE lines); the environment wins.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"runbook/internal/dotenv"
	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/server"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 && inBundle() {
		args = []string{"app"}
	}
	if len(args) == 0 {
		usage()
	}
	var err error
	switch args[0] {
	case "app":
		err = desktopApp(args[1:])
	case "serve":
		err = serve(args[1:])
	case "check":
		err = check(args[1:])
	case "run":
		err = run(args[1:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: runbook app [-folder dir] | runbook serve [-addr 127.0.0.1:8080] [-dir projects] [-env .env] [-edit] | runbook check [-dir projects] [-env .env] | runbook run [-dir projects] [-env .env] [-ds name] [-rows 10] [-json] project/query [param=value ...]")
	os.Exit(2)
}

// envFlag adds -env to fs; load reads the file, which must exist only when
// -env was given explicitly.
func envFlag(fs *flag.FlagSet) func(log *slog.Logger) (*dotenv.Env, error) {
	path := fs.String("env", ".env", "file with KEY=VALUE lines (DSNs); the environment wins over it")
	return func(log *slog.Logger) (*dotenv.Env, error) {
		explicit := false
		fs.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "env" })
		return dotenv.Load(*path, explicit, log)
	}
}

func check(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	dir := fs.String("dir", "projects", "directory with the project files (subfolders group them)")
	loadEnv := envFlag(fs)
	fs.Parse(args)
	set, err := project.LoadDir(*dir)
	if err != nil {
		return err
	}
	env, err := loadEnv(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err != nil {
		return err
	}
	for _, p := range set.Projects {
		name := p.Name
		if len(p.Group) > 0 {
			name = strings.Join(p.Group, "/") + "/" + p.Name
		}
		fmt.Printf("%s: %d queries, %d on the dashboard, %d pages\n", name, len(p.Queries), len(p.Dashboard), len(p.Pages))
		for _, ds := range p.DatasourceNames() {
			state := "set"
			if env.Get(p.Datasources[ds].DSNEnv) == "" {
				state = "NOT SET"
			}
			fmt.Printf("  datasource %s: %s %s\n", ds, p.Datasources[ds].DSNEnv, state)
		}
	}
	return nil
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "listen address; there is no login, so think before opening it to the network")
	dir := fs.String("dir", "projects", "directory with the project files (subfolders group them)")
	edit := fs.Bool("edit", false, "allow running edited SQL as drafts (never saved, logged)")
	cacheRows := fs.Int("cache-rows", 200000, "result rows kept in the cache, in all")
	loadEnv := envFlag(fs)
	fs.Parse(args)

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	env, err := loadEnv(log)
	if err != nil {
		return err
	}
	store, err := project.NewStore(*dir, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go store.Watch(ctx, 2*time.Second)
	go env.Watch(ctx, 2*time.Second)

	ora := exec.NewOracle()
	defer ora.Close()
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(store.Get, exec.NewCache(ora, *cacheRows), log, server.WithEdit(*edit), server.WithEnv(env.Get), server.WithDocs(docs())),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", *addr, "projects", len(store.Get().Projects), "edit", *edit)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
