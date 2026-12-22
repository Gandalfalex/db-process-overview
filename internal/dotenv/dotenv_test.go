package dotenv

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := `
# data sources
SHOP_PROD_DSN=oracle://ro:p#w$x@db:1521/SVC   # prod
export SHOP_TEST_DSN = oracle://ro:pw@test:1521/SVC
SINGLE='a "b" \n #c'
DOUBLE="line1\nq\"uote\\" # comment
EMPTY=
`
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"SHOP_PROD_DSN": "oracle://ro:p#w$x@db:1521/SVC",
		"SHOP_TEST_DSN": "oracle://ro:pw@test:1521/SVC",
		"SINGLE":        `a "b" \n #c`,
		"DOUBLE":        "line1\nq\"uote\\",
		"EMPTY":         "",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("extra keys: %v", got)
	}
}

func TestParseErrors(t *testing.T) {
	for src, want := range map[string]string{
		"JUST_A_WORD":       "line 1: want KEY=VALUE",
		"1BAD=x":            "want KEY=VALUE",
		"A='open":           "unterminated '",
		"\n\nA=\"open":      "line 3 (A): unterminated \"",
		`A="x" trailing`:    "unexpected",
		"A-B=oracle://x/y ": "want KEY=VALUE",
	} {
		_, err := Parse(strings.NewReader(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
}

func TestEnvPrecedenceAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(path, []byte("A=file\nB=file\n"), 0o600)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e, err := Load(path, true, log)
	if err != nil {
		t.Fatal(err)
	}
	e.lookup = func(k string) (string, bool) {
		if k == "A" {
			return "process", true
		}
		return "", false
	}
	if e.Get("A") != "process" || e.Get("B") != "file" || e.Get("C") != "" {
		t.Errorf("A=%q B=%q C=%q", e.Get("A"), e.Get("B"), e.Get("C"))
	}

	os.WriteFile(path, []byte("B=changed\n"), 0o600)
	e.reloadIfChanged()
	if e.Get("B") != "changed" {
		t.Errorf("not reloaded: %q", e.Get("B"))
	}
	os.WriteFile(path, []byte("B='broken\n"), 0o600)
	e.reloadIfChanged()
	if e.Get("B") != "changed" {
		t.Errorf("broken file should keep the last values: %q", e.Get("B"))
	}
}

func TestLoadMissing(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), ".env")
	if _, err := Load(path, false, log); err != nil {
		t.Errorf("optional missing file: %v", err)
	}
	if _, err := Load(path, true, log); err == nil {
		t.Error("required missing file should fail")
	}
}

func TestSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(path, []byte("# keep\nA=1\nB=2\nexport A=3\n"), 0o600)
	e, err := Load(path, true, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(e.Set("A", "oracle://u:p%23$@h/s"), e.Set("C", "x")); err != nil {
		t.Fatal(err)
	}
	if e.Get("A") != "oracle://u:p%23$@h/s" || e.Get("B") != "2" || e.Get("C") != "x" {
		t.Error(e.Get("A"), e.Get("B"), e.Get("C"))
	}
	b, _ := os.ReadFile(path)
	if want := "# keep\nA='oracle://u:p%23$@h/s'\nB=2\nC='x'\n"; string(b) != want {
		t.Errorf("%q", b)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Error(fi.Mode())
	}
	if e.Set("A", "a\nB=9") == nil || e.Set("A B", "x") == nil {
		t.Error("bad key or value written")
	}
}
