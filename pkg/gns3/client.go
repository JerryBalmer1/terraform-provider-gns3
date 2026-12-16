package gns3

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client is every GNS3 controller operation the provider uses.
type Client interface {
	ProjectsAPI
	NodesAPI
	LinksAPI
	TemplatesAPI
	ComputesAPI
	ImagesAPI
	SnapshotsAPI
	DrawingsAPI
	VersionAPI

	// APIVersion is the REST API generation this client speaks, "v2" or "v3".
	APIVersion() string
}

// Config holds connection settings shared by every API generation.
type Config struct {
	Scheme             string // "http" or "https"
	Host               string
	Port               int64
	Username           string // v2: HTTP Basic auth user
	Password           string // v2: HTTP Basic auth password
	Token              string // v3: JWT bearer token; unused by v2
	InsecureSkipVerify bool
	UserAgent          string
	Timeout            time.Duration // per request; 0 means 2 minutes
}

// BaseURL is scheme://host:port with no trailing slash.
func (c Config) BaseURL() string {
	scheme := c.Scheme
	if scheme == "" {
		scheme = "http"
	}
	return (&url.URL{Scheme: scheme, Host: net.JoinHostPort(c.Host, strconv.FormatInt(c.Port, 10))}).String()
}

// APIError is a non-2xx response from the server. Error() always names the
// method, the endpoint, the HTTP status and the server's message, then adds
// the request body that was sent and any part of the response body the
// message leaves out.
type APIError struct {
	Method       string
	Endpoint     string // path including /v2 prefix and IDs
	StatusCode   int
	Message      string // "message" from the server's JSON error body, or the raw body
	RequestBody  string // JSON sent, "" when the request had no body
	ResponseBody string // raw body received
}

// maxErrorBody caps each body quoted in Error().
const maxErrorBody = 4096

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	s := fmt.Sprintf("GNS3 API %s %s returned HTTP %d: %s", e.Method, e.Endpoint, e.StatusCode, msg)
	if e.RequestBody != "" && e.RequestBody != "{}" {
		s += "\nRequest body: " + truncate(e.RequestBody)
	}
	if responseAddsDetail(e.ResponseBody, e.Message) {
		s += "\nResponse body: " + truncate(e.ResponseBody)
	}
	return s
}

// responseAddsDetail is false when the body is empty, is the message itself,
// or is a JSON object holding only "message" and "status".
func responseAddsDetail(body, message string) bool {
	body = strings.TrimSpace(body)
	if body == "" || body == message {
		return false
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &obj) != nil {
		return true
	}
	for k := range obj {
		if k != "message" && k != "status" {
			return true
		}
	}
	return false
}

func truncate(s string) string {
	if len(s) <= maxErrorBody {
		return s
	}
	return s[:maxErrorBody] + fmt.Sprintf("... (%d bytes)", len(s))
}

// IsNotFound reports whether err is an APIError with HTTP 404.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// restCore is what the v2 and v3 clients share: the HTTP transport and every
// call whose path and bodies are the same on both generations. Paths in this
// package are written in their v2 form ("/v2/projects/..."); prefix replaces
// the leading "/v2" when the request is sent, so a v3 client reaches
// "/v3/projects/...". A call whose v3 form differs is overridden on v3Client
// (see v3.go); docs/api-v3-map.md lists them.
type restCore struct {
	cfg        Config
	baseURL    string
	httpClient *http.Client
	preflight  func(ctx context.Context, method, endpoint string) error
	prefix     string // "/v2" or "/v3"
	// authorize adds credentials to a request; nil sends none.
	authorize func(ctx context.Context, req *http.Request) error
	// reauth is called once when a request with a replayable body answers 401;
	// it reports whether fresh credentials were obtained and the request
	// should be sent again. nil: a 401 is final.
	reauth func(ctx context.Context) bool
}

// v2Client implements Client against GNS3 server 2.2.x.
type v2Client struct{ *restCore }

var _ Client = (*v2Client)(nil)
var _ Gated = (*restCore)(nil)

// Gated is implemented by clients that can run a check before their first
// real request. Building a client makes no network call; the provider uses
// the gate to check the server version once, on the first operation that
// needs the server.
type Gated interface {
	// SetPreflight installs f. f runs before every request except
	// GET /v2/version and GET /v3/version, with the method and endpoint about
	// to be sent; a non-nil error is returned in place of the request. Call it
	// before the client is shared.
	SetPreflight(f func(ctx context.Context, method, endpoint string) error)
}

// SetPreflight implements Gated.
func (c *restCore) SetPreflight(f func(ctx context.Context, method, endpoint string) error) {
	c.preflight = f
}

