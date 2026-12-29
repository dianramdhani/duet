package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const unitName = appName + ".service"

//go:embed combine.conf
var combineConf string

func engineConf() string {
	return strings.ReplaceAll(combineConf, "@NAME@", appName)
}

func engineRunning() bool {
	_, err := run("systemctl", "--user", "is-active", unitName)
	return err == nil
}

// startEngine runs the shared output as a transient systemd unit, so it outlives
// the terminal and disappears on logout.
func startEngine() error {
	if engineRunning() {
		return nil
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return errors.New("XDG_RUNTIME_DIR is not set; run this from a normal desktop session")
	}
	conf := filepath.Join(runtimeDir, appName+".conf")
	if err := os.WriteFile(conf, []byte(engineConf()), 0o600); err != nil {
		return err
	}
	_, err := run("systemd-run", "--user", "--quiet", "--collect",
		"--unit="+unitName,
		"--description=Shared Bluetooth headphone output ("+appName+")",
		"--property=BindsTo=pipewire.service",
		"--property=After=pipewire.service",
		"--property=Restart=on-failure",
		"--slice=session.slice",
		"pipewire", "-c", conf)
	return err
}

func stopEngine() error {
	_, err := run("systemctl", "--user", "stop", unitName)
	return err
}

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("program %q is not installed", name)
	}
	if err != nil {
		return string(out), fmt.Errorf("%s: %w %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
