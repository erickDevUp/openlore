#!/bin/sh
# Build release archives for every supported OS/arch into dist/.
set -eu

usage() {
  echo "Usage: scripts/build-release.sh <version>" >&2
}

if [ "$#" -ne 1 ]; then
  usage
  exit 2
fi
version=$1
if [ -z "$version" ]; then
  echo "build-release.sh: version is required" >&2
  usage
  exit 2
fi
case "$version" in
  *[!A-Za-z0-9._-]*)
    echo "build-release.sh: invalid version \"$version\" (allowed: letters, digits, '.', '_', '-')" >&2
    exit 2
    ;;
esac

if ! command -v go >/dev/null 2>&1; then
  echo "build-release.sh: go not found in PATH (install Go 1.27.5 or add it to PATH)" >&2
  exit 1
fi
for tool in tar sha256sum; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "build-release.sh: required tool not found in PATH: $tool" >&2
    exit 1
  fi
done

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH= cd -- "$script_dir/.." && pwd)
dist="$repo_root/dist"

rm -rf "$dist"
mkdir -p "$dist"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/openlore-release.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Building openlore $version..."
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  binary=openlore
  if [ "$os" = "windows" ]; then
    binary=openlore.exe
  fi
  out="$tmp/$binary"
  rm -f "$out"
  echo "  $os/$arch"
  (cd "$repo_root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build \
    -trimpath -ldflags "-s -w -X main.version=$version" -o "$out" ./cmd/openlore)
  archive="openlore_${version}_${os}_${arch}.tar.gz"
  tar -czf "$dist/$archive" -C "$tmp" "$binary"
  rm -f "$out"
done

(cd "$dist" && sha256sum openlore_"$version"_*.tar.gz > checksums.txt)
echo "Wrote 6 archives and checksums.txt to $dist"
