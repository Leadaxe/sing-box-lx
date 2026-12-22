//go:build with_lxd && linux

package lxd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// PRINCIPLE (linux): --service ONLY PRINTS. Everything that touches the disk —
// the unit/init script, daemon.json, deleting state — is run by the operator.
//
// Why not install for real, as on darwin: launchd is one vendor with one API,
// while linux is a zoo (systemd hosts, OpenWrt/procd routers, containers with
// neither), and a wrong guess that mutates /etc is worse than an exact
// printout. Read-only also has no half-states: a recipe that is never
// partially applied cannot leave the host between two configurations, and the
// operator sees every byte before it lands. The daemon itself is fully
// functional here — only the installer is advisory.
const ServiceInstallIsAdvisory = true

const serviceName = "sing-box-lxd"

// docsURL points at the branch this fork releases from, so the link stays
// valid for whoever is reading a shipped binary's output.
const docsURL = "https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md"

const procdInitPath = "/etc/init.d/" + serviceName

type initSystem int

const (
	initUnknown initSystem = iota
	initSystemd
	initProcd
)

// detectInit is the host's init for the recipe, from the detector shared
// with /admin/info (initsystem.go, SPEC 127). openrc has no recipe here and
// reads as unknown.
func detectInit() initSystem {
	switch detectLinuxInit(linuxInitProbe()) {
	case initNameSystemd:
		return initSystemd
	case initNameProcd:
		return initProcd
	}
	return initUnknown
}

func (i initSystem) docsAnchor() string {
	switch i {
	case initProcd:
		return "#83-openwrt--procd-routers"
	case initSystemd:
		return "#82-systemd-a-regular-serverdesktop"
	default:
		return "#81-common-part-any-init"
	}
}

// secretGenCommand is the shell snippet that mints the daemon secret in place,
// so it never reaches the screen or the ssh log. It is per-init because the
// tool that reads /dev/urandom is not the same everywhere: OpenWrt's busybox
// ships neither xxd nor od, so `xxd` there expands to nothing and silently
// writes an empty secret — but openssl is present (libustream-openssl pulls it
// in). On a systemd host the reverse is usual, so keep the xxd form there.
func (i initSystem) secretGenCommand() string {
	if i == initProcd {
		return "$(openssl rand -hex 32)"
	}
	return "$(head -c 32 /dev/urandom | xxd -p -c 64)"
}

// DefaultServiceStateDir is the daemon home a service should use, per init
// convention. OpenWrt: /var is tmpfs (lost on reboot) and /etc is the
// persistent overlay, so state goes to /etc. systemd: /var/lib for the system
// scope, XDG state for the user scope. This is also where the `client`
// subcommands look for an installed daemon.
func DefaultServiceStateDir(user bool) string {
	if detectInit() == initProcd {
		return filepath.Join("/etc", serviceName, "state")
	}
	if user {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".local/state", serviceName, "state")
	}
	return filepath.Join("/var/lib", serviceName, "state")
}

// dryRun is accepted and ignored on purpose: every action here is already a
// printout, so "show what you would do" and "do it" coincide by construction.
// execDir is macOS-only (the root-owned binary copy, SPEC 100): on linux the
// operator picks the binary path the unit runs.
func InstallService(daemonArgs []string, execDir string, dryRun bool) error {
	noteExecDirIgnored(execDir)
	return printRecipe(false, daemonArgs)
}

// InstallServiceCopy is macOS-only: the root-owned copy lives in
// /Library/PrivilegedHelperTools; on linux the operator places the binary.
func InstallServiceCopy(execDir string, dryRun bool) error {
	return E.New("lxd: --service=copy is macOS-only; on linux install the binary root-owned yourself (e.g. install -o root -g root -m 0755 sing-box /usr/local/bin/)")
}

func noteExecDirIgnored(execDir string) {
	if execDir != "" {
		fmt.Println("lxd: --exec-dir is macOS-only; ignored here — the unit runs the binary path you put into it")
		fmt.Println()
	}
}

// ServiceStatus is macOS-only: here the init system owns the service.
func ServiceStatus(execDir string) (ServiceVerdict, error) {
	return ServiceNotInstalled, E.New("lxd: --service=status is macOS-only; on linux ask the init system (systemctl status " + serviceName + ", or " + procdInitPath + " status on OpenWrt)")
}

func InstallUserService(daemonArgs []string, dryRun bool) error {
	return printRecipe(true, daemonArgs)
}

