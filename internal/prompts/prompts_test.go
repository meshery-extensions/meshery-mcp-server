package prompts

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegister_NilServer(t *testing.T) {
	if _, err := Register(nil); err == nil {
		t.Fatal("expected error for nil server")
	}
}

func TestRegister_AddsPromptsAndValidatesArgs(t *testing.T) {
	ctx := context.Background()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	names, err := Register(s)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("got %d prompts, want 2: %v", len(names), names)
	}

	ct, st := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("s.Connect: %v", err)
	}
	defer func() { _ = ss.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() { _ = cs.Close() }()

	listRes, err := cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(listRes.Prompts) != 2 {
		t.Fatalf("ListPrompts got %d, want 2", len(listRes.Prompts))
	}

	got, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "design_infrastructure",
		Arguments: map[string]string{"goal": "multi-region mesh"},
	})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(got.Messages) == 0 {
		t.Fatal("expected prompt messages")
	}
	tc, ok := got.Messages[0].Content.(*mcp.TextContent)
	if !ok || !strings.Contains(tc.Text, "multi-region mesh") {
		t.Fatalf("unexpected prompt content: %#v", got.Messages[0].Content)
	}

	if _, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "design_infrastructure"}); err == nil {
		t.Fatal("expected error when required argument goal is missing")
	}
}
