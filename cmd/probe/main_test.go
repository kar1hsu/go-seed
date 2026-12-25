package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPReadiness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/readyz" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()

	if err := check(t.Context(), server.URL+"/readyz"); err != nil {
		t.Fatal(err)
	}
	if err := check(t.Context(), server.URL+"/down"); err == nil || err.Error() != "HTTP health: 503" {
		t.Fatalf("expected failed readiness check, got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := check(ctx, server.URL+"/readyz"); err == nil {
		t.Fatal("canceled probe succeeded")
	}
}
