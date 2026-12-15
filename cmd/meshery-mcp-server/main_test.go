package main

import (
	"bytes"
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/meshery-extensions/meshery-mcp-server/internal/config"
	"github.com/meshery-extensions/meshery-mcp-server/internal/logging"
)

func TestRejectPositionalArguments(t *testing.T) {
	for _, args := range [][]string{
		{"config.local.yaml", "--toolsets", "components"},
		{"--toolsets", "components", "config.local.yaml"},
		{"--", "config.local.yaml"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			fs := flag.NewFlagSet(appName, flag.ContinueOnError)
			_, err := parseFlags(fs, args)
			if err == nil || !strings.Contains(err.Error(), "--config <path>") {
				t.Fatalf("expected a config flag hint, got %v", err)
			}
		})
	}
}

func TestConfigPathWithToolsets(t *testing.T) {
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	cli, err := parseFlags(fs, []string{"--config", "config.local.yaml", "--toolsets", "components"})
	if err != nil {
		t.Fatal(err)
	}
	if cli.configPath != "config.local.yaml" || cli.flags.Toolsets == nil || *cli.flags.Toolsets != "components" {
		t.Fatalf("expected the config path and components toolset, got path %q, flags %+v", cli.configPath, cli.flags)
	}
}

func TestParseDecimalPort(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  int
	}{
		{"5000", 5000},
		{"05000", 5000},
		{"08080", 8080},
		{"065536", 65536}, // Config validation rejects this after parsing.
		{"8080\n", 8080},  // As from --port "$(cat port.txt)".
		{" 08080 ", 8080},
	} {
		t.Run(tt.input, func(t *testing.T) {
			fs := flag.NewFlagSet(appName, flag.ContinueOnError)
			cli, err := parseFlags(fs, []string{"--port", tt.input})
			if err != nil {
				t.Fatal(err)
			}
			if cli.flags.Port == nil {
				t.Fatal("missing port override")
			}
			if *cli.flags.Port != tt.want {
				t.Fatalf("port = %d, want %d", *cli.flags.Port, tt.want)
			}
		})
	}
}

func TestVersionString(t *testing.T) {
	oldVersion, oldCommit := version, commitsha
	t.Cleanup(func() { version, commitsha = oldVersion, oldCommit })

	version, commitsha = "v1.2.3", "abc1234"
	if got, want := versionString(), "meshery-mcp-server v1.2.3 (commit abc1234)"; got != want {
		t.Fatalf("versionString() = %q, want %q", got, want)
	}
}

// TestRunVersion checks that --version prints the version and returns before
// the configuration is loaded, so an invalid configuration does not stop it.
func TestRunVersion(t *testing.T) {
	// Invalid for the server: HTTP without an access key.
	t.Setenv("MESHERY_MCP_TRANSPORT", "http")
	t.Setenv("MESHERY_MCP_ACCESS_KEY", "")

	boot, _, err := logging.New(appName, config.LogFormatText, config.LogLevelInfo, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--version"},
		{"-version"},
		{"--config", "does-not-exist.yaml", "--version"},
		{"--version", "--transport", "http"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout bytes.Buffer
			if _, err := run(boot, args, &stdout); err != nil {
				t.Fatalf("run() error = %v, want nil", err)
			}
			if got, want := stdout.String(), versionString()+"\n"; got != want {
				t.Fatalf("stdout = %q, want %q", got, want)
			}
		})
	}
}
