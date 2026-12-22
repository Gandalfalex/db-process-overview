package server

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	var changed []string
	choose := ""
	b := builder(t)
	set := Settings{Folder: "/a", Default: "/d", Show: func() {}, Choose: func() string { return choose },
		Change: func(f string) error {
			if f == "/bad" {
				return errors.New("no such folder")
			}
			changed = append(changed, f)
			return nil
		}}
	b.h = setup(t, &fakeExec{}, WithSettings(set))
	_, body := get(b.h, "/settings")
	mustContain(t, body, `value="/a"`, "Default: /d", "Use default")

	if rec := b.post("/settings", url.Values{"folder": {"/x"}}, "cross-site"); rec.Code != 403 {
		t.Errorf("cross-site: %d", rec.Code)
	}
	b.post("/settings", url.Values{"folder": {"/x"}, "do": {"save"}}, "same-origin")
	b.post("/settings", url.Values{"folder": {"/x"}, "do": {"choose"}}, "same-origin") // cancelled
	choose = "/c"
	b.post("/settings", url.Values{"folder": {"/x"}, "do": {"choose"}}, "same-origin")
	b.post("/settings", url.Values{"folder": {"/x"}, "do": {"default"}}, "same-origin")
	if got := strings.Join(changed, ","); got != "/x,/c," {
		t.Errorf("changed to %q", got)
	}
	rec := b.post("/settings", url.Values{"folder": {"/bad"}, "do": {"save"}}, "same-origin")
	if rec.Code != 422 {
		t.Error(rec.Code)
	}
	mustContain(t, rec.Body.String(), "no such folder", `value="/bad"`)

	if code, _ := get(setup(t, &fakeExec{}), "/settings"); code != 404 {
		t.Errorf("without the app: %d", code)
	}
}
