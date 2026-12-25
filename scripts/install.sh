#!/bin/sh
# Install the openlore binary from GitHub Releases or a local dist/ directory.
set -eu

REPO="erickDevUp/openlore"

fail() {
  echo "install.sh: $*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage: scripts/install.sh [--from-dist <dir>] [--local-embedding|--no-local-embedding]

Installs the openlore binary.

Modes:
  (default)              Download the release archive and checksums.txt from
                         GitHub Releases (https://github.com/erickDevUp/openlore).
                         This curl | sh path assumes a public repository and
                         requires curl.
  --from-dist <dir>      Install from a local dist/ directory produced by
                         scripts/build-release.sh (works offline/private).

Local embeddings model:
  --local-embedding      Default and recommended. After installing, run
                         `<installed> model pull` to download and load the local
                         embeddings model (~390 MB, one-time download to the
                         cache), enabling hybrid semantic + lexical retrieval.
  --no-local-embedding   Not recommended. Install the binary only and skip the
                         prefetch; the model will download on first use (unless
                         a bank is opted out with `openlore bank set-embedding
                         --clear`). `openlore model pull` can be run anytime.

Environment:
  OPENLORE_VERSION       Optional release version (for example 0.1.0 or v0.1.0).
                         In --from-dist mode, selects the archive when more than
                         one version is present.
  OPENLORE_INSTALL_DIR   Install directory (default $HOME/.local/bin).

The installer detects OS/arch with uname (linux/darwin; amd64/arm64), verifies
sha256 against checksums.txt (fail closed), extracts openlore, chmod 755, prints
the installed path and runs openlore --version.
EOF
}

from_dist=
local_embedding=1
embedding_choice=default
while [ "$#" -gt 0 ]; do
  case "$1" in
    --from-dist)
      if [ "$#" -lt 2 ] || [ -z "$2" ]; then
        fail "--from-dist requires a directory"
      fi
      from_dist=$2
      shift 2
      ;;
    --from-dist=*)
      from_dist=${1#--from-dist=}
      if [ -z "$from_dist" ]; then
        fail "--from-dist requires a directory"
      fi
      shift
      ;;
    --local-embedding)
      if [ "$embedding_choice" = "no" ]; then
        fail "use only one of --local-embedding and --no-local-embedding"
      fi
      embedding_choice=local
      local_embedding=1
      shift
      ;;
    --no-local-embedding)
      if [ "$embedding_choice" = "local" ]; then
        fail "use only one of --local-embedding and --no-local-embedding"
      fi
      embedding_choice=no
      local_embedding=0
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "install.sh: unknown argument \"$1\"" >&2
      usage >&2
      exit 2
      ;;
  esac
done

uname_s=$(uname -s)
case "$uname_s" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "unsupported operating system: $uname_s (supported: Linux, Darwin)" ;;
esac
uname_m=$(uname -m)
case "$uname_m" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported architecture: $uname_m (supported: x86_64/amd64, arm64/aarch64)" ;;
esac

if [ -n "${OPENLORE_INSTALL_DIR:-}" ]; then
  install_dir=$OPENLORE_INSTALL_DIR
else
  if [ -z "${HOME:-}" ]; then
    fail "HOME is not set; set OPENLORE_INSTALL_DIR"
  fi
  install_dir="$HOME/.local/bin"
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/openlore-install.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM

