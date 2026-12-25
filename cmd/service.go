package cmd

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"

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
		"Use the system manager instead of the user manager (except for list, requires sudo)")

	cmd.AddCommand(
		opt.addCmd(),
		opt.listCmd(),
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

func (o *serviceOption) listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List systemd services added by hd",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			manager := o.manager()
			tools, err := manager.List()
			if err != nil {
				return fmt.Errorf("cannot list %s services: %w", manager.Scope, err)
			}
			if len(tools) == 0 {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "No %s services added by hd.\n", manager.Scope)
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "TOOL\tUNIT\tSCOPE")
			for _, name := range tools {
				fmt.Fprintf(w, "%s\t%s\t%s\n", name, systemd.UnitName(name), manager.Scope)
			}
			return w.Flush()
		},
	}
}

func (o *serviceOption) addCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "add <tool|absolute-path>",
		Short:   "Install and start an hd tool or a local executable as a systemd service",
		Example: "hd service add jcli --command \"server --port 8080\"",
		Args:    cobra.ExactArgs(1),
		RunE:    o.addRunE,
	}
	cmd.Flags().StringVar(&o.command, "command", "",
		"Command and arguments to run; saved to the tool record only for hd-managed tools")
	return cmd
}

func serviceName(target string) string {
	if filepath.IsAbs(target) {
		return filepath.Base(target)
	}
	return target
}

func (o *serviceOption) addRunE(cmd *cobra.Command, args []string) (err error) {
	target := args[0]
	name := serviceName(target)
	if strings.ContainsAny(name, "\r\n") || (!filepath.IsAbs(target) && filepath.Base(target) != target) {
		return fmt.Errorf("provide a tool name or an absolute executable path")
	}
	// An explicit path must not inherit or change a same-named tool's record.
	var tool *installer.InstalledPackage
	if !filepath.IsAbs(target) {
		tool, _ = installer.FindInstalledPackage(name)
	}
	command := strings.TrimSpace(o.command)
	var binPath string
	if tool != nil {
		binPath = findInstalledBinary(tool, o.execer)
		if command == "" {
			command = tool.LaunchCommand
		}
	} else {
		binPath, err = exec.LookPath(target)
	}
	if err != nil || binPath == "" {
		return fmt.Errorf("cannot find executable %q; check PATH and execute permissions", target)
	}
	argsForTool, splitErr := splitCommand(command, name)
	if splitErr != nil {
		return fmt.Errorf("the launch command of %s has unbalanced quotes", name)
	}
	if tool != nil && command != tool.LaunchCommand {
		tool.LaunchCommand = command
		if err = installer.RecordInstalledPackage(*tool); err != nil {
			return fmt.Errorf("cannot save the launch command: %w", err)
		}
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
			name := serviceName(args[0])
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
			name := serviceName(args[0])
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
			name := serviceName(args[0])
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
