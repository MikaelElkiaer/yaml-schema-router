// Package kubernetes implements a schema detector for standard Kubernetes manifests.
package kubernetes

import (
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/MikaelElkiaer/yaml-schema-router/internal/config"
	"github.com/MikaelElkiaer/yaml-schema-router/internal/detector"
	"github.com/MikaelElkiaer/yaml-schema-router/internal/schemaregistry"
)

// K8sDetector implements the detector.Detector interface for Kubernetes manifests.
type K8sDetector struct {
	Registry *schemaregistry.Registry
}

var _ detector.Detector = (*K8sDetector)(nil)

// K8sDetectorName is the unique identifier for the built-in Kubernetes detector.
const K8sDetectorName = "kubernetes-builtin"

// Name returns the unique string identifier for the Kubernetes detector.
func (d *K8sDetector) Name() string {
	return K8sDetectorName
}

type typeMeta struct {
	APIVersion string
	Kind       string
}

// Detect inspects the YAML content for all Kubernetes apiVersion and kind pairs
// to construct the appropriate schema URLs.
func (d *K8sDetector) Detect(_ string, content []byte) ([]string, error) {
	metas := extractAllTypeMeta(content)
	if len(metas) == 0 {
		return nil, nil
	}

	var schemaURLs []string

	for _, meta := range metas {
		if schemaURL := d.resolveSchemaURL(meta); schemaURL != "" {
			schemaURLs = append(schemaURLs, schemaURL)
		}
	}

	return schemaURLs, nil
}

func (d *K8sDetector) resolveSchemaURL(meta typeMeta) string {
	log.Printf("[%s] Found apiVersion='%s', kind='%s'", d.Name(), meta.APIVersion, meta.Kind)

	if meta.Kind == "CustomResourceDefinition" {
		log.Printf("[%s] Ignoring CustomResourceDefinition", d.Name())
		return ""
	}

	group := meta.APIVersion
	version := ""
	if strings.Contains(group, "/") {
		parts := strings.Split(group, "/")
		group = parts[0]
		version = parts[1]
	}

	if !isBuiltinGroup(group) {
		log.Printf("[%s] Ignoring Custom Resource (group: %s)", d.Name(), group)
		return ""
	}

	// Standardize the API group name for the schema registry by stripping the domain
	// e.g., "rbac.authorization.k8s.io" -> "rbac", "networking.k8s.io" -> "networking"
	formattedGroup, _, _ := strings.Cut(group, ".")

	var apiVersionFormatted string
	if version != "" {
		apiVersionFormatted = fmt.Sprintf("%s-%s", formattedGroup, version)
	} else {
		apiVersionFormatted = formattedGroup // For core groups like "v1"
	}

	kindFormatted := strings.ToLower(meta.Kind)
	fileName := fmt.Sprintf("%s-%s.json", kindFormatted, apiVersionFormatted)
	versionDir := fmt.Sprintf("%s%s", config.DefaultK8sSchemaVersion, config.DefaultK8sSchemaFlavour)

	remoteSchemaURL, err := url.JoinPath(
		config.DefaultK8sSchemaRegistry,
		versionDir,
		fileName,
	)
	if err != nil {
		log.Printf("[%s] Failed to build URL for %s: %v", d.Name(), meta.Kind, err)
		return ""
	}

	cachePath := filepath.Join(d.Name(), versionDir, fileName)
	localURI, err := d.Registry.GetSchemaURI(remoteSchemaURL, cachePath)
	if err != nil {
		log.Printf("[%s] Failed to fetch schema for %s: %v", d.Name(), meta.Kind, err)
		return ""
	}

	return localURI
}

// crdGroupsUnderK8sIO are CRD-backed API groups that nonetheless end in .k8s.io.
// shortcut: hand-maintained list; fall back to a CRD lookup on builtin 404 if it grows.
var crdGroupsUnderK8sIO = map[string]bool{
	"gateway.networking.k8s.io": true,
	"snapshot.storage.k8s.io":   true,
	"policy.networking.k8s.io":  true,
}

// isBuiltinGroup reports whether an API group (the part of apiVersion before "/")
// is served by Kubernetes itself rather than by a CustomResourceDefinition.
func isBuiltinGroup(group string) bool {
	if !strings.Contains(group, ".") {
		return true // core ("v1") and short groups like "apps", "batch"
	}
	return strings.HasSuffix(group, ".k8s.io") &&
		!strings.HasSuffix(group, ".x-k8s.io") &&
		!crdGroupsUnderK8sIO[group]
}

// extractAllTypeMeta splits the raw YAML content by document separators
// and extracts the apiVersion and kind for each top-level document.
func extractAllTypeMeta(content []byte) []typeMeta {
	var metas []typeMeta
	var apiVersion, kind string

	flush := func() {
		if apiVersion != "" && kind != "" {
			metas = append(metas, typeMeta{APIVersion: apiVersion, Kind: kind})
		}
		apiVersion, kind = "", ""
	}

	for line := range strings.SplitSeq(string(content), "\n") {
		// Only a line starting with "---" separates documents, not "---" inside a value.
		if strings.HasPrefix(line, "---") {
			flush()
			continue
		}
		// Only check top-level keys
		if after, ok := strings.CutPrefix(line, "apiVersion:"); ok {
			apiVersion = scalarValue(after)
		} else if after, ok := strings.CutPrefix(line, "kind:"); ok {
			kind = scalarValue(after)
		}
	}
	flush()

	return metas
}

// scalarValue cleans a plain YAML scalar: drops trailing comments and quotes.
// Templated values (e.g. Helm "{{ .Values.x }}") yield "" since they can't be resolved.
func scalarValue(raw string) string {
	if strings.Contains(raw, "{{") {
		return ""
	}
	if i := strings.Index(raw, " #"); i >= 0 {
		raw = raw[:i]
	}
	return strings.Trim(strings.TrimSpace(raw), `"'`)
}
