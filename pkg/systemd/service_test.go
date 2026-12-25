package systemd

import (
	"errors"
	"os"
	"os/exec"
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

func TestListManagedUnits(t *testing.T) {
	home := setTestHome(t)
	m := NewManager(nil, ScopeUser)
	tools, err := m.List()
	assert.NoError(t, err)
	assert.Empty(t, tools)
	dir := filepath.Join(home, ".config", "systemd", "user")
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, "hd-dir.service"), 0750))
	for file, contents := range map[string]string{
		"hd-other.service": "[Unit]\nDescription=other\n",
		"hd-copy.service":  "[Unit]\nDescription=original managed by hd\n",
		"hd-test.timer":    "[Unit]\nDescription=test managed by hd\n",
		"hd-z.service":     "[Unit]\nDescription=z managed by hd\n",
		"hd-a-b.service":   renderUnit(Config{Name: "a%b", Binary: "/bin/a%b"}, false),
	} {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(contents), 0644))
	}
	tools, err = m.List()
	assert.NoError(t, err)
	assert.Equal(t, []string{"a%b", "z"}, tools)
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
	assert.Equal(t, `"a\tb"`, escapeArg("a\tb"))
	assert.Equal(t, `"a\nb"`, escapeArg("a\nb"))
	assert.Equal(t, `"a\rb"`, escapeArg("a\rb"))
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

// the system scope writes the unit through a temp file and sudo, none of
// which touches /etc when the execer is faked
func TestInstallSystem(t *testing.T) {
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeSystem)
	err := manager.Install(Config{Name: "jcli", Binary: "/usr/local/bin/jcli", Args: []string{"server"}})
	assert.NoError(t, err)
}

// the lifecycle commands forward to systemctl, a fake execer returns no
// error so every verb succeeds
func TestLifecycleCommands(t *testing.T) {
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeUser)
	assert.NoError(t, manager.Start("jcli"))
	assert.NoError(t, manager.Stop("jcli"))
	assert.NoError(t, manager.Restart("jcli"))
	assert.NoError(t, manager.Enable("jcli"))
	assert.NoError(t, manager.Disable("jcli"))
}

func TestStateQueries(t *testing.T) {
	// a nil error means the queried state is true
	active, err := NewManager(&fakeruntime.FakeExecer{}, ScopeUser).IsActive("jcli")
	assert.NoError(t, err)
	assert.True(t, active)

	enabled, err := NewManager(&fakeruntime.FakeExecer{}, ScopeUser).IsEnabled("jcli")
	assert.NoError(t, err)
	assert.True(t, enabled)
}

// a non-zero exit of systemctl means the queried state is false, not an
// error, which is what is-active returns for an inactive unit
func TestStateQueriesInactive(t *testing.T) {
	exitErr := exec.Command("false").Run()
	manager := NewManager(&fakeruntime.FakeExecer{ExpectError: exitErr}, ScopeUser)

	active, err := manager.IsActive("jcli")
	assert.NoError(t, err)
	assert.False(t, active)

	enabled, err := manager.IsEnabled("jcli")
	assert.NoError(t, err)
	assert.False(t, enabled)
}

// a failure to run systemctl at all surfaces as an error
func TestStateQueriesUnavailable(t *testing.T) {
	manager := NewManager(&fakeruntime.FakeExecer{ExpectError: errors.New("no systemctl")}, ScopeUser)
	_, err := manager.IsActive("jcli")
	assert.Error(t, err)
}

func TestStatusAndStatusText(t *testing.T) {
	setTestHome(t)
	manager := NewManager(&fakeruntime.FakeExecer{}, ScopeUser)

	status, err := manager.Status("jcli")
	assert.NoError(t, err)
	assert.Equal(t, "hd-jcli.service", status.Unit)
	assert.False(t, status.Installed)
	assert.True(t, status.Active)
	assert.True(t, status.Enabled)

	assert.NoError(t, manager.StatusText("jcli"))
}

func TestExitCode(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, -1, exitCode(errors.New("boom")))
}
