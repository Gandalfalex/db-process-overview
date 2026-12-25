package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"runbook/internal/dotenv"
	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/server"
)

// workspace is a served directory of project files.
type workspace struct {
	handler http.Handler
	store   *project.Store
	close   func()
}

// openWorkspace loads the projects in dir and takes over changes to them and
// to env until closed. With build, the builders can write to dir, and it may
// be empty at first.
func openWorkspace(dir string, env *dotenv.Env, build bool, cacheRows int, log *slog.Logger, opts ...server.Option) (*workspace, error) {
	open := project.NewStore
	if build {
		open = project.NewStoreOrEmpty
	}
	store, err := open(dir, log)
	if err != nil {
		return nil, err
	}
	opts = append(opts, server.WithEnv(env.Get), server.WithDocs(docs()))
	if build {
		opts = append(opts, server.WithBuilder(server.Files{Dir: dir, Reload: store.Reload, SetEnv: env.Set, FromEnv: env.FromProcess}))
	}
	ctx, cancel := context.WithCancel(context.Background())
	go every(ctx, 2*time.Second, func() { store.Reload(); env.Reload() })
	ora := exec.NewOracle()
	return &workspace{
		handler: server.New(store.Get, exec.NewCache(ora, cacheRows), log, opts...),
		store:   store,
		close:   func() { cancel(); ora.Close() },
	}, nil
}

// every calls f at each interval until ctx ends. Polling the files keeps
// working on ConfigMap and git-sync volumes, where they are swapped through
// symlinks.
func every(ctx context.Context, interval time.Duration, f func()) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f()
		}
	}
}
