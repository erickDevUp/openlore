package locomo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlore/internal/modelregistry"
)

func TestParseVmHWM(t *testing.T) {
	status := "Name:\topenlore\nVmPeak:\t  1000 kB\nVmHWM:\t  2048 kB\nVmRSS:\t   512 kB\n"
	got, err := parseVmHWM(status)
	if err != nil {
		t.Fatalf("parseVmHWM: %v", err)
	}
	const want = uint64(2048 * 1024)
	if got != want {
		t.Fatalf("parseVmHWM = %d, want %d", got, want)
	}
	if _, err := parseVmHWM("Name:\topenlore\n"); err == nil {
		t.Fatal("parseVmHWM missing VmHWM: want error")
	}
	if _, err := parseVmHWM("VmHWM:\t  abc kB\n"); err == nil {
		t.Fatal("parseVmHWM invalid value: want error")
	}
}

func TestBytesToMiB(t *testing.T) {
	if got := bytesToMiB(2 * 1024 * 1024); got != 2 {
		t.Fatalf("bytesToMiB = %v, want 2", got)
	}
	if got := bytesToMiB(0); got != 0 {
		t.Fatalf("bytesToMiB(0) = %v, want 0", got)
	}
}

func TestRunResourcesMetadata(t *testing.T) {
	var r runResources
	r.observeConversation(100, 1, 2)
	r.observeConversation(300, 3, 6)
	meta := r.metadata()
	if meta.PeakRSSMiB != bytesToMiB(300) {
		t.Fatalf("peak_rss_mib = %v, want %v", meta.PeakRSSMiB, bytesToMiB(300))
	}
	if meta.PeakRSSMethod != peakRSSMethod {
		t.Fatalf("peak_rss_method = %q", meta.PeakRSSMethod)
	}
	if meta.IngestSeconds != 4 {
		t.Fatalf("ingest_seconds = %v, want 4", meta.IngestSeconds)
	}
	if meta.IngestTurnsPerSecond != 2 {
		t.Fatalf("ingest_turns_per_second = %v, want 2", meta.IngestTurnsPerSecond)
	}
	empty := runResources{}.metadata()
	if empty.IngestTurnsPerSecond != 0 || empty.PeakRSSMiB != 0 {
		t.Fatalf("empty resources = %+v", empty)
	}
}

func TestResolveRunModel(t *testing.T) {
	desc, explicit, err := resolveRunModel("")
	if err != nil {
		t.Fatalf("resolveRunModel empty: %v", err)
	}
	if explicit || desc.ID != modelregistry.Default().ID {
		t.Fatalf("default = %+v explicit=%t", desc, explicit)
	}

	const graniteID = "ibm-granite/granite-embedding-97m-multilingual-r2"
	desc, explicit, err = resolveRunModel(graniteID)
	if err != nil {
		t.Fatalf("resolveRunModel granite: %v", err)
	}
	if !explicit || desc.ID != graniteID || desc.Dim != 384 || desc.Revision == "" {
		t.Fatalf("granite = %+v explicit=%t", desc, explicit)
	}

	_, _, err = resolveRunModel("nope/unknown")
	if err == nil || !strings.Contains(err.Error(), "unknown embedding model") || !strings.Contains(err.Error(), modelregistry.Default().ID) {
		t.Fatalf("unknown model err = %v", err)
	}
}

