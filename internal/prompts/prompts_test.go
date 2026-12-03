package prompts

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegister_NilServer(t *testing.T) {
	if _, err := Register(nil); err == nil {
		t.Fatal("expected error for nil server")
	}
}

func TestRegister_AddsPrompts(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	names, err := Register(s)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("got %d prompts, want 2: %v", len(names), names)
	}
}
