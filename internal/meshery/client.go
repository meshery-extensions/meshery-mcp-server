// Package meshery provides the client used to call the Meshery server API.
package meshery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	// maxErrorBody is how much of an error reply is shown to the AI.
	maxErrorBody = 512
	// tokenCookie is where Meshery Server reads the provider token.
	tokenCookie = "token"
)

// Client knows where Meshery is. It holds no identity: the caller's token
// travels with each request's context (see WithToken).
type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http: &http.Client{
			Timeout: requestTimeout,
			// Meshery redirects to its login page when it needs a user. Report
			// that instead of following it and reading HTML.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// getJSON sends a GET request to path, relative to the Meshery URL, and
// decodes the reply into out.
func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	u = u.JoinPath(path)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if token, ok := TokenFromContext(ctx); ok {
		req.AddCookie(&http.Cookie{Name: tokenCookie, Value: token})
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest:
		return fmt.Errorf("meshery asks for a login (HTTP %d): check MESHERY_API_TOKEN", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return fmt.Errorf("meshery returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("meshery returned an invalid reply: %w", err)
	}
	return nil
}

type tokenKey struct{}

// credentials is stored in the context by pointer so that printing the
// context never shows the token. A context prints its values with their
// String method, and fmt's %#v prints a pointer held inside another value as
// an address. A string, even of a type with a String method, would appear
// in full under %#v.
type credentials struct {
	token string
}

func (*credentials) String() string { return "[REDACTED]" }

// WithToken returns a copy of ctx carrying the Meshery token for this request.
func WithToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, &credentials{token: token})
}

// TokenFromContext returns the Meshery token carried by ctx, if any.
func TokenFromContext(ctx context.Context) (string, bool) {
	c, ok := ctx.Value(tokenKey{}).(*credentials)
	if !ok || c.token == "" {
		return "", false
	}
	return c.token, true
}
