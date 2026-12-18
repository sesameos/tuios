package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/selfbin"
	"github.com/Gaurav-Gosain/tuios/internal/serverscope"
	"github.com/Gaurav-Gosain/tuios/internal/service"
	"github.com/Gaurav-Gosain/tuios/internal/session"
	"github.com/spf13/cobra"
)

const serviceOffEnv = "TUIOS_NO_SERVICE"

func serviceName() string { return service.Name(serverscope.Name()) }

func serviceSpec(binary string) (service.Spec, error) {
	if binary == "" {
		b, err := selfbin.Stable()
		if err != nil {
			return service.Spec{}, errfmt.Errorf("find the tuios binary: %w", err)
		}
		if b.Versioned {
			fmt.Fprintf(os.Stderr, "Warning: %s changes when tuios is upgraded, and the service keeps running the old build. Set [daemon] binary, or put tuios on PATH, or pass --binary with a path that stays the same.\n", b.Path)
		}
		binary = b.Path
	}
	if !filepath.IsAbs(binary) {
		return service.Spec{}, errfmt.Errorf("--binary must be an absolute path, not %q", binary)
	}
	if _, err := os.Stat(binary); err != nil {
		return service.Spec{}, errfmt.Errorf("--binary: %w", err)
	}
	socket, err := session.GetSocketPath()
	if err != nil {
		return service.Spec{}, err
	}
	manager, err := service.ManagerEnv()
	if err != nil {
		return service.Spec{}, err
	}
	home, _ := os.UserHomeDir()
	spec := service.Spec{
		Name:   serviceName(),
		Binary: binary,
		Shell:  os.Getenv("SHELL"),
		Socket: socket,
		Dir:    home,
		Env:    service.CarriedEnv(os.Getenv, manager),
	}
	if runtime.GOOS == "darwin" && isDaemonApp(defaultDaemonAppPath()) {
		spec.App = defaultDaemonAppPath()
	}
	return spec, nil
}

func unsupportedServiceError(err error) error {
	return &diagnosticError{
		What:  "tuios cannot install the daemon as a service on this machine.",
		Cause: err.Error() + ".",
		Fix:   "start the daemon from your own init system with the command 'tuios daemon --service'.",
		Err:   err,
	}
}

