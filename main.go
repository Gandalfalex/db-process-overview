// Command runbook serves saved, parameterized Oracle queries per project.
//
//	runbook serve [-addr :8080] [-dir projects]   run the HTTP server
//	runbook check [-dir projects]                 validate the project files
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
	"syscall"
	"time"

	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/server"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "check":
		err = check(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: runbook serve [-addr :8080] [-dir projects] | runbook check [-dir projects]")
	os.Exit(2)
}

func check(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	dir := fs.String("dir", "projects", "directory with the project files")
	fs.Parse(args)
	set, err := project.LoadDir(*dir)
	if err != nil {
		return err
	}
	for _, p := range set.Projects {
		fmt.Printf("%s: %d queries, datasources %v\n", p.Name, len(p.Queries), p.DatasourceNames())
	}
	return nil
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	dir := fs.String("dir", "projects", "directory with the project files")
	fs.Parse(args)

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	store, err := project.NewStore(*dir, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go store.Watch(ctx, 2*time.Second)

	ora := exec.NewOracle()
	defer ora.Close()
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(store.Get, ora, log),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", *addr, "projects", len(store.Get().Projects))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
