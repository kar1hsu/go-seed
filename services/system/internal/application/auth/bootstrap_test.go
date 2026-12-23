package auth

import (
	"strings"
	"testing"
)

func TestAdministratorPassword(t *testing.T) {
	for _, password := range []string{"12345678", strings.Repeat("字", 8), strings.Repeat("a", 72), strings.Repeat("字", 24)} {
		if !ValidPassword(password) {
			t.Errorf("rejected valid password (%d bytes)", len(password))
		}
	}
	for _, password := range []string{"1234567", strings.Repeat("字", 7), strings.Repeat("a", 73), strings.Repeat("字", 25), "1234567\x00", "12345678\xff"} {
		if ValidPassword(password) {
			t.Errorf("accepted invalid password (%d bytes)", len(password))
		}
	}
}

func TestDevelopmentBootstrapPassword(t *testing.T) {
	for _, tc := range []struct {
		mode, user, password string
		want                 bool
	}{
		{"dev", "admin", "admin", false},
		{"dev", "admin", "admin123", true},
		{"dev", "operator", "admin123", false},
		{"dev", "admin", "short", false},
		{"dev", "admin", "", false},
		{"", "admin", "admin123", false},
		{"test", "admin", "admin123", false},
		{"pro", "admin", "admin123", false},
		{"pro", "admin", "12345678", true},
		{"pro", "admin", "long-password", true},
		{"dev", "operator", "long-password", true},
	} {
		if got := validBootstrapPassword(tc.mode, tc.user, tc.password); got != tc.want {
			t.Errorf("mode=%q user=%q length=%d: accepted=%t, want %t", tc.mode, tc.user, len(tc.password), got, tc.want)
		}
	}
}