func newDaemonInstallServiceCommand() *cobra.Command {
	var dryRun bool
	var binary string
	cmd := &cobra.Command{
		Use:   "install-service",
		Short: "Start the daemon when you log in, or at boot on Linux",
		Long: `Install the daemon as a service of your user: a systemd user unit on
Linux, a launchd agent on macOS, a Task Scheduler task on Windows. A crash
starts the daemon again. A daemon that runs now continues, and moves under
the service when it starts again. See docs/SESSIONS.md.`,
		Example: `  tuios daemon install-service
  tuios daemon install-service --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInstallService(cmd.OutOrStdout(), binary, dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show the service file and change nothing")
	cmd.Flags().StringVar(&binary, "binary", "", "The tuios the service runs (default [daemon] binary, else the tuios on PATH when it is this tuios)")
	return cmd
}

func runInstallService(out io.Writer, binary string, dryRun bool) error {
	if err := session.CheckSocketEnv(); err != nil {
		return err
	}
	spec, err := serviceSpec(binary)
	if errors.Is(err, service.ErrUnsupported) {
		return unsupportedServiceError(err)
	}
	if err != nil {
		return err
	}
	path, text, err := service.Render(spec)
	if errors.Is(err, service.ErrUnsupported) {
		return unsupportedServiceError(err)
	}
	if err != nil {
		return err
	}
	if dryRun {
		fmt.Fprintf(out, "# %s\n%s", path, text)
		return nil
	}
	running := session.IsDaemonRunning()
	if err := service.Install(spec, !running); err != nil {
		return &diagnosticError{
			What: "The service could not be installed: " + err.Error() + ".",
			Fix:  "run 'tuios daemon install-service --dry-run' to see the file, and check the service manager.",
			Err:  err,
		}
	}
	fmt.Fprintf(out, "Installed the service %s (%s). It runs %s.\n", spec.Name, path, spec.Binary)
	if running {
		fmt.Fprintf(out, "A daemon runs now outside the service. It moves under the service when it starts again. To move it now, run: %s. This stops the programs in its panes.\n", serverCommand("restart-server"))
	} else {
		fmt.Fprintln(out, "The service started the daemon.")
	}
	writeLingerAdvice(out, service.Get(spec.Name))
	return nil
}

func writeLingerAdvice(out io.Writer, st service.Status) {
	if !service.UsesLinger() || st.Linger {
		return
	}
	fmt.Fprintf(out, "Linger is off. The daemon stops when you log out, and does not start at boot. To turn linger on, run: loginctl enable-linger %[1]s. If that fails, run: sudo loginctl enable-linger %[1]s\n", st.User)
}

func defaultServiceUnitSocket() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	dir := "%t/tuios"
	if name := serverscope.Name(); name != "" {
		dir = serverscope.SocketDir(dir)
	}
	return dir + "/tuios.sock"
}

func newDaemonServiceUnitCommand() *cobra.Command {
	var binary, shell, socket string
	var args, env []string
	cmd := &cobra.Command{
		Use:   "service-unit",
		Short: "Print the daemon service install-service writes, from flags alone",
		Long: `Print the service file 'tuios daemon install-service' writes, for the binary,
shell, socket, environment and daemon arguments given as flags. It asks no
service manager, reads no file and writes none, so a package build or a
configuration module (a Nix module, a provisioning tool) generates the same
unit install-service would.

On Linux --socket may name the runtime folder with systemd's %t and the home
folder with %h. The default is %t/tuios/tuios.sock, the socket of the default
daemon, or the socket of the server --server names. A client that finds the
unit in systemd's user unit path starts the daemon through it when its
socket is the one the unit names.`,
		Example: `  tuios daemon service-unit --binary /nix/store/...-tuios/bin/tuios --shell /nix/store/...-bash/bin/bash`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !filepath.IsAbs(binary) {
				return errfmt.Errorf("--binary must be an absolute path, not %q", binary)
			}
			for _, kv := range env {
				if k, _, ok := strings.Cut(kv, "="); !ok || k == "" {
					return errfmt.Errorf("--env %q: want NAME=VALUE", kv)
				}
			}
			if name := serverscope.Name(); name != "" {
				env = append([]string{"TUIOS_SERVER=" + name}, env...)
			}
			text, err := service.Unit(service.Spec{
				Name: serviceName(), Binary: binary, Shell: shell, Socket: socket, Env: env, Args: args,
			})
			if errors.Is(err, service.ErrUnsupported) {
				return unsupportedServiceError(err)
			}
			if err != nil {
				return err
			}
			_, err = io.WriteString(cmd.OutOrStdout(), text)
			return err
		},
	}
	cmd.Flags().StringVar(&binary, "binary", "", "The absolute path of the tuios the service runs (required)")
	cmd.Flags().StringVar(&shell, "shell", "", "The login shell the daemon starts through (default /bin/sh)")
	cmd.Flags().StringVar(&socket, "socket", defaultServiceUnitSocket(), "The socket the daemon serves, named in the unit")
	cmd.Flags().StringArrayVar(&env, "env", nil, "A variable the unit sets for the daemon, NAME=VALUE. Repeatable")
	cmd.Flags().StringArrayVar(&args, "arg", nil, "An argument for tuios daemon, after --service. Repeatable")
	_ = cmd.MarkFlagRequired("binary")
	return cmd
}

func newDaemonUninstallServiceCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall-service",
		Short: "Remove the daemon service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			name := serviceName()
			if !service.Get(name).Installed {
				fmt.Fprintf(out, "The service %s is not installed.\n", name)
				return nil
			}
			if err := service.Uninstall(name); err != nil {
				return errfmt.Errorf("remove the service %s: %w", name, err)
			}
			fmt.Fprintf(out, "Removed the service %s.\n", name)
			fmt.Fprintln(out, "A daemon that runs now continues. New daemons start without the service.")
			return nil
		},
	}
}

type serviceReport struct {
	service.Status
	DaemonPID    int  `json:"daemon_pid,omitzero"`
	UnderService bool `json:"under_service"`
}

func newDaemonServiceStatusCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "service-status",
		Short: "Show the daemon service and whether the daemon runs under it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep := serviceReport{Status: service.Get(serviceName())}
			if session.IsDaemonRunning() {
				rep.DaemonPID = session.GetDaemonPID()
			}
			rep.UnderService = rep.DaemonPID != 0 && rep.DaemonPID == rep.PID
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}
			writeServiceStatus(out, rep)
			return nil
		},
	}
	addJSONFlag(cmd, &asJSON, "Print the status as JSON")
	return cmd
}

func writeServiceStatus(out io.Writer, rep serviceReport) {
	st := rep.Status
	switch {
	case !st.Supported:
		fmt.Fprintln(out, "This machine has no service manager that tuios knows.")
	case !st.Installed:
		fmt.Fprintf(out, "The service %s is not installed. To install it, run: %s\n", st.Name, serverCommand("daemon install-service"))
	default:
		fmt.Fprintf(out, "Service: %s, enabled %t, state %s\nFile:    %s\nRuns:    %s\n", st.Name, st.Enabled, st.Detail, st.File, st.Binary)
	}
	where := "not running"
	if rep.DaemonPID != 0 {
		where = fmt.Sprintf("PID %d, under the service %t", rep.DaemonPID, rep.UnderService)
	}
	fmt.Fprintf(out, "Daemon:  %s\n", where)
	if st.Installed {
		writeLingerAdvice(out, st)
	}
}

func startDaemonThroughService() bool {
	if os.Getenv(serviceOffEnv) == "1" {
		return false
	}
	socket, err := session.GetSocketPath()
	if err != nil {
		return false
	}
	name := serviceName()
	if !service.Serves(name, socket) {
		return false
	}
	if st := service.Get(name); st.Binary != "" && !selfbin.SameFile(st.Binary, selfbin.Running()) {
		fmt.Fprintf(os.Stderr, "The service %s runs %s, not this tuios. tuios starts the daemon without the service. To change the service, run: tuios daemon install-service\n", name, st.Binary)
		return false
	}
	if missing := service.GroupsMissing(); len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "The service manager started before you joined these groups: %s. tuios starts the daemon without the service, so new panes get these groups. After the next reboot, the service starts the daemon again.\n", strings.Join(missing, ", "))
		return false
	}
	if err := service.Start(name); err != nil {
		fmt.Fprintf(os.Stderr, "The service %s did not start: %v. tuios starts the daemon without it.\n", name, err)
		return false
	}
	return waitForDaemon(daemonStartTimeout)
}

func runServiceDaemon(noRestore bool) error {
	if session.IsDaemonRunning() {
		fmt.Fprintf(os.Stderr, "A daemon already runs (PID %d). The service does not start another one.\n", session.GetDaemonPID())
		return nil
	}
	err := runDaemon(true, noRestore)
	if err != nil && session.IsDaemonRunning() {
		fmt.Fprintf(os.Stderr, "Another daemon started first (PID %d). The service does not start another one.\n", session.GetDaemonPID())
		return nil
	}
	return err
}
