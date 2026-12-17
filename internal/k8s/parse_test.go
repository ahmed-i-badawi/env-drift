package k8s

import (
	"strings"
	"testing"
)

func TestParseManifestMultiDoc(t *testing.T) {
	yaml := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
spec:
  replicas: 2
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: api-config
  namespace: prod
data:
  PORT: "8080"
  LOG_LEVEL: info # runtime verbosity
  EMPTY_CFG: ""
  CERT_PEM: |
    line-one
    line-two
---
apiVersion: v1
kind: Secret
metadata:
  name: api-secrets
type: Opaque
stringData:
  DATABASE_URL: 'postgres://db:5432/app'
  EMPTY_SECRET:
data:
  JWT_SECRET: c2VjcmV0
`

	entries, err := ParseManifest(strings.NewReader(yaml))
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}

	want := []Entry{
		{Key: "PORT", Value: "8080", Line: 15, Resource: "ConfigMap/api-config"},
		{Key: "LOG_LEVEL", Value: "info", Line: 16, Resource: "ConfigMap/api-config"},
		{Key: "EMPTY_CFG", Value: "", Line: 17, Resource: "ConfigMap/api-config"},
		{Key: "CERT_PEM", Value: "line-one\nline-two", Line: 18, Resource: "ConfigMap/api-config"},
		{Key: "DATABASE_URL", Value: "postgres://db:5432/app", Line: 28, Resource: "Secret/api-secrets"},
		{Key: "EMPTY_SECRET", Value: "", Line: 29, Resource: "Secret/api-secrets"},
		{Key: "JWT_SECRET", Value: "c2VjcmV0", Line: 31, Resource: "Secret/api-secrets"},
	}

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(entries), len(want), entries)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestParseManifestNullAndEmptyMap(t *testing.T) {
	yaml := `
apiVersion: v1
kind: ConfigMap
metadata:
  name: empty
data: {}
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: nulls
data:
  A: null
  B: ~
  C: 'it''s ok'
`
	entries, err := ParseManifest(strings.NewReader(yaml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(entries), entries)
	}
	if entries[0].Value != "" || entries[1].Value != "" || entries[2].Value != "it's ok" {
		t.Fatalf("unexpected values: %+v", entries)
	}
}
