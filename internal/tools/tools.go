// Package tools implements the MCP tools the server exposes: actions the AI can invoke.
//
// Two kinds of types meet here. Meshery's types (from github.com/meshery/schemas)
// are what the registry interfaces return. Each tool's In and Out types are
// what the AI sends and sees; they are part of the tool's contract and carry
// only the fields the AI needs. Handlers map the first to the second.
//
// "Model" in this package always means a Meshery model, never the AI model.
package tools

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Registry is everything the tools need from Meshery. Each domain declares
// its own narrow interface; an implementation satisfies all of them.
//
// Implementations should return MeshKit errors that say what failed: tools
// pass those to the AI unchanged, and wrap any other error.
type Registry interface {
	ComponentRegistry
	ConnectionRegistry
	DesignRegistry
	EnvironmentRegistry
	ModelRegistry
	PerformanceRegistry
	RelationshipRegistry
}

// notImplementedNote is appended to the description of every tool whose
// Meshery calls do not exist yet, so the AI knows not to rely on it.
// Remove it from a tool when that tool is implemented.
const notImplementedNote = "Not implemented yet: always returns an error."

type toolset struct {
	name  string
	tools []toolEntry
}

// toolEntry pairs a tool's metadata with the call that adds it to a server.
// The add func hides the handler's In and Out type parameters, so tools with
// different types fit in one slice.
type toolEntry struct {
	tool *mcp.Tool
	add  func(*mcp.Server)
}

// newToolEntry returns the toolEntry for tool t handled by h.
func newToolEntry[In, Out any](t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) toolEntry {
	return toolEntry{
		tool: t,
		add:  func(s *mcp.Server) { mcp.AddTool(s, t, h) },
	}
}

// ValidToolsets returns the supported toolset names in canonical order.
func ValidToolsets() []string {
	return []string{
		"components",
		"connections",
		"designs",
		"environments",
		"models",
		"performance",
		"relationships",
		"clusters",
	}
}

// Register adds every tool to s and returns their names, in registration
// order. The SDK has no way to list a server's tools, so this is how the
// server learns what it registered.
func Register(s *mcp.Server, r Registry) ([]string, error) {
	return RegisterToolsets(s, r, nil)
}

// RegisterToolsets adds tools belonging to enabled toolsets to s and returns
// their names in registration order. An empty enabled slice registers every
// available toolset.
func RegisterToolsets(s *mcp.Server, r Registry, enabled []string) ([]string, error) {
	if s == nil {
		return nil, ErrServerRequired()
	}
	if r == nil {
		return nil, ErrRegistryRequired()
	}

	var filter map[string]bool
	if len(enabled) > 0 {
		known := make(map[string]bool, len(ValidToolsets()))
		for _, name := range ValidToolsets() {
			known[name] = true
		}
		filter = make(map[string]bool, len(enabled))
		for _, raw := range enabled {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" {
				continue
			}
			if !known[name] {
				return nil, ErrUnknownToolset(name)
			}
			filter[name] = true
		}
	}

	var names []string
	for _, ts := range toolsets(r) {
		if len(filter) > 0 && !filter[ts.name] {
			continue
		}
		for _, entry := range ts.tools {
			entry.add(s)
			names = append(names, entry.tool.Name)
		}
	}
	return names, nil
}

func toolsets(r Registry) []toolset {
	sets := []toolset{
		componentToolset(r),
		connectionToolset(r),
		designToolset(r),
		environmentToolset(r),
		modelToolset(r),
		performanceToolset(r),
		relationshipToolset(r),
	}
	if cr, ok := r.(ClusterRegistry); ok {
		sets = append(sets, clusterToolset(cr))
	}
	return sets
}

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}
