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
