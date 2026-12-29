package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func labels(reqs []requirement) string {
	var s []string
	for _, r := range reqs {
		s = append(s, r.command+r.library)
	}
	return strings.Join(s, ",")
}

func TestFindMissing(t *testing.T) {
	const lib = "spa-0.2/bluez5/libspa-bluez5.so"
	reqs := []requirement{{command: "pipewire"}, {command: "pw-dump"}, {library: lib}}
	only := func(names ...string) func(string) bool {
		return func(n string) bool { return strings.Contains(strings.Join(names, " "), n) }
	}
	root := t.TempDir()
	libDir := filepath.Join(root, "usr/lib/x86_64-linux-gnu")

	if got := labels(findMissing(reqs, only(), libraryDirs(root))); got != "pipewire,pw-dump,"+lib {
		t.Errorf("empty system: %s", got)
	}
	if got := labels(findMissing(reqs, only("pipewire"), libraryDirs(root))); got != "pw-dump" {
		t.Errorf("unknown library location: %s", got)
	}
	if err := os.MkdirAll(filepath.Join(libDir, "spa-0.2/bluez5"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := labels(findMissing(reqs, only("pipewire", "pw-dump"), libraryDirs(root))); got != lib {
		t.Errorf("missing plugin: %s", got)
	}
	if err := os.WriteFile(filepath.Join(libDir, lib), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := labels(findMissing(reqs, only("pipewire", "pw-dump"), libraryDirs(root))); got != "" {
		t.Errorf("complete system: %s", got)
	}
}

func TestDetectDistro(t *testing.T) {
	for in, want := range map[string]distro{
		"ID=ubuntu\nID_LIKE=debian\n":               debian,
		"ID=debian\n":                               debian,
		"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n": debian,
		"NAME=\"Fedora Linux\"\nID=fedora\n":        fedora,
		"ID=manjaro\nID_LIKE=arch\n":                arch,
		"ID=nixos\n":                                "",
	} {
		if got := detectDistro(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestMissingMessageListsEachPackageOnce(t *testing.T) {
	var tools []requirement
	for _, r := range requirements {
		if strings.HasPrefix(r.command, "pw-") {
			tools = append(tools, r)
		}
	}
	msg := missingMessage(tools, debian)
	if !strings.Contains(msg, "sudo apt install pipewire-bin\n") {
		t.Error(msg)
	}
	if msg := missingMessage(tools, ""); strings.Contains(msg, "sudo") {
		t.Error(msg)
	}
}

func TestInstallerPackages(t *testing.T) {
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []distro{debian, fedora, arch} {
		_, rest, ok := strings.Cut(string(script), string(d)+") packages=(")
		list, _, _ := strings.Cut(rest, ")")
		if !ok {
			t.Fatalf("install.sh has no package list for %s", d)
		}
		got := map[string]bool{}
		for _, p := range strings.Fields(list) {
			got[p] = true
		}
		for _, r := range requirements {
			for _, p := range strings.Fields(r.packages[d]) {
				if !got[p] {
					t.Errorf("install.sh: package %s missing for %s", p, d)
				}
			}
		}
	}
}
