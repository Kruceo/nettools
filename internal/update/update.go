// Package update checks whether a newer release exists and builds the link the
// UI should open.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// DefaultClient is a small HTTP client; release metadata is tiny.
func DefaultClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

// Release is the subset of the GitHub API the app needs.
type Release struct {
	Tag        string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// ParseSemver reads "v1.3.4" (or "1.3.4") into its numbers. ok is false when the
// tag is not plain MAJOR.MINOR.PATCH, which lets callers fall back safely.
func ParseSemver(tag string) (maj, min, patch int, ok bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "v"))
	// Drop any pre-release/build suffix ("1.4.0-beta+2" -> "1.4.0").
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		if p == "" {
			return 0, 0, 0, false
		}
		n := 0
		for _, r := range p {
			if r < '0' || r > '9' {
				return 0, 0, 0, false
			}
			n = n*10 + int(r-'0')
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

// Compare returns -1, 0 or 1 comparing a with b. A build that is not itself a
// version (a "dev" build, say) never compares as newer: it cannot claim an
// update it does not have.
func Compare(a, b string) int {
	amaj, amin, apatch, aok := ParseSemver(a)
	bmaj, bmin, bpatch, bok := ParseSemver(b)
	if !aok {
		if !bok {
			return 0
		}
		return -1 // unversioned build counts as older
	}
	if !bok {
		return 1
	}
	switch {
	case amaj != bmaj:
		return sign(amaj - bmaj)
	case amin != bmin:
		return sign(amin - bmin)
	default:
		return sign(apatch - bpatch)
	}
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// Link fills {version} in the configured URL. An empty template falls back to
// the release's own page.
func Link(template, version, fallback string) string {
	t := strings.TrimSpace(template)
	if t == "" {
		return fallback
	}
	return strings.ReplaceAll(t, "{version}", version)
}

// Status is what the UI needs to render the version label.
type Status struct {
	Current       string `json:"current"`
	Latest        string `json:"latest"`
	UpdateAvail   bool   `json:"update_available"`
	URL           string `json:"url"`
	CheckedAtUnix int64  `json:"checked_at"`
	Err           string `json:"error,omitempty"`
}

// Checker queries the releases API, caching the answer so the UI can poll
// freely without burning the anonymous rate limit.
type Checker struct {
	API      string
	Current  string
	URLTmpl  string
	HTTP     *http.Client
	Token    string
	CacheFor time.Duration

	mu       sync.Mutex
	cached   *Status
	cachedAt time.Time
}

// NewChecker builds a checker with sane defaults.
func NewChecker(api, current, urlTmpl string) *Checker {
	return &Checker{
		API:      strings.TrimRight(api, "/"),
		Current:  current,
		URLTmpl:  urlTmpl,
		HTTP:     DefaultClient(),
		Token:    firstEnv("NETTOOLS_GH_TOKEN", "GITHUB_TOKEN", "GH_TOKEN"),
		CacheFor: 30 * time.Minute,
	}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// Latest fetches the newest published release.
func (c *Checker) Latest(ctx context.Context) (Release, error) {
	if c.API == "" {
		return Release{}, fmt.Errorf("no updates API configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.API+"/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "nettools/"+c.Current)
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Release{}, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Release{}, fmt.Errorf("no releases found")
	case http.StatusForbidden:
		return Release{}, fmt.Errorf("GitHub rate limit reached")
	default:
		return Release{}, fmt.Errorf("updates API returned HTTP %d", resp.StatusCode)
	}

	var r Release
	if err := json.Unmarshal(body, &r); err != nil {
		return Release{}, fmt.Errorf("decode release: %w", err)
	}
	return r, nil
}

// Check returns the version status, using the cache when it is still fresh.
// force bypasses the cache.
func (c *Checker) Check(ctx context.Context, force bool) Status {
	c.mu.Lock()
	if !force && c.cached != nil && time.Since(c.cachedAt) < c.CacheFor {
		st := *c.cached
		c.mu.Unlock()
		return st
	}
	c.mu.Unlock()

	st := Status{Current: cleanVersion(c.Current), CheckedAtUnix: time.Now().Unix()}

	rel, err := c.Latest(ctx)
	if err != nil {
		st.Err = err.Error()
		// Keep a previous good answer's version so the label keeps a link.
		c.mu.Lock()
		if c.cached != nil {
			st.Latest = c.cached.Latest
			st.UpdateAvail = c.cached.UpdateAvail
			st.URL = c.cached.URL
		}
		c.mu.Unlock()
		return st
	}

	st.Latest = rel.Tag
	st.UpdateAvail = Compare(rel.Tag, c.Current) > 0
	st.URL = Link(c.URLTmpl, rel.Tag, rel.HTMLURL)
	if st.URL == "" {
		st.URL = rel.HTMLURL
	}

	c.mu.Lock()
	c.cached = &st
	c.cachedAt = time.Now()
	c.mu.Unlock()
	return st
}

// cleanVersion drops a leading "v" for display and any build noise after "+".
func cleanVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if i := strings.Index(v, "+"); i >= 0 {
		v = v[:i]
	}
	return v
}
