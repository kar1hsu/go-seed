package model

import "testing"

func TestIntegerSettingAtPointOfUse(t *testing.T) {
	s := Setting{Enabled: true, Type: "integer"}
	for _, test := range []struct {
		raw  string
		want int
	}{
		{"1", 1}, {"10000", 10000}, {"0", 0}, {"-1", 0}, {"10001", 0},
		{"01", 0}, {"+2", 0}, {" 3", 0}, {"1e3", 0}, {"9223372036854775808", 0},
	} {
		s.Value = test.raw
		n, ok := s.Integer(1, 10000)
		if n != test.want || ok != (test.want != 0) {
			t.Fatalf("%q returned %d, %t", test.raw, n, ok)
		}
	}
	s.Value = "7"
	if _, ok := s.Integer(1, 3650); !ok {
		t.Fatal("expected valid day count")
	}
	for _, item := range []Setting{
		{Type: "integer", Value: "7"},
		{Enabled: true, Type: "text", Value: "7"},
		{Enabled: true, Type: "dictionary", Value: "7", DictionaryCode: &s.Code},
	} {
		if _, ok := item.Integer(1, 3650); ok {
			t.Fatal("disabled or non-integer value in use")
		}
	}
}
