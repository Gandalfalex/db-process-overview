package server

import (
	"fmt"
	"slices"
	"strings"
)

// markdownRows caps the rows of a copied result: it goes into a ticket.
const markdownRows = 100

// markdown is a result as text for a ticket: query, parameters and rows.
func markdown(pn *panel) string {
	res := pn.Result
	var b strings.Builder
	fmt.Fprintf(&b, "**%s** (%s/%s, %s, %s)\n", mdText(pn.Query.Title), res.Project, res.Query, res.Datasource,
		res.FetchedAt.Format("2006-01-02 15:04:05"))
	var names []string
	for k := range res.Params {
		names = append(names, k)
	}
	slices.Sort(names)
	for i, k := range names {
		sep := ", "
		if i == 0 {
			sep = "\n"
		}
		fmt.Fprintf(&b, "%s%s = %s", sep, mdText(k), mdText(res.Params[k]))
	}
	if len(names) > 0 {
		b.WriteString("\n")
	}
	if len(res.Rows) == 0 {
		return b.String() + "\nNo rows.\n"
	}
	b.WriteString("\n|")
	for _, c := range res.Columns {
		b.WriteString(" " + mdText(c.Name) + " |")
	}
	b.WriteString("\n|" + strings.Repeat(" --- |", len(res.Columns)) + "\n")
	for _, row := range res.Rows[:min(len(res.Rows), markdownRows)] {
		b.WriteString("|")
		for _, v := range row {
			s := "NULL"
			if v != nil {
				s = mdText(fmt.Sprint(v))
			}
			b.WriteString(" " + s + " |")
		}
		b.WriteString("\n")
	}
	if n := len(res.Rows); n > markdownRows {
		fmt.Fprintf(&b, "\nFirst %d of %d rows.\n", markdownRows, n)
	}
	if res.Truncated {
		b.WriteString("\nThe query has more rows than were fetched.\n")
	}
	return b.String()
}

var mdEscaper = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r\n", " ", "\n", " ", "\r", " ",
	"*", `\*`, "_", `\_`, "`", "\\`", "<", `\<`, "[", `\[`)

func mdText(s string) string { return mdEscaper.Replace(s) }
