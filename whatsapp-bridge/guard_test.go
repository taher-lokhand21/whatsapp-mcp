package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	h := guard("0123456789abcdef0123456789abcdef", ok)
	cases := []struct {
		name, auth, origin, fetchSite string
		want                          int
	}{
		{"no token", "", "", "", 401},
		{"wrong token", "Bearer nope", "", "", 401},
		{"right token", "Bearer 0123456789abcdef0123456789abcdef", "", "", 204},
		{"browser with token", "Bearer 0123456789abcdef0123456789abcdef", "https://evil.example", "", 403},
		{"fetch metadata", "Bearer 0123456789abcdef0123456789abcdef", "", "cross-site", 403},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/api/send", nil)
		if c.auth != "" {
			r.Header.Set("Authorization", c.auth)
		}
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.fetchSite != "" {
			r.Header.Set("Sec-Fetch-Site", c.fetchSite)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, w.Code, c.want)
		}
	}
}