func TestModelArtifactMetaSelectsFirstCandidateAndSizesCache(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)
	graniteID := "ibm-granite/granite-embedding-97m-multilingual-r2"
	modelDir := filepath.Join(cacheDir, "ibm-granite_granite-embedding-97m-multilingual-r2")
	firstPath := filepath.Join(modelDir, "onnx", "model.onnx")
	secondPath := filepath.Join(modelDir, "onnx", "model_quint8_avx2.onnx")
	if err := os.MkdirAll(filepath.Dir(firstPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(firstPath, []byte("fp32-graph-longer"), 0o644); err != nil {
		t.Fatalf("write first: %v", err)
	}
	if err := os.WriteFile(secondPath, []byte("quantized-graph"), 0o644); err != nil {
		t.Fatalf("write second: %v", err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "config.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	desc, err := modelregistry.Lookup(graniteID)
	if err != nil {
		t.Fatalf("lookup granite: %v", err)
	}
	meta := modelArtifactMeta(desc, true, "")
	if meta.Name != graniteID || meta.Dims != 384 || meta.Revision != desc.Revision {
		t.Fatalf("model meta = %+v", meta)
	}
	if meta.Precision != "fp32" {
		t.Fatalf("first candidate precision = %q, want fp32", meta.Precision)
	}
	if !strings.Contains(meta.BankMode, "bank set-embedding") || !strings.Contains(meta.BankMode, graniteID) {
		t.Fatalf("bank_mode = %q", meta.BankMode)
	}
	if meta.ONNXFile != "onnx/model.onnx" {
		t.Fatalf("onnx_file = %q, want first candidate", meta.ONNXFile)
	}
	if meta.ONNXBytes != int64(len("fp32-graph-longer")) {
		t.Fatalf("onnx_bytes = %d", meta.ONNXBytes)
	}
	wantSHA, err := fileSHA256(firstPath)
	if err != nil {
		t.Fatalf("hash first: %v", err)
	}
	if meta.ONNXSHA256 != wantSHA {
		t.Fatalf("onnx_sha256 = %q, want %q", meta.ONNXSHA256, wantSHA)
	}
	wantDisk := int64(len("fp32-graph-longer") + len("quantized-graph") + len("{}"))
	if meta.ModelDiskBytes != wantDisk {
		t.Fatalf("model_disk_bytes = %d, want %d", meta.ModelDiskBytes, wantDisk)
	}

	forcedMeta := modelArtifactMeta(desc, true, "onnx/model_quint8_avx2.onnx")
	if forcedMeta.ONNXFile != "onnx/model_quint8_avx2.onnx" || forcedMeta.Precision != "qint8" {
		t.Fatalf("forced meta = %+v", forcedMeta)
	}
	if forcedMeta.ONNXBytes != int64(len("quantized-graph")) {
		t.Fatalf("forced onnx_bytes = %d", forcedMeta.ONNXBytes)
	}
	wantForcedSHA, err := fileSHA256(secondPath)
	if err != nil {
		t.Fatalf("hash second: %v", err)
	}
	if forcedMeta.ONNXSHA256 != wantForcedSHA {
		t.Fatalf("forced onnx_sha256 = %q, want %q", forcedMeta.ONNXSHA256, wantForcedSHA)
	}

	defaultMeta := modelArtifactMeta(modelregistry.Default(), false, "")
	if defaultMeta.BankMode != ModelBankMode || defaultMeta.ONNXFile != "onnx/model.onnx" || defaultMeta.Precision != "fp32" || defaultMeta.ModelDiskBytes != wantDisk {
		t.Fatalf("default meta = %+v", defaultMeta)
	}
}

func TestResolveModelFileValidation(t *testing.T) {
	desc := modelregistry.Default()
	got, err := resolveModelFile(desc, "")
	if err != nil || got != "" {
		t.Fatalf("empty model file = %q, %v", got, err)
	}
	got, err = resolveModelFile(desc, " onnx/model_quint8_avx2.onnx ")
	if err != nil || got != "onnx/model_quint8_avx2.onnx" {
		t.Fatalf("forced model file = %q, %v", got, err)
	}
	if _, err := resolveModelFile(desc, "onnx/nope.onnx"); err == nil {
		t.Fatal("unknown candidate accepted")
	} else {
		for _, want := range []string{"unknown ONNX candidate", "onnx/nope.onnx", desc.ID, "onnx/model.onnx", "onnx/model_quint8_avx2.onnx"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want substring %q", err.Error(), want)
			}
		}
	}
}

func TestWithModelFileEnv(t *testing.T) {
	base := []string{"PATH=/bin", "OPENLORE_MODEL_FILE=onnx/old.onnx", "OPENLORE_MODEL_CACHE=/cache"}
	got := withModelFileEnv(base, "onnx/model_qint8_avx512_vnni.onnx")
	wantLast := "OPENLORE_MODEL_FILE=onnx/model_qint8_avx512_vnni.onnx"
	if len(got) != len(base) || got[len(got)-1] != wantLast {
		t.Fatalf("env = %v, want OPENLORE_MODEL_FILE=%s as last entry", got, wantLast)
	}
	if got[0] != "PATH=/bin" || got[1] != "OPENLORE_MODEL_CACHE=/cache" {
		t.Fatalf("env = %v, got unexpected base entries", got)
	}
	if plain := withModelFileEnv(base, ""); len(plain) != len(base) || plain[1] != base[1] {
		t.Fatalf("empty override changed env: %v", plain)
	}
}

func TestRunUnknownModelFileError(t *testing.T) {
	for _, modelFile := range []string{"onnx/nope.onnx"} {
		_, err := Run(Config{ModelFile: modelFile, DatasetPath: "missing.json"})
		if err == nil || !strings.Contains(err.Error(), "unknown ONNX candidate") || !strings.Contains(err.Error(), "onnx/nope.onnx") {
			t.Fatalf("Run unknown model file err = %v", err)
		}
		_, err = RunV2(V2Config{ModelFile: modelFile, DatasetPath: "missing.json"})
		if err == nil || !strings.Contains(err.Error(), "unknown ONNX candidate") || !strings.Contains(err.Error(), "onnx/nope.onnx") {
			t.Fatalf("RunV2 unknown model file err = %v", err)
		}
	}
}

func TestRunUnknownModelError(t *testing.T) {
	_, err := Run(Config{Model: "nope/unknown", DatasetPath: "missing.json"})
	if err == nil || !strings.Contains(err.Error(), "unknown embedding model") {
		t.Fatalf("Run unknown model err = %v", err)
	}
	_, err = RunV2(V2Config{Model: "nope/unknown", DatasetPath: "missing.json"})
	if err == nil || !strings.Contains(err.Error(), "unknown embedding model") {
		t.Fatalf("RunV2 unknown model err = %v", err)
	}
}

func TestExplicitModelPreseedsBankWithStub(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	fixtureSHA := testFileSHA(t, fixture)
	logPath := filepath.Join(t.TempDir(), "bank.log")
	t.Setenv("STUB_BANK_EMBEDDING_LOG", logPath)
	cacheDir := t.TempDir()
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)

	const graniteID = "ibm-granite/granite-embedding-97m-multilingual-r2"
	firstPath := filepath.Join(cacheDir, "ibm-granite_granite-embedding-97m-multilingual-r2", "onnx", "model.onnx")
	if err := os.MkdirAll(filepath.Dir(firstPath), 0o755); err != nil {
		t.Fatalf("mkdir model dir: %v", err)
	}
	if err := os.WriteFile(firstPath, []byte("fake-onnx"), 0o644); err != nil {
		t.Fatalf("write fake onnx: %v", err)
	}

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  fixtureSHA,
		Model:          graniteID,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read bank log: %v", err)
	}
	if !strings.Contains(string(logged), "model="+graniteID) || !strings.Contains(string(logged), "bank=default") {
		t.Fatalf("bank log = %q", string(logged))
	}
	if lines := strings.Count(strings.TrimSpace(string(logged)), "\n") + 1; lines != report.Metadata.Counts.Conversations {
		t.Fatalf("bank log lines = %d, want %d conversations", lines, report.Metadata.Counts.Conversations)
	}

	meta := report.Metadata
	if meta.Model.Name != graniteID || !strings.Contains(meta.Model.BankMode, "bank set-embedding") {
		t.Fatalf("model metadata = %+v", meta.Model)
	}
	if meta.Model.ONNXFile != "onnx/model.onnx" || meta.Model.ONNXBytes != int64(len("fake-onnx")) || meta.Model.ONNXSHA256 == "" {
		t.Fatalf("artifact metadata = %+v", meta.Model)
	}
	res := meta.Resources
	if res.PeakRSSMiB <= 0 || res.PeakRSSMethod == "" {
		t.Fatalf("peak RSS metadata = %+v", res)
	}
	if res.IngestSeconds <= 0 || res.IngestTurnsPerSecond <= 0 {
		t.Fatalf("ingest metadata = %+v", res)
	}
	wantRate := float64(meta.Counts.TurnsIngested) / res.IngestSeconds
	if diff := res.IngestTurnsPerSecond - wantRate; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("ingest_turns_per_second = %v, want %v", res.IngestTurnsPerSecond, wantRate)
	}

	data, err := MarshalJSON(report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"resources"`, `"peak_rss_method"`, `"onnx_sha256"`, `"model_disk_bytes"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("json missing %q", want)
		}
	}
	md := RenderMarkdown(report)
	for _, want := range []string{"Model artifact:", "Resources: peak RSS"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
}

