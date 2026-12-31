// Package mcpserver builds the MCP server and serves it over a transport.
package mcpserver

import (
	"context"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/meshery-extensions/meshery-mcp-server/internal/resources"
	"github.com/meshery-extensions/meshery-mcp-server/internal/prompts"
	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

// CredentialsFunc runs before every request and returns the context the
// request is handled with, carrying the caller's credentials. An error
// rejects the request.
type CredentialsFunc func(ctx context.Context, req mcp.Request) (context.Context, error)

type Options struct {
	Name     string
	Version  string
	Logger   *slog.Logger
	Registry tools.Registry
	// Toolsets restricts which MCP toolsets are registered; empty means all.
	Toolsets []string
	// Credentials is optional; nil means requests carry no credentials.
	Credentials CredentialsFunc
}

func newServer(opts Options) (*mcp.Server, error) {
	server := mcp.NewServer(
		&mcp.Implementation{Name: opts.Name, Version: opts.Version},
		&mcp.ServerOptions{
			Logger: opts.Logger,
			// Advertise only what is registered. With nil Capabilities the SDK
			// also advertises logging, which this server does not use and
			// protocol 2026-07-28 deprecates.
			Capabilities: &mcp.ServerCapabilities{},
		},
	)
	if opts.Credentials != nil {
		server.AddReceivingMiddleware(credentialsMiddleware(opts.Credentials))
	}
	toolNames, err := tools.RegisterToolsets(server, opts.Registry, opts.Toolsets)
	if err != nil {
		return nil, err
	}
	promptNames, err := prompts.Register(server)
	if err != nil {
		return nil, err
	}
	var resourceProvider resources.Provider
	if p, ok := opts.Registry.(resources.Provider); ok {
		resourceProvider = p
	}
	resourceURIs, err := resources.Register(server, resourceProvider)
	if err != nil {
		return nil, err
	}
	if opts.Logger != nil {
		opts.Logger.Info("registered capabilities",
			"tools", toolNames,
			"resources", resourceURIs,
			"prompts", []string{},
			"resources", []string{},
			"prompts", promptNames,
		)
	}
	return server, nil
}

func credentialsMiddleware(resolve CredentialsFunc) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ctx, err := resolve(ctx, req)
			if err != nil {
				return nil, err
			}
			return next(ctx, method, req)
		}
	}
}
