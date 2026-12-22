package systemd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	fakeruntime "github.com/linuxsuren/go-fake-runtime"
	"github.com/mitchellh/go-homedir"
	"github.com/stretchr/testify/assert"
)

func setTestHome(t *testing.T) string {
	t.Helper()
	tmpHome := t.TempDir()
	old := homedir.DisableCache
	homedir.DisableCache = true
	t.Setenv("HOME", tmpHome)
	t.Cleanup(func() { homedir.DisableCache = old })
	return tmpHome
}

func TestUnitName(t *testing.T) {
	assert.Equal(t, "hd-jcli.service", UnitName("jcli"))
	assert.Equal(t, "hd-my-tool-x.service", UnitName("my tool/x"))
	assert.Equal(t, "hd-a-b.service", UnitName("a%b"))
}

func TestEscapeArg(t *testing.T) {
	assert.Equal(t, `"plain"`, escapeArg("plain"))
	assert.Equal(t, `"server --port 8080"`, escapeArg("server --port 8080"))
	assert.Equal(t, `"100%%"`, escapeArg("100%"))
	assert.Equal(t, `"a\"b"`, escapeArg(`a"b`))
	assert.Equal(t, `"a\\b"`, escapeArg(`a\b`))
}

func TestEscapeSpecifiers(t *testing.T) {
	assert.Equal(t, "100%% done", escapeSpecifiers("100% done"))
}

func TestRenderUnitUser(t *testing.T) {
	unit := renderUnit(Config{Name: "jcli", Binary: "/usr/local/bin/jcli", Args: []string{"server", "--port 8080"}}, false)
	assert.Contains(t, unit, "Description=jcli managed by hd\n")
	assert.Contains(t, unit, "ExecStart=\"/usr/local/bin/jcli\" \"server\" \"--port 8080\"\n")
	assert.Contains(t, unit, "WantedBy=default.target\n")
	assert.NotContains(t, unit, "multi-user.target")
}

func TestRenderUnitSystem(t *testing.T) {
	unit := renderUnit(Config{Name: "jcli", Binary: "/usr/local/bin/jcli", Args: []string{"server"}}, true)
	assert.Contains(t, unit, "WantedBy=multi-user.target\n")
	assert.NotContains(t, unit, "default.target")
}

func TestRenderUnitNoArgs(t *testing.T) {
	unit := renderUnit(Config{Name: "jcli", Binary: "/usr/local/bin/jcli"}, false)
	assert.Contains(t, unit, "ExecStart=\"/usr/local/bin/jcli\"\n")
}

func TestUnitPathUser(t *testing.T) {
	home := setTestHome(t)
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeUser)
	path, err := manager.unitPath("jcli")
	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".config", "systemd", "user", "hd-jcli.service"), path)
}

func TestUnitPathSystem(t *testing.T) {
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeSystem)
	path, err := manager.unitPath("jcli")
	assert.NoError(t, err)
	assert.Equal(t, "/etc/systemd/system/hd-jcli.service", path)
}

func TestNewManagerDefaultsToUser(t *testing.T) {
	assert.Equal(t, ScopeUser, NewManager(&fakeruntime.FakeExecer{}, "").Scope)
	assert.Equal(t, ScopeSystem, NewManager(&fakeruntime.FakeExecer{}, ScopeSystem).Scope)
}

func TestInstallUser(t *testing.T) {
	home := setTestHome(t)
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeUser)
	err := manager.Install(Config{Name: "jcli", Binary: "/usr/local/bin/jcli", Args: []string{"server"}})
	assert.NoError(t, err)

	path := filepath.Join(home, ".config", "systemd", "user", "hd-jcli.service")
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Contains(t, string(data), "ExecStart=\"/usr/local/bin/jcli\" \"server\"\n")
	assert.True(t, manager.IsInstalled("jcli"))
}

func TestRemoveUser(t *testing.T) {
	setTestHome(t)
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeUser)
	assert.NoError(t, manager.Install(Config{Name: "jcli", Binary: "/usr/local/bin/jcli"}))
	assert.True(t, manager.IsInstalled("jcli"))

	assert.NoError(t, manager.Remove("jcli"))
	assert.False(t, manager.IsInstalled("jcli"))

	// removing an absent unit is a no-op
	assert.NoError(t, manager.Remove("jcli"))
}

func TestRemoveSystemUsesSudo(t *testing.T) {
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeSystem)
	assert.NoError(t, manager.Remove("jcli"))
}

func TestExitCode(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, -1, exitCode(errors.New("boom")))
}
