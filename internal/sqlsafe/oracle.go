package sqlsafe

// Oracle is how Oracle statements are read. SHOW, DESCRIBE and PRAGMA are
// not SQL in Oracle, and EXPLAIN PLAN writes to the plan table, so only
// SELECT, WITH and VALUES read. DDL commits before and after it runs.
var Oracle = &Dialect{
	QQuotes: true, SlashTerminator: true, Blocks: true, Fold: FoldUpper,
	ReadVerbs: map[string]bool{"SELECT": true, "WITH": true, "VALUES": true},
	ImplicitCommit: map[string]bool{
		"CREATE": true, "DROP": true, "ALTER": true, "TRUNCATE": true, "RENAME": true,
		"GRANT": true, "REVOKE": true, "COMMENT": true, "FLASHBACK": true, "PURGE": true,
		"ANALYZE": true, "AUDIT": true, "NOAUDIT": true, "ASSOCIATE": true, "DISASSOCIATE": true,
	},
}

// Binds lists the named bind variables (:name) of a statement in order of
// first use, upper-cased, skipping strings, quoted identifiers and comments.
// Positional binds (:1) are not names and are left out.
func Binds(sql string, d *Dialect) []string {
	var out []string
	seen := map[string]bool{}
	colon := -1 // position of a ':' that may start a bind
	scan(sql, d.or(), func(pos int, word string, punct byte, _ bool) {
		switch {
		case punct == ':':
			colon = pos
		case word != "" && colon >= 0 && pos == colon+1:
			if !seen[word] {
				seen[word] = true
				out = append(out, word)
			}
			colon = -1
		default:
			colon = -1
		}
	})
	return out
}

// BindSpan is the byte range of one named bind (":name") in a statement;
// Name is upper case.
type BindSpan struct {
	Start, End int
	Name       string
}

// BindSpans locates the named binds of a statement, skipping strings,
// quoted identifiers and comments, in order of appearance.
func BindSpans(sql string, d *Dialect) []BindSpan {
	var out []BindSpan
	colon := -1
	scan(sql, d.or(), func(pos int, word string, punct byte, _ bool) {
		switch {
		case punct == ':':
			colon = pos
		case word != "" && colon >= 0 && pos == colon+1:
			end := pos
			for end < len(sql) && isWordPart(rune(sql[end])) {
				end++
			}
			out = append(out, BindSpan{Start: colon, End: end, Name: word})
			colon = -1
		default:
			colon = -1
		}
	})
	return out
}
