// Package meshery provides the client used to call the Meshery server API.
package meshery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	// maxErrorBody is how much of an error reply is read, and maxErrorText how
	// much of it is shown to the AI.
	maxErrorBody = 64 << 10
	maxErrorText = 512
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
			// Meshery redirects to its login page when it needs a user, and a
			// proxy may redirect too. Report that instead of following it.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// getJSON sends a GET request to endpoint, relative to the Meshery URL, and
// decodes the reply into out.
func (c *Client) getJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	u = u.JoinPath(endpoint)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	token, ok := TokenFromContext(ctx)
	if ok {
		req.AddCookie(&http.Cookie{Name: tokenCookie, Value: token}) //nolint:gosec // G124: request cookie, attributes belong to responses
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusUnauthorized, isLoginRedirect(resp):
		return fmt.Errorf("meshery asks for a login (HTTP %d): check MESHERY_API_TOKEN", resp.StatusCode)
	case isRedirect(resp):
		return fmt.Errorf("meshery redirects to %s (HTTP %d): check MESHERY_SERVER_URL", redirectTarget(resp), resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return fmt.Errorf("meshery returned HTTP %d: %s", resp.StatusCode, errorText(string(body), token))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("meshery returned an invalid reply: %w", err)
	}
	return nil
}

func isRedirect(resp *http.Response) bool {
	return resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest
}

// isLoginRedirect reports whether resp leads to a page where a user signs in:
// Meshery's provider page, or the login page of Meshery or its provider.
func isLoginRedirect(resp *http.Response) bool {
	if !isRedirect(resp) {
		return false
	}
	u, err := resp.Location()
	if err != nil {
		return false
	}
	page := path.Base(u.Path)
	return page == "provider" || page == "login"
}

// redirectTarget returns where resp leads, without the parts of the URL that
// can hold a credential.
func redirectTarget(resp *http.Response) string {
	u, err := resp.Location()
	if err != nil {
		return "an unknown address"
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
}

// errorText prepares an error reply for the caller. The reply could repeat the
// token, which must never be shown.
func errorText(body, token string) string {
	if token != "" {
		body = strings.ReplaceAll(body, token, "[REDACTED]")
	}
	body = strings.TrimSpace(body)
	if len(body) > maxErrorText {
		body = body[:maxErrorText]
	}
	return strings.ToValidUTF8(body, "")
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
