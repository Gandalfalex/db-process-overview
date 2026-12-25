package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"

	"runbook/internal/project"
)

// A run the frontend starts is answered at once when it is quick (cached
// results mostly), else with a token: the frontend then asks for the result
// with short requests. Browsers open only about six connections to a
// server, over all tabs; requests held for minutes would block every other
// page.

// pendingRun is a run that took longer than runWait.
type pendingRun struct {
	done    chan struct{} // closed when res or err is set
	cancel  context.CancelFunc
	res     *runResponse
	err     *runError
	expires time.Time
}

const (
	// pendingTTL is how long a finished run waits to be fetched.
	pendingTTL = 15 * time.Minute
	// resultWait is how long one request for a result is held; the
	// frontend pauses before it asks again.
	resultWait = 200 * time.Millisecond
)

type tokenResponse struct {
	Run string `json:"run"`
}

// start runs fn and answers with its result, or with 202 and a token when
// it is not done within runWait. The run outlives the request, so a result
// nobody waits for any more still lands in the cache and nothing runs
// twice; the data source's timeout applies, and it can be cancelled.
func (s *Server) start(w http.ResponseWriter, r *http.Request, fn func(context.Context) (*runResponse, *runError)) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	p := &pendingRun{done: make(chan struct{}), cancel: cancel}
	go func() {
		defer cancel()
		p.res, p.err = fn(ctx)
		close(p.done)
	}()
	select {
	case <-p.done:
		writeRun(w, p.res, p.err)
	case <-time.After(s.runWait):
		writeJSON(w, http.StatusAccepted, tokenResponse{Run: s.addPending(p)})
	case <-r.Context().Done():
	}
}

func (s *Server) addPending(p *pendingRun) string {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	now := time.Now()
	p.expires = now.Add(pendingTTL)
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	for k, v := range s.pending {
		if now.After(v.expires) {
			delete(s.pending, k)
		}
	}
	s.pending[token] = p
	return token
}

func (s *Server) findPending(token string) *pendingRun {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	return s.pending[token]
}

// runResult is GET /api/runs/{token}: the result of a run, or 202 while it
// still runs. A result can be fetched once.
func (s *Server) runResult(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	w.Header().Set("Cache-Control", "no-store")
	p := s.findPending(token)
	if p == nil {
		writeError(w, http.StatusNotFound, "this result is no longer available; run the query again")
		return
	}
	select {
	case <-p.done:
	case <-time.After(resultWait):
		writeJSON(w, http.StatusAccepted, tokenResponse{Run: token})
		return
	case <-r.Context().Done():
		return
	}
	s.pendMu.Lock()
	delete(s.pending, token)
	s.pendMu.Unlock()
	writeRun(w, p.res, p.err)
}

// cancelRun is POST /api/runs/{token}/cancel: stop a run that is still
// going. Its result is then "Cancelled".
func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	p := s.findPending(r.PathValue("token"))
	if p == nil {
		writeError(w, http.StatusNotFound, "this run is over")
		return
	}
	p.cancel()
	w.WriteHeader(http.StatusNoContent)
}

// --- drafts

type draftRequest struct {
	SQL        string            `json:"sql"`
	Params     map[string]string `json:"params"`
	Datasource string            `json:"datasource"`
}

// draftRun is POST /api/projects/{p}/queries/{q}/draft: run an edited
// statement once. Only with -edit, only from this site's own pages, only by
// POST (so no link or link preview can run edited SQL), under the same
// rules and guards as the saved queries. Nothing is saved; every run is
// logged with its SQL.
func (s *Server) draftRun(w http.ResponseWriter, r *http.Request) {
	p, q, ok := s.lookup(w, r)
	if !ok {
		return
	}
	var req draftRequest
	if !readJSON(w, r, &req) {
		return
	}
	dq, err := p.DraftQuery(q, strings.ReplaceAll(req.SQL, "\r\n", "\n"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error(), Refused: true})
		return
	}
	s.log.Warn("draft run", "project", p.Name, "query", q.ID, "datasource", pickDatasource(p, q, req.Datasource),
		"user", requestUser(r), "sql", dq.SQL)
	s.start(w, r, func(ctx context.Context) (*runResponse, *runError) {
		res, rerr := s.execute(ctx, p, dq, ownValues(dq, req.Params), runOpts{Datasource: req.Datasource, NoCache: true})
		if res != nil {
			res.URL = "" // the address would run the saved query
			res.SQL, res.DraftYAML = sqlParts(dq.SQL), draftYAML(dq.SQL)
		}
		return res, rerr
	})
}

func draftYAML(sql string) string {
	var b strings.Builder
	b.WriteString("sql: |\n")
	for _, line := range strings.Split(sql, "\n") {
		b.WriteString("  " + strings.TrimRight(line, " \t") + "\n")
	}
	return b.String()
}

// ownValues picks the values of q's params, by name in any case; empty
// ones count as not given.
func ownValues(q *project.Query, raw map[string]string) map[string]string {
	out := map[string]string{}
	for _, par := range q.Params {
		for k, v := range raw {
			if strings.EqualFold(k, par.Name) && v != "" {
				out[par.Name] = v
			}
		}
	}
	return out
}

func pickDatasource(p *project.Project, q *project.Query, requested string) string {
	switch {
	case requested != "":
		return requested
	case q.Datasource != "":
		return q.Datasource
	}
	return p.DefaultDatasource
}

// sameOrigin accepts requests the browser marks as coming from this site.
// Requests with neither Sec-Fetch-Site nor Origin are refused.
func sameOrigin(r *http.Request) bool {
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		return sfs == "same-origin"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	return false
}

// requestUser is who ran a draft: the user oauth2-proxy passes on, else the
// client address.
func requestUser(r *http.Request) string {
	for _, h := range []string{"X-Forwarded-Email", "X-Forwarded-User", "X-Auth-Request-Email"} {
		if v := r.Header.Get(h); v != "" {
			return v
		}
	}
	return r.RemoteAddr
}