if [ -n "$from_dist" ]; then
  [ -d "$from_dist" ] || fail "dist directory not found: $from_dist"
  if [ -n "${OPENLORE_VERSION:-}" ]; then
    version=${OPENLORE_VERSION#v}
    case "$version" in
      ""|*[!A-Za-z0-9._-]*) fail "invalid OPENLORE_VERSION: $OPENLORE_VERSION" ;;
    esac
    archive="openlore_${version}_${os}_${arch}.tar.gz"
    [ -f "$from_dist/$archive" ] || fail "archive not found: $from_dist/$archive"
  else
    matched=
    count=0
    for candidate in "$from_dist"/openlore_*_"${os}"_"${arch}".tar.gz; do
      [ -f "$candidate" ] || continue
      matched=$candidate
      count=$((count + 1))
    done
    if [ "$count" -eq 0 ]; then
      fail "no archive matching openlore_<version>_${os}_${arch}.tar.gz in $from_dist"
    fi
    if [ "$count" -gt 1 ]; then
      fail "multiple archives match ${os}/${arch} in $from_dist; set OPENLORE_VERSION to choose one"
    fi
    archive=${matched##*/}
  fi
  [ -f "$from_dist/checksums.txt" ] || fail "checksums file not found: $from_dist/checksums.txt"
  cp "$from_dist/$archive" "$tmp/$archive" || fail "could not read $from_dist/$archive"
  cp "$from_dist/checksums.txt" "$tmp/checksums.txt" || fail "could not read $from_dist/checksums.txt"
else
  command -v curl >/dev/null 2>&1 || fail "curl is required for release mode (use --from-dist <dir> for offline installs)"
  if [ -n "${OPENLORE_VERSION:-}" ]; then
    version=${OPENLORE_VERSION#v}
    case "$version" in
      ""|*[!A-Za-z0-9._-]*) fail "invalid OPENLORE_VERSION: $OPENLORE_VERSION" ;;
    esac
    tag="v$version"
  else
    latest_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest") ||
      fail "could not resolve the latest release for $REPO (is the repository public and network access available?)"
    tag=${latest_url##*/}
    case "$tag" in
      v*) ;;
      *) fail "could not determine the latest release tag from $latest_url" ;;
    esac
    version=${tag#v}
  fi
  archive="openlore_${version}_${os}_${arch}.tar.gz"
  base_url="https://github.com/$REPO/releases/download/$tag"
  curl -fsSL "$base_url/$archive" -o "$tmp/$archive" || fail "download failed: $base_url/$archive"
  curl -fsSL "$base_url/checksums.txt" -o "$tmp/checksums.txt" || fail "download failed: $base_url/checksums.txt"
fi

if command -v sha256sum >/dev/null 2>&1; then
  sha256_file() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
  sha256_file() { shasum -a 256 "$1" | awk '{print $1}'; }
else
  fail "sha256sum (or shasum) is required to verify checksums"
fi

entry_count=$(awk -v f="$archive" '{name=$2; sub(/^\*/,"",name); if (name==f) n++} END {print n+0}' "$tmp/checksums.txt")
if [ "$entry_count" -eq 0 ]; then
  fail "checksum entry for $archive not found in checksums.txt"
fi
if [ "$entry_count" -gt 1 ]; then
  fail "multiple checksum entries for $archive in checksums.txt"
fi
expected=$(awk -v f="$archive" '{name=$2; sub(/^\*/,"",name); if (name==f) print $1}' "$tmp/checksums.txt")
actual=$(sha256_file "$tmp/$archive")
expected_lc=$(printf '%s' "$expected" | tr 'A-F' 'a-f')
actual_lc=$(printf '%s' "$actual" | tr 'A-F' 'a-f')
if [ "$expected_lc" != "$actual_lc" ]; then
  fail "checksum mismatch for $archive: expected $expected_lc, got $actual_lc"
fi

archive_listing=$(tar -tvzf "$tmp/$archive") || fail "failed to inspect archive $archive"
if [ -z "$archive_listing" ]; then
  fail "archive $archive is empty"
fi
if ! printf '%s\n' "$archive_listing" | awk 'NF > 0 && substr($0, 1, 1) != "-" { bad = 1 } END { exit bad ? 1 : 0 }'; then
  fail "archive $archive contains a non-regular member; refusing to install openlore"
fi

mkdir -p "$tmp/extract"
tar -xzf "$tmp/$archive" -C "$tmp/extract" openlore || fail "failed to extract openlore from $archive"
candidate="$tmp/extract/openlore"
if [ -L "$candidate" ]; then
  fail "archive $archive contains a symlink for openlore; refusing to install it"
fi
if [ ! -f "$candidate" ]; then
  fail "archive $archive does not contain a regular file openlore"
fi
chmod 755 "$candidate" || fail "could not chmod extracted binary"
if ! "$candidate" --version >/dev/null 2>&1; then
  fail "candidate binary failed validation ('$candidate --version'); refusing to install a broken binary into $install_dir"
fi

mkdir -p "$install_dir" || fail "could not create install directory: $install_dir"
cp "$candidate" "$install_dir/openlore.tmp" || fail "could not copy binary into $install_dir"
chmod 755 "$install_dir/openlore.tmp" || fail "could not chmod binary"
mv "$install_dir/openlore.tmp" "$install_dir/openlore" || fail "could not move binary into $install_dir"

echo "installed $install_dir/openlore"
"$install_dir/openlore" --version || fail "installed binary failed: $install_dir/openlore --version"

if [ "$local_embedding" = "1" ]; then
  echo "install.sh: local embeddings are the recommended install: the model (~390 MB, one-time download to the cache) enables hybrid semantic + lexical retrieval."
  echo "install.sh: prefetching the local embeddings model now; use --no-local-embedding to skip it."
  echo "install.sh: running '$install_dir/openlore model pull'..."
  if ! "$install_dir/openlore" model pull; then
    echo "install.sh: error: local embeddings prefetch failed; the openlore binary is installed at $install_dir/openlore. Retry later with '$install_dir/openlore model pull' (or 'openlore model pull' once in PATH), or re-run this installer with --no-local-embedding to skip the download." >&2
    exit 1
  fi
else
  echo "install.sh: notice: --no-local-embedding skips the local embeddings model, which is not recommended. Without local embeddings, the model (~390 MB) will download on first use (unless a bank is opted out with 'openlore bank set-embedding --clear'). Run 'openlore model pull' anytime to preload it."
fi

case ":${PATH:-}:" in
  *":$install_dir:"*) ;;
  *) echo "install.sh: warning: $install_dir is not in PATH; add it to PATH to run openlore directly" >&2 ;;
esac
