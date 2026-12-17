package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ahmed-i-badawi/env-drift/internal/drift"
)

func sampleReport(strict bool) drift.Report {
	return drift.Report{
		ExamplePath: ".env.example",
		TargetPath:  ".env",
		Mode:        "dotenv",
		Strict:      strict,
		HasDrift:    true,
		Summary: drift.Summary{
			Checked: 3,
			Missing: 1,
			Empty:   1,
			Extra:   1,
		},
		Missing: []drift.Item{{Key: "JWT_SECRET", ExampleLine: 3}},
		Empty:   []drift.Item{{Key: "DATABASE_URL", ExampleLine: 2, TargetLine: 2}},
		Extra:   []drift.Item{{Key: "LEGACY_KEY", TargetLine: 5}},
	}
}

func TestWriteText(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sampleReport(false), "text"); err != nil {
		t.Fatalf("Write text error: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"MISSING (1)", "JWT_SECRET", "EMPTY (1)", "DATABASE_URL", "EXTRA (1, warning)", "LEGACY_KEY", "drift detected"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sampleReport(true), "json"); err != nil {
		t.Fatalf("Write json error: %v", err)
	}
	var decoded drift.Report
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, buf.String())
	}
	if !decoded.HasDrift || decoded.Summary.Missing != 1 || decoded.Summary.Empty != 1 || decoded.Summary.Extra != 1 {
		t.Fatalf("unexpected decoded report: %+v", decoded)
	}
}

func TestWriteGitHub(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sampleReport(false), "github"); err != nil {
		t.Fatalf("Write github error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "::error file=.env,title=Missing environment key::") {
		t.Errorf("missing error annotation:\n%s", out)
	}
	if !strings.Contains(out, "::error file=.env,line=2,title=Empty required value::") {
		t.Errorf("missing empty annotation:\n%s", out)
	}
	if !strings.Contains(out, "::warning file=.env,line=5,title=Undocumented environment key::") {
		t.Errorf("missing extra warning annotation:\n%s", out)
	}
}
