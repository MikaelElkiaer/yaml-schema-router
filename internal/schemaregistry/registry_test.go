package schemaregistry //nolint:testpackage // tests unexported helpers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestGetSchemaURICachesFailures(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.NotFound(w, nil)
	}))
	defer srv.Close()

	r := &Registry{baseDir: t.TempDir(), failed: make(map[string]struct{})}

	for range 3 {
		if _, err := r.GetSchemaURI(srv.URL+"/missing.json", "missing.json"); err == nil {
			t.Fatal("expected error for 404")
		}
	}

	if got := hits.Load(); got != 1 {
		t.Errorf("expected 1 download attempt, got %d", got)
	}
}

func TestFailedURLCacheIsCapped(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	r := &Registry{baseDir: t.TempDir(), failed: make(map[string]struct{})}

	for i := range maxFailedURLs + 5 {
		_, _ = r.GetSchemaURI(fmt.Sprintf("%s/%d.json", srv.URL, i), "x.json")
	}

	if got := len(r.failed); got > maxFailedURLs {
		t.Errorf("failed cache has %d entries, cap is %d", got, maxFailedURLs)
	}
}
