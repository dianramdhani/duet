#!/usr/bin/env bash
# Install or update duet:
#   curl -fsSL https://raw.githubusercontent.com/dianramdhani/duet/main/install.sh | bash
set -euo pipefail

BASE_URL="${DUET_BASE_URL:-https://github.com/dianramdhani/duet/releases/latest/download}"
BIN_DIR="$HOME/.local/bin"

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

download() { # url destination
  if have curl; then
    curl -fsSL --retry 3 -o "$2" "$1"
  elif have wget; then
    wget -q -O "$2" "$1"
  else
    die "curl or wget is required."
  fi
}

detect_distro() {
  local ids="" id
  if [ -r /etc/os-release ]; then
    ids="$(. /etc/os-release && printf '%s %s' "${ID:-}" "${ID_LIKE:-}")"
  fi
  for id in $ids; do
    case "$id" in debian | fedora | arch) say "$id"; return ;; esac
  done
}

# Keep the package lists in sync with deps.go; TestInstallerPackages checks this.
install_packages() {
  local packages=() missing=() p
  case "$1" in
    debian) packages=(bluez pipewire pipewire-bin wireplumber pipewire-pulse libspa-0.2-bluetooth libpipewire-0.3-modules) ;;
    fedora) packages=(bluez pipewire pipewire-utils wireplumber pipewire-pulseaudio pipewire-libs) ;;
    arch) packages=(bluez bluez-utils pipewire wireplumber pipewire-pulse pipewire-audio libpipewire) ;;
    *)
      say "Unknown distro, so required components were not installed automatically."
      say "Run duet to see what is missing."
      return
      ;;
  esac
  for p in "${packages[@]}"; do
    package_installed "$1" "$p" || missing+=("$p")
  done
  if [ ${#missing[@]} -eq 0 ]; then
    say "All required components are already installed."
    return
  fi

  say "Installing required components (needs sudo): ${missing[*]}"
  have sudo || die "sudo not found. Install the packages above as root, then run this again."
  case "$1" in
    debian)
      sudo apt-get update -q </dev/null
      sudo apt-get install -y -q "${missing[@]}" </dev/null
      ;;
    fedora) sudo dnf install -y "${missing[@]}" </dev/null ;;
    arch) sudo pacman -S --needed --noconfirm "${missing[@]}" </dev/null ;;
  esac || die "could not install the required components."
  PACKAGES_ADDED=1
}

package_installed() { # distro package
  case "$1" in
    debian) [ "$(dpkg-query -W -f='${db:Status-Status}' "$2" 2>/dev/null)" = installed ] ;;
    fedora) rpm -q "$2" >/dev/null 2>&1 ;;
    arch) pacman -Q "$2" >/dev/null 2>&1 ;;
  esac
}

# Wrapped in a function so a truncated download never runs halfway.
main() {
  [ "$(uname -s)" = Linux ] || die "duet only supports Linux."
  [ "$(id -u)" -ne 0 ] || die "run this as a regular user, without sudo."
  local arch
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) die "no binary available for $(uname -m)." ;;
  esac

  local file="duet-linux-$arch"
  TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$TMP_DIR"' EXIT
  say "Downloading duet..."
  download "$BASE_URL/$file" "$TMP_DIR/$file" || die "could not download $BASE_URL/$file"
  download "$BASE_URL/checksums.txt" "$TMP_DIR/checksums.txt" || die "could not download checksums.txt"
  (cd "$TMP_DIR" && grep " $file\$" checksums.txt | sha256sum -c --status -) ||
    die "checksum mismatch, the download is corrupt or was altered."

  PACKAGES_ADDED=0
  install_packages "$(detect_distro)"

  mkdir -p "$BIN_DIR"
  install -m 755 "$TMP_DIR/$file" "$BIN_DIR/duet"
  say ""
  say "Installed $("$BIN_DIR/duet" version) to $BIN_DIR/duet"

  if [ "$PACKAGES_ADDED" -eq 1 ]; then
    say "Log out and back in to activate the new audio components."
  fi
  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *)
      say "$BIN_DIR is not in your PATH. Add this line to ~/.bashrc or ~/.zshrc:"
      say "  export PATH=\"\$HOME/.local/bin:\$PATH\""
      ;;
  esac
  say "Pair your headphones, then run: duet"
}

main "$@"
