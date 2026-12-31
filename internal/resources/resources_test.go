package resources

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegister_NilServer(t *testing.T) {
	if _, err := Register(nil, nil); err == nil {
		t.Fatal("expected error for nil server")
	}
}

func TestRegister_ListsAndReadsResources(t *testing.T) {
	ctx := context.Background()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	uris, err := Register(s, nil)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(uris) != 2 {
		t.Fatalf("got %d resources, want 2: %v", len(uris), uris)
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

	listRes, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	if len(listRes.Resources) != 2 {
		t.Fatalf("ListResources got %d, want 2", len(listRes.Resources))
	}

	for _, uri := range uris {
		readRes, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			t.Fatalf("ReadResource(%q): %v", uri, err)
		}
		if len(readRes.Contents) == 0 || !strings.Contains(readRes.Contents[0].Text, `"status":"unavailable"`) {
			t.Fatalf("ReadResource(%q) unexpected contents: %#v", uri, readRes.Contents)
		}
	}

	if _, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "meshery://unknown/resource"}); err == nil {
		t.Fatal("expected error for unknown resource URI")
	}
}
