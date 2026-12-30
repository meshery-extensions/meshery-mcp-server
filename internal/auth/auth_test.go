package auth

import (
	"context"
	"testing"

	"github.com/meshery-extensions/meshery-mcp-server/internal/config"
	"github.com/meshery-extensions/meshery-mcp-server/internal/meshery"
)

func TestResolver(t *testing.T) {
	t.Run("no token attaches nothing", func(t *testing.T) {
		if resolve := Resolver(config.AuthConfig{}); resolve != nil {
			t.Error("want nil resolver without a token")
		}
	})

	t.Run("token is attached to every request", func(t *testing.T) {
		resolve := Resolver(config.AuthConfig{Token: "abc"})
		if resolve == nil {
			t.Fatal("want a resolver for a token")
		}
		for range 2 {
			ctx, err := resolve(context.Background(), nil)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if got, ok := meshery.TokenFromContext(ctx); !ok || got != "abc" {
				t.Errorf("token = (%q, %v), want (%q, true)", got, ok, "abc")
			}
		}
	})

	t.Run("loaded token is trimmed and whitespace-only attaches nothing", func(t *testing.T) {
		for _, k := range []string{
			"MESHERY_SERVER_URL",
			"MESHERY_MCP_TRANSPORT",
			"MESHERY_MCP_HOST",
			"MESHERY_MCP_PORT",
			"MESHERY_MCP_ACCESS_KEY",
			"LOG_LEVEL",
			"LOG_FORMAT",
			"MESHERY_MCP_TOOLSETS",
		} {
			t.Setenv(k, "")
		}

		t.Setenv("MESHERY_API_TOKEN", " abc\r\n")
		cfg, err := config.Load("", config.Flags{})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		resolve := Resolver(cfg.Auth)
		if resolve == nil {
			t.Fatal("want a resolver for a trimmed token")
		}
		ctx, err := resolve(context.Background(), nil)
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if got, ok := meshery.TokenFromContext(ctx); !ok || got != "abc" {
			t.Errorf("token = (%q, %v), want (%q, true)", got, ok, "abc")
		}

		t.Setenv("MESHERY_API_TOKEN", "   \n\t ")
		cfg, err = config.Load("", config.Flags{})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if resolve := Resolver(cfg.Auth); resolve != nil {
			t.Error("want nil resolver for a whitespace-only token")
		}
	})
}
