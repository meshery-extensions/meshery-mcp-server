// Package prompts implements the MCP prompts the server exposes: reusable prompt templates users can pick.
package prompts

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Prompts struct{}

// Register adds Meshery's guided infrastructure workflow prompts to s and returns their names.
func Register(s *mcp.Server) ([]string, error) {
	if s == nil {
		return nil, fmt.Errorf("prompts: mcp server is required")
	}

	defs := []struct {
		prompt  *mcp.Prompt
		handler mcp.PromptHandler
	}{
		{
			prompt: &mcp.Prompt{
				Name:        "design_infrastructure",
				Description: "Guided workflow to design cloud-native infrastructure using Meshery models and components.",
				Arguments: []*mcp.PromptArgument{
					{Name: "goal", Description: "Target workload or architecture goal", Required: true},
				},
			},
			handler: func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				goal := strings.TrimSpace(req.Params.Arguments["goal"])
				if goal == "" {
					return nil, fmt.Errorf("prompts: required argument %q is missing", "goal")
				}
				return &mcp.GetPromptResult{
					Description: "Guided infrastructure design workflow",
					Messages: []*mcp.PromptMessage{
						{
							Role: "user",
							Content: &mcp.TextContent{
								Text: fmt.Sprintf("Design a Meshery infrastructure configuration for: %s. Use search_components and list_models to select valid Meshery components and relationships.", goal),
							},
						},
					},
				}, nil
			},
		},
		{
			prompt: &mcp.Prompt{
				Name:        "troubleshoot_workload",
				Description: "Guided workflow to inspect and troubleshoot a Kubernetes workload or Meshery relationship.",
				Arguments: []*mcp.PromptArgument{
					{Name: "target", Description: "Workload, namespace, or component to inspect", Required: true},
				},
			},
			handler: func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				target := strings.TrimSpace(req.Params.Arguments["target"])
				if target == "" {
					return nil, fmt.Errorf("prompts: required argument %q is missing", "target")
				}
				return &mcp.GetPromptResult{
					Description: "Guided workload troubleshooting workflow",
					Messages: []*mcp.PromptMessage{
						{
							Role: "user",
							Content: &mcp.TextContent{
								Text: fmt.Sprintf("Troubleshoot %s. Check Meshery component definitions, relationships, and cluster connections to identify misconfigurations.", target),
							},
						},
					},
				}, nil
			},
		},
	}

	names := make([]string, 0, len(defs))
	for _, d := range defs {
		s.AddPrompt(d.prompt, d.handler)
		names = append(names, d.prompt.Name)
	}
	return names, nil
}
