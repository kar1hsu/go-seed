package xhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadinessWithdrawsBeforeShutdown(t *testing.T) {
	stopping := make(chan struct{})
	calls := 0
	handler := readiness(func(context.Context) error {
		calls++
		if calls == 2 {
			return errors.New("offline")
		}
		return nil
	}, stopping)
	for i, want := range []int{http.StatusOK, http.StatusServiceUnavailable, http.StatusServiceUnavailable} {
		if i == 2 {
			close(stopping)
		}
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if w.Code != want {
			t.Fatalf("check %d: HTTP %d, want %d", i, w.Code, want)
		}
	}
	if calls != 2 {
		t.Fatalf("shutdown should skip downstream probes, calls = %d", calls)
	}
}
