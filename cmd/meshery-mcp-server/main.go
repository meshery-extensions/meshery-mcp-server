package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/meshery/meshkit/logger"

	"github.com/meshery-extensions/meshery-mcp-server/internal/auth"
	"github.com/meshery-extensions/meshery-mcp-server/internal/config"
	"github.com/meshery-extensions/meshery-mcp-server/internal/logging"
	mcpserver "github.com/meshery-extensions/meshery-mcp-server/internal/mcp-server"
	"github.com/meshery-extensions/meshery-mcp-server/internal/meshery"
)

const appName = "meshery-mcp-server"

// Set at build time via -ldflags "-X main.version=... -X main.commitsha=...".
var (
	version   = "v0.0.0-unknown"
	commitsha = "unknown"
)

func main() {
	// Until the config is loaded, log as text at info level. Logs go to
	// stderr: over stdio, stdout carries the MCP protocol.
	boot, _, err := logging.New(appName, config.LogFormatText, config.LogLevelInfo, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	if log, err := run(boot, os.Args[1:], os.Stdout); err != nil {
		log.Error(err)
		os.Exit(1)
	}
}

// cliArgs is what parseFlags reads from the command line.
type cliArgs struct {
	configPath string
	flags      config.Flags
	// showVersion means print the version and exit without loading the config.
	showVersion bool
}

// versionString is what --version prints.
func versionString() string {
	return fmt.Sprintf("%s %s (commit %s)", appName, version, commitsha)
}

func parseFlags(fs *flag.FlagSet, args []string) (cliArgs, error) {
	showVersion := fs.Bool("version", false, "print the version and exit")
	configPath := fs.String("config", "", "path to a YAML config file (optional)")
	transport := fs.String("transport", "", "stdio or http (default stdio; env MESHERY_MCP_TRANSPORT)")
	host := fs.String("host", "", "http only: loopback address to listen on (default 127.0.0.1; env MESHERY_MCP_HOST)")
	// flag.Int interprets a leading zero as octal.
	var flags config.Flags
	fs.Func("port", "http only: decimal `port` to listen on (default 8080; env MESHERY_MCP_PORT)", func(value string) error {
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return err
		}
		flags.Port = &port
		return nil
	})
	toolsets := fs.String("toolsets", "", "comma-separated toolsets to enable (default all; env MESHERY_MCP_TOOLSETS)")
	if err := fs.Parse(args); err != nil {
		return cliArgs{}, err
	}
	if fs.NArg() > 0 {
		return cliArgs{}, errors.New("unexpected positional argument: use --config <path> to load a configuration file")
	}

	// Only flags given on the command line override the environment and file.
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "transport":
			flags.Transport = transport
		case "host":
			flags.Host = host
		case "toolsets":
			flags.Toolsets = toolsets
		}
	})

	return cliArgs{configPath: *configPath, flags: flags, showVersion: *showVersion}, nil
}

// run returns the logger to report its error with: the boot logger if the
// config could not be loaded, the configured logger otherwise. args are the
// command-line arguments without the program name; --version is printed to
// stdout.
func run(boot logger.Handler, args []string, stdout io.Writer) (logger.Handler, error) {
	cli, err := parseFlags(flag.NewFlagSet(appName, flag.ExitOnError), args)
	if err != nil {
		return boot, err
	}
	if cli.showVersion {
		// Before config.Load, so the version prints even when the
		// configuration is invalid.
		_, err := fmt.Fprintln(stdout, versionString())
		return boot, err
	}
	cfg, err := config.Load(cli.configPath, cli.flags)
	if err != nil {
		return boot, err
	}
	log, sdkLog, err := logging.New(appName, cfg.Log.Format, cfg.Log.Level, os.Stderr)
	if err != nil {
		return boot, err
	}

	log.Infof("starting %s version=%s commit=%s meshery_url=%s token_configured=%t transport=%s",
		appName, version, commitsha, cfg.Meshery.RedactedURL(), cfg.Auth.Token != "", cfg.Transport.Mode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		// After the first signal, restore default handling so a second
		// Ctrl+C exits immediately instead of waiting for shutdown.
		<-ctx.Done()
		stop()
	}()

	opts := mcpserver.Options{
		Name:        appName,
		Version:     version,
		Logger:      sdkLog,
		Registry:    meshery.NewRegistry(meshery.NewClient(cfg.Meshery.URL)),
		Toolsets:    cfg.Tools.Toolsets,
		Credentials: auth.Resolver(cfg.Auth),
	}

	switch cfg.Transport.Mode {
	case config.TransportHTTP:
		err = mcpserver.RunHTTP(ctx, opts, mcpserver.HTTPOptions{
			Addr:      net.JoinHostPort(cfg.Transport.Host, strconv.Itoa(cfg.Transport.Port)),
			AccessKey: string(cfg.Transport.AccessKey),
		})
	default:
		err = mcpserver.RunStdio(ctx, opts)
	}
	if err != nil {
		return log, err
	}
	log.Info("stopped")
	return log, nil
}
