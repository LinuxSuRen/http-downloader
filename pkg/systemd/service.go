// Package systemd installs and controls an installed tool as a systemd
// service. Both user and system scopes are supported: the user scope writes
// the unit under ~/.config/systemd/user and talks to systemctl --user, the
// system scope writes under /etc/systemd/system and runs the commands with
// sudo.
package systemd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	fakeruntime "github.com/linuxsuren/go-fake-runtime"
	"github.com/mitchellh/go-homedir"
)

// Scope selects where the unit lives and how systemctl is invoked.
type Scope string

const (
	// ScopeUser installs the unit in the user manager, no sudo is needed.
	ScopeUser Scope = "user"
	// ScopeSystem installs the unit in the system manager, sudo is needed.
	ScopeSystem Scope = "system"
)

// Config describes the systemd unit of an installed tool.
type Config struct {
	Name   string
	Binary string
	Args   []string
}

// Manager installs and controls the systemd unit of an installed tool.
type Manager struct {
	Execer fakeruntime.Execer
	Scope  Scope
}

// NewManager returns a manager for the given scope, an unknown scope falls
// back to the user manager.
func NewManager(execer fakeruntime.Execer, scope Scope) *Manager {
	if scope != ScopeSystem {
		scope = ScopeUser
	}
	return &Manager{Execer: execer, Scope: scope}
}