func printRecipe(user bool, daemonArgs []string) error {
	executable, err := os.Executable()
	if err != nil {
		executable = serviceName
	}
	detected := detectInit()
	stateDir := stateDirFromArgs(daemonArgs, user)
	commandLine := shellJoin(append([]string{executable}, daemonArgs...))

	fmt.Println("lxd: docs —", docsURL+detected.docsAnchor())
	fmt.Println()
	switch detected {
	case initProcd:
		if user {
			fmt.Println("lxd: detected OpenWrt/procd — it has no per-user services; the recipe below is system-wide.")
		} else {
			fmt.Println("lxd: detected OpenWrt/procd.")
		}
	case initSystemd:
		fmt.Println("lxd: detected systemd.")
	default:
		fmt.Println("lxd: no supported init detected (systemd/procd).")
	}
	fmt.Println("lxd: NOTHING was installed — on Linux --service only prints; you run the steps.")
	fmt.Println()

	fmt.Println("# 1. create the daemon's home and its settings file")
	fmt.Printf("mkdir -p %s\n", shellArg(stateDir))
	fmt.Printf("cat > %s <<EOF\n", shellArg(filepath.Join(stateDir, daemonConfigFile)))
	fmt.Println("{")
	fmt.Println(`  "api": {`)
	fmt.Println(`    "listen": "127.0.0.1:19091",`)
	fmt.Println(`    "tls": true,`)
	// The secret is generated by the command, not by us: it never reaches this
	// screen, the operator's scrollback, or the ssh session log. The generator
	// is per-init — busybox on OpenWrt has no xxd (see secretGenCommand).
	fmt.Printf("    \"secret\": \"%s\"\n", detected.secretGenCommand())
	fmt.Println("  }")
	fmt.Println("}")
	fmt.Println("EOF")
	fmt.Printf("chmod 700 %s && chmod 600 %s\n",
		shellArg(stateDir), shellArg(filepath.Join(stateDir, daemonConfigFile)))
	fmt.Println()

	switch detected {
	case initProcd:
		fmt.Println("# 2. install the service")
		fmt.Printf("cat > %s <<'EOF'\n%sEOF\n", procdInitPath, procdInitScript(commandLine))
		fmt.Printf("chmod +x %s\n%s enable\n%s start\n", procdInitPath, procdInitPath, procdInitPath)
	case initSystemd:
		unitPath := systemdUnitPath(user)
		control := systemctl(user)
		fmt.Println("# 2. install the service")
		fmt.Printf("mkdir -p %s\n", shellArg(filepath.Dir(unitPath)))
		fmt.Printf("cat > %s <<'EOF'\n%sEOF\n", shellArg(unitPath), systemdUnit(commandLine, user))
		fmt.Printf("%s daemon-reload\n%s enable --now %s\n", control, control, serviceName)
	default:
		fmt.Println("# 2. run this under your init (restart it on exit):")
		fmt.Println(commandLine)
	}
	fmt.Println()

	fmt.Println("# 3. pair a launcher (once the service is running)")
	// --state-dir is only worth printing when it differs from the default the
	// `client` subcommands would find on their own.
	pairFlag := " --state-dir " + shellArg(stateDir)
	if stateDir == DefaultServiceStateDir(user) {
		pairFlag = ""
	}
	fmt.Printf("%s lxd%s client add --name my-launcher\n", executable, pairFlag)
	fmt.Println()

	fmt.Println("# the secret lives in", filepath.Join(stateDir, daemonConfigFile), "— read it there, it is never printed")
	fmt.Println("# to manage the daemon from another machine, set \"api.listen\" to a LAN address (e.g. 192.168.10.1:19091) and restart the service")
	if detected == initProcd {
		fmt.Println("# /etc survives reboot on OpenWrt, /var does not — keep the state dir where the recipe puts it")
		fmt.Println("# without extroot the log shares the NAND overlay (rotated: the daemon log 1 MB, the core log 3 MB, one backup each by default); extroot is preferable")
		fmt.Println("# sysupgrade does NOT keep any of this — add to /etc/sysupgrade.conf:")
		fmt.Println("#   " + procdInitPath)
		fmt.Println("#   " + filepath.Dir(stateDir) + "/")
	}
	return nil
}

