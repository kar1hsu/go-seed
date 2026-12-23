package auth

import "testing"

func TestDevelopmentBootstrapPassword(t *testing.T) {
	for _, tc := range []struct {
		mode, user, password string
		want                 bool
	}{
		{"dev", "admin", "admin", true},
		{"dev", "operator", "admin", false},
		{"dev", "admin", "short", false},
		{"dev", "admin", "", false},
		{"", "admin", "admin", false},
		{"test", "admin", "admin", false},
		{"pro", "admin", "admin", false},
		{"pro", "admin", "long-password", true},
		{"dev", "operator", "long-password", true},
	} {
		if got := validBootstrapPassword(tc.mode, tc.user, tc.password); got != tc.want {
			t.Errorf("mode=%q user=%q length=%d: accepted=%t, want %t", tc.mode, tc.user, len(tc.password), got, tc.want)
		}
	}
	if ValidPassword("admin") {
		t.Fatal("bootstrap exception must not apply to account creation or password changes")
	}
}
