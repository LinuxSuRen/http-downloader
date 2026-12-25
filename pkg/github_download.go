package pkg

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/go-github/v29/github"
)

func githubToken() string {
	if token := strings.TrimSpace(os.Getenv("GH_TOKEN")); token != "" {
		return token
	}
	return strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
}

type releaseTransport struct {
	base   http.RoundTripper
	token  string
	binary bool
}

func (tr releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Only modify a clone, so net/http cannot copy the token on redirects.
	if tr.token != "" && req.Response == nil && req.URL.Scheme == "https" && req.URL.Host == "api.github.com" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+tr.token)
		if tr.binary {
			req.Header.Set("Accept", "application/octet-stream")
		}
	}
	return tr.base.RoundTrip(req)
}

// ResolveGitHubRelease returns an API asset URL and its authenticated transport.
// Unrelated URLs and anonymous downloads keep the caller's URL and transport.
func ResolveGitHubRelease(ctx context.Context, raw string, base http.RoundTripper, noProxy bool, timeout time.Duration) (string, http.RoundTripper, error) {
	token := githubToken()
	u, err := url.Parse(raw)
	if token == "" || err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil {
		return raw, base, nil
	}
	p := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(p) < 6 || p[2] != "releases" || p[0] == "" || p[1] == "" || p[len(p)-1] == "" {
		return raw, base, nil
	}
	latest := len(p) == 6 && p[3] == "latest" && p[4] == "download"
	if !latest && p[3] != "download" {
		return raw, base, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if base == nil {
		transport := &http.Transport{
			DialContext:         (&net.Dialer{Timeout: timeout}).DialContext,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
		if !noProxy {
			transport.Proxy = http.ProxyFromEnvironment
		}
		base = transport
	}
	tr := releaseTransport{base: base, token: token}
	repos := github.NewClient(&http.Client{Transport: tr, Timeout: timeout}).Repositories
	owner, repo, name := url.PathEscape(p[0]), url.PathEscape(p[1]), p[len(p)-1]
	var release *github.RepositoryRelease
	if latest {
		release, _, err = repos.GetLatestRelease(ctx, owner, repo)
	} else {
		tag := strings.Join(p[4:len(p)-1], "/")
		release, _, err = repos.GetReleaseByTag(ctx, owner, repo, url.PathEscape(tag))
	}
	if err != nil {
		return "", nil, fmt.Errorf("cannot read GitHub release for %s/%s; check the tag and token Contents read permission: %w", owner, repo, err)
	}
	for _, asset := range release.Assets {
		if asset.GetName() == name && asset.GetID() > 0 {
			tr.binary = true
			return fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/assets/%d", owner, repo, asset.GetID()), tr, nil
		}
	}
	return "", nil, fmt.Errorf("asset %q not found in %s/%s release %s", name, owner, repo, release.GetTagName())
}