// UninstallService prints the removal steps. Read-only as well — including
// --purge, which prints the rm command instead of running it: the state
// directory holds the client registry and the server key, and deleting it is
// the operator's call to make with their own hands.
func UninstallService(purge bool, keepCopy bool, execDir string, dryRun bool) error {
	noteExecDirIgnored(execDir)
	if keepCopy {
		fmt.Println("lxd: --keep-copy is macOS-only (the root-owned copy); ignored here")
		fmt.Println()
	}
	detected := detectInit()
	stateDir := DefaultServiceStateDir(false)
	supportDir := filepath.Dir(stateDir)

	fmt.Println("lxd: docs —", docsURL+detected.docsAnchor())
	fmt.Println()
	fmt.Println("lxd: NOTHING was removed — on Linux --service only prints; you run the steps.")
	fmt.Println()

	fmt.Println("# 1. stop and disable the service")
	switch detected {
	case initProcd:
		fmt.Printf("%s stop\n%s disable\n", procdInitPath, procdInitPath)
	case initSystemd:
		fmt.Printf("%s disable --now %s\n", systemctl(false), serviceName)
	default:
		fmt.Println("# no supported init detected — stop the daemon the way you started it")
	}
	fmt.Println()

	fmt.Println("# 2. remove the unit")
	switch detected {
	case initProcd:
		fmt.Printf("rm %s\n", procdInitPath)
	case initSystemd:
		fmt.Printf("rm %s\n%s daemon-reload\n", shellArg(systemdUnitPath(false)), systemctl(false))
		fmt.Printf("# user scope: %s disable --now %s && rm %s\n",
			systemctl(true), serviceName, shellArg(systemdUnitPath(true)))
	default:
		fmt.Println("# nothing to remove — no unit was ever written by lxd")
	}
	fmt.Println()

	fmt.Println("# 3. state (trusted clients, server key, last-good config)")
	if _, err := os.Stat(supportDir); err != nil {
		fmt.Println("# none found at", supportDir)
		return nil
	}
	if purge {
		fmt.Println("# --purge: run this to delete it (it is NOT deleted for you)")
	} else {
		fmt.Println("# kept — a reinstall reuses the enrolled clients; to delete it:")
	}
	fmt.Println("rm -rf " + shellArg(supportDir))
	return nil
}

// stateDirFromArgs recovers the --state-dir the caller put in the daemon args
// (it is the one the printed unit will run with), falling back to the
// platform default.
func stateDirFromArgs(daemonArgs []string, user bool) string {
	for index, arg := range daemonArgs {
		if arg == "--state-dir" && index+1 < len(daemonArgs) {
			return daemonArgs[index+1]
		}
	}
	return DefaultServiceStateDir(user)
}

func systemctl(user bool) string {
	if user {
		return "systemctl --user"
	}
	return "systemctl"
}

func systemdUnitPath(user bool) string {
	if user {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config/systemd/user", serviceName+".service")
	}
	return filepath.Join("/etc/systemd/system", serviceName+".service")
}

func systemdUnit(commandLine string, user bool) string {
	wantedBy := "multi-user.target"
	if user {
		wantedBy = "default.target"
	}
	// LimitNOFILE is the descriptor ceiling of the service (SPEC 057): the
	// default soft limit of 1024 is a few hundred TCP connections through the
	// tun, each costing two sockets and usually a pipe. A user manager that
	// may not go this high applies the nearest limit it is allowed.
	return fmt.Sprintf(`[Unit]
Description=sing-box-lx daemon
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=600
StartLimitBurst=10

[Service]
ExecStart=%s
Restart=always
RestartSec=2
LimitNOFILE=%d

[Install]
WantedBy=%s
`, commandLine, serviceNofile, wantedBy)
}

func procdInitScript(commandLine string) string {
	// stdout/stderr 1 routes the early output (before the daemon takes the log
	// file over) into logd; after the takeover the rotated file gets it all.
	return fmt.Sprintf(`#!/bin/sh /etc/rc.common
# sing-box-lx daemon (lxd)
START=95
USE_PROCD=1

start_service() {
    procd_open_instance
    procd_set_param command %s
    # an exit within 600 s of the start counts; 10 such exits in a row stop the service (SPEC 183 §4.11); errors that persist wait inside the daemon
    procd_set_param respawn 600 5 10
    procd_set_param limits nofile="%d %d"
    procd_set_param stdout 1
    procd_set_param stderr 1
    procd_close_instance
}
`, commandLine, serviceNofile, serviceNofile)
}

// shellArg quotes a single argument only when it needs it, so ordinary paths
// stay readable in the printed recipe.
func shellArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t'\"\\$&|;<>()*?#~`") {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

func shellJoin(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, shellArg(arg))
	}
	return strings.Join(quoted, " ")
}
