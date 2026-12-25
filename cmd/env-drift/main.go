package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ahmed-i-badawi/env-drift/internal/drift"
	"github.com/ahmed-i-badawi/env-drift/internal/envfile"
	"github.com/ahmed-i-badawi/env-drift/internal/k8s"
	"github.com/ahmed-i-badawi/env-drift/internal/output"
)

var version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("env-drift", flag.ContinueOnError)
	fs.SetOutput(stderr)

	examplePath := fs.String("example", ".env.example", "path to example env file")
	targetPath := fs.String("target", ".env", "path to target env file")
	k8sManifest := fs.String("k8s-manifest", "", "path to Kubernetes ConfigMap/Secret YAML manifest")
	format := fs.String("format", "text", "output format: text, json, or github")
	strict := fs.Bool("strict", false, "treat undocumented extra keys as drift")
	allowEmpty := fs.String("allow-empty", "", "comma-separated key names allowed to have empty values")
	showVersion := fs.Bool("version", false, "print version and exit")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: env-drift [flags]\n\nCompare .env.example against .env or a Kubernetes ConfigMap/Secret YAML manifest.\n\nFlags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		fmt.Fprintf(stdout, "env-drift %s\n", version)
		return 0
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "env-drift: unexpected positional arguments: %v\n", fs.Args())
		return 2
	}

	targetExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "target" {
			targetExplicit = true
		}
	})

	if *k8sManifest != "" && targetExplicit {
		fmt.Fprintln(stderr, "env-drift: --target and --k8s-manifest cannot be used together")
		return 2
	}

	if *format != "text" && *format != "json" && *format != "github" {
		fmt.Fprintf(stderr, "env-drift: invalid --format %q (expected text, json, or github)\n", *format)
		return 2
	}

	exampleEntries, err := envfile.ParseFile(*examplePath)
	if err != nil {
		fmt.Fprintf(stderr, "env-drift: %v\n", err)
		return 2
	}

	var (
		targetEntries []drift.TargetEntry
		effectivePath string
		mode          string
	)

	if *k8sManifest != "" {
		k8sEntries, err := k8s.ParseManifestFile(*k8sManifest)
		if err != nil {
			fmt.Fprintf(stderr, "env-drift: %v\n", err)
			return 2
		}
		targetEntries = drift.FromK8sEntries(k8sEntries)
		effectivePath = *k8sManifest
		mode = "k8s-manifest"
	} else {
		envEntries, err := envfile.ParseFile(*targetPath)
		if err != nil {
			fmt.Fprintf(stderr, "env-drift: %v\n", err)
			return 2
		}
		targetEntries = drift.FromEnvEntries(envEntries)
		effectivePath = *targetPath
		mode = "dotenv"
	}

	report := drift.Compare(exampleEntries, targetEntries, drift.Options{
		ExamplePath: *examplePath,
		TargetPath:  effectivePath,
		Mode:        mode,
		Strict:      *strict,
		AllowEmpty:  drift.ParseAllowEmpty(*allowEmpty),
	})

	if err := output.Write(stdout, report, *format); err != nil {
		fmt.Fprintf(stderr, "env-drift: %v\n", err)
		return 2
	}

	if report.HasDrift {
		return 1
	}
	return 0
}
