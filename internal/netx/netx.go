// Package netx is the one HTTP client a run shares: timeouts, retries, and
// the GitHub and download helpers built on it. Base URLs come from the
// environment so tests can stand in for GitHub.
package netx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
)

// GitHubURL is github.com, or EPITECH_GITHUB_URL (tests).
func GitHubURL() string {
	if v := os.Getenv("EPITECH_GITHUB_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://github.com"
}

// GitURL is the clone URL of a GitHub repository ("Epitech/vim-epitech"),
// under EPITECH_GIT_BASE when set (tests use file:// repositories).
func GitURL(repo string) string {
	if v := os.Getenv("EPITECH_GIT_BASE"); v != "" {
		return strings.TrimRight(v, "/") + "/" + repo + ".git"
	}
	return "https://github.com/" + repo + ".git"
}

// Client wraps http.Client with retries.
type Client struct {
	hc      *http.Client
	noRedir *http.Client
	Retries int
}

// HTTPError is a response with a status that isn't 2xx.
type HTTPError struct {
	URL    string
	Status int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s: HTTP %d", e.URL, e.Status)
}

// New is a client with connection and header timeouts; whole requests are
// bounded by the caller's context.
func New() *Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   8,
		ForceAttemptHTTP2:     true,
	}
	return &Client{
		hc: &http.Client{Transport: tr},
		noRedir: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		Retries: 3,
	}
}

func userAgent() string { return "epitech-toolkit/" + buildinfo.Version }

func retryable(err error, status int) bool {
	if err != nil {
		var he *HTTPError
		if errors.As(err, &he) {
			return he.Status == 429 || he.Status >= 500
		}
		return !errors.Is(err, context.Canceled)
	}
	return false
}

func (c *Client) do(ctx context.Context, hc *http.Client, method, url string) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < max(c.Retries, 1); attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 700 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent())
		resp, err := hc.Do(req)
		if err == nil && (resp.StatusCode < 400) {
			return resp, nil
		}
		if err == nil {
			resp.Body.Close()
			err = &HTTPError{URL: url, Status: resp.StatusCode}
		}
		last = err
		if !retryable(err, 0) || ctx.Err() != nil {
			break
		}
	}
	return nil, last
}

// Get fetches a URL into memory (at most limit bytes).
func (c *Client) Get(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := c.do(ctx, c.hc, http.MethodGet, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, limit)
	}
	return b, nil
}

// Redirect is where a URL redirects to, without following it.
func (c *Client) Redirect(ctx context.Context, url string) (string, error) {
	resp, err := c.do(ctx, c.noRedir, http.MethodHead, url)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("%s: no redirect", url)
	}
	return loc, nil
}

// Download writes a URL to a new file at dst and returns its SHA-256.
func (c *Client) Download(ctx context.Context, url, dst string, limit int64) (string, int64, error) {
	resp, err := c.do(ctx, c.hc, http.MethodGet, url)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", 0, err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("%s: larger than %d bytes", url, limit)
	}
	if err != nil {
		os.Remove(dst)
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// SHA256 is the hex SHA-256 of data.
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// LatestTag is the tag of a GitHub repository's latest release, read from
// the redirect of /releases/latest: no API call, so no rate limit (a school
// network shares one address).
func (c *Client) LatestTag(ctx context.Context, repo string) (string, error) {
	loc, err := c.Redirect(ctx, GitHubURL()+"/"+repo+"/releases/latest")
	if err != nil {
		return "", err
	}
	return tagFromLocation(loc)
}

func tagFromLocation(loc string) (string, error) {
	i := strings.LastIndex(loc, "/releases/tag/")
	if i < 0 {
		return "", fmt.Errorf("no release (redirected to %s)", loc)
	}
	tag := loc[i+len("/releases/tag/"):]
	if j := strings.IndexAny(tag, "?#"); j >= 0 {
		tag = tag[:j]
	}
	if tag == "" {
		return "", fmt.Errorf("no release tag in %s", loc)
	}
	return tag, nil
}

// AssetURL is the download URL of a release asset.
func AssetURL(repo, tag, name string) string {
	return GitHubURL() + "/" + repo + "/releases/download/" + tag + "/" + name
}

var digestRe = regexp.MustCompile(`digest for ([^"]+)" type="button" value="sha256:([0-9a-f]{64})"`)

// AssetDigests are the SHA-256 digests GitHub shows for a release's assets,
// by asset name, from the release page's asset list (no API call). Empty
// when the page doesn't show them.
func (c *Client) AssetDigests(ctx context.Context, repo, tag string) (map[string]string, error) {
	b, err := c.Get(ctx, GitHubURL()+"/"+repo+"/releases/expanded_assets/"+tag, 8<<20)
	if err != nil {
		return nil, err
	}
	return ParseAssetDigests(string(b)), nil
}

// ParseAssetDigests reads the digests out of an expanded_assets page.
func ParseAssetDigests(html string) map[string]string {
	out := map[string]string{}
	for _, m := range digestRe.FindAllStringSubmatch(html, -1) {
		out[m[1]] = m[2]
	}
	return out
}

// ParseSHA256SUMS finds name's checksum in a sha256sum file.
func ParseSHA256SUMS(data, name string) string {
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && (f[1] == name || f[1] == "*"+name) && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// Short is a commit hash cut to 7 characters, for display.
func Short(sha string) string {
	if len(sha) > 7 && regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(sha) {
		return sha[:7]
	}
	return sha
}
