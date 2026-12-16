package gns3

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// v3Client implements Client against GNS3 server 3.x (/v3). Most calls are the
// v2 calls with the prefix swapped and live on the embedded restCore; this file
// holds the ones that differ and the APIs not ported yet. docs/api-v3-map.md
// lists every call, recorded from the 3.0.6 server's own OpenAPI document.
type v3Client struct{ *restCore }

var _ Client = (*v3Client)(nil)

// NewV3 returns a Client for the GNS3 3.x REST API (/v3). It authenticates with
// the JWT in Config.Token when set, otherwise it logs in once with Username and
// Password (POST /v3/access/users/login) on the first request that needs a
// token. Building the client makes no network call.
func NewV3(cfg Config) Client {
	core := newCore(cfg, "/v3")
	a := &v3Auth{core: core, token: cfg.Token}
	core.authorize = a.authorize
	return &v3Client{core}
}

func (c *v3Client) APIVersion() string { return "v3" }

// v3Auth holds the bearer token for one client.
type v3Auth struct {
	core *restCore
	mu   sync.Mutex
	// token is Config.Token, or the token a login returned.
	token string
}

func (a *v3Auth) authorize(ctx context.Context, req *http.Request) error {
	if req.URL.Path == "/v3/version" {
		return nil // answered without credentials
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token == "" {
		if a.core.cfg.Username == "" {
			return nil // no credentials: the server answers 401 and the caller sees it
		}
		t, err := a.login(ctx)
		if err != nil {
			return err
		}
		a.token = t
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	return nil
}

// login is POST /v3/access/users/login (form body username and password; 200
// {"access_token", "token_type"}, 401 on bad credentials).
func (a *v3Auth) login(ctx context.Context) (string, error) {
	const endpoint = "/v3/access/users/login"
	form := url.Values{"username": {a.core.cfg.Username}, "password": {a.core.cfg.Password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.core.baseURL+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if a.core.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", a.core.cfg.UserAgent)
	}
	resp, err := a.core.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("GNS3 API POST %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		// The request body holds the password; it is not quoted.
		return "", &APIError{Method: http.MethodPost, Endpoint: endpoint, StatusCode: resp.StatusCode, Message: errorMessage(body), ResponseBody: string(body)}
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("GNS3 API POST %s returned HTTP 200 without an access_token", endpoint)
	}
	return out.AccessToken, nil
}

// StartNode is POST /v3/projects/{project_id}/nodes/{node_id}/start. v3
// answers 204 with no body (v2: 200 and the node), so the node is read back.
func (c *v3Client) StartNode(ctx context.Context, projectID, nodeID string) (*Node, error) {
	if err := c.do(ctx, http.MethodPost, nodePath(projectID, nodeID)+"/start", struct{}{}, nil); err != nil {
		return nil, err
	}
	return c.GetNode(ctx, projectID, nodeID)
}

// StopNode is POST /v3/projects/{project_id}/nodes/{node_id}/stop (204; v2: 200
// and the node), so the node is read back.
func (c *v3Client) StopNode(ctx context.Context, projectID, nodeID string) (*Node, error) {
	if err := c.do(ctx, http.MethodPost, nodePath(projectID, nodeID)+"/stop", struct{}{}, nil); err != nil {
		return nil, err
	}
	return c.GetNode(ctx, projectID, nodeID)
}

// StartCapture is POST /v3/projects/{project_id}/links/{link_id}/capture/start
// (v2: .../start_capture).
func (c *v3Client) StartCapture(ctx context.Context, projectID, linkID string, req CaptureStartRequest) (*Link, error) {
	var out Link
	if err := c.do(ctx, http.MethodPost, linkPath(projectID, linkID)+"/capture/start", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StopCapture is POST /v3/projects/{project_id}/links/{link_id}/capture/stop
// (v2: .../stop_capture). v3 answers 204 with no body, so the link is read back.
func (c *v3Client) StopCapture(ctx context.Context, projectID, linkID string) (*Link, error) {
	if err := c.do(ctx, http.MethodPost, linkPath(projectID, linkID)+"/capture/stop", struct{}{}, nil); err != nil {
		return nil, err
	}
	return c.GetLink(ctx, projectID, linkID)
}

// ErrNotOnV3 is wrapped by every call this provider release has not ported to
// the v3 API.
type notOnV3Error struct{ what string }

func (e *notOnV3Error) Error() string {
	return fmt.Sprintf("%s is not supported on GNS3 3.x by this provider release (it is ported for projects, templates, nodes, links and the node power actions only; see docs/api-v3-map.md)", e.what)
}

// IsNotOnV3 reports whether err says a call is not ported to the v3 API.
func IsNotOnV3(err error) bool { _, ok := err.(*notOnV3Error); return ok }

func notOnV3(what string) error { return &notOnV3Error{what} }

// NotOnV3 returns the error for a feature that is not ported to the v3 API;
// what names it ("gns3_nat", "drawings"). IsNotOnV3 recognises it.
func NotOnV3(what string) error { return notOnV3(what) }

func (c *v3Client) ListComputes(context.Context) ([]Compute, error) {
	return nil, notOnV3("listing computes")
}
func (c *v3Client) GetCompute(context.Context, string) (*Compute, error) {
	return nil, notOnV3("reading a compute")
}
func (c *v3Client) GetDrawing(context.Context, string, string) (*Drawing, error) {
	return nil, notOnV3("drawings")
}
func (c *v3Client) CreateDrawing(context.Context, string, DrawingRequest) (*Drawing, error) {
	return nil, notOnV3("drawings")
}
func (c *v3Client) UpdateDrawing(context.Context, string, string, DrawingRequest) (*Drawing, error) {
	return nil, notOnV3("drawings")
}
func (c *v3Client) DeleteDrawing(context.Context, string, string) error { return notOnV3("drawings") }
func (c *v3Client) ListImages(context.Context, string, string) ([]Image, error) {
	return nil, notOnV3("images")
}
func (c *v3Client) UploadImage(context.Context, string, string, string, io.Reader) error {
	return notOnV3("images")
}
func (c *v3Client) ListDockerImages(context.Context, string) ([]string, error) {
	return nil, notOnV3("images")
}
func (c *v3Client) ListSnapshots(context.Context, string) ([]Snapshot, error) {
	return nil, notOnV3("snapshots")
}
func (c *v3Client) CreateSnapshot(context.Context, string, string) (*Snapshot, error) {
	return nil, notOnV3("snapshots")
}
func (c *v3Client) RestoreSnapshot(context.Context, string, string) error {
	return notOnV3("snapshots")
}
func (c *v3Client) DeleteSnapshot(context.Context, string, string) error {
	return notOnV3("snapshots")
}

// CreateNodeFromTemplate is POST /v3/projects/{project_id}/templates/{template_id}.
// 3.0.6 accepts "name" in the body and ignores it (the node gets the
// template's default_name_format, PC1, PC2, ...; v2 honours it), so a
// requested name that differs is applied with PUT .../nodes/{node_id}.
//
// The server also de-duplicates names silently (a node renamed to a name in
// use becomes "PC31"), and nodes created in parallel from one template take
// each other's requested names (A asks for PC3 and gets PC1 while B asks for
// PC1 and gets PC3). So the node first moves to a name of its own, which frees
// the one it holds, then to the requested name, retried while a sibling still
// holds it.
func (c *v3Client) CreateNodeFromTemplate(ctx context.Context, projectID, templateID string, req NodeFromTemplateRequest) (*Node, error) {
	n, err := c.restCore.CreateNodeFromTemplate(ctx, projectID, templateID, req)
	if err != nil || req.Name == nil || *req.Name == n.Name {
		return n, err
	}
	rename := func(name string) (*Node, error) {
		return c.UpdateNode(ctx, projectID, n.NodeID, NodeUpdateRequest{ComputeID: n.ComputeID, Name: name, NodeType: n.NodeType})
	}
	fail := func(err error) (*Node, error) {
		return n, fmt.Errorf("node %s was created from template %s as %q, and renaming it to %q failed: %w", n.NodeID, templateID, n.Name, *req.Name, err)
	}
	if _, err := rename("tf-" + n.NodeID[:8]); err != nil {
		return fail(err)
	}
	var last *Node
	for attempt := 0; attempt < 30; attempt++ {
		if last, err = rename(*req.Name); err != nil {
			return fail(err)
		}
		if last.Name == *req.Name {
			return last, nil
		}
		select {
		case <-ctx.Done():
			return fail(ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fail(fmt.Errorf("the server kept the name %q: another node in the project holds %q", last.Name, *req.Name))
}

// CreateTemplate is POST /v3/templates. 2.2.61 refuses a key the template type
// does not have (400 "'ram' was unexpected"); 3.0.6 accepts it and drops it
// from the stored template. The provider's trial create relies on a refusal,
// so a key missing from the answer is reported as one, after the template just
// created is deleted again.
func (c *v3Client) CreateTemplate(ctx context.Context, req TemplateCreateRequest) (*Template, error) {
	t, err := c.restCore.CreateTemplate(ctx, req)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for k := range req.Properties {
		if _, ok := t.Properties[k]; !ok {
			dropped = append(dropped, "'"+k+"'")
		}
	}
	if len(dropped) == 0 {
		return t, nil
	}
	sort.Strings(dropped)
	if err := c.DeleteTemplate(ctx, t.TemplateID); err != nil && !IsNotFound(err) {
		return nil, fmt.Errorf("%s was unexpected: a %s template has no such property, and GNS3 3.x accepts and discards it; "+
			"the template %q (%s) it created could not be deleted: %w", strings.Join(dropped, ", "), req.TemplateType, t.Name, t.TemplateID, err)
	}
	return nil, fmt.Errorf("%s was unexpected: a %s template has no such property, and GNS3 3.x accepts and discards it", strings.Join(dropped, ", "), req.TemplateType)
}
