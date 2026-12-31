package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	componentv1beta3     "github.com/meshery/schemas/models/v1beta3/component"
	modelv1beta1         "github.com/meshery/schemas/models/v1beta1/model"
	relationshipv1alpha3 "github.com/meshery/schemas/models/v1alpha3/relationship"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

// TestToolsReferenceDrift asserts that docs/tools-reference.md documents
// every tool the server registers.
func TestToolsReferenceDrift(t *testing.T) {
	undocumented := map[string]bool{}

	registered := registeredTools(t)
	if len(registered) == 0 {
		t.Fatal("no tools registered; drift test would pass vacuously")
	}
	for _, name := range registered {
		if undocumented[name] {
			continue
		}
		if !toolDocumented(t, name) {
			t.Errorf("registered tool %q is not documented in docs/tools-reference.md", name)
		}
	}
}

// registeredTools returns the names of all tools RegisterToolsets adds for
// a stub registry implementing every domain interface (including clusters).
func registeredTools(t *testing.T) []string {
	t.Helper()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0.0.0"}, nil)
	names, err := tools.RegisterToolsets(s, stubRegistry{}, nil)
	if err != nil {
		t.Fatalf("RegisterToolsets: %v", err)
	}
	return names
}

type stubRegistry struct{}

func (stubRegistry) SearchComponents(context.Context, string, string, string, int, int) ([]componentv1beta3.ComponentDefinition, error) {
	return nil, nil
}
func (stubRegistry) GetComponent(context.Context, string) (componentv1beta3.ComponentDefinition, error) {
	return componentv1beta3.ComponentDefinition{}, nil
}
func (stubRegistry) ListConnections(context.Context, string, int, int) ([]tools.ConnectionSummary, error) {
	return nil, nil
}
func (stubRegistry) ListDesigns(context.Context, string, int, int) ([]tools.DesignSummary, error) {
	return nil, nil
}
func (stubRegistry) ListEnvironments(context.Context, string, int, int) ([]tools.EnvironmentSummary, error) {
	return nil, nil
}
func (stubRegistry) ListModels(context.Context, string, int, int) ([]modelv1beta1.ModelDefinition, error) {
	return nil, nil
}
func (stubRegistry) GetModel(context.Context, string) (modelv1beta1.ModelDefinition, error) {
	return modelv1beta1.ModelDefinition{}, nil
}
func (stubRegistry) ListRelationships(context.Context, tools.RelationshipFilter, int, int) ([]relationshipv1alpha3.RelationshipDefinition, error) {
	return nil, nil
}
func (stubRegistry) GetCluster(context.Context, string) (tools.ClusterSummary, error) {
	return tools.ClusterSummary{}, nil
}
func (stubRegistry) ConnectCluster(context.Context, string) (tools.ClusterSummary, error) {
	return tools.ClusterSummary{}, nil
}
func (stubRegistry) DisconnectCluster(context.Context, string) error { return nil }
func (stubRegistry) GetClusterResources(context.Context, string) ([]string, error) {
	return nil, nil
}
func (stubRegistry) GetClusterNodes(context.Context, string) ([]string, error) {
	return nil, nil
}

// toolDocumented reports whether the given tool name appears in the tools
// reference doc.
func toolDocumented(t *testing.T, name string) bool {
	t.Helper()
	path := filepath.Join("..", "docs", "tools-reference.md")
	data, err := os.ReadFile(path) //nolint:gosec // G304: path is a constant relative path to docs/tools-reference.md
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	content := string(data)

	lookahead := "| " + name + " |"
	if strings.Contains(content, lookahead) {
		return true
	}
	// Accept backtick-wrapped table cells (`| `name` |`) as well.
	return strings.Contains(content, "| `"+name+"` |")
}