// Status is the API view of a managed service.
type Status struct {
	Unit      string `json:"unit"`
	Scope     Scope  `json:"scope"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Enabled   bool   `json:"enabled"`
}

// UnitName turns a tool name into a valid systemd unit name. Characters
// which are not allowed in a unit name become dashes.
func UnitName(tool string) string {
	var b strings.Builder
	b.WriteString("hd-")
	for _, r := range tool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == ':', r == '@':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	b.WriteString(".service")
	return b.String()
}

// unitDir returns the directory which holds the unit files of the scope.
func (m *Manager) unitDir() (string, error) {
	if m.Scope == ScopeSystem {
		return "/etc/systemd/system", nil
	}
	home, err := homedir.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// unitPath returns the absolute path of the unit file of a tool.
func (m *Manager) unitPath(tool string) (string, error) {
	dir, err := m.unitDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, UnitName(tool)), nil
}

const managedSuffix = " managed by hd"

// List returns the tool names of units written by hd, including stopped and
// disabled services. Reading the unit files requires neither systemctl nor sudo.
func (m *Manager) List() ([]string, error) {
	dir, err := m.unitDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tools []string
	for _, entry := range entries {
		unit := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(unit, "hd-") || !strings.HasSuffix(unit, ".service") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, unit))
		if os.IsNotExist(err) {
			continue // removed since ReadDir
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "Description=") && strings.HasSuffix(line, managedSuffix) {
				name := strings.TrimSuffix(strings.TrimPrefix(line, "Description="), managedSuffix)
				name = strings.ReplaceAll(name, "%%", "%")
				if name != "" && UnitName(name) == unit {
					tools = append(tools, name)
				}
				break
			}
		}
	}
	return tools, nil
}

// Install writes the unit, reloads systemd and enables and starts it.
func (m *Manager) Install(cfg Config) (err error) {
	unit := UnitName(cfg.Name)
	content := renderUnit(cfg, m.Scope == ScopeSystem)

	if m.Scope == ScopeSystem {
		var tmp *os.File
		if tmp, err = os.CreateTemp("", "hd-*.service"); err != nil {
			return
		}
		defer os.Remove(tmp.Name()) // #nosec G703 -- best effort cleanup
		if _, err = tmp.WriteString(content); err != nil {
			_ = tmp.Close()
			return
		}
		if err = tmp.Close(); err != nil {
			return
		}

		var unitPath string
		if unitPath, err = m.unitPath(cfg.Name); err != nil {
			return
		}
		if err = m.Execer.RunCommandWithSudo("install", "-m", "0644", tmp.Name(), unitPath); err != nil {
			return
		}
		if err = m.Execer.RunCommandWithSudo("systemctl", "daemon-reload"); err != nil {
			return
		}
		return m.Execer.RunCommandWithSudo("systemctl", "enable", "--now", unit)
	}

	var dir string
	if dir, err = m.unitDir(); err != nil {
		return
	}
	if err = os.MkdirAll(dir, 0750); err != nil {
		return
	}
	var unitPath string
	if unitPath, err = m.unitPath(cfg.Name); err != nil {
		return
	}
	if err = os.WriteFile(unitPath, []byte(content), 0644); err != nil {
		return
	}
	if err = m.runSystemctl("daemon-reload"); err != nil {
		return
	}
	return m.runSystemctl("enable", "--now", unit)
}

// Remove stops, disables and deletes the unit of a tool.
func (m *Manager) Remove(tool string) (err error) {
	unit := UnitName(tool)
	// stopping a unit which is not active is a non-zero exit, ignore it
	_ = m.runSystemctl("disable", "--now", unit)

	var unitPath string
	if unitPath, err = m.unitPath(tool); err != nil {
		return
	}
	if m.Scope == ScopeSystem {
		if err = m.Execer.RunCommandWithSudo("rm", "-f", unitPath); err != nil {
			return
		}
		return m.Execer.RunCommandWithSudo("systemctl", "daemon-reload")
	}
	if err = os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return
	}
	return m.runSystemctl("daemon-reload")
}

// Start starts the unit of a tool.
func (m *Manager) Start(tool string) error {
	return m.runSystemctl("start", UnitName(tool))
}

// Stop stops the unit of a tool.
func (m *Manager) Stop(tool string) error {
	return m.runSystemctl("stop", UnitName(tool))
}

// Restart restarts the unit of a tool.
func (m *Manager) Restart(tool string) error {
	return m.runSystemctl("restart", UnitName(tool))
}

// Enable enables and starts the unit of a tool.
func (m *Manager) Enable(tool string) error {
	return m.runSystemctl("enable", "--now", UnitName(tool))
}

// Disable stops and disables the unit of a tool.
func (m *Manager) Disable(tool string) error {
	return m.runSystemctl("disable", "--now", UnitName(tool))
}

// IsInstalled reports whether the unit file of a tool exists.
func (m *Manager) IsInstalled(tool string) bool {
	path, err := m.unitPath(tool)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// IsActive reports whether the unit is currently active.
func (m *Manager) IsActive(tool string) (bool, error) {
	return m.queryState("is-active", tool)
}

// IsEnabled reports whether the unit is enabled.
func (m *Manager) IsEnabled(tool string) (bool, error) {
	return m.queryState("is-enabled", tool)
}

// Status collects the installed, active and enabled state of a tool.
func (m *Manager) Status(tool string) (Status, error) {
	active, err := m.IsActive(tool)
	if err != nil {
		return Status{}, err
	}
	enabled, err := m.IsEnabled(tool)
	if err != nil {
		return Status{}, err
	}
	return Status{
		Unit:      UnitName(tool),
		Scope:     m.Scope,
		Installed: m.IsInstalled(tool),
		Active:    active,
		Enabled:   enabled,
	}, nil
}

// StatusText prints the human readable systemctl status of a tool to stdout.
func (m *Manager) StatusText(tool string) error {
	if m.Scope == ScopeSystem {
		return m.Execer.RunCommandWithSudo("systemctl", "status", UnitName(tool))
	}
	return m.Execer.RunCommand("systemctl", "--user", "status", UnitName(tool))
}

// queryState runs a boolean systemctl query such as is-active or is-enabled.
// A non-zero exit means the queried state is false, only a failure to run
// systemctl at all is returned as an error.
func (m *Manager) queryState(verb, tool string) (bool, error) {
	err := m.runSystemctl(verb, UnitName(tool))
	if err == nil {
		return true, nil
	}
	if exitCode(err) != -1 {
		return false, nil
	}
	return false, err
}

// runSystemctl runs a systemctl command, with sudo in the system scope.
func (m *Manager) runSystemctl(args ...string) error {
	if m.Scope == ScopeSystem {
		return m.Execer.RunCommandWithSudo("systemctl", args...)
	}
	_, err := m.Execer.RunCommandAndReturn("systemctl", "", append([]string{"--user"}, args...)...)
	return err
}

// renderUnit renders the unit file of a tool.
func renderUnit(cfg Config, system bool) string {
	wantedBy := "default.target"
	if system {
		wantedBy = "multi-user.target"
	}

	execStart := make([]string, 0, len(cfg.Args)+1)
	execStart = append(execStart, escapeArg(cfg.Binary))
	for _, arg := range cfg.Args {
		execStart = append(execStart, escapeArg(arg))
	}

	return strings.Join([]string{
		"[Unit]",
		"Description=" + escapeSpecifiers(cfg.Name) + managedSuffix,
		"After=network.target",
		"",
		"[Service]",
		"Type=simple",
		"ExecStart=" + strings.Join(execStart, " "),
		"Restart=on-failure",
		"",
		"[Install]",
		"WantedBy=" + wantedBy,
		"",
	}, "\n")
}

// escapeArg quotes a single ExecStart argument: spaces stay literal inside
// the quotes, a backslash, quote and the systemd specifier are escaped.
func escapeArg(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '%':
			b.WriteString("%%")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		case '\t':
			b.WriteString("\\t")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// escapeSpecifiers doubles the percent sign, systemd expands %n and friends
// in unit string values, a literal percent must be written twice.
func escapeSpecifiers(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

// exitCode returns the exit code of a command which ran, -1 when the error
// is not an exit error, which means the command could not run at all.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
