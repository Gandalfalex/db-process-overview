package server

import (
	"errors"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	var changed []string
	choose := ""
	set := Settings{Folder: "/a", Default: "/d", Show: func() {}, Choose: func() string { return choose },
		Change: func(f string) error {
			if f == "/bad" {
				return errors.New("no such folder")
			}
			changed = append(changed, f)
			return nil
		}}
	h := setup(t, &fakeExec{}, WithSettings(set))
	_, body := get(h, "/api/settings")
	mustContain(t, body, `"folder": "/a"`, `"default": "/d"`)

	put := func(body map[string]any, site string) (int, string) {
		rec := send(h, "PUT", "/api/settings", body, site)
		return rec.Code, rec.Body.String()
	}
	for _, e := range []string{"PUT ", "POST /show", "POST /choose"} {
		method, path, _ := strings.Cut(e, " ")
		if rec := send(h, method, "/api/settings"+path, map[string]any{"folder": "/x"}, "cross-site"); rec.Code != 403 {
			t.Errorf("%s cross-site: %d", e, rec.Code)
		}
	}
	put(map[string]any{"folder": "/x"}, "same-origin")
	put(map[string]any{"default": true}, "same-origin")
	if got := strings.Join(changed, ","); got != "/x," {
		t.Errorf("changed to %q", got)
	}
	if code, body := put(map[string]any{"folder": "/bad"}, "same-origin"); code != 422 || !strings.Contains(body, "no such folder") {
		t.Errorf("%d %s", code, body)
	}
	if code, _ := put(map[string]any{"folder": ""}, "same-origin"); code != 422 {
		t.Errorf("empty: %d", code)
	}
	choose = "/c"
	mustContain(t, send(h, "POST", "/api/settings/choose", nil, "same-origin").Body.String(), `"folder": "/c"`)

	if code, _ := get(setup(t, &fakeExec{}), "/api/settings"); code != 404 {
		t.Errorf("without the app: %d", code)
	}
}
