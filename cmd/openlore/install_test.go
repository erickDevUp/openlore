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
	return writeStubDistOptions(t, distDir, version, osName, archName, tamperChecksum, false)
}

func writeStubDistOptions(t *testing.T, distDir, version, osName, archName string, tamperChecksum, failModelPull bool) string {
	t.Helper()
	pullScript := "  echo \"stub model pull invoked\"\n"
	if failModelPull {
		pullScript = "  echo \"stub model pull failed\" >&2\n  exit 1\n"
	}
	stub := []byte("#!/bin/sh\n" +
		"if [ \"${1:-}\" = \"--version\" ]; then\n" +
		"  echo \"openlore " + version + "\"\n" +
		"elif [ \"${1:-}\" = \"model\" ] && [ \"${2:-}\" = \"pull\" ]; then\n" +
		pullScript +
		"else\n" +
		"  echo \"unexpected args: $*\" >&2\n" +
		"  exit 2\n" +
		"fi\n")
	return writeDistArchive(t, distDir, version, osName, archName, tamperChecksum, func(tw *tar.Writer) {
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
	})
}

func writeDistArchive(t *testing.T, distDir, version, osName, archName string, tamperChecksum bool, writeEntries func(*tar.Writer)) string {
	t.Helper()
	archiveName := fmt.Sprintf("openlore_%s_%s_%s.tar.gz", version, osName, archName)
	archivePath := filepath.Join(distDir, archiveName)
	f, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	writeEntries(tw)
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

func writeSymlinkDist(t *testing.T, distDir, version, osName, archName, target string) string {
	t.Helper()
	return writeDistArchive(t, distDir, version, osName, archName, false, func(tw *tar.Writer) {
		hdr := &tar.Header{
			Name:     "openlore",
			Mode:     0o777,
			Typeflag: tar.TypeSymlink,
			Linkname: target,
			ModTime:  time.Unix(0, 0).UTC(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar symlink header: %v", err)
		}
	})
}

func writeInvalidCandidateDist(t *testing.T, distDir, version, osName, archName string) string {
	t.Helper()
	bad := []byte("#!/bin/sh\necho \"broken candidate\" >&2\nexit 1\n")
	return writeDistArchive(t, distDir, version, osName, archName, false, func(tw *tar.Writer) {
		hdr := &tar.Header{
			Name:     "openlore",
			Mode:     0o755,
			Size:     int64(len(bad)),
			Typeflag: tar.TypeReg,
			ModTime:  time.Unix(0, 0).UTC(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar broken header: %v", err)
		}
		if _, err := tw.Write(bad); err != nil {
			t.Fatalf("tar broken write: %v", err)
		}
	})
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
	}), "--from-dist", distDir, "--no-local-embedding")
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
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--no-local-embedding invoked model pull:\n%s", out)
	}
	if !strings.Contains(out, "not recommended") || !strings.Contains(out, "openlore model pull") {
		t.Errorf("--no-local-embedding output missing notice:\n%s", out)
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
	}), "--from-dist="+distDir, "--no-local-embedding")
	if err != nil || !strings.Contains(out, "installed "+installed) {
		t.Fatalf("install with OPENLORE_VERSION failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "openlore model pull") {
		t.Errorf("--no-local-embedding output missing hint:\n%s", out)
	}
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--no-local-embedding invoked model pull:\n%s", out)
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
	}), "--from-dist", distDir, "--no-local-embedding")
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
	}), "--from-dist", distDir, "--no-local-embedding")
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
	}), "--from-dist", distDir, "--no-local-embedding")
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
	}), "--no-local-embedding")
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
	recommendedNotice := []string{
		"local embeddings are the recommended install",
		"~470 MB, one-time download to the cache",
		"hybrid semantic + lexical retrieval",
		"--no-local-embedding",
	}

	// Default: installs the binary and prefetches via `model pull`.
	defaultDir := filepath.Join(t.TempDir(), "bin")
	out, err := run(defaultDir, "--from-dist", distDir)
	if err != nil {
		t.Fatalf("default install failed: %v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(defaultDir, "openlore")); statErr != nil {
		t.Fatalf("default install binary missing: %v", statErr)
	}
	for _, want := range append(append([]string{}, recommendedNotice...), "stub model pull invoked") {
		if !strings.Contains(out, want) {
			t.Errorf("default output missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "local embeddings are the recommended install") > strings.Index(out, "stub model pull invoked") {
		t.Errorf("default notice must print before model pull:\n%s", out)
	}

	// --local-embedding is the explicit same as default.
	localDir := filepath.Join(t.TempDir(), "bin")
	out, err = run(localDir, "--from-dist", distDir, "--local-embedding")
	if err != nil {
		t.Fatalf("--local-embedding install failed: %v\n%s", err, out)
	}
	for _, want := range append(append([]string{}, recommendedNotice...), "stub model pull invoked") {
		if !strings.Contains(out, want) {
			t.Errorf("--local-embedding output missing %q:\n%s", want, out)
		}
	}

	// --no-local-embedding skips the pull and prints the not-recommended notice.
	noLocalDir := filepath.Join(t.TempDir(), "bin")
	out, err = run(noLocalDir, "--from-dist", distDir, "--no-local-embedding")
	if err != nil {
		t.Fatalf("--no-local-embedding install failed: %v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(noLocalDir, "openlore")); statErr != nil {
		t.Fatalf("--no-local-embedding binary missing: %v", statErr)
	}
	if strings.Contains(out, "stub model pull invoked") {
		t.Errorf("--no-local-embedding invoked stub model pull:\n%s", out)
	}
	for _, want := range []string{
		"not recommended",
		"first use",
		"openlore bank set-embedding --clear",
		"openlore model pull",
		"~470 MB",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("--no-local-embedding output missing %q:\n%s", want, out)
		}
	}

	// Prefetch failure keeps the binary installed and exits non-zero with hints.
	failDist := t.TempDir()
	writeStubDistOptions(t, failDist, "0.1.0-test", osName, archName, false, true)
	failDir := filepath.Join(t.TempDir(), "bin")
	out, err = run(failDir, "--from-dist", failDist)
	if err == nil {
		t.Fatalf("prefetch failure install exited 0:\n%s", out)
	}
	for _, want := range []string{
		"installed " + filepath.Join(failDir, "openlore"),
		"stub model pull failed",
		"openlore model pull",
		"--no-local-embedding",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("prefetch failure output missing %q:\n%s", want, out)
		}
	}
	failInstalled := filepath.Join(failDir, "openlore")
	info, statErr := os.Stat(failInstalled)
	if statErr != nil {
		t.Fatalf("binary not kept after prefetch failure: %v", statErr)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("kept binary mode = %o, want 755", info.Mode().Perm())
	}
	versionOut, versionErr := exec.Command(failInstalled, "--version").CombinedOutput()
	if versionErr != nil || strings.TrimSpace(string(versionOut)) != "openlore 0.1.0-test" {
		t.Fatalf("kept binary --version = %q, %v", versionOut, versionErr)
	}

	// Conflicting and unknown flags are rejected cleanly.
	if out, err := run(filepath.Join(t.TempDir(), "bin"), "--from-dist", distDir, "--local-embedding", "--no-local-embedding"); err == nil {
		t.Fatalf("conflicting embedding flags succeeded:\n%s", out)
	} else if !strings.Contains(out, "only one of --local-embedding and --no-local-embedding") {
		t.Errorf("conflict error = %q", out)
	}
	if out, err := run(filepath.Join(t.TempDir(), "bin"), "--from-dist", distDir, "--bogus-flag"); err == nil {
		t.Fatalf("unknown flag succeeded:\n%s", out)
	} else if !strings.Contains(out, "unknown argument") {
		t.Errorf("unknown flag error = %q", out)
	}
}

func TestInstallScriptRejectsSymlinkMember(t *testing.T) {
	osName, archName := hostInstallTarget(t)
	distDir := t.TempDir()
	targetPath := filepath.Join(t.TempDir(), "local-target")
	targetContent := []byte("#!/bin/sh\necho SYMLINK_TARGET_CONTENT\n")
	if err := os.WriteFile(targetPath, targetContent, 0o755); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}
	writeSymlinkDist(t, distDir, "0.1.0-test", osName, archName, targetPath)

	// With an existing binary, it must remain byte-for-byte unchanged.
	installDir := t.TempDir()
	installed := filepath.Join(installDir, "openlore")
	previous := []byte("previous-working-binary-marker\n")
	if err := os.WriteFile(installed, previous, 0o755); err != nil {
		t.Fatalf("write previous binary: %v", err)
	}
	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": installDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--no-local-embedding")
	if err == nil {
		t.Fatalf("symlink archive install succeeded:\n%s", out)
	}
	if !strings.Contains(out, "refusing to install") || (!strings.Contains(out, "non-regular") && !strings.Contains(out, "symlink")) {
		t.Errorf("symlink archive output = %q", out)
	}
	got, readErr := os.ReadFile(installed)
	if readErr != nil {
		t.Fatalf("read previous binary: %v", readErr)
	}
	if string(got) != string(previous) {
		t.Fatalf("previous binary was modified: %q", got)
	}
	if strings.Contains(string(got), "SYMLINK_TARGET_CONTENT") {
		t.Fatal("symlink target content was copied into installed binary")
	}

	// Fresh install directory: nothing is installed.
	freshDir := filepath.Join(t.TempDir(), "bin")
	out, err = runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": freshDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--no-local-embedding")
	if err == nil {
		t.Fatalf("symlink archive fresh install succeeded:\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(freshDir, "openlore")); !os.IsNotExist(statErr) {
		t.Fatalf("symlink archive installed a binary (stat err %v)", statErr)
	}
}

