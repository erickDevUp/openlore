package modelregistry_test

import (
	"errors"
	"strings"
	"testing"

	"openlore/internal/features/banks"
	"openlore/internal/modelregistry"
)

const (
	e5ID      = "intfloat/multilingual-e5-small"
	graniteID = "ibm-granite/granite-embedding-97m-multilingual-r2"
)

func TestDefaultDescriptor(t *testing.T) {
	d := modelregistry.Default()
	if d.ID != graniteID {
		t.Fatalf("default ID = %q, want %q", d.ID, graniteID)
	}
	if d.Dim != 384 || d.Pooling != modelregistry.PoolingCLS {
		t.Fatalf("default dim/pooling = %d/%q, want 384/cls", d.Dim, d.Pooling)
	}
	if d.QueryPrefix != "" || d.PassagePrefix != "" || d.QueryTemplate != "" {
		t.Fatalf("default prefixes = query %q template %q passage %q, want none", d.QueryPrefix, d.QueryTemplate, d.PassagePrefix)
	}
	wantCandidates := []string{"onnx/model.onnx", "onnx/model_quint8_avx2.onnx"}
	if len(d.ONNXCandidates) != len(wantCandidates) {
		t.Fatalf("default ONNX candidates = %v, want %v", d.ONNXCandidates, wantCandidates)
	}
	for i, want := range wantCandidates {
		if d.ONNXCandidates[i] != want {
			t.Fatalf("default ONNX candidate %d = %q, want %q", i, d.ONNXCandidates[i], want)
		}
	}
	if d.MaxTokens != 32768 {
		t.Fatalf("default max tokens = %d, want 32768", d.MaxTokens)
	}
	if d.ShortName() != "granite-embedding-97m-multilingual-r2" {
		t.Fatalf("default short name = %q", d.ShortName())
	}
	if d.Revision != "d0638e6c9b1f30388df3fd3187951b547c422883" || d.PipelineName != "" {
		t.Fatalf("default revision/pipeline = %q/%q", d.Revision, d.PipelineName)
	}
}

func TestLookupGraniteDescriptor(t *testing.T) {
	d, err := modelregistry.Lookup(graniteID)
	if err != nil {
		t.Fatalf("Lookup(%q): %v", graniteID, err)
	}
	if d.ID != graniteID || d.Dim != 384 || d.Pooling != modelregistry.PoolingCLS {
		t.Fatalf("granite descriptor = id %q dim %d pooling %q", d.ID, d.Dim, d.Pooling)
	}
	if d.QueryPrefix != "" || d.QueryTemplate != "" || d.PassagePrefix != "" {
		t.Fatalf("granite prefixes = query %q template %q passage %q, want none", d.QueryPrefix, d.QueryTemplate, d.PassagePrefix)
	}
	wantCandidates := []string{"onnx/model.onnx", "onnx/model_quint8_avx2.onnx"}
	if len(d.ONNXCandidates) != len(wantCandidates) {
		t.Fatalf("granite ONNX candidates = %v, want %v", d.ONNXCandidates, wantCandidates)
	}
	for i, want := range wantCandidates {
		if d.ONNXCandidates[i] != want {
			t.Fatalf("granite ONNX candidate %d = %q, want %q", i, d.ONNXCandidates[i], want)
		}
	}
	if d.MaxTokens != 32768 {
		t.Fatalf("granite max tokens = %d, want 32768", d.MaxTokens)
	}
	if d.Revision != "d0638e6c9b1f30388df3fd3187951b547c422883" {
		t.Fatalf("granite revision = %q", d.Revision)
	}
	if d.ShortName() != "granite-embedding-97m-multilingual-r2" {
		t.Fatalf("granite short name = %q", d.ShortName())
	}
}

