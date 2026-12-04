package mcpserver

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestIntegration_InMemoryClientServer(t *testing.T) {
	ctx := context.Background()
	srv, err := newServer(Options{
		Name:     "meshery-mcp-server-integration",
		Version:  "0.0.1",
		Registry: &fakeRegistry{},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	ct, st := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("srv.Connect: %v", err)
	}
	defer func() {
		if err := ss.Close(); err != nil {
			t.Logf("server session Close: %v", err)
		}
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() {
		if err := cs.Close(); err != nil {
			t.Logf("client session Close: %v", err)
		}
	}()

	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(res.Tools) == 0 {
		t.Fatal("expected at least 1 tool in ListTools")
	}
}
