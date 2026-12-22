package server

import (
	"bytes"
	"html/template"
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// The docs (docs/*.md in the repository) are served under /docs, so the
// app's users have them without a checkout. Links between the pages are
// rewritten to /docs/...; links out of the docs folder become plain text.

// WithDocs serves the Markdown files of docs under /docs; README.md is
// the index.
func WithDocs(docs fs.FS) Option { return func(s *Server) { s.docs = docs } }

type docView struct {
	Title string
	HTML  template.HTML
	Pages []docLink
}

type docLink struct {
	Href, Title string
	Current     bool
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
	docPageRE = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func (s *Server) docsRoutes() {
	s.mux.HandleFunc("GET /docs", s.docPage)
	s.mux.HandleFunc("GET /docs/{page}", s.docPage)
}

func (s *Server) docPage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("page")
	file := name + ".md"
	if name == "" {
		file = "README.md"
	}
	if name != "" && (!docPageRE.MatchString(name) || name == "README") {
		s.notFound(w, "no such docs page")
		return
	}
	src, err := fs.ReadFile(s.docs, file)
	if err != nil {
		s.notFound(w, "no such docs page")
		return
	}
	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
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
	v := &docView{Title: title(src, "Docs"), HTML: template.HTML(html)} // goldmark escapes raw HTML
	v.Pages = s.docPages(name)
	set := s.projects()
	s.render(w, http.StatusOK, &pageData{Title: v.Title, Projects: set.Projects, Root: set.Root, Doc: v})
}

// docPages lists the docs in the index's order, for the page's own menu.
func (s *Server) docPages(current string) []docLink {
	out := []docLink{{Href: "/docs", Title: "Overview", Current: current == ""}}
	index, _ := fs.ReadFile(s.docs, "README.md")
	for _, m := range regexp.MustCompile(`\[([^\]]+)\]\(([a-z0-9-]+)\.md\)`).FindAllStringSubmatch(string(index), -1) {
		out = append(out, docLink{Href: "/docs/" + m[2], Title: m[1], Current: m[2] == current})
	}
	return out
}

func title(src []byte, fallback string) string {
	if m := docTitle.FindSubmatch(src); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return fallback
}
