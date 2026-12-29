package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type distro string

const (
	debian distro = "debian"
	fedora distro = "fedora"
	arch   distro = "arch"
)

var installCommand = map[distro]string{
	debian: "sudo apt install",
	fedora: "sudo dnf install",
	arch:   "sudo pacman -S --needed",
}

// requirement is one system component: either a program or a library.
type requirement struct {
	label    string
	command  string // program name, or
	library  string // library path inside a lib directory
	packages map[distro]string
}

var requirements = []requirement{
	{label: "bluetoothctl (Bluetooth control)", command: "bluetoothctl",
		packages: map[distro]string{debian: "bluez", fedora: "bluez", arch: "bluez bluez-utils"}},
	{label: "pipewire (audio server)", command: "pipewire",
		packages: map[distro]string{debian: "pipewire", fedora: "pipewire", arch: "pipewire"}},
	{label: "pw-dump (PipeWire tool)", command: "pw-dump",
		packages: map[distro]string{debian: "pipewire-bin", fedora: "pipewire-utils", arch: "pipewire"}},
	{label: "pw-metadata (PipeWire tool)", command: "pw-metadata",
		packages: map[distro]string{debian: "pipewire-bin", fedora: "pipewire-utils", arch: "pipewire"}},
	{label: "wireplumber (audio session manager)", command: "wireplumber",
		packages: map[distro]string{debian: "wireplumber", fedora: "wireplumber", arch: "wireplumber"}},
	{label: "pipewire-pulse (audio for browsers and other apps)", command: "pipewire-pulse",
		packages: map[distro]string{debian: "pipewire-pulse", fedora: "pipewire-pulseaudio", arch: "pipewire-pulse"}},
	{label: "PipeWire Bluetooth plugin", library: "spa-0.2/bluez5/libspa-bluez5.so",
		packages: map[distro]string{debian: "libspa-0.2-bluetooth", fedora: "pipewire-libs", arch: "pipewire-audio"}},
	{label: "PipeWire combine-stream module (not available in old PipeWire versions)", library: "pipewire-0.3/libpipewire-module-combine-stream.so",
		packages: map[distro]string{debian: "libpipewire-0.3-modules", fedora: "pipewire-libs", arch: "libpipewire"}},
	{label: "systemctl (systemd)", command: "systemctl"},
	{label: "systemd-run (systemd)", command: "systemd-run"},
}

// checkSystem verifies that every component is installed and PipeWire is running.
// Bluetooth is checked separately, so sharing can be stopped without it.
func checkSystem() error {
	if err := checkInstalled(requirements); err != nil {
		return err
	}
	for _, unit := range []string{"pipewire.service", "wireplumber.service"} {
		if _, err := run("systemctl", "--user", "is-active", unit); err != nil {
			return fmt.Errorf("%s is not running. Start it with:\n\n  systemctl --user enable --now pipewire pipewire-pulse wireplumber\n", unit)
		}
	}
	return nil
}

// checkBluetoothService must pass before calling bluetoothctl, which waits
// forever when the service is down.
func checkBluetoothService() error {
	if _, err := run("systemctl", "is-active", "bluetooth.service"); err != nil {
		return errors.New("the Bluetooth service is not running. Start it with:\n\n  sudo systemctl enable --now bluetooth\n")
	}
	return nil
}

func checkInstalled(reqs []requirement) error {
	missing := findMissing(reqs, hasCommand, libraryDirs("/"))
	if len(missing) == 0 {
		return nil
	}
	osRelease, _ := os.ReadFile("/etc/os-release")
	return errors.New(missingMessage(missing, detectDistro(string(osRelease))))
}

func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func libraryDirs(root string) []string {
	var dirs []string
	for _, pattern := range []string{"usr/lib", "usr/lib64", "usr/lib/*-linux-gnu*"} {
		found, _ := filepath.Glob(filepath.Join(root, pattern))
		dirs = append(dirs, found...)
	}
	return dirs
}

func findMissing(reqs []requirement, hasCommand func(string) bool, libDirs []string) []requirement {
	inLibDirs := func(path string) bool {
		return slices.ContainsFunc(libDirs, func(dir string) bool {
			_, err := os.Stat(filepath.Join(dir, path))
			return err == nil
		})
	}
	// Distros like NixOS keep libraries elsewhere. If PipeWire is installed but
	// its directory is not found, do not report the libraries as missing.
	unknownLayout := hasCommand("pipewire") && !inLibDirs("spa-0.2")

	var missing []requirement
	for _, r := range reqs {
		present := false
		if r.command != "" {
			present = hasCommand(r.command)
		} else {
			present = unknownLayout || inLibDirs(r.library)
		}
		if !present {
			missing = append(missing, r)
		}
	}
	return missing
}

// detectDistro reads the contents of /etc/os-release. It returns "" if unknown.
func detectDistro(osRelease string) distro {
	var ids []string
	for line := range strings.Lines(osRelease) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		if key == "ID" || key == "ID_LIKE" {
			ids = append(ids, strings.Fields(strings.Trim(value, `"'`))...)
		}
	}
	for _, d := range []distro{debian, fedora, arch} {
		if slices.Contains(ids, string(d)) {
			return d
		}
	}
	return ""
}

func missingMessage(missing []requirement, d distro) string {
	var b strings.Builder
	b.WriteString("some required components are not installed:\n\n")
	var packages []string
	for _, r := range missing {
		fmt.Fprintf(&b, "  - %s\n", r.label)
		for _, p := range strings.Fields(r.packages[d]) {
			if !slices.Contains(packages, p) {
				packages = append(packages, p)
			}
		}
	}
	if len(packages) > 0 {
		fmt.Fprintf(&b, "\nInstall them with:\n\n  %s %s\n\nThen log out, log back in, and run `%s`.",
			installCommand[d], strings.Join(packages, " "), appName)
	} else {
		b.WriteString("\nInstall them with your distro's package manager, then try again.")
	}
	if slices.ContainsFunc(missing, func(r requirement) bool { return strings.HasPrefix(r.command, "system") }) {
		fmt.Fprintf(&b, "\n%s only works on distros that use systemd.", appName)
	}
	return b.String()
}
