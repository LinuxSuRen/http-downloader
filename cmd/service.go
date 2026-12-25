package cmd

import (
	"context"
	"fmt"
	"strings"

	fakeruntime "github.com/linuxsuren/go-fake-runtime"
	"github.com/linuxsuren/http-downloader/pkg/installer"
	"github.com/linuxsuren/http-downloader/pkg/systemd"
	"github.com/spf13/cobra"
)

func newServiceCmd(ctx context.Context) (cmd *cobra.Command) {
	opt := &serviceOption{execer: fakeruntime.NewDefaultExecer()}
	cmd = &cobra.Command{
		Use:     "service",
		Short:   "Manage an installed tool as a systemd service",
		Example: "hd service add jcli --command \"server --port 8080\"",
		GroupID: coreGroup.ID,
	}
	cmd.PersistentFlags().BoolVar(&opt.system, "system", false,
		"Use the system manager instead of the user manager, sudo is required")

	cmd.AddCommand(
		opt.addCmd(),
		opt.removeCmd(),
		opt.startCmd(),
		opt.stopCmd(),
		opt.restartCmd(),
		opt.statusCmd(),
		opt.enableCmd(),
		opt.disableCmd(),
	)
	return
}

type serviceOption struct {
	execer  fakeruntime.Execer
	system  bool
	command string
}

func (o *serviceOption) scope() systemd.Scope {
	if o.system {
		return systemd.ScopeSystem
	}
	return systemd.ScopeUser
}

func (o *serviceOption) manager() *systemd.Manager {
	return systemd.NewManager(o.execer, o.scope())
}

func (o *serviceOption) addCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "add <tool>",
		Short:   "Install and start a tool as a systemd service",
		Example: "hd service add jcli --command \"server --port 8080\"",
		Args:    cobra.ExactArgs(1),
		RunE:    o.addRunE,
	}
	cmd.Flags().StringVar(&o.command, "command", "",
		"The command and arguments passed to the tool, saved into the tool record when set")
	return cmd
}

func (o *serviceOption) addRunE(cmd *cobra.Command, args []string) (err error) {
	name := args[0]
	tool, _ := installer.FindInstalledPackage(name)
	if tool == nil {
		return fmt.Errorf("tool %s is not installed yet, run: hd install %s", name, name)
	}

	if command := strings.TrimSpace(o.command); command != "" {
		tool.LaunchCommand = command
		if err = installer.RecordInstalledPackage(*tool); err != nil {
			return fmt.Errorf("cannot save the launch command: %w", err)
		}
	}

	binPath := findInstalledBinary(tool, o.execer)
	if binPath == "" {
		return fmt.Errorf("cannot find the binary of %s, please reinstall it", name)
	}
	argsForTool, splitErr := splitCommand(tool.LaunchCommand, name)
	if splitErr != nil {
		return fmt.Errorf("the launch command of %s has unbalanced quotes", name)
	}

	if err = o.manager().Install(systemd.Config{Name: name, Binary: binPath, Args: argsForTool}); err != nil {
		return fmt.Errorf("failed to install the service: %w", err)
	}
	cmd.Printf("installed and started %s\n", systemd.UnitName(name))
	return
}

func (o *serviceOption) removeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <tool>",
		Short: "Stop, disable and remove the systemd service of a tool",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := o.manager().Remove(name); err != nil {
				return fmt.Errorf("failed to remove the service: %w", err)
			}
			cmd.Printf("removed %s\n", systemd.UnitName(name))
			return nil
		},
	}
}

func (o *serviceOption) startCmd() *cobra.Command {
	return o.simpleServiceCmd("start", "Start the systemd service of a tool",
		func(m *systemd.Manager, name string) error { return m.Start(name) })
}

func (o *serviceOption) stopCmd() *cobra.Command {
	return o.simpleServiceCmd("stop", "Stop the systemd service of a tool",
		func(m *systemd.Manager, name string) error { return m.Stop(name) })
}

func (o *serviceOption) restartCmd() *cobra.Command {
	return o.simpleServiceCmd("restart", "Restart the systemd service of a tool",
		func(m *systemd.Manager, name string) error { return m.Restart(name) })
}

func (o *serviceOption) enableCmd() *cobra.Command {
	return o.simpleServiceCmd("enable", "Enable and start the systemd service of a tool",
		func(m *systemd.Manager, name string) error { return m.Enable(name) })
}

func (o *serviceOption) disableCmd() *cobra.Command {
	return o.simpleServiceCmd("disable", "Stop and disable the systemd service of a tool",
		func(m *systemd.Manager, name string) error { return m.Disable(name) })
}

func (o *serviceOption) simpleServiceCmd(use, short string, fn func(*systemd.Manager, string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use + " <tool>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := fn(o.manager(), name); err != nil {
				return fmt.Errorf("failed to %s the service: %w", use, err)
			}
			cmd.Printf("%s %s\n", use, systemd.UnitName(name))
			return nil
		},
	}
}

func (o *serviceOption) statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status <tool>",
		Short: "Show the state of the systemd service of a tool",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			status, err := o.manager().Status(name)
			if err != nil {
				return fmt.Errorf("cannot read the service state: %w", err)
			}
			cmd.Printf("unit: %s\ninstalled: %v\nactive: %v\nenabled: %v\n",
				status.Unit, status.Installed, status.Active, status.Enabled)
			// the verbose status of an inactive unit exits non-zero, that is
			// not an error of the status command
			_ = o.manager().StatusText(name)
			return nil
		},
	}
}
