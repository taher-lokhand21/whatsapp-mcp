package main

import "testing"

func TestBridgePort(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want int
		ok   bool
	}{
		{"", 8080, true},
		{"8765", 8765, true},
		{"80", 0, false},
		{"70000", 0, false},
		{"eighty", 0, false},
	} {
		got, err := bridgePort(c.raw)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("bridgePort(%q) = %d, %v", c.raw, got, err)
		}
	}
}