func newCore(cfg Config, prefix string) *restCore {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.InsecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &restCore{
		cfg:        cfg,
		baseURL:    cfg.BaseURL(),
		httpClient: &http.Client{Transport: transport, Timeout: timeout},
		prefix:     prefix,
	}
}

// NewV2 returns a Client for the GNS3 2.2.x REST API (/v2). Config.Token is
// ignored; v2 authenticates with HTTP Basic auth when Username is set.
func NewV2(cfg Config) Client {
	core := newCore(cfg, "/v2")
	if cfg.Username != "" {
		core.authorize = func(_ context.Context, req *http.Request) error {
			req.SetBasicAuth(cfg.Username, cfg.Password)
			return nil
		}
	}
	return &v2Client{core}
}

func (c *v2Client) APIVersion() string { return "v2" }

// do sends one request. body is JSON-encoded when non-nil; out is decoded from
// a 2xx response body when non-nil. Any non-2xx status becomes an *APIError.
func (c *restCore) do(ctx context.Context, method, endpoint string, body, out any) error {
	var sent []byte
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("GNS3 API %s %s: encoding request body: %w", method, endpoint, err)
		}
		sent = buf
	}
	respBody, status, err := c.send(ctx, method, endpoint, sent, "application/json")
	if err != nil {
		return err
	}
	if out == nil || len(bytes.TrimSpace(respBody)) == 0 {
		return nil
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("GNS3 API %s %s returned HTTP %d; decoding body: %w", method, endpoint, status, err)
	}
	return nil
}

// authError is a failure to obtain credentials (a refused login), as opposed
// to a request the server refused with 401; send does not log in again for it.
type authError struct{ err error }

func (e *authError) Error() string { return e.err.Error() }
func (e *authError) Unwrap() error { return e.err }

// send sends one request with a raw body (none when body is nil) and returns
// the 2xx response body. Any non-2xx status becomes an *APIError.
func (c *restCore) send(ctx context.Context, method, endpoint string, body []byte, contentType string) ([]byte, int, error) {
	do := func() ([]byte, int, error) {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		return c.sendStream(ctx, c.httpClient, method, endpoint, reader, -1, contentType, string(body))
	}
	out, status, err := do()
	var apiErr *APIError
	var failedLogin *authError
	if c.reauth != nil && !errors.As(err, &failedLogin) && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized && c.reauth(ctx) {
		return do()
	}
	return out, status, err
}

// sendStream is send with a streamed body. size is the body length, or -1
// when it is unknown or the reader reports it itself; errBody is what an
// APIError quotes as the request body.
func (c *restCore) sendStream(ctx context.Context, hc *http.Client, method, endpoint string, body io.Reader, size int64, contentType, errBody string) ([]byte, int, error) {
	if c.prefix != "/v2" && strings.HasPrefix(endpoint, "/v2/") {
		endpoint = c.prefix + endpoint[len("/v2"):]
	}
	if c.preflight != nil && !(method == http.MethodGet && (endpoint == "/v2/version" || endpoint == "/v3/version")) {
		if err := c.preflight(ctx, method, endpoint); err != nil {
			return nil, 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+endpoint, body)
	if err != nil {
		return nil, 0, fmt.Errorf("GNS3 API %s %s: building request: %w", method, endpoint, err)
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}
	if c.authorize != nil {
		if err := c.authorize(ctx, req); err != nil {
			return nil, 0, &authError{fmt.Errorf("GNS3 API %s %s: authenticating: %w", method, endpoint, err)}
		}
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("GNS3 API %s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("GNS3 API %s %s returned HTTP %d; reading body: %w", method, endpoint, resp.StatusCode, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, resp.StatusCode, &APIError{
			Method: method, Endpoint: endpoint, StatusCode: resp.StatusCode, Message: c.errorMessage(respBody),
			RequestBody: errBody, ResponseBody: string(respBody),
		}
	}
	return respBody, resp.StatusCode, nil
}

// errorMessage pulls "message" out of the server's error body
// ({"message": "...", "status": N}, per the 409 sample on
// https://gns3-server.readthedocs.io/en/stable/api/v2/controller/link/projectsprojectidlinks.html),
// falling back to the trimmed raw body.
func errorMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return e.Message
	}
	return strings.TrimSpace(string(body))
}

// errorMessage is the package function plus, on /v3, FastAPI's own
// {"detail": "Not Found"} shape that unknown routes and wrong methods answer
// (docs/api-drift-v3.md, "Error body shape"). v3 error bodies have no "status".
func (c *restCore) errorMessage(body []byte) string {
	if c.prefix == "/v3" {
		var e struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		}
		if json.Unmarshal(body, &e) == nil && e.Message == "" && e.Detail != "" {
			return e.Detail
		}
	}
	return errorMessage(body)
}

func pathEscape(id string) string { return url.PathEscape(id) }
