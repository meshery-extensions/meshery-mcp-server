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

	defaultMaxRetries = 3
	// maxErrorBodyBytes bounds how much of an error response is read. The
	// caller's token length is added so a token split by the bound is still
	// redacted before truncation.
	maxErrorBodyBytes = 64 << 10
)

var errResponseTooLarge = errors.New("response exceeds size limit")

// Client knows where Meshery is. It holds no identity: the caller's token
// travels with each request's context (see WithToken).
type Client struct {
	baseURL    string
	http       *http.Client
	maxRetries int
	backoff    Backoff
	sleep      func(context.Context, time.Duration) error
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
		maxRetries: defaultMaxRetries,
		backoff:    Backoff{Base: DefaultBaseBackoff, Cap: DefaultCapBackoff},
		sleep:      sleepContext,
	}
}

func (c *Client) endpointURL(endpoint string, query url.Values) (*url.URL, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, err
	}
	//nolint:gosec // G125: path segments are escaped by pathSegment before reaching here.
	u = u.JoinPath(endpoint)
	if query == nil {
		u.RawQuery = ""
	} else {
		u.RawQuery = query.Encode()
	}
	return u, nil
}

func redactedURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<unparsable URL>"
	}
	return u.Redacted()
}

// sanitizeURLError returns err with any *url.Error URL redacted so embedded
// credentials cannot leak through Unwrap or logging.
func sanitizeURLError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	sanitized := *urlErr
	sanitized.URL = redactedURL(urlErr.URL)
	return &sanitized
}

// getJSON sends a GET request to endpoint, relative to the Meshery URL, and
// decodes the reply into out. A 429 or 503 response is retried up to
// maxRetries times, honoring Retry-After or falling back to exponential
// backoff with jitter. Non-2xx responses return typed API errors. Its errors
// never quote the reply unredacted, because a reply could repeat the token.
func (c *Client) getJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	u, err := c.endpointURL(endpoint, query)
	if err != nil {
		return err
	}
	token, _ := TokenFromContext(ctx)

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		if token != "" {
			req.AddCookie(&http.Cookie{Name: tokenCookie, Value: token}) //nolint:gosec // G124: request cookie, attributes belong to responses
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return requestError(err)
		}

		if resp.StatusCode == http.StatusOK {
			decodeErr := json.NewDecoder(resp.Body).Decode(out)
			_ = resp.Body.Close()
			if decodeErr != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if errors.Is(decodeErr, context.Canceled) || errors.Is(decodeErr, context.DeadlineExceeded) {
					return requestError(decodeErr)
				}
				return errors.New("meshery returned an invalid reply")
			}
			return nil
		}

		body, readErr := readLimited(resp.Body, maxErrorBodyBytes+int64(len(token)))
		_ = resp.Body.Close()
		// Cancellation during the body read is still returned to the caller.
		if readErr != nil && !errors.Is(readErr, errResponseTooLarge) &&
			(ctx.Err() != nil || errors.Is(readErr, context.Canceled) || errors.Is(readErr, context.DeadlineExceeded)) {
			return requestError(readErr)
		}
		// If the diagnostic body was incomplete, body is nil; status and
		// headers still classify the response, including retryable 429/503.

		result := Classify(resp, body)
		switch {
		case result.Class == ClassReauth || isLoginRedirect(resp):
			return fmt.Errorf("meshery asks for a login (HTTP %d): check MESHERY_API_TOKEN", resp.StatusCode)
		case isRedirect(resp):
			return fmt.Errorf("meshery redirects to %s (HTTP %d): check MESHERY_SERVER_URL", redirectTarget(resp, token), resp.StatusCode)
		case result.Class == ClassInsufficientScope:
			return &ErrInsufficientScope{
				MissingScope: redact(token, result.MissingScope),
				Underlying:   newAPIError(http.MethodGet, endpoint, resp.StatusCode, body, token),
			}
		case result.Class == ClassRateLimited || result.Class == ClassServiceUnavailable:
			if attempt >= c.maxRetries {
				return newAPIError(http.MethodGet, endpoint, resp.StatusCode, body, token)
			}
			delay := result.RetryAfter
			capDelay := c.backoff.Cap
			if capDelay <= 0 {
				capDelay = DefaultCapBackoff
			}
			if delay > capDelay {
				// Retrying earlier than the server asked would defeat the
				// rate limit; waiting that long would stall the tool call.
				return newAPIError(http.MethodGet, endpoint, resp.StatusCode, body, token)
			}
			if delay <= 0 {
				delay = c.backoff.Delay(attempt)
			}
			if err := c.requestSleep(ctx, delay); err != nil {
				return err
			}
			continue
		default:
			return newAPIError(http.MethodGet, endpoint, resp.StatusCode, body, token)
		}
	}
}

// readLimited reads at most limit bytes. On overflow it returns the truncated
// bytes and errResponseTooLarge so callers can decide whether to reject or
// use the prefix.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return b[:limit], errResponseTooLarge
	}
	return b, nil
}

func (c *Client) requestSleep(ctx context.Context, delay time.Duration) error {
	if c.sleep != nil {
		return c.sleep(ctx, delay)
	}
	return sleepContext(ctx, delay)
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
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
		return sanitizeURLError(err)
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
