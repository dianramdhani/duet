# duet

Play your computer's audio on several Bluetooth headphones at once. For Linux with PipeWire.

```
duet          # start sharing; run again to go back to the previous output
duet status   # show the current state and battery levels
duet on|off   # start or stop explicitly
```

Headphones must already be paired. Any that connect later join automatically.

## Install

```
curl -fsSL https://raw.githubusercontent.com/dianramdhani/duet/main/install.sh | bash
```

The script downloads the latest release, verifies its checksum and installs any
missing system components (Debian/Ubuntu, Fedora, Arch). Run it again to update.

## Requirements

duet checks for these on every run and prints the install command if any are missing.

- Debian/Ubuntu: `sudo apt install bluez pipewire pipewire-bin wireplumber pipewire-pulse libspa-0.2-bluetooth libpipewire-0.3-modules`
- Fedora: `sudo dnf install bluez pipewire pipewire-utils wireplumber pipewire-pulseaudio pipewire-libs`
- Arch: `sudo pacman -S --needed bluez bluez-utils pipewire wireplumber pipewire-pulse pipewire-audio libpipewire`

A distro that uses systemd is required.

## Development

Build from source with `go install .` (Go 1.25 or later).

To release, push a version tag. GitHub Actions tests the code, builds the amd64
and arm64 binaries and publishes the release.

```
git tag v0.1.0
git push origin v0.1.0
```
