package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ahmed-i-badawi/env-drift/internal/drift"
)

// Write formats and writes report to w using format ("text", "json", or "github").
func Write(w io.Writer, report drift.Report, format string) error {
	switch format {
	case "text":
		return writeText(w, report)
	case "json":
		return writeJSON(w, report)
	case "github":
		return writeGitHub(w, report)
	default:
		return fmt.Errorf("unsupported format %q (expected text, json, or github)", format)
	}
}

func writeText(w io.Writer, r drift.Report) error {
	if _, err := fmt.Fprintf(w, "env-drift: comparing %s against %s (%s)\n", r.TargetPath, r.ExamplePath, r.Mode); err != nil {
		return err
	}

	if len(r.Missing) == 0 && len(r.Empty) == 0 && len(r.Extra) == 0 {
		_, err := fmt.Fprintf(w, "OK: %d keys checked, no drift detected\n", r.Summary.Checked)
		return err
	}

	if len(r.Missing) > 0 {
		if _, err := fmt.Fprintf(w, "\nMISSING (%d)\n", len(r.Missing)); err != nil {
			return err
		}
		for _, item := range r.Missing {
			if _, err := fmt.Fprintf(w, "  - %s (defined at %s:%d)\n", item.Key, r.ExamplePath, item.ExampleLine); err != nil {
				return err
			}
		}
	}

	if len(r.Empty) > 0 {
		if _, err := fmt.Fprintf(w, "\nEMPTY (%d)\n", len(r.Empty)); err != nil {
			return err
		}
		for _, item := range r.Empty {
			loc := formatTargetLoc(r.TargetPath, item)
			if _, err := fmt.Fprintf(w, "  - %s (empty at %s, defined at %s:%d)\n", item.Key, loc, r.ExamplePath, item.ExampleLine); err != nil {
				return err
			}
		}
	}

	if len(r.Extra) > 0 {
		label := "warning"
		if r.Strict {
			label = "error, strict"
		}
		if _, err := fmt.Fprintf(w, "\nEXTRA (%d, %s)\n", len(r.Extra), label); err != nil {
			return err
		}
		for _, item := range r.Extra {
			loc := formatTargetLoc(r.TargetPath, item)
			if _, err := fmt.Fprintf(w, "  - %s (present at %s, not in %s)\n", item.Key, loc, r.ExamplePath); err != nil {
				return err
			}
		}
	}

	status := "no failing drift"
	if r.HasDrift {
		status = "drift detected"
	}
	_, err := fmt.Fprintf(w, "\nSummary: %d missing, %d empty, %d extra (%s)\n",
		r.Summary.Missing, r.Summary.Empty, r.Summary.Extra, status)
	return err
}

func formatTargetLoc(targetPath string, item drift.Item) string {
	loc := fmt.Sprintf("%s:%d", targetPath, item.TargetLine)
	if item.Resource != "" {
		loc = fmt.Sprintf("%s %s", loc, item.Resource)
	}
	return loc
}

func writeJSON(w io.Writer, r drift.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func writeGitHub(w io.Writer, r drift.Report) error {
	var lines []string
	for _, item := range r.Missing {
		lines = append(lines, fmt.Sprintf("::error file=%s,title=Missing environment key::Key %s is defined in %s:%d but missing from %s",
			r.TargetPath, item.Key, r.ExamplePath, item.ExampleLine, r.TargetPath))
	}
	for _, item := range r.Empty {
		lines = append(lines, fmt.Sprintf("::error file=%s,line=%d,title=Empty required value::Key %s is empty in %s (defined at %s:%d)",
			r.TargetPath, item.TargetLine, item.Key, r.TargetPath, r.ExamplePath, item.ExampleLine))
	}
	level := "warning"
	if r.Strict {
		level = "error"
	}
	for _, item := range r.Extra {
		lines = append(lines, fmt.Sprintf("::%s file=%s,line=%d,title=Undocumented environment key::Key %s is present in %s but not documented in %s",
			level, r.TargetPath, item.TargetLine, item.Key, r.TargetPath, r.ExamplePath))
	}
	if len(lines) == 0 {
		return nil
	}
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}