func TestDefaultModelDoesNotPreseedBank(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	logPath := filepath.Join(t.TempDir(), "bank.log")
	t.Setenv("STUB_BANK_EMBEDDING_LOG", logPath)
	t.Setenv("OPENLORE_MODEL_CACHE", t.TempDir())

	report, err := Run(Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  testFileSHA(t, fixture),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("default run must not invoke bank set-embedding; log stat err=%v", err)
	}
	if report.Metadata.Model.Name != ModelName || report.Metadata.Model.BankMode != ModelBankMode {
		t.Fatalf("model metadata = %+v", report.Metadata.Model)
	}
}

func TestV2ForcedModelFilePropagatesAndRecordsArtifact(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	logPath := filepath.Join(t.TempDir(), "bank.log")
	mcpEnvLog := filepath.Join(t.TempDir(), "mcp-env.log")
	t.Setenv("STUB_BANK_EMBEDDING_LOG", logPath)
	t.Setenv("STUB_MCP_ENV_LOG", mcpEnvLog)
	cacheDir := t.TempDir()
	t.Setenv("OPENLORE_MODEL_CACHE", cacheDir)
	const forcedFile = "onnx/model_quint8_avx2.onnx"
	forcedPath := filepath.Join(cacheDir, "ibm-granite_granite-embedding-97m-multilingual-r2", "onnx", "model_quint8_avx2.onnx")
	if err := os.MkdirAll(filepath.Dir(forcedPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(forcedPath, []byte("fake-qint8-graph"), 0o644); err != nil {
		t.Fatalf("write fake onnx: %v", err)
	}
	// The parent env may carry a stale override; the bench value must win.
	t.Setenv("OPENLORE_MODEL_FILE", "onnx/stale.onnx")

	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  testFileSHA(t, fixture),
		TokenizerPath:  tokenizerPath,
		Model:          modelregistry.Default().ID,
		ModelFile:      forcedFile,
	})
	if err != nil {
		t.Fatalf("RunV2: %v", err)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read bank log: %v", err)
	}
	if !strings.Contains(string(logged), "model_file="+forcedFile) {
		t.Fatalf("bank log missing forced model_file: %q", string(logged))
	}
	envLogged, err := os.ReadFile(mcpEnvLog)
	if err != nil {
		t.Fatalf("read mcp env log: %v", err)
	}
	if string(envLogged) != "model_file="+forcedFile+"\n" {
		t.Fatalf("mcp env log = %q, want forced model_file", string(envLogged))
	}
	meta := report.Metadata.Model
	if meta.ONNXFile != forcedFile || meta.Precision != "qint8" || meta.ONNXBytes != int64(len("fake-qint8-graph")) || meta.ONNXSHA256 == "" {
		t.Fatalf("forced artifact metadata = %+v", meta)
	}
	md := RenderMarkdownV2(report)
	if !strings.Contains(md, "precision `qint8`") {
		t.Fatalf("markdown missing precision: %s", md)
	}
}

