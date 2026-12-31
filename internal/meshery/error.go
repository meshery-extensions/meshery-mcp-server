package meshery

import (
	"fmt"

	"github.com/meshery/meshkit/errors"
)

const (
	ErrNotImplementedCode = "meshery-mcp-server-1009"
)

// ErrInsufficientScope is returned when Cloud answers 403: the token is
// valid but lacks the keychain scope or key the route requires. This is not
// an authentication failure and must not trigger sign-in.
type ErrInsufficientScope struct {
	// MissingScope is the scope or key Cloud identified as missing, when
	// Cloud's response identifies it; empty otherwise.
	MissingScope string
	Underlying   error
}

func (e *ErrInsufficientScope) Error() string {
	base := fmt.Sprintf("Cloud rejected the request (403 insufficient scope): %s", e.Underlying)
	if e.MissingScope != "" {
		return fmt.Sprintf("%s: the missing scope or key is %q. Ask your Cloud "+
			"administrator to grant it, or set MESHERY_KEYCHAIN_SCOPE to include it.", base, e.MissingScope)
	}
	return base + ". Cloud's response did not identify the missing scope or key; " +
		"verify that MESHERY_KEYCHAIN_SCOPE covers the keys this route needs."
}

func (e *ErrInsufficientScope) Unwrap() error { return e.Underlying }

// ErrNotImplemented is returned by every Registry method until its Meshery
// API call exists. Tools wrap it, so the AI sees a tool error naming the
// operation instead of data that looks real.
func ErrNotImplemented(operation string) error {
	return errors.New(ErrNotImplementedCode, errors.Alert,
		[]string{"Not implemented"},
		[]string{fmt.Sprintf("%s does not call the Meshery server yet", operation)},
		[]string{"This tool is a placeholder until its Meshery API call is implemented"},
		[]string{"Do not rely on this tool; it always returns this error for now"})
}
