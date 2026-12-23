package xhttp

import (
	"net/http"
	"time"

	"github.com/kar1hsu/go-seed/pkg/xerr"
	"google.golang.org/grpc/codes"
)

// RefreshCookie is scoped to a project and an API. Browsers share cookies
// between ports on the same host, even when Compose networks are separate.
type RefreshCookie struct {
	Name   string
	Path   string
	Secure bool
}

func RefreshCookieName(project, base string) string {
	if project == "" || project == "goseed" {
		return base
	}
	return project + "_" + base
}

func (c RefreshCookie) Read(r *http.Request) (string, error) {
	var value string
	count := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name == c.Name {
			value = cookie.Value
			count++
		}
	}
	if count > 1 {
		return "", xerr.New(codes.Unauthenticated)
	}
	return value, nil
}

func (c RefreshCookie) Set(w http.ResponseWriter, value string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	if value == "" {
		maxAge = -1
		expires = time.Unix(1, 0)
	}
	http.SetCookie(w, &http.Cookie{Name: c.Name, Value: value, Path: c.Path, Expires: expires, MaxAge: maxAge, HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteStrictMode})
	w.Header().Set("Cache-Control", "no-store")
}