func TestV2ExplicitModelPreseedsBankWithStub(t *testing.T) {
	stub := buildStub(t)
	fixture := filepath.Join("testdata", "synthetic.json")
	tokenizerPath := filepath.Join("testdata", "tiny-qwen-tokenizer.json")
	logPath := filepath.Join(t.TempDir(), "bank.log")
	t.Setenv("STUB_BANK_EMBEDDING_LOG", logPath)
	t.Setenv("OPENLORE_MODEL_CACHE", t.TempDir())

	const graniteID = "ibm-granite/granite-embedding-97m-multilingual-r2"
	report, err := RunV2(V2Config{
		OpenLoreBinary: stub,
		DatasetPath:    fixture,
		DatasetSHA256:  testFileSHA(t, fixture),
		TokenizerPath:  tokenizerPath,
		Model:          graniteID,
	})
	if err != nil {
		t.Fatalf("RunV2: %v", err)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read bank log: %v", err)
	}
	if !strings.Contains(string(logged), "model="+graniteID) {
		t.Fatalf("bank log = %q", string(logged))
	}
	meta := report.Metadata
	if meta.Model.Name != graniteID || !strings.Contains(meta.Model.BankMode, "bank set-embedding") {
		t.Fatalf("model metadata = %+v", meta.Model)
	}
	if meta.Resources.PeakRSSMiB <= 0 || meta.Resources.IngestSeconds <= 0 || meta.Resources.IngestTurnsPerSecond <= 0 {
		t.Fatalf("resources metadata = %+v", meta.Resources)
	}
	md := RenderMarkdownV2(report)
	for _, want := range []string{"Model artifact:", "Resources: peak RSS"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
}
