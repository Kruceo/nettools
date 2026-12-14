package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseSemver(t *testing.T) {
	tests := []struct {
		in              string
		maj, min, patch int
		ok              bool
	}{
		{"v1.3.4", 1, 3, 4, true},
		{"1.3.4", 1, 3, 4, true},
		{"v0.0.0", 0, 0, 0, true},
		{"v1.4.0-beta+2", 1, 4, 0, true},
		{"dev", 0, 0, 0, false},
		{"v1.3", 0, 0, 0, false},
		{"v1.x.4", 0, 0, 0, false},
		{"", 0, 0, 0, false},
	}
	for _, tt := range tests {
		maj, min, patch, ok := ParseSemver(tt.in)
		if maj != tt.maj || min != tt.min || patch != tt.patch || ok != tt.ok {
			t.Errorf("ParseSemver(%q) = %d.%d.%d,%v; want %d.%d.%d,%v",
				tt.in, maj, min, patch, ok, tt.maj, tt.min, tt.patch, tt.ok)
		}
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"v1.3.5", "v1.3.4", 1},
		{"v1.3.4", "v1.3.5", -1},
		{"v1.3.4", "v1.3.4", 0},
		{"v1.4.0", "v1.3.9", 1},
		{"v2.0.0", "v1.99.99", 1},
		{"1.3.5", "v1.3.4", 1}, // prefix must not matter
	}
	for _, tt := range tests {
		if got := Compare(tt.a, tt.b); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

// A dev build must never look newer than a real release.
func TestDevBuildIsNotNewer(t *testing.T) {
	if Compare("dev", "v1.3.4") > 0 {
		t.Error("dev should not compare as newer than a release")
	}
}

func TestLink(t *testing.T) {
	got := Link("https://example.com/dl/{version}", "v1.4.0", "https://fallback")
	if got != "https://example.com/dl/v1.4.0" {
		t.Errorf("Link = %q", got)
	}
	if got := Link("", "v1.4.0", "https://fallback"); got != "https://fallback" {
		t.Errorf("empty template should fall back, got %q", got)
	}
	if got := Link("https://x/{version}/{version}", "v1.0.0", ""); got != "https://x/v1.0.0/v1.0.0" {
		t.Errorf("all placeholders should be replaced, got %q", got)
	}
}

func TestCheckDetectsUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/latest" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(Release{Tag: "v1.4.0", HTMLURL: "https://gh/rel/v1.4.0"})
	}))
	defer srv.Close()

	c := NewChecker(srv.URL, "v1.3.4", "https://site/{version}")
	st := c.Check(context.Background(), true)

	if !st.UpdateAvail {
		t.Error("expected an update to be available")
	}
	if st.Latest != "v1.4.0" || st.Current != "1.3.4" {
		t.Errorf("status = %+v", st)
	}
	if st.URL != "https://site/v1.4.0" {
		t.Errorf("url = %q, want the template filled", st.URL)
	}
	if st.CheckedAtUnix == 0 {
		t.Error("expected a timestamp")
	}
}

func TestCheckSameVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{Tag: "v1.3.4"})
	}))
	defer srv.Close()

	st := NewChecker(srv.URL, "v1.3.4", "").Check(context.Background(), true)
	if st.UpdateAvail {
		t.Errorf("same version must not report an update: %+v", st)
	}
	if st.URL != "" {
		t.Errorf("url should stay empty without a release page, got %q", st.URL)
	}
}

// Offline or rate-limited must not break the label: it keeps the version and
// reports the error instead of panicking.
func TestCheckFailureKeepsVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	st := NewChecker(srv.URL, "v1.3.4", "").Check(context.Background(), true)
	if st.Err == "" {
		t.Error("expected an error to be reported")
	}
	if st.Current != "1.3.4" {
		t.Errorf("current version must survive a failure, got %q", st.Current)
	}
	if st.UpdateAvail {
		t.Error("a failure must not claim an update")
	}
}

func TestCheckCaches(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(Release{Tag: "v1.4.0"})
	}))
	defer srv.Close()

	c := NewChecker(srv.URL, "v1.3.4", "")
	c.CacheFor = time.Hour

	c.Check(context.Background(), false)
	c.Check(context.Background(), false)
	if calls != 1 {
		t.Errorf("expected the cache to serve the second call, got %d requests", calls)
	}

	c.Check(context.Background(), true) // force bypasses it
	if calls != 2 {
		t.Errorf("force should re-check, got %d requests", calls)
	}
}
