# Release builds (maintainers)

Back to [README](../README.md).

```sh
# 6 archives (linux/darwin/windows x amd64/arm64) + checksums.txt
scripts/build-release.sh 0.2.0
# -> dist/openlore_0.2.0_<os>_<arch>.tar.gz and dist/checksums.txt (dist/ is gitignored)

# Install from a local dist/ directory (offline/private repo)
OPENLORE_INSTALL_DIR="$HOME/.local/bin" scripts/install.sh --from-dist dist
scripts/install.sh --from-dist dist --no-local-embedding   # binary only
```

`scripts/build-release.sh <version>` needs Go, `tar` and `sha256sum`. The release workflow (`.github/workflows/release.yml`) runs tests, builds the archives on a `v*` tag and uploads `dist/*` to the GitHub Release. `scripts/install.sh` works in release mode (default) and `--from-dist` mode; `OPENLORE_VERSION` accepts `0.2.0` or `v0.2.0`.
