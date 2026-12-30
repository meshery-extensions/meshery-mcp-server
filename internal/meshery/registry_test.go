package meshery

import (
	"context"
	"testing"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
	"github.com/meshery/meshkit/errors"
)

// Until a method calls Meshery, it must fail rather than return data that
// looks real.
func TestRegistry_NotImplemented(t *testing.T) {
	r := NewRegistry(&Client{})
	ctx := context.Background()

	calls := map[string]func() error{
		"SearchComponents": func() error {
			_, err := r.SearchComponents(ctx, "pod", "", "", 1, 25)
			return err
		},
		"GetComponent": func() error {
			_, err := r.GetComponent(ctx, "c1")
			return err
		},
		"ListRelationships": func() error {
			_, err := r.ListRelationships(ctx, tools.RelationshipFilter{}, 1, 25)
			return err
		},
		"ListDesigns": func() error {
			_, err := r.ListDesigns(ctx, "", 1, 25)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			if err := call(); errors.GetCode(err) != ErrNotImplementedCode {
				t.Errorf("err = %v, want code %s", err, ErrNotImplementedCode)
			}
		})
	}
}
