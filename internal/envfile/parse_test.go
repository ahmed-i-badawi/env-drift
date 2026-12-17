package envfile

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	input := "\uFEFF" + `
# App config
PORT=8080
export DATABASE_URL="postgres://user:pass@localhost:5432/app?sslmode=disable"
API_SECRET='raw#value$1' # inline comment

# @optional
SENTRY_DSN=

REDIS_URL=redis://localhost:6379 # optional
EMPTY_UNQUOTED=
QUOTED_EMPTY=""
MULTILINE="line1\nline2"
PASS_HASH=abc#123
`

	entries, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	want := []Entry{
		{Key: "PORT", Value: "8080", Line: 3, Optional: false},
		{Key: "DATABASE_URL", Value: "postgres://user:pass@localhost:5432/app?sslmode=disable", Line: 4, Optional: false},
		{Key: "API_SECRET", Value: "raw#value$1", Line: 5, Optional: false},
		{Key: "SENTRY_DSN", Value: "", Line: 8, Optional: true},
		{Key: "REDIS_URL", Value: "redis://localhost:6379", Line: 10, Optional: true},
		{Key: "EMPTY_UNQUOTED", Value: "", Line: 11, Optional: false},
		{Key: "QUOTED_EMPTY", Value: "", Line: 12, Optional: false},
		{Key: "MULTILINE", Value: "line1\nline2", Line: 13, Optional: false},
		{Key: "PASS_HASH", Value: "abc#123", Line: 14, Optional: false},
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

func TestParseDuplicateOverrides(t *testing.T) {
	input := "PORT=3000\nPORT=8080\n"
	entries, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 || entries[0].Value != "8080" || entries[0].Line != 2 {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"missing equals", "JUST_A_KEY\n"},
		{"empty key", "=value\n"},
		{"unterminated single quote", "KEY='abc\n"},
		{"unterminated double quote", "KEY=\"abc\n"},
		{"trailing chars after quote", "KEY=\"abc\" extra\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(strings.NewReader(tc.input)); err == nil {
				t.Fatalf("expected error for %q", tc.name)
			}
		})
	}
}
