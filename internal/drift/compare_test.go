package drift

import (
	"testing"

	"github.com/ahmed-i-badawi/env-drift/internal/envfile"
)

func TestCompare(t *testing.T) {
	example := []envfile.Entry{
		{Key: "PORT", Value: "8080", Line: 1},
		{Key: "DATABASE_URL", Value: "", Line: 2},
		{Key: "JWT_SECRET", Value: "", Line: 3},
		{Key: "SENTRY_DSN", Value: "", Line: 4, Optional: true},
		{Key: "FEATURE_FLAG", Value: "", Line: 5, Optional: true},
	}

	target := []TargetEntry{
		{Key: "PORT", Value: "3000", Line: 1},
		{Key: "DATABASE_URL", Value: "", Line: 2},
		{Key: "SENTRY_DSN", Value: "", Line: 3},
		{Key: "LEGACY_TOKEN", Value: "abc", Line: 4},
	}

	t.Run("non-strict flags missing and empty as drift", func(t *testing.T) {
		r := Compare(example, target, Options{
			ExamplePath: ".env.example",
			TargetPath:  ".env",
			Mode:        "dotenv",
			Strict:      false,
		})
		if !r.HasDrift {
			t.Fatal("expected HasDrift=true")
		}
		if len(r.Missing) != 1 || r.Missing[0].Key != "JWT_SECRET" {
			t.Fatalf("unexpected missing: %+v", r.Missing)
		}
		if len(r.Empty) != 1 || r.Empty[0].Key != "DATABASE_URL" {
			t.Fatalf("unexpected empty: %+v", r.Empty)
		}
		if len(r.Extra) != 1 || r.Extra[0].Key != "LEGACY_TOKEN" {
			t.Fatalf("unexpected extra: %+v", r.Extra)
		}
	})

	t.Run("extra only passes without strict and fails with strict", func(t *testing.T) {
		cleanTarget := []TargetEntry{
			{Key: "PORT", Value: "3000", Line: 1},
			{Key: "DATABASE_URL", Value: "postgres://localhost/db", Line: 2},
			{Key: "JWT_SECRET", Value: "s3cr3t", Line: 3},
			{Key: "LEGACY_TOKEN", Value: "abc", Line: 4},
		}

		nonStrict := Compare(example, cleanTarget, Options{Strict: false})
		if nonStrict.HasDrift {
			t.Fatal("expected HasDrift=false when only extra keys exist and strict=false")
		}

		strict := Compare(example, cleanTarget, Options{Strict: true})
		if !strict.HasDrift {
			t.Fatal("expected HasDrift=true when extra keys exist and strict=true")
		}
	})

	t.Run("allow-empty permits listed keys to be empty but still flags missing", func(t *testing.T) {
		keys := ParseAllowEmpty(" DATABASE_URL, ,JWT_SECRET,DATABASE_URL ")
		if len(keys) != 2 || keys[0] != "DATABASE_URL" || keys[1] != "JWT_SECRET" {
			t.Fatalf("unexpected parsed keys: %v", keys)
		}

		r := Compare(example, target, Options{AllowEmpty: []string{"DATABASE_URL", "JWT_SECRET"}})
		if len(r.Empty) != 0 {
			t.Fatalf("expected 0 empty items, got %+v", r.Empty)
		}
		if len(r.Missing) != 1 || r.Missing[0].Key != "JWT_SECRET" {
			t.Fatalf("expected JWT_SECRET to remain missing, got %+v", r.Missing)
		}
		if !r.HasDrift {
			t.Fatal("expected HasDrift=true because JWT_SECRET is missing")
		}

		allPresentTarget := []TargetEntry{
			{Key: "PORT", Value: "3000", Line: 1},
			{Key: "DATABASE_URL", Value: "", Line: 2},
			{Key: "JWT_SECRET", Value: "s3cr3t", Line: 3},
		}
		clean := Compare(example, allPresentTarget, Options{AllowEmpty: []string{"DATABASE_URL"}})
		if clean.HasDrift || len(clean.Empty) != 0 {
			t.Fatalf("expected no drift when empty key is allowed, got %+v", clean)
		}
	})
}
