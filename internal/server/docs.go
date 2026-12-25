package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// The docs (docs/*.md in the repository) are shown under /docs, so the
// app's users have them without a checkout. Links between the pages are
// rewritten to /docs/...; links out of the docs folder become plain text.

// WithDocs serves the Markdown files of docs as HTML; README.md is the
// index.
func WithDocs(docs fs.FS) Option { return func(s *Server) { s.docs = docs } }

type docView struct {
	Title string    `json:"title"`
	HTML  string    `json:"html"`
	Pages []docLink `json:"pages"`
}

type docLink struct {
	Href  string `json:"href"`
	Title string `json:"title"`
}

var (
	md = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		// raw HTML in the Markdown stays escaped (the default)
	)
	mdLink    = regexp.MustCompile(`href="([a-z0-9-]+|README)\.md(#[^"]*)?"`)
	outLink   = regexp.MustCompile(`<a href="\.\./[^"]*">(.*?)</a>`)
	docTitle  = regexp.MustCompile(`(?m)^# (.+)$`)
	indexLink = regexp.MustCompile(`\[([^\]]+)\]\(([a-z0-9-]+)\.md\)`)
	docPageRE = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func (s *Server) docsRoutes() {
	s.mux.HandleFunc("GET /api/docs", s.docPage)
	s.mux.HandleFunc("GET /api/docs/{page}", s.docPage)
}

func (s *Server) docPage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("page")
	file := name + ".md"
	if name == "" {
		file = "README.md"
	}
	if name != "" && !docPageRE.MatchString(name) {
		writeError(w, http.StatusNotFound, "no such docs page")
		return
	}
	src, err := fs.ReadFile(s.docs, file)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such docs page")
		return
	}
	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	html := mdLink.ReplaceAllStringFunc(buf.String(), func(m string) string {
		sm := mdLink.FindStringSubmatch(m)
		href := "/docs/" + sm[1]
		if sm[1] == "README" {
			href = "/docs"
		}
		return `href="` + href + sm[2] + `"`
	})
	html = outLink.ReplaceAllString(html, "$1")
	// goldmark escapes raw HTML, so the frontend can insert this as it is
	writeJSON(w, http.StatusOK, docView{Title: title(src, "Docs"), HTML: html, Pages: s.docPages()})
}

// docPages lists the docs in the index's order, for their menu.
func (s *Server) docPages() []docLink {
	out := []docLink{{Href: "/docs", Title: "Overview"}}
	index, _ := fs.ReadFile(s.docs, "README.md")
	for _, m := range indexLink.FindAllStringSubmatch(string(index), -1) {
		out = append(out, docLink{Href: "/docs/" + m[2], Title: m[1]})
	}
	return out
}

func title(src []byte, fallback string) string {
	if m := docTitle.FindSubmatch(src); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return fallback
}
