# Install

Back to [README](../README.md).

## Release installer (recommended)

```sh
curl -fsSL https://raw.githubusercontent.com/erickDevUp/openlore/main/scripts/install.sh | sh
```

The installer detects OS/arch (`linux`/`darwin`, `x86_64|amd64` -> `amd64`, `arm64|aarch64` -> `arm64`), downloads the release archive for the latest release, verifies its sha256 against `checksums.txt` (fail closed), extracts `openlore` into `OPENLORE_INSTALL_DIR` (default `$HOME/.local/bin`), sets mode 755 and runs `openlore --version`.

By default it also runs `openlore model pull` to prefetch the recommended local embeddings model (`ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`, about 390 MB, one-time download to the model cache). Pass `--no-local-embedding` to skip it; the binary is still installed and the model will download on first use unless the bank is lexical-only. If the prefetch fails (for example offline), the binary stays installed, the installer prints the retry hint `openlore model pull` and exits non-zero.

Pin a release with `OPENLORE_VERSION=v0.2.0` and choose the target with `OPENLORE_INSTALL_DIR=/some/dir`.

To install offline from a local `dist/` directory, see [`release.md`](release.md).

### Windows

The installer script supports Linux and macOS only. Download the matching archive from the [v0.2.0 release](https://github.com/erickDevUp/openlore/releases/tag/v0.2.0), verify it against `checksums.txt` and extract `openlore.exe` into a folder on your `PATH`.

## Build from source

Requires Go 1.27.5 and builds with `CGO_ENABLED=0`:

```sh
git clone https://github.com/erickDevUp/openlore
cd openlore
CGO_ENABLED=0 go build -o openlore ./cmd/openlore
./openlore --version                 # openlore dev (release builds inject the version)
```

Note for Linux: current builds dynamically link glibc (`libc.so.6`, `libpthread.so.0`, `libdl.so.2`; interpreter `/lib64/ld-linux-x86-64.so.2`), so glibc-based Linux is required. It is not a static or musl/Alpine binary.
