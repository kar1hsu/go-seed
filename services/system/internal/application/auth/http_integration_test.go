//go:build integration

package auth

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/pkg/xhttp"
)

type httpEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		Admin        struct {
			Username string `json:"username"`
		} `json:"admin"`
	} `json:"data"`
	TraceID string `json:"traceId"`
}

func TestHTTPAuthLifecycle(t *testing.T) {
	adminCookieName := xhttp.RefreshCookieName(os.Getenv("PROJECT_NAME"), "mini_admin_refresh")
	base := os.Getenv("AUTH_SMOKE_URL")
	if base == "" {
		t.Skip("set AUTH_SMOKE_URL to run against a live admin API")
	}
	port, err := strconv.Atoi(os.Getenv("MYSQL_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	f := authFixture(t, dbx.MySQLConfig{
		Host: os.Getenv("MYSQL_HOST"), Port: port, Database: os.Getenv("MYSQL_DATABASE"),
		User: os.Getenv("MYSQL_USER"), Password: os.Getenv("MYSQL_PASSWORD"),
		MaxOpenConns: 10, MaxIdleConns: 2, ConnMaxLifetime: time.Minute,
	})
	client := &http.Client{Timeout: 10 * time.Second}
	retryKey := ""
	request := func(method, path string, body any, cookie, access, origin string, csrf bool, want int) (httpEnvelope, string) {
		t.Helper()
		payload, _ := json.Marshal(body)
		req, err := http.NewRequest(method, base+"/admin-api/v1/auth"+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if retryKey != "" {
			req.Header.Set("X-Refresh-Key", retryKey)
		}
		req.Header.Set("X-User-ID", "1") // Untrusted identity headers must not grant access.
		if csrf {
			req.Header.Set("X-CSRF", "1")
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: adminCookieName, Value: cookie})
		}
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		var envelope httpEnvelope
		if err = json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("%s %s: invalid JSON status %d", method, path, resp.StatusCode)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s: status %d expected %d code=%d", method, path, resp.StatusCode, want, envelope.Code)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("auth response can be cached")
		}
		if envelope.Data.RefreshToken != "" {
			t.Fatal("refresh token leaked into JSON")
		}
		if envelope.TraceID == "" {
			t.Fatal("missing trace ID")
		}
		nextCookie := ""
		for _, item := range resp.Cookies() {
			if item.Name == adminCookieName {
				if !item.HttpOnly || item.Path != "/admin-api/v1/auth" || item.SameSite != http.SameSiteStrictMode || item.Domain != "" {
					t.Fatal("invalid cookie policy")
				}
				nextCookie = item.Value
			}
		}
		return envelope, nextCookie
	}
	credentials := map[string]string{"username": f.username, "password": testPassword}
	request("POST", "/login", credentials, "", "", "", false, 403)
	request("POST", "/login", credentials, "", "", "https://foreign.example", true, 403)
	request("GET", "/me", nil, "", "", "", false, 401)
	logged, cookie := request("POST", "/login", credentials, "", "", base, true, 200)
	if cookie == "" || logged.Data.AccessToken == "" || logged.Data.Admin.Username != f.username {
		t.Fatal("missing login result")
	}
	request("GET", "/me", nil, "", logged.Data.AccessToken, "", false, 200)
	public, err := base64.RawURLEncoding.DecodeString(os.Getenv("ADMIN_TOKEN_PUBLIC_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	private, err := base64.RawURLEncoding.DecodeString(os.Getenv("ADMIN_TOKEN_PRIVATE_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	var claims identity.Claims
	_, err = jwt.NewParser(jwt.WithValidMethods([]string{"EdDSA"})).ParseWithClaims(logged.Data.AccessToken, &claims, func(*jwt.Token) (any, error) { return ed25519.PublicKey(public), nil })
	if err != nil {
		t.Fatal("cannot inspect issued claims", err)
	}
	namespace := os.Getenv("APP_NAMESPACE")
	if namespace == "" || !claims.VerifyIssuer(namespace+"-admin", true) || !claims.VerifyAudience(namespace+"-admin-api", true) {
		t.Fatal("unexpected administrator JWT namespace")
	}
	claims.Kind = "member"
	memberToken, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(ed25519.PrivateKey(private))
	if err != nil {
		t.Fatal(err)
	}
	request("GET", "/me", nil, "", memberToken, "", false, 401)

	retryKey, err = identity.Random()
	if err != nil {
		t.Fatal(err)
	}
	recovered, once := request("POST", "/refresh", nil, cookie, "", base, true, 200)
	_, twice := request("POST", "/refresh", nil, cookie, "", base, true, 200)
	if once == "" || twice != once {
		t.Fatal("HTTP/RPC lost-response retry did not recover identical cookie")
	}
	request("GET", "/me", nil, "", recovered.Data.AccessToken, "", false, 200)
	cookie = once
	retryKey = ""
	refreshed, next := request("POST", "/refresh", nil, cookie, "", base, true, 200)
	if next == cookie || next == "" {
		t.Fatal("cookie not rotated")
	}
	request("POST", "/refresh", nil, cookie, "", base, true, 401)
	request("GET", "/me", nil, "", refreshed.Data.AccessToken, "", false, 401)
	request("POST", "/refresh", nil, next, "", base, true, 401)
	logged, cookie = request("POST", "/login", credentials, "", "", base, true, 200)
	request("POST", "/password", map[string]string{"currentPassword": "incorrect-password", "newPassword": "test1234"}, cookie, logged.Data.AccessToken, base, true, 400)
	request("GET", "/me", nil, "", logged.Data.AccessToken, "", false, 200)
	request("POST", "/password", map[string]string{"currentPassword": testPassword, "newPassword": "七个字还不够用"}, cookie, logged.Data.AccessToken, base, true, 400)
	_, cleared := request("POST", "/password", map[string]string{"currentPassword": testPassword, "newPassword": "test1234"}, cookie, logged.Data.AccessToken, base, true, 200)
	if cleared != "" {
		t.Fatal("cookie not cleared after password change")
	}
	request("GET", "/me", nil, "", logged.Data.AccessToken, "", false, 401)
	request("POST", "/refresh", nil, cookie, "", base, true, 401)
	request("POST", "/login", credentials, "", "", base, true, 401)
	credentials["password"] = "test1234"
	logged, cookie = request("POST", "/login", credentials, "", "", base, true, 200)
	request("POST", "/logout", nil, cookie, "", base, true, 200)
	request("GET", "/me", nil, "", logged.Data.AccessToken, "", false, 401)
	request("POST", "/logout", nil, "", "", base, true, 200)
}
