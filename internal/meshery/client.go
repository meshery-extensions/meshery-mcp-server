// Package meshery provides the client used to call the Meshery server API.
package meshery

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	requestTimeout = 30 * time.Second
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
// decodes the reply into out. Its errors never quote the reply, because a reply
// could repeat the token.
func (c *Client) getJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	//nolint:gosec // G125: path segments are escaped by pathSegment before reaching here.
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
		return requestError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusUnauthorized, isLoginRedirect(resp):
		return fmt.Errorf("meshery asks for a login (HTTP %d): check MESHERY_API_TOKEN", resp.StatusCode)
	case isRedirect(resp):
		return fmt.Errorf("meshery redirects to %s (HTTP %d): check MESHERY_SERVER_URL", redirectTarget(resp, token), resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("meshery returned HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return errors.New("meshery returned an invalid reply")
	}
	return nil
}

// pathSegment escapes s for use as one segment of a URL path. A dot segment
// would lead to another endpoint, so it is an error; what says what s should be.
func pathSegment(s, what string) (string, error) {
	if s == "." || s == ".." {
		return "", fmt.Errorf("%q is not a %s", s, what)
	}
	return url.PathEscape(s), nil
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
func redirectTarget(resp *http.Response, token string) string {
	u, err := resp.Location()
	if err != nil {
		return "an unknown address"
	}
	target := u.Scheme + "://" + u.Host + u.Path
	if !isPlain(target) || token != "" && strings.Contains(target, token) {
		return "an address that is not shown because it may contain the token"
	}
	return target
}

// isPlain reports whether s has only characters that need no escaping in a URL.
// Text with any other character could hold the token in an escaped form.
func isPlain(s string) bool {
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.ContainsRune("-._~:/[]", c):
		default:
			return false
		}
	}
	return true
}

// requestError returns err if it describes the connection. Any other error is
// about a malformed reply and can quote it.
func requestError(err error) error {
	cause := err
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		cause = urlErr.Err
	}
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	if errors.As(cause, &netErr) || errors.As(cause, &certErr) ||
		errors.Is(cause, context.Canceled) || errors.Is(cause, io.EOF) || errors.Is(cause, http.ErrSchemeMismatch) {
		return err
	}
	return errors.New("meshery sent a malformed reply")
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