func TestInstallScriptRejectsInvalidCandidate(t *testing.T) {
	osName, archName := hostInstallTarget(t)
	distDir := t.TempDir()
	writeInvalidCandidateDist(t, distDir, "0.1.0-test", osName, archName)

	// Fresh install directory: invalid candidate is not installed.
	freshDir := filepath.Join(t.TempDir(), "bin")
	out, err := runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": freshDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--no-local-embedding")
	if err == nil {
		t.Fatalf("invalid candidate install succeeded:\n%s", out)
	}
	if !strings.Contains(out, "candidate binary failed validation") || !strings.Contains(out, "refusing to install") {
		t.Errorf("invalid candidate output = %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(freshDir, "openlore")); !os.IsNotExist(statErr) {
		t.Fatalf("invalid candidate was installed (stat err %v)", statErr)
	}

	// Existing binary must not be clobbered by a candidate failing --version.
	installDir := t.TempDir()
	installed := filepath.Join(installDir, "openlore")
	previous := []byte("previous-valid-binary-marker\n")
	if err := os.WriteFile(installed, previous, 0o755); err != nil {
		t.Fatalf("write previous binary: %v", err)
	}
	out, err = runInstallScript(t, scriptEnv(map[string]string{
		"OPENLORE_INSTALL_DIR": installDir,
		"OPENLORE_VERSION":     "",
	}), "--from-dist", distDir, "--no-local-embedding")
	if err == nil {
		t.Fatalf("invalid candidate replaced existing install:\n%s", out)
	}
	got, readErr := os.ReadFile(installed)
	if readErr != nil {
		t.Fatalf("read previous binary: %v", readErr)
	}
	if string(got) != string(previous) {
		t.Fatalf("existing binary was clobbered: %q", got)
	}
	info, statErr := os.Stat(installed)
	if statErr != nil {
		t.Fatalf("stat previous binary: %v", statErr)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("previous binary mode = %o, want 755", info.Mode().Perm())
	}
}
