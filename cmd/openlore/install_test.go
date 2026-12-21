package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func scriptEnv(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, kv := range os.Environ() {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, replaced := overrides[key]; replaced {
			continue
		}
		if _, ok := overrides["OPENLORE_VERSION"]; !ok && key == "OPENLORE_VERSION" {
			continue
		}
		if _, ok := overrides["OPENLORE_INSTALL_DIR"]; !ok && key == "OPENLORE_INSTALL_DIR" {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

func writeStubDist(t *testing.T, distDir, version, osName, archName string, tamperChecksum bool) string {
	t.Helper()
	archiveName := fmt.Sprintf("openlore_%s_%s_%s.tar.gz", version, osName, archName)
	archivePath := filepath.Join(distDir, archiveName)
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	stub := []byte("#!/bin/sh\n" +
		"if [ \"${1:-}\" = \"--version\" ]; then\n" +
		"  echo \"openlore " + version + "\"\n" +
		"elif [ \"${1:-}\" = \"model\" ] && [ \"${2:-}\" = \"pull\" ]; then\n" +
		"  echo \"stub model pull invoked\"\n" +
		"else\n" +
		"  echo \"unexpected args: $*\" >&2\n" +
		"  exit 2\n" +
		"fi\n")
	hdr := &tar.Header{
		Name:     "openlore",
		Mode:     0o755,
		Size:     int64(len(stub)),
		Typeflag: tar.TypeReg,
		ModTime:  time.Unix(0, 0).UTC(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("tar header: %v", err)
	}
	if _, err := tw.Write(stub); err != nil {
		t.Fatalf("tar write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	data, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if tamperChecksum {
		hash = strings.Repeat("0", 64)
	}
	if err := os.WriteFile(filepath.Join(distDir, "checksums.txt"), []byte(hash+"  "+archiveName+"\n"), 0o644); err != nil {
		t.Fatalf("write checksums: %v", err)
	}
	return archiveName
}

func repoRootDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func runInstallScript(t *testing.T, env []string, args ...string) (string, error) {
	t.Helper()
	script := filepath.Join(repoRootDir(t), "scripts", "install.sh")
	cmd := exec.Command("sh", append([]string{script}, args...)...)
	cmd.Dir = t.TempDir()
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", path, err)
	}
}

func hostInstallTarget(t *testing.T) (string, string) {
	t.Helper()
	var osName string
	switch runtime.GOOS {
	case "linux":
		osName = "linux"
	case "darwin":
		osName = "darwin"
	default:
		t.Skipf("install.sh tests need linux or darwin host, got %s", runtime.GOOS)
	}
	var archName string
	switch runtime.GOARCH {
	case "amd64":
		archName = "amd64"
	case "arm64":
		archName = "arm64"
	default:
		t.Skipf("install.sh tests need amd64 or arm64 host, got %s", runtime.GOARCH)
	}
	return osName, archName
}

func TestInstallScriptFromDistHappyPath(t *testing.T) {
	osName, archName := hostInstallTarget(t)
	distDir := t.TempDir()
	archiveName := writeStubDist(t, distDir, "0.1.0-test", osName, archName, false)
	installDir := filepath.Join(t.TempDir(), "bin")

	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": installDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--without-model")
	if err != nil {
		t.Fatalf("install --from-dist failed: %v\n%s", err, out)
	}
	installed := filepath.Join(installDir, "openlore")
	if !strings.Contains(out, "installed "+installed) {
		t.Errorf("install output missing installed path %q:\n%s", installed, out)
	}
	if !strings.Contains(out, "openlore 0.1.0-test") {
		t.Errorf("install output missing --version line:\n%s", out)
	}
	if !strings.Contains(out, "not in PATH") {
		t.Errorf("install output missing PATH warning:\n%s", out)
	}
	info, err := os.Stat(installed)
	if err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("installed mode = %o, want 755", info.Mode().Perm())
	}
	versionOut, err := exec.Command(installed, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("installed --version failed: %v\n%s", err, versionOut)
	}
	if strings.TrimSpace(string(versionOut)) != "openlore 0.1.0-test" {
		t.Fatalf("installed --version = %q", versionOut)
	}

	// OPENLORE_VERSION selects the archive (with optional leading v).
	out, err = runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": installDir,
		"OPENLORE_VERSION":     "v0.1.0-test",
	}), "--from-dist="+distDir, "--without-model")
	if err != nil || !strings.Contains(out, "installed "+installed) {
		t.Fatalf("install with OPENLORE_VERSION failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "openlore model pull") {
		t.Errorf("--without-model output missing hint:\n%s", out)
	}
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--without-model invoked model pull:\n%s", out)
	}
	_ = archiveName
}

func TestInstallScriptChecksumMismatchFailsClosed(t *testing.T) {
	osName, archName := hostInstallTarget(t)
	distDir := t.TempDir()
	writeStubDist(t, distDir, "0.1.0-test", osName, archName, true)
	installDir := filepath.Join(t.TempDir(), "bin")

	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": installDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--without-model")
	if err == nil {
		t.Fatalf("installer succeeded despite checksum mismatch:\n%s", out)
	}
	if !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("checksum mismatch output = %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(installDir, "openlore")); !os.IsNotExist(statErr) {
		t.Fatalf("installed binary exists after checksum mismatch (stat err %v)", statErr)
	}
}

