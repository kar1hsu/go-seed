package authhttp

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestRefreshCookieAttributes(t *testing.T) {
	session := Cookie("goseed", true)
	recorder := httptest.NewRecorder()
	session.Set(recorder, "opaque", time.Now().Add(time.Hour))
	cookie := recorder.Result().Cookies()[0]
	if cookie.Name != "mini_admin_refresh" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != 3 || cookie.Path != "/admin-api/v1/auth" || cookie.Domain != "" || cookie.MaxAge <= 0 {
		t.Fatal("cookie attributes invalid")
	}
	recorder = httptest.NewRecorder()
	session.Set(recorder, "", time.Time{})
	if recorder.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("cookie not expired")
	}
	request := httptest.NewRequest("POST", "/admin-api/v1/auth/refresh", nil)
	request.Header.Set("Cookie", "mini_admin_refresh=one; mini_admin_refresh=two")
	if _, err := session.Read(request); err == nil {
		t.Fatal("ambiguous cookie accepted")
	}
}

func TestCookiesAreIsolatedAcrossLocalProjects(t *testing.T) {
	a, b := Cookie("shop", false), Cookie("crm", false)
	if a.Name != "shop_mini_admin_refresh" || a.Name == b.Name {
		t.Fatal("project cookie names must differ")
	}
	r := httptest.NewRequest("POST", a.Path+"/refresh", nil)
	r.Header.Set("Cookie", b.Name+"=other; "+a.Name+"=mine")
	if got, err := a.Read(r); err != nil || got != "mine" {
		t.Fatal("wrong project cookie")
	}
	r.Header.Set("Cookie", b.Name+"=other")
	if got, err := a.Read(r); err != nil || got != "" {
		t.Fatal("accepted another project's cookie")
	}
	w := httptest.NewRecorder()
	a.Set(w, "", time.Time{})
	if c := w.Result().Cookies()[0]; c.Name != a.Name || c.MaxAge != -1 || c.Path != a.Path {
		t.Fatal("logout must expire only the current project's cookie")
	}
}
