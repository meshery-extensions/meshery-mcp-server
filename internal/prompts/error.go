package prompts

import (
	"fmt"

	"github.com/meshery/meshkit/errors"
)

const (
	ErrServerRequiredCode   = "meshery-mcp-server-1041"
	ErrRequiredArgumentCode = "meshery-mcp-server-1042"
)

// ErrServerRequired is returned when Register is called with a nil MCP server.
func ErrServerRequired() error {
	return errors.New(ErrServerRequiredCode, errors.Alert,
		[]string{"MCP server is required"},
		[]string{"prompts.Register was called with a nil *mcp.Server"},
		[]string{"A nil *mcp.Server was passed to prompts.Register"},
		[]string{"Pass a non-nil *mcp.Server to prompts.Register"})
}

// ErrRequiredArgument is returned when a prompt invocation is missing a required argument.
func ErrRequiredArgument(name string) error {
	return errors.New(ErrRequiredArgumentCode, errors.Alert,
		[]string{"Required prompt argument is missing"},
		[]string{fmt.Sprintf("prompts: required argument %q is missing", name)},
		[]string{fmt.Sprintf("The %q argument was not provided or was empty", name)},
		[]string{fmt.Sprintf("Provide a non-empty %q argument when invoking the prompt", name)})
}
