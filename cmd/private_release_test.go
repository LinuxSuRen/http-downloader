package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type releaseRoundTrip func(*http.Request) (*http.Response, error)

func (f releaseRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPrivateReleaseDownload(t *testing.T) {
	t.Setenv("GH_TOKEN", "test-token")
	t.Setenv("GITHUB_TOKEN", "lower-priority")
	const content = "private binary payload"
	for _, tc := range []struct {
		path, api string
		threads   int
	}{
		{"download/cli/v1.0", "tags/cli%2Fv1.0", 1},
		{"latest/download", "latest", 2},
	} {
		t.Run(tc.path, func(t *testing.T) {
			o := &downloadOption{URL: "https://github.com/org/app/releases/" + tc.path + "/tool%20x.zip", Output: filepath.Join(t.TempDir(), "tool x.zip"), Mod: -1}
			o.ProxyGitHub = "mirror.example"
			o.Thread = tc.threads
			o.RoundTripper = releaseRoundTrip(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				if r.URL.Host == "storage.example" {
					assert.Empty(t, r.Header.Get("Authorization"))
					http.ServeContent(w, r, "tool.zip", time.Time{}, strings.NewReader(content))
					return w.Result(), nil
				}
				assert.Equal(t, "api.github.com", r.URL.Host)
				assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
				switch r.URL.EscapedPath() {
				case "/repos/org/app/releases/" + tc.api:
					w.WriteString(`{"assets":[{"id":1,"name":"other"},{"id":42,"name":"tool x.zip"}]}`)
				case "/repos/org/app/releases/assets/42":
					assert.Equal(t, "application/octet-stream", r.Header.Get("Accept"))
					if tc.threads > 1 {
						http.Redirect(w, r, "https://storage.example/file", http.StatusFound)
					} else {
						w.WriteString(content)
					}
				default:
					t.Errorf("unexpected request: %s", r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
				return w.Result(), nil
			})
			require.NoError(t, o.runE(&cobra.Command{}, nil))
			data, err := os.ReadFile(o.Output)
			require.NoError(t, err)
			assert.Equal(t, content, string(data))
		})
	}
}
