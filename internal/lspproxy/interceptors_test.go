package lspproxy //nolint:testpackage // tests unexported helpers

import (
	"encoding/json"
	"testing"
)

const (
	testFileURI       = "file:///workspace/deploy.yaml"
	testK8sSchema     = "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/v1.30.0/all.json"
	testWorkflowGlob  = ".github/workflows/*.yaml"
	testWorkflowURL   = "https://json.schemastore.org/github-workflow.json"
	testCustomURL     = "https://example.com/custom-schema.json"
	testCustomPattern = "configs/*.yaml"
)

// intercept wraps yamlSection in a workspace/configuration response, runs the
// interceptor, and returns the resulting "yaml" section.
func intercept(t *testing.T, p *Proxy, yamlSection any) map[string]any {
	t.Helper()

	rawResult, err := json.Marshal([]any{yamlSection})
	if err != nil {
		t.Fatal(err)
	}
	msg := &BaseRPC{JSONRPC: "2.0", ID: 1, Result: rawResult}
	payload, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}

	var resMsg BaseRPC
	if err := json.Unmarshal(p.interceptWorkspaceConfiguration(msg, payload), &resMsg); err != nil {
		t.Fatalf("failed to unmarshal modified message: %v", err)
	}
	var res []map[string]any
	if err := json.Unmarshal(resMsg.Result, &res); err != nil {
		t.Fatalf("failed to unmarshal result: %v", err)
	}
	return res[0]
}

func schemasOf(t *testing.T, yamlSection map[string]any) map[string]any {
	t.Helper()

	schemas, ok := yamlSection["schemas"].(map[string]any)
	if !ok {
		t.Fatalf("expected schemas map in result, got: %v", yamlSection["schemas"])
	}
	return schemas
}

func TestInterceptPreservesEditorSchemasWhenNothingDetected(t *testing.T) {
	p := &Proxy{schemaState: make(map[string]string)}

	got := intercept(t, p, map[string]any{
		"hover":      true,
		"completion": true,
		"validation": true,
		"schemas": map[string]any{
			testWorkflowURL: []any{testWorkflowGlob},
			testCustomURL:   []any{testCustomPattern},
		},
	})

	schemas := schemasOf(t, got)
	for _, url := range []string{testWorkflowURL, testCustomURL} {
		if _, exists := schemas[url]; !exists {
			t.Errorf("expected %s to be preserved, got: %v", url, schemas)
		}
	}
}

func TestInterceptMergesDetectedWithEditorSchemas(t *testing.T) {
	p := &Proxy{schemaState: map[string]string{testFileURI: testK8sSchema}}

	got := intercept(t, p, map[string]any{
		"hover":      true,
		"completion": true,
		"validation": true,
		"schemas": map[string]any{
			testWorkflowURL: []any{testWorkflowGlob},
		},
	})

	schemas := schemasOf(t, got)
	for _, url := range []string{testWorkflowURL, testK8sSchema} {
		if _, exists := schemas[url]; !exists {
			t.Errorf("expected %s to be present, got: %v", url, schemas)
		}
	}
}

func TestInterceptInjectsDefaultsWhenEditorReturnsNil(t *testing.T) {
	p := &Proxy{schemaState: map[string]string{testFileURI: testK8sSchema}}

	got := intercept(t, p, nil)

	if got["hover"] != true || got["completion"] != true || got["validation"] != true {
		t.Errorf("expected feature defaults to be injected, got: %v", got)
	}
	if schemas := schemasOf(t, got); len(schemas) != 1 {
		t.Errorf("expected 1 injected schema, got: %v", schemas)
	}
}
