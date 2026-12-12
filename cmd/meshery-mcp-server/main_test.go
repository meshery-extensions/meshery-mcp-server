package main

import (
	"flag"
	"strings"
	"testing"
)

func TestRejectPositionalArguments(t *testing.T) {
	for _, args := range [][]string{
		{"config.local.yaml", "--toolsets", "components"},
		{"--toolsets", "components", "config.local.yaml"},
		{"--", "config.local.yaml"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			fs := flag.NewFlagSet(appName, flag.ContinueOnError)
			_, _, err := parseFlags(fs, args)
			if err == nil || !strings.Contains(err.Error(), "--config <path>") {
				t.Fatalf("expected a config flag hint, got %v", err)
			}
		})
	}
}

func TestConfigPathWithToolsets(t *testing.T) {
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	path, flags, err := parseFlags(fs, []string{"--config", "config.local.yaml", "--toolsets", "components"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "config.local.yaml" || flags.Toolsets == nil || *flags.Toolsets != "components" {
		t.Fatalf("expected the config path and components toolset, got path %q, flags %+v", path, flags)
	}
}
