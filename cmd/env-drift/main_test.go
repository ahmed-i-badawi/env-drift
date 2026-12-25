package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func TestRunDotenvAndK8sModes(t *testing.T) {
	dir := t.TempDir()
	ex := writeTempFile(t, dir, ".env.example", "PORT=8080\nDATABASE_URL=\n# optional\nDEBUG=\n")
	cleanEnv := writeTempFile(t, dir, ".env.clean", "PORT=8080\nDATABASE_URL=postgres://localhost/db\n")
	driftEnv := writeTempFile(t, dir, ".env.drift", "PORT=8080\nDATABASE_URL=\nEXTRA_FLAG=1\n")
	extraOnlyEnv := writeTempFile(t, dir, ".env.extra", "PORT=8080\nDATABASE_URL=postgres://localhost/db\nEXTRA_FLAG=1\n")
	k8sYaml := writeTempFile(t, dir, "configmap.yaml", `
apiVersion: v1
kind: ConfigMap
metadata:
  name: web
data:
  PORT: "8080"
  DATABASE_URL: "postgres://db/prod"
`)

	t.Run("clean dotenv exits 0", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"--example", ex, "--target", cleanEnv}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("got exit %d, stderr=%s", code, errBuf.String())
		}
		if !strings.Contains(out.String(), "no drift detected") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("empty value exits 1", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"--example", ex, "--target", driftEnv, "--format=json"}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("got exit %d, want 1", code)
		}
		if !strings.Contains(out.String(), `"DATABASE_URL"`) {
			t.Fatalf("unexpected json: %s", out.String())
		}
	})

	t.Run("strict fails on extra keys", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		if code := run([]string{"--example", ex, "--target", extraOnlyEnv}, &out, &errBuf); code != 0 {
			t.Fatalf("non-strict got %d, want 0", code)
		}
		out.Reset()
		if code := run([]string{"--example", ex, "--target", extraOnlyEnv, "--strict"}, &out, &errBuf); code != 1 {
			t.Fatalf("strict got %d, want 1", code)
		}
	})

	t.Run("k8s-manifest passes when all required keys exist", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"--example", ex, "--k8s-manifest", k8sYaml}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("got exit %d, out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	})

	t.Run("mutually exclusive target and k8s-manifest returns 2", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"--example", ex, "--target", cleanEnv, "--k8s-manifest", k8sYaml}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("got exit %d, want 2", code)
		}
	})

	t.Run("allow-empty skips flagged empty key", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"--example", ex, "--target", driftEnv, "--allow-empty", "DATABASE_URL"}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("got exit %d, out=%s stderr=%s", code, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "no failing drift") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})
}
