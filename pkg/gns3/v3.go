package gns3

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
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
	core.reauth = a.relogin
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

// relogin is called after a 401 on a request that can be sent again. With a
// username it logs in afresh (the token expired, or the server restarted with a
// new key) and reports true; with only a token there is nothing to try. The
// login error is dropped: the caller returns the original 401.
func (a *v3Auth) relogin(ctx context.Context) bool {
	if a.core.cfg.Username == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t, err := a.login(ctx)
	if err != nil {
		return false
	}
	a.token = t
	return true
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
	return fmt.Sprintf("%s is not supported on GNS3 3.x by this provider release (it is ported for projects, templates, nodes, links, drawings, snapshots, images and the node power and capture actions only; see docs/api-v3-map.md)", e.what)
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

// ListDockerImages stays refused on 3.x. The old route is still routed
// (GET /v3/computes/local/docker/images, docs/api-v3-map.md), but the only
// answer seen was 409 "Cannot connect to unix socket /var/run/docker.sock" from
// a container without a Docker daemon, so its success shape was never observed
// (docs/api-drift-v3.md, "Not probed"). Nothing in the provider calls it.
func (c *v3Client) ListDockerImages(context.Context, string) ([]string, error) {
	return nil, notOnV3("listing Docker images")
}

// v3Image is an image as GET /v3/images and GET /v3/images/{path} return it.
type v3Image struct {
	Filename          string `json:"filename"`
	Path              string `json:"path"`
	ImageType         string `json:"image_type"`
	ImageSize         int64  `json:"image_size"`
	Checksum          string `json:"checksum"`
	ChecksumAlgorithm string `json:"checksum_algorithm"`
}

// image maps a v3 image onto Image: checksum is md5sum, image_size is
// filesize. 3.0.6 reports "md5" for every image seen (docs/api-drift-v3.md); any
// other algorithm would put a hash in MD5Sum that is not one, so it is an error.
func (i v3Image) image() (Image, error) {
	if i.ChecksumAlgorithm != "md5" {
		return Image{}, fmt.Errorf("GNS3 3.x reports a %q checksum for image %q; this provider release compares MD5 only", i.ChecksumAlgorithm, i.Path)
	}
	return Image{Filename: i.Filename, Path: i.Path, MD5Sum: i.Checksum, Filesize: i.ImageSize, ImageType: i.ImageType}, nil
}

// emulatorImageType is the image_type the 3.x server gives a file of each
// emulator (the dynamips emulator's images are "ios").
func emulatorImageType(emulator string) (string, bool) {
	switch emulator {
	case "qemu", "iou":
		return emulator, true
	case "dynamips":
		return "ios", true
	}
	return "", false
}

// v3ImagePath is the path after /v3/images/ for an image's file name or the
// absolute path the server reported. Each segment is escaped; an absolute path
// keeps its leading "/" as an empty first segment ("/v3/images//root/..."),
// which the server accepts (DELETE answered 204, GET 200).
func v3ImagePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = pathEscape(s)
	}
	return "/v3/images/" + strings.Join(segs, "/")
}

// ListImages is GET /v3/images[?image_type=...]. v3 has one list for the whole
// controller, so computeID is not sent (3.0.6 has no per-compute image list) and
// emulator becomes the image_type filter (qemu, iou; dynamips is ios). The list
// is the server's: names are not unique, the same file name can appear in more
// than one folder.
// GET /v3/images in the server's OpenAPI document; recorded in testdata/v3/images/list.
func (c *v3Client) ListImages(ctx context.Context, _, emulator string) ([]Image, error) {
	endpoint := "/v3/images"
	if t, ok := emulatorImageType(emulator); ok {
		endpoint += "?image_type=" + url.QueryEscape(t)
	}
	var raw []v3Image
	if err := c.do(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Image, 0, len(raw))
	for _, r := range raw {
		img, err := r.image()
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// GetImage is GET /v3/images/{path}: path is a file name ("x.img"), a path under
// the images folder ("sub/x.img") or the absolute path the server reported. A
// missing image is 404 "Image '<path>' not found". A bare file name that exists
// in two folders is answered 500 "Database error detected" (probed, see
// docs/api-drift-v3.md): read it by its absolute path.
func (c *v3Client) GetImage(ctx context.Context, path string) (*Image, error) {
	var raw v3Image
	if err := c.do(ctx, http.MethodGet, v3ImagePath(path), nil, &raw); err != nil {
		return nil, err
	}
	img, err := raw.image()
	if err != nil {
		return nil, err
	}
	return &img, nil
}

// DeleteImage is DELETE /v3/images/{path}: 204, 404 once gone, 409 "Image '<n>'
// is used by one or more templates: <names>" and 400 for a bare file name that
// matches several images (pass the absolute path).
func (c *v3Client) DeleteImage(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, v3ImagePath(path), nil, nil)
}

// UploadImage is POST /v3/images/upload/{filename} with the raw file as the body:
// 201 with the image. computeID and emulator are not sent: the server picks the
// folder from the type it detects in the file's content. A name that exists
// already is answered 500 "Database error detected" (UNIQUE constraint), so the
// caller checks first; this call never retries. The upload is not bound by
// Config.Timeout, only by ctx.
func (c *v3Client) UploadImage(ctx context.Context, _, _, filename string, content io.Reader) error {
	segs := strings.Split(filename, "/")
	for i, s := range segs {
		segs[i] = pathEscape(s)
	}
	endpoint := "/v3/images/upload/" + strings.Join(segs, "/")
	size := int64(-1)
	if f, ok := content.(interface{ Stat() (os.FileInfo, error) }); ok {
		fi, err := f.Stat()
		if err != nil {
			return fmt.Errorf("GNS3 API POST %s: reading image size: %w", endpoint, err)
		}
		size = fi.Size()
	}
	if content == nil {
		content, size = strings.NewReader(""), 0
	}
	upload := *c.httpClient
	upload.Timeout = 0
	_, _, err := c.sendStream(ctx, &upload, http.MethodPost, endpoint, content, size, "application/octet-stream", "")
	return err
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
