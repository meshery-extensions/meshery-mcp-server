package resources

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegister_NilServer(t *testing.T) {
	if _, err := Register(nil); err == nil {
		t.Fatal("expected error for nil server")
	}
}

func TestRegister_AddsResources(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	uris, err := Register(s)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(uris) != 2 {
		t.Fatalf("got %d resources, want 2: %v", len(uris), uris)
	}
}