func TestAllRegisteredDescriptorsAreComplete(t *testing.T) {
	all := modelregistry.All()
	if len(all) < 2 {
		t.Fatalf("registered descriptors = %d, want at least 2", len(all))
	}
	seen := map[string]bool{}
	for _, d := range all {
		if d.ID == "" || seen[d.ID] {
			t.Fatalf("descriptor invalid or duplicate: %+v", d)
		}
		seen[d.ID] = true
		if d.Dim <= 0 || !d.Pooling.Valid() || len(d.ONNXCandidates) == 0 || d.MaxTokens <= 0 {
			t.Fatalf("descriptor %q incomplete: %+v", d.ID, d)
		}
		for _, candidate := range d.ONNXCandidates {
			if candidate == "" || strings.HasPrefix(candidate, "/") || strings.Contains(candidate, "..") {
				t.Fatalf("descriptor %q has invalid ONNX candidate %q", d.ID, candidate)
			}
		}
	}
	if !seen[e5ID] || !seen[graniteID] {
		t.Fatalf("registered ids = %v, want %s and %s", modelregistry.IDs(), e5ID, graniteID)
	}
	ids := modelregistry.IDs()
	for i := 1; i < len(ids); i++ {
		if ids[i-1] >= ids[i] {
			t.Fatalf("IDs not sorted: %v", ids)
		}
	}
}

func TestLookupUnknownModelNamesRegistered(t *testing.T) {
	_, err := modelregistry.Lookup("other/model")
	if !errors.Is(err, modelregistry.ErrUnknownModel) {
		t.Fatalf("Lookup unknown error = %v, want ErrUnknownModel", err)
	}
	msg := err.Error()
	for _, want := range []string{"other/model", e5ID, graniteID, "registered"} {
		if !strings.Contains(msg, want) {
			t.Errorf("unknown model error = %q, want substring %q", msg, want)
		}
	}
}

func TestFormattingPrefixesAndTemplate(t *testing.T) {
	e5, err := modelregistry.Lookup(e5ID)
	if err != nil {
		t.Fatalf("Lookup e5: %v", err)
	}
	if got := e5.FormatQuery("where is the cat"); got != "query: where is the cat" {
		t.Fatalf("e5 FormatQuery = %q", got)
	}
	if got := e5.FormatPassage("the cat sleeps"); got != "passage: the cat sleeps" {
		t.Fatalf("e5 FormatPassage = %q", got)
	}
	granite, err := modelregistry.Lookup(graniteID)
	if err != nil {
		t.Fatalf("Lookup granite: %v", err)
	}
	if got := granite.FormatQuery("where is the cat"); got != "where is the cat" {
		t.Fatalf("granite FormatQuery = %q, want raw", got)
	}
	if got := granite.FormatPassage("the cat sleeps"); got != "the cat sleeps" {
		t.Fatalf("granite FormatPassage = %q, want raw", got)
	}
	templated := modelregistry.Descriptor{
		ID:            "example/instruct",
		Dim:           8,
		Pooling:       modelregistry.PoolingMean,
		QueryPrefix:   "ignored: ",
		QueryTemplate: "Instruct: retrieve\nQuery: {query}",
		PassagePrefix: "doc: ",
	}
	if got := templated.FormatQuery("cats"); got != "Instruct: retrieve\nQuery: cats" {
		t.Fatalf("templated FormatQuery = %q", got)
	}
	if got := templated.FormatPassage("cats"); got != "doc: cats" {
		t.Fatalf("templated FormatPassage = %q", got)
	}
}

// Golden regression: the default new-bank config JSON must stay byte-identical.
func TestDefaultBankConfigJSONUnchanged(t *testing.T) {
	want := `{"embedding":{"model":"ibm-granite/granite-embedding-97m-multilingual-r2","dim":384},"retrieval":{"top_k":10,"context_tokens":800}}`
	if got := banks.DefaultConfigJSON(); got != want {
		t.Fatalf("DefaultConfigJSON = %q, want %q", got, want)
	}
}

func TestLookupCopiesCandidates(t *testing.T) {
	d, err := modelregistry.Lookup(e5ID)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	d.ONNXCandidates[0] = "mutated"
	again, err := modelregistry.Lookup(e5ID)
	if err != nil {
		t.Fatalf("Lookup again: %v", err)
	}
	if again.ONNXCandidates[0] != "onnx/model.onnx" {
		t.Fatalf("registry candidates mutated: %v", again.ONNXCandidates)
	}
}