func TestInstallScriptUnsupportedPlatformFails(t *testing.T) {
	fakeBin := t.TempDir()
	writeExecutable(t, filepath.Join(fakeBin, "uname"), `#!/bin/sh
case "$1" in
  -s) printf '%s\n' "${FAKE_UNAME_S:-Linux}" ;;
  -m) printf '%s\n' "${FAKE_UNAME_M:-x86_64}" ;;
  *) exit 1 ;;
esac
`)
	distDir := t.TempDir()
	path := fakeBin + ":" + os.Getenv("PATH")

	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"PATH":                 path,
		"FAKE_UNAME_S":         "Plan9",
		"FAKE_UNAME_M":         "x86_64",
		"OPENLORE_INSTALL_DIR": t.TempDir(),
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--without-model")
	if err == nil {
		t.Fatalf("unsupported OS succeeded:\n%s", out)
	}
	if !strings.Contains(out, "unsupported operating system") || !strings.Contains(out, "Plan9") {
		t.Fatalf("unsupported OS output = %q", out)
	}

	out, err = runInstallScript(t, scriptEnv(map[string]string{
		"PATH":                 path,
		"FAKE_UNAME_S":         "Linux",
		"FAKE_UNAME_M":         "mips64",
		"OPENLORE_INSTALL_DIR": t.TempDir(),
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--without-model")
	if err == nil {
		t.Fatalf("unsupported arch succeeded:\n%s", out)
	}
	if !strings.Contains(out, "unsupported architecture") || !strings.Contains(out, "mips64") {
		t.Fatalf("unsupported arch output = %q", out)
	}
}

func TestInstallScriptReleaseModeFailsClearlyWithoutNetwork(t *testing.T) {
	fakeBin := t.TempDir()
	writeExecutable(t, filepath.Join(fakeBin, "uname"), `#!/bin/sh
case "$1" in
  -s) echo Linux ;;
  -m) echo x86_64 ;;
  *) exit 1 ;;
esac
`)
	writeExecutable(t, filepath.Join(fakeBin, "curl"), `#!/bin/sh
echo "curl: simulated offline failure" >&2
exit 22
`)
	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"PATH":                 fakeBin + ":" + os.Getenv("PATH"),
		"OPENLORE_INSTALL_DIR": t.TempDir(),
		"OPENLORE_VERSION":     "v0.1.0",
	}), "--without-model")
	if err == nil {
		t.Fatalf("release mode download failure succeeded:\n%s", out)
	}
	if !strings.Contains(out, "download failed: https://github.com/erickDevUp/openlore/releases/download/v0.1.0/openlore_0.1.0_linux_amd64.tar.gz") {
		t.Fatalf("release failure output = %q", out)
	}
}

func TestInstallScriptModelPrefetchSelection(t *testing.T) {
	osName, archName := hostInstallTarget(t)
	distDir := t.TempDir()
	writeStubDist(t, distDir, "0.1.0-test", osName, archName, false)
	script := filepath.Join(repoRootDir(t), "scripts", "install.sh")

	run := func(installDir string, args ...string) (string, error) {
		cmd := exec.Command("sh", append([]string{script}, args...)...)
		cmd.Dir = t.TempDir()
		cmd.Env = scriptEnv(map[string]string{
			"OPENLORE_INSTALL_DIR": installDir,
			"OPENLORE_VERSION":     "",
		})
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// --with-model runs the installed binary's `model pull`.
	withDir := filepath.Join(t.TempDir(), "bin")
	out, err := run(withDir, "--from-dist", distDir, "--with-model")
	if err != nil {
		t.Fatalf("--with-model install failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--with-model did not invoke stub model pull:\n%s", out)
	}
	if !strings.Contains(out, "prefetching embedding model") {
		t.Errorf("--with-model output missing prefetch notice:\n%s", out)
	}

	// --without-model skips and prints the hint.
	withoutDir := filepath.Join(t.TempDir(), "bin")
	out, err = run(withoutDir, "--from-dist", distDir, "--without-model")
	if err != nil {
		t.Fatalf("--without-model install failed: %v\n%s", err, out)
	}
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--without-model invoked stub model pull:\n%s", out)
	}
	if !strings.Contains(out, "openlore model pull") {
		t.Errorf("--without-model output missing hint:\n%s", out)
	}

	// No flag without a TTY: non-interactive skip and hint.
	setsidPath, err := exec.LookPath("setsid")
	if err != nil {
		t.Skip("setsid not available to detach TTY for non-interactive test")
	}
	nonInteractiveDir := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command(setsidPath, "sh", script, "--from-dist", distDir)
	cmd.Dir = t.TempDir()
	cmd.Env = scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": nonInteractiveDir,
		"OPENLORE_VERSION":     "",
	})
	nonInteractiveOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("non-interactive install failed: %v\n%s", err, nonInteractiveOut)
	}
	out = string(nonInteractiveOut)
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("non-interactive install invoked stub model pull:\n%s", out)
	}
	if !strings.Contains(out, "openlore model pull") || !strings.Contains(out, "no TTY available") {
		t.Errorf("non-interactive output missing TTY skip/hint:\n%s", out)
	}

	// Both prefetch flags together are rejected.
	if out, err := run(filepath.Join(t.TempDir(), "bin"), "--from-dist", distDir, "--with-model", "--without-model"); err == nil {
		t.Fatalf("mutually exclusive prefetch flags succeeded:\n%s", out)
	} else if !strings.Contains(out, "only one of --with-model and --without-model") {
		t.Errorf("mutual exclusion error = %q", out)
	}
}
