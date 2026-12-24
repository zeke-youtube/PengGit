package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedirectRegistration(t *testing.T) {
	for input, want := range map[string]bool{
		"http://127.0.0.1:44527":               true,
		"http://127.0.0.1:80":                  false,
		"http://localhost:3000":                false,
		"https://example.org":                  false,
		"http://127.0.0.1:3000/path":           false,
		"http://127.0.0.1:3000?next=elsewhere": false,
		"http://127.0.0.1:65536":               false,
	} {
		if validRedirect(input) != want {
			t.Errorf("redirect validity %q", input)
		}
	}
}
func TestRoutesReserved(t *testing.T) {
	for _, name := range []string{"orgs", "settings", "oauth", "error", "api", "..", "docs", "a/b", "--admin", "admin", "assets", "new", "dashboard", "forgot", "register", "verify"} {
		if allowed(name) {
			t.Errorf("accepted reserved or invalid name %q", name)
		}
	}
	for _, name := range []string{"penguin", "ice-1", "a", "snow_fall"} {
		if !allowed(name) {
			t.Errorf("rejected username %q", name)
		}
	}
}
func TestBrowserBoundaries(t *testing.T) {
	for _, crossSite := range []bool{true, false} {
		r := httptest.NewRequest("POST", "/api/logout", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		if crossSite {
			r.Header.Set("X-PengGit", "1")
			r.Header.Set("Origin", "https://example.org")
		}
		w := httptest.NewRecorder()
		serve(w, r)
		if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("cross-site or missing header accepted")
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("missing response protection")
		}
	}
}
