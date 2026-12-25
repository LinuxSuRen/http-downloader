package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	fakeruntime "github.com/linuxsuren/go-fake-runtime"
	"github.com/linuxsuren/http-downloader/pkg/installer"
	"github.com/linuxsuren/http-downloader/pkg/systemd"
	"github.com/mitchellh/go-homedir"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedServiceTool prepares a temp home and records an installed tool with a
// real binary, so the service commands resolve it without touching PATH.
func seedServiceTool(t *testing.T) (home, bin string) {
	t.Helper()
	home = t.TempDir()
	old := homedir.DisableCache
	homedir.DisableCache = true
	t.Setenv("HOME", home)
	t.Cleanup(func() { homedir.DisableCache = old })

	bin = filepath.Join(home, "bin", "fake-cli")
	assert.NoError(t, os.MkdirAll(filepath.Dir(bin), 0750))
	assert.NoError(t, os.WriteFile(bin, []byte("bin"), 0750))
	assert.NoError(t, installer.RecordInstalledPackage(installer.InstalledPackage{
		Name:            "fake-cli",
		Org:             "fake-org",
		Repo:            "fake-cli",
		Version:         "v1.0.0",
		Binaries:        []string{bin},
		TargetDirectory: filepath.Dir(bin),
	}))
	return
}

func TestServiceAddRunE(t *testing.T) {
	home, _ := seedServiceTool(t)
	opt := &serviceOption{execer: &fakeruntime.FakeExecer{}, command: "server --port 8080"}

	cmd := &cobra.Command{Use: "hd"}
	output := &bytes.Buffer{}
	cmd.SetOut(output)

	assert.NoError(t, opt.addRunE(cmd, []string{"fake-cli"}))
	assert.Contains(t, output.String(), "hd-fake-cli.service")

	// the launch command was persisted to the record
	tool, _ := installer.FindInstalledPackage("fake-cli")
	assert.Equal(t, "server --port 8080", tool.LaunchCommand)

	// the unit file was written with the binary and the split arguments
	unit := filepath.Join(home, ".config", "systemd", "user", "hd-fake-cli.service")
	content, err := os.ReadFile(unit)
	assert.NoError(t, err)
	assert.Contains(t, string(content), "ExecStart=")
	assert.Contains(t, string(content), `"server" "--port" "8080"`)
}

func TestServiceAddRunEToolNotFound(t *testing.T) {
	home := setServiceTestHome(t)
	t.Setenv("PATH", home)
	nonExecutable := filepath.Join(home, "not-executable")
	require.NoError(t, os.WriteFile(nonExecutable, nil, 0600))
	opt := &serviceOption{execer: &fakeruntime.FakeExecer{}}
	for _, target := range []string{"missing", nonExecutable, home} {
		err := opt.addRunE(&cobra.Command{}, []string{target})
		assert.ErrorContains(t, err, "cannot find executable")
	}
	assert.NoDirExists(t, filepath.Join(home, ".config", "systemd"))
}

func TestServiceAddExternalExecutable(t *testing.T) {
	home := setServiceTestHome(t)
	t.Setenv("PATH", home)
	bin := filepath.Join(home, "compose-installer")
	require.NoError(t, os.WriteFile(bin, nil, 0755))
	opt := &serviceOption{execer: &fakeruntime.FakeExecer{}}
	cmd := &cobra.Command{}
	unit := filepath.Join(home, ".config", "systemd", "user", "hd-compose-installer.service")
	require.NoError(t, opt.addRunE(cmd, []string{"compose-installer"}))
	content, err := os.ReadFile(unit)
	require.NoError(t, err)
	assert.Contains(t, string(content), `ExecStart="`+bin+`"`+"\n")
	list := newServiceCmd(nil)
	var out bytes.Buffer
	list.SetOut(&out)
	list.SetArgs([]string{"list"})
	require.NoError(t, list.Execute())
	assert.Contains(t, out.String(), "hd-compose-installer.service")
	assert.Contains(t, out.String(), "user")
	require.NoError(t, opt.removeCmd().RunE(cmd, []string{bin}))
	out.Reset()
	require.NoError(t, list.Execute())
	assert.Contains(t, out.String(), "No user services added by hd")
	assert.NoFileExists(t, unit)
	assert.FileExists(t, bin)
	opt.command = `server --config "my config"`
	require.NoError(t, opt.addRunE(cmd, []string{"compose-installer"}))
	content, err = os.ReadFile(unit)
	require.NoError(t, err)
	assert.Contains(t, string(content), `ExecStart="`+bin+`" "server" "--config" "my config"`)
	assert.NoFileExists(t, filepath.Join(home, ".config", "hd-installed.yaml"))
}

func TestServiceExplicitPathOverridesRecord(t *testing.T) {
	home, _ := seedServiceTool(t)
	bin := filepath.Join(home, "fake-cli")
	require.NoError(t, os.WriteFile(bin, nil, 0755))
	opt := &serviceOption{execer: &fakeruntime.FakeExecer{}, command: "serve"}
	require.NoError(t, opt.addRunE(&cobra.Command{}, []string{bin}))
	content, err := os.ReadFile(filepath.Join(home, ".config", "systemd", "user", "hd-fake-cli.service"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `ExecStart="`+bin+`" "serve"`)
	tool, _ := installer.FindInstalledPackage("fake-cli")
	require.NotNil(t, tool)
	assert.Empty(t, tool.LaunchCommand)
}

func TestServiceAddRunEInvalidCommand(t *testing.T) {
	seedServiceTool(t)
	tool, _ := installer.FindInstalledPackage("fake-cli")
	tool.LaunchCommand = "server 'unclosed"
	assert.NoError(t, installer.RecordInstalledPackage(*tool))

	opt := &serviceOption{execer: &fakeruntime.FakeExecer{}}
	err := opt.addRunE(&cobra.Command{Use: "hd"}, []string{"fake-cli"})
	assert.ErrorContains(t, err, "unbalanced quotes")
}

// the thin service commands only drive the systemd manager, a fake execer
// keeps them from touching the real systemctl
func TestServiceSimpleCommands(t *testing.T) {
	setServiceTestHome(t)
	o := &serviceOption{execer: &fakeruntime.FakeExecer{}}
	commands := map[string]func() *cobra.Command{
		"start":   o.startCmd,
		"stop":    o.stopCmd,
		"restart": o.restartCmd,
		"enable":  o.enableCmd,
		"disable": o.disableCmd,
		"remove":  o.removeCmd,
		"status":  o.statusCmd,
	}
	for name, ctor := range commands {
		sub := ctor()
		output := &bytes.Buffer{}
		sub.SetOut(output)
		assert.NoError(t, sub.RunE(sub, []string{"fake-cli"}), name)
	}
}

func TestServiceScopeParsing(t *testing.T) {
	assert.Equal(t, systemd.ScopeUser, serviceScope(""))
	assert.Equal(t, systemd.ScopeUser, serviceScope("user"))
	assert.Equal(t, systemd.ScopeSystem, serviceScope("system"))
	assert.Equal(t, systemd.ScopeSystem, serviceScope(" SYSTEM "))
}

func setServiceTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	old := homedir.DisableCache
	homedir.DisableCache = true
	t.Setenv("HOME", home)
	t.Cleanup(func() { homedir.DisableCache = old })
	return home
}
