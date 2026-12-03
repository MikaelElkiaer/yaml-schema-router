package kubernetes //nolint:testpackage // tests unexported helpers

import (
	"reflect"
	"testing"
)

func TestExtractAllTypeMeta(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []typeMeta
	}{
		{
			name:    "single document",
			content: "apiVersion: apps/v1\nkind: Deployment\n",
			want:    []typeMeta{{"apps/v1", "Deployment"}},
		},
		{
			name:    "quotes and CRLF",
			content: "apiVersion: \"v1\"\r\nkind: 'ConfigMap'\r\n",
			want:    []typeMeta{{"v1", "ConfigMap"}},
		},
		{
			name:    "trailing comments",
			content: "apiVersion: v1 # core\nkind: Service # svc\n",
			want:    []typeMeta{{"v1", "Service"}},
		},
		{
			name:    "multiple documents",
			content: "---\napiVersion: v1\nkind: Service\n---\napiVersion: apps/v1\nkind: Deployment\n",
			want:    []typeMeta{{"v1", "Service"}, {"apps/v1", "Deployment"}},
		},
		{
			name:    "dashes inside a value do not split documents",
			content: "apiVersion: v1\ndata:\n  x: a---b\nkind: ConfigMap\n",
			want:    []typeMeta{{"v1", "ConfigMap"}},
		},
		{
			name:    "nested keys are ignored",
			content: "spec:\n  kind: Nested\n  apiVersion: nested/v1\n",
			want:    nil,
		},
		{
			name:    "helm templated values are skipped",
			content: "apiVersion: {{ .Values.apiVersion }}\nkind: Deployment\n",
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractAllTypeMeta([]byte(tt.content)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsBuiltinGroup(t *testing.T) {
	tests := map[string]bool{
		"v1":                        true,
		"apps":                      true,
		"networking.k8s.io":         true,
		"rbac.authorization.k8s.io": true,
		"cert-manager.io":           false,
		"myapp.example.com":         false,
		"cluster.x-k8s.io":          false,
		"gateway.networking.k8s.io": false,
		"snapshot.storage.k8s.io":   false,
	}

	for group, want := range tests {
		if got := isBuiltinGroup(group); got != want {
			t.Errorf("isBuiltinGroup(%q) = %v, want %v", group, got, want)
		}
	}
}
