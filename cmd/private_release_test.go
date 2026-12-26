package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/linuxsuren/http-downloader/pkg/installer"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type releaseRoundTrip func(*http.Request) (*http.Response, error)

func (f releaseRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCLIReleaseFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake gh uses a POSIX shell")
	}
	const asset = "https://github.com/org/app/releases/latest/download/tool.zip"
	for _, tc := range []struct {
		name, url                                              string
		status, threads                                        int
		web, missing, loggedOut, explicit, wantGH, wantSuccess bool
	}{
		{name: "direct", url: asset, status: 404, threads: 1, wantGH: true, wantSuccess: true},
		{name: "mirror", url: asset, status: 404, threads: 2, wantGH: true, wantSuccess: true},
		{name: "public", url: asset, status: 200, wantSuccess: true},
		{name: "forbidden", url: asset, status: 403},
		{name: "other host", url: "https://github.com.example/org/app/releases/latest/download/tool.zip", status: 404},
		{name: "not release", url: "https://github.com/org/app/archive/main.zip", status: 404},
		{name: "web", url: asset, status: 404, web: true},
		{name: "no gh", url: asset, status: 404, missing: true},
		{name: "logged out", url: asset, status: 404, loggedOut: true, wantGH: true},
		{name: "explicit token", url: asset, status: 404, explicit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			t.Setenv("GH_TOKEN", "")
			t.Setenv("GITHUB_TOKEN", "")
			if tc.explicit {
				t.Setenv("GH_TOKEN", "explicit")
			}
			calls := filepath.Join(dir, "calls")
			t.Setenv("GH_CALLS", calls)
			if !tc.missing {
				script := "#!/bin/sh\necho \"$*\" >> \"$GH_CALLS\"\necho fake-secret\n"
				if tc.loggedOut {
					script += "exit 1\n"
				}
				require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0755))
			}
			o := newCLIDownloadOption(context.Background())
			if tc.web {
				o = (&webServer{}).newInstallOption().downloadOption
			}
			o.fetcher = &installer.FakeFetcher{}
			o.Fetch, o.Thread, o.Mod = true, tc.threads, -1
			o.Output = filepath.Join(dir, "tool.zip")
			host := "github.com"
			if tc.name == "mirror" {
				host = "mirror.example"
				o.ProxyGitHub = host
			}
			cmd := &cobra.Command{}
			require.NoError(t, o.preRunE(cmd, []string{tc.url}))
			anonymous := 0
			o.RoundTripper = releaseRoundTrip(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				switch r.URL.Host {
				case "api.github.com":
					if tc.explicit {
						assert.Equal(t, "Bearer explicit", r.Header.Get("Authorization"))
						w.WriteHeader(404)
					} else if r.URL.Path == "/repos/org/app/releases/latest" {
						assert.Equal(t, "Bearer fake-secret", r.Header.Get("Authorization"))
						w.WriteString(`{"assets":[{"id":12,"name":"tool.zip"}]}`)
					} else {
						assert.Equal(t, "/repos/org/app/releases/assets/12", r.URL.Path)
						assert.Equal(t, "Bearer fake-secret", r.Header.Get("Authorization"))
						http.Redirect(w, r, "https://storage.example/release", 302)
					}
				case "storage.example":
					assert.Empty(t, r.Header.Get("Authorization"))
					http.ServeContent(w, r, "tool.zip", time.Time{}, strings.NewReader("binary data"))
				default:
					anonymous++
					if tc.url == asset {
						assert.Equal(t, host, r.URL.Host)
					}
					assert.Empty(t, r.Header.Get("Authorization"))
					w.WriteHeader(tc.status)
					w.WriteString("binary data")
				}
				return w.Result(), nil
			})
			err := o.runE(cmd, nil)
			if tc.wantSuccess {
				require.NoError(t, err)
				data, readErr := os.ReadFile(o.Output)
				require.NoError(t, readErr)
				assert.Equal(t, "binary data", string(data))
			} else {
				require.Error(t, err)
				assert.NotContains(t, err.Error(), "fake-secret")
				if !tc.explicit && tc.status == 404 {
					assert.ErrorContains(t, err, "status code: 404")
				}
			}
			if !tc.explicit {
				assert.Equal(t, 1, anonymous)
			}
			if tc.wantGH {
				data, readErr := os.ReadFile(calls)
				require.NoError(t, readErr)
				assert.Equal(t, "auth token --hostname github.com\n", string(data))
			} else {
				assert.NoFileExists(t, calls)
			}
		})
	}
}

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
