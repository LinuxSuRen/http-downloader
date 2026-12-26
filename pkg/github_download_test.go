package pkg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeReleaseAPI func(*http.Request) *http.Response

func (f fakeReleaseAPI) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestReleaseDownloadUnchanged(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	check := func(raw string) {
		t.Helper()
		got, tr, err := ResolveGitHubRelease(context.Background(), raw, nil, false, 0)
		require.NoError(t, err)
		assert.Equal(t, raw, got)
		assert.Nil(t, tr)
	}
	check("https://github.com/org/app/releases/download/v1/tool.zip")
	t.Setenv("GH_TOKEN", "test-only")
	check("http://github.com/org/app/releases/download/v1/tool.zip")
	check("https://github.com.example/org/app/releases/download/v1/tool.zip")
	check("https://github.com/org/app/archive/refs/tags/v1.zip")
	check("https://github.com/org/app/releases/tag/v1/tool.zip")
}

func TestReleaseDownloadErrors(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "test-only")
	for _, code := range []int{401, 403, 404, 200} {
		api := fakeReleaseAPI(func(r *http.Request) *http.Response {
			assert.Equal(t, "Bearer test-only", r.Header.Get("Authorization"))
			w := httptest.NewRecorder()
			w.WriteHeader(code)
			w.WriteString(`{"assets":[]}`)
			return w.Result()
		})
		_, _, err := ResolveGitHubRelease(context.Background(), "https://github.com/org/app/releases/download/v1/tool.zip", api, false, 0)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "test-only")
		if code == 200 {
			assert.ErrorContains(t, err, "tool.zip")
		} else {
			assert.ErrorContains(t, err, "Contents")
		}
	}
}

func TestAuthenticatedReleaseVersions(t *testing.T) {
	t.Setenv("GH_TOKEN", "test-only")
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = fakeReleaseAPI(func(r *http.Request) *http.Response {
		assert.Equal(t, "Bearer test-only", r.Header.Get("Authorization"))
		w := httptest.NewRecorder()
		if r.URL.Path == "/repos/org/app/releases/latest" {
			w.WriteString(`{"tag_name":"v1"}`)
		} else {
			w.WriteString(`[]`)
		}
		return w.Result()
	})
	client := ReleaseClient{Org: "org", Repo: "app"}
	client.Init()
	latest, err := client.GetLatestAsset(false)
	require.NoError(t, err)
	assert.Equal(t, "v1", latest.TagName)
	_, err = client.GetLatestAsset(true)
	assert.ErrorContains(t, err, "no GitHub releases")
	_, err = client.ListReleases("org", "app", 10)
	assert.NoError(t, err)
}

func TestReleaseVersionFallback(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, tc := range []struct {
		name                    string
		status                  int
		token                   string
		wantCalls, wantRequests int
	}{
		{"private", 404, "test", 1, 2},
		{"no credentials", 404, "", 1, 1},
		{"forbidden", 403, "test", 0, 1},
		{"public", 200, "test", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, requests := 0, 0
			auth := &ReleaseAuth{Fallback: func() string { calls++; return tc.token }}
			http.DefaultTransport = fakeReleaseAPI(func(r *http.Request) *http.Response {
				requests++
				w := httptest.NewRecorder()
				if requests == 1 {
					assert.Empty(t, r.Header.Get("Authorization"))
					w.WriteHeader(tc.status)
				} else {
					assert.Equal(t, "Bearer test", r.Header.Get("Authorization"))
				}
				w.WriteString(`{"tag_name":"v2","assets":[{"name":"app.zip","id":12}]}`)
				return w.Result()
			})
			client := ReleaseClient{Org: "org", Repo: "app", Auth: auth}
			client.Init()
			latest, err := client.GetLatestAsset(false)
			assert.Equal(t, tc.wantRequests, requests)
			if tc.status != 200 && tc.wantRequests == 1 {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "v2", latest.TagName)
			}
			raw := "https://github.com/org/app/releases/download/v2/app.zip"
			resolved, _, err := auth.Resolve(context.Background(), raw, http.DefaultTransport, false, 0, false)
			require.NoError(t, err)
			if tc.wantRequests == 2 {
				assert.Equal(t, "https://api.github.com/repos/org/app/releases/assets/12", resolved)
			} else {
				assert.Equal(t, raw, resolved)
			}
			assert.Equal(t, tc.wantCalls, calls)
		})
	}
}
