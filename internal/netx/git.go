package netx

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/sys"
)

var gitEnv = []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true", "GIT_SSH_COMMAND=ssh -o BatchMode=yes", "LC_ALL=C"}

var githubRepoRe = regexp.MustCompile(`^(?:https://|git@|ssh://git@)github\.com[:/]([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

// HTTPSRemote turns a GitHub SSH remote (git@github.com:owner/repo.git)
// into its HTTPS URL: asking it needs no key, which a systemd timer has
// no agent for.
func HTTPSRemote(url string) string {
	if m := githubRepoRe.FindStringSubmatch(url); m != nil {
		return GitURL(m[1])
	}
	return url
}

// RemoteHead is the commit a repository's HEAD points to. Over HTTPS it's
// one request on the shared connection (git's smart HTTP ref list); other
// URLs go through `git ls-remote`. Nothing is cloned.
func (c *Client) RemoteHead(ctx context.Context, url string) (string, error) {
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		b, err := c.Get(ctx, strings.TrimSuffix(url, "/")+"/info/refs?service=git-upload-pack", 16<<20)
		if err != nil {
			return "", err
		}
		return ParseRefsHead(b)
	}
	return lsRemote(ctx, url)
}

// ParseRefsHead finds HEAD in a smart HTTP ref advertisement (pkt-lines).
func ParseRefsHead(b []byte) (string, error) {
	for len(b) >= 4 {
		n, err := strconv.ParseUint(string(b[:4]), 16, 16)
		if err != nil {
			return "", fmt.Errorf("bad ref list from the server")
		}
		if n == 0 {
			b = b[4:]
			continue
		}
		if int(n) > len(b) || n < 4 {
			return "", fmt.Errorf("truncated ref list from the server")
		}
		line := string(b[4:n])
		b = b[n:]
		line, _, _ = strings.Cut(line, "\x00")
		line = strings.TrimRight(line, "\n")
		sha, ref, ok := strings.Cut(line, " ")
		if ok && ref == "HEAD" && len(sha) == 40 {
			return sha, nil
		}
	}
	return "", fmt.Errorf("the repository has no HEAD")
}

func lsRemote(ctx context.Context, url string) (string, error) {
	var last sys.Result
	for attempt := 0; attempt < 2; attempt++ {
		last = sys.Run(ctx, sys.Cmd{Name: "git", Args: []string{"ls-remote", url, "HEAD"}, Env: gitEnv, Timeout: 30 * time.Second})
		if last.OK() {
			if f := strings.Fields(last.Stdout); len(f) >= 1 && len(f[0]) == 40 {
				return f[0], nil
			}
			return "", fmt.Errorf("%s has no HEAD", url)
		}
		if ctx.Err() != nil {
			break
		}
	}
	if last.Err != nil {
		return "", last.Err
	}
	return "", fmt.Errorf("git ls-remote %s: %s", url, sys.FirstLine(last.Stderr))
}

// Clone makes a shallow clone of url's HEAD in dir and returns its commit.
func Clone(ctx context.Context, url, dir string) (string, error) {
	r := sys.Run(ctx, sys.Cmd{Name: "git", Args: []string{"clone", "-q", "--depth", "1", url, dir}, Env: gitEnv, Timeout: 120 * time.Second})
	if !r.OK() {
		if r.Err != nil {
			return "", r.Err
		}
		return "", fmt.Errorf("git clone %s: %s", url, sys.FirstLine(r.Stderr))
	}
	head := sys.Run(ctx, sys.Cmd{Name: "git", Args: []string{"-C", dir, "rev-parse", "HEAD"}, Timeout: 10 * time.Second})
	if !head.OK() {
		return "", fmt.Errorf("git rev-parse in %s failed", dir)
	}
	return strings.TrimSpace(head.Stdout), nil
}
