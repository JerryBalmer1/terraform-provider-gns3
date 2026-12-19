package gns3

import (
	"context"
	"errors"
	"io"
	"sync"
)

// autoClient is the Client the provider uses. It makes no network call when
// built; the first operation asks the server which API generation it speaks
// (GET /v2/version, then GET /v3/version when the first answers 404) and every
// call goes to the v2 or the v3 client from then on. Resources never see which.
// A failed detection is not remembered: the server may come up later in the
// same run.
//
// Generated from the Client interface by hand-run tooling; keep one method per
// interface method.
type autoClient struct {
	cfg Config

	mu        sync.Mutex
	impl      Client
	preflight func(ctx context.Context, method, endpoint string) error
}

var _ Client = (*autoClient)(nil)
var _ Gated = (*autoClient)(nil)

// New returns a Client that detects the server's API generation on first use.
func New(cfg Config) Client { return &autoClient{cfg: cfg} }

// SetPreflight implements Gated; the gate is installed on the client that
// detection picks.
func (a *autoClient) SetPreflight(f func(ctx context.Context, method, endpoint string) error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.preflight = f
}

// APIVersion is "v2" or "v3" once an operation has detected it, "" before.
func (a *autoClient) APIVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.impl == nil {
		return ""
	}
	return a.impl.APIVersion()
}

// detect picks the implementation, once.
func (a *autoClient) detect(ctx context.Context) (Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.impl != nil {
		return a.impl, nil
	}
	v2 := NewV2(a.cfg)
	_, err := v2.GetVersion(ctx)
	chosen := v2
	if err != nil {
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			return nil, err // nothing answered
		}
		if apiErr.StatusCode == 404 {
			v3 := NewV3(a.cfg)
			if _, err3 := v3.GetVersion(ctx); err3 == nil {
				chosen = v3
			} else {
				return nil, err // neither generation answers; report the v2 answer
			}
		}
		// Any other status (401 on a 2.2 server with auth) is still a 2.2 server.
	}
	if g, ok := chosen.(Gated); ok && a.preflight != nil {
		g.SetPreflight(a.preflight)
	}
	a.impl = chosen
	return chosen, nil
}

func (a *autoClient) ListComputes(ctx context.Context) ([]Compute, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListComputes(ctx)
}

func (a *autoClient) GetCompute(ctx context.Context, computeID string) (*Compute, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetCompute(ctx, computeID)
}

func (a *autoClient) GetDrawing(ctx context.Context, projectID, drawingID string) (*Drawing, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetDrawing(ctx, projectID, drawingID)
}

func (a *autoClient) CreateDrawing(ctx context.Context, projectID string, req DrawingRequest) (*Drawing, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateDrawing(ctx, projectID, req)
}

func (a *autoClient) UpdateDrawing(ctx context.Context, projectID, drawingID string, req DrawingRequest) (*Drawing, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.UpdateDrawing(ctx, projectID, drawingID, req)
}

func (a *autoClient) DeleteDrawing(ctx context.Context, projectID, drawingID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteDrawing(ctx, projectID, drawingID)
}

func (a *autoClient) ListImages(ctx context.Context, computeID, emulator string) ([]Image, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListImages(ctx, computeID, emulator)
}

func (a *autoClient) UploadImage(ctx context.Context, computeID, emulator, filename string, content io.Reader) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.UploadImage(ctx, computeID, emulator, filename, content)
}

func (a *autoClient) GetImage(ctx context.Context, path string) (*Image, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetImage(ctx, path)
}

func (a *autoClient) DeleteImage(ctx context.Context, path string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteImage(ctx, path)
}

func (a *autoClient) ListDockerImages(ctx context.Context, computeID string) ([]string, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListDockerImages(ctx, computeID)
}

func (a *autoClient) ListLinks(ctx context.Context, projectID string) ([]Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListLinks(ctx, projectID)
}

func (a *autoClient) GetLink(ctx context.Context, projectID, linkID string) (*Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetLink(ctx, projectID, linkID)
}

func (a *autoClient) CreateLink(ctx context.Context, projectID string, req LinkCreateRequest) (*Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateLink(ctx, projectID, req)
}

func (a *autoClient) UpdateLink(ctx context.Context, projectID, linkID string, req LinkUpdateRequest) (*Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.UpdateLink(ctx, projectID, linkID, req)
}

func (a *autoClient) DeleteLink(ctx context.Context, projectID, linkID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteLink(ctx, projectID, linkID)
}

func (a *autoClient) StartCapture(ctx context.Context, projectID, linkID string, req CaptureStartRequest) (*Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.StartCapture(ctx, projectID, linkID, req)
}

func (a *autoClient) StopCapture(ctx context.Context, projectID, linkID string) (*Link, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.StopCapture(ctx, projectID, linkID)
}

func (a *autoClient) ListNodes(ctx context.Context, projectID string) ([]Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListNodes(ctx, projectID)
}

func (a *autoClient) GetNode(ctx context.Context, projectID, nodeID string) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetNode(ctx, projectID, nodeID)
}

func (a *autoClient) CreateNode(ctx context.Context, projectID string, req NodeCreateRequest) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateNode(ctx, projectID, req)
}

func (a *autoClient) CreateNodeFromTemplate(ctx context.Context, projectID, templateID string, req NodeFromTemplateRequest) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateNodeFromTemplate(ctx, projectID, templateID, req)
}

func (a *autoClient) UpdateNode(ctx context.Context, projectID, nodeID string, req NodeUpdateRequest) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.UpdateNode(ctx, projectID, nodeID, req)
}

func (a *autoClient) DeleteNode(ctx context.Context, projectID, nodeID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteNode(ctx, projectID, nodeID)
}

func (a *autoClient) StartNode(ctx context.Context, projectID, nodeID string) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.StartNode(ctx, projectID, nodeID)
}

func (a *autoClient) StopNode(ctx context.Context, projectID, nodeID string) (*Node, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.StopNode(ctx, projectID, nodeID)
}

func (a *autoClient) ReloadNode(ctx context.Context, projectID, nodeID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.ReloadNode(ctx, projectID, nodeID)
}

func (a *autoClient) SuspendNode(ctx context.Context, projectID, nodeID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.SuspendNode(ctx, projectID, nodeID)
}

func (a *autoClient) StartAllNodes(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.StartAllNodes(ctx, projectID)
}

func (a *autoClient) StopAllNodes(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.StopAllNodes(ctx, projectID)
}

func (a *autoClient) SuspendAllNodes(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.SuspendAllNodes(ctx, projectID)
}

func (a *autoClient) ReloadAllNodes(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.ReloadAllNodes(ctx, projectID)
}

func (a *autoClient) ReadNodeFile(ctx context.Context, projectID, nodeID, path string) ([]byte, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ReadNodeFile(ctx, projectID, nodeID, path)
}

func (a *autoClient) WriteNodeFile(ctx context.Context, projectID, nodeID, path string, content []byte) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.WriteNodeFile(ctx, projectID, nodeID, path, content)
}

func (a *autoClient) ListProjects(ctx context.Context) ([]Project, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListProjects(ctx)
}

func (a *autoClient) GetProject(ctx context.Context, projectID string) (*Project, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetProject(ctx, projectID)
}

func (a *autoClient) CreateProject(ctx context.Context, req ProjectCreateRequest) (*Project, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateProject(ctx, req)
}

func (a *autoClient) UpdateProject(ctx context.Context, projectID string, req ProjectUpdateRequest) (*Project, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.UpdateProject(ctx, projectID, req)
}

func (a *autoClient) OpenProject(ctx context.Context, projectID string) (*Project, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.OpenProject(ctx, projectID)
}

func (a *autoClient) CloseProject(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.CloseProject(ctx, projectID)
}

func (a *autoClient) DeleteProject(ctx context.Context, projectID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteProject(ctx, projectID)
}

func (a *autoClient) ListSnapshots(ctx context.Context, projectID string) ([]Snapshot, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListSnapshots(ctx, projectID)
}

func (a *autoClient) CreateSnapshot(ctx context.Context, projectID, name string) (*Snapshot, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateSnapshot(ctx, projectID, name)
}

func (a *autoClient) RestoreSnapshot(ctx context.Context, projectID, snapshotID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.RestoreSnapshot(ctx, projectID, snapshotID)
}

func (a *autoClient) DeleteSnapshot(ctx context.Context, projectID, snapshotID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteSnapshot(ctx, projectID, snapshotID)
}

func (a *autoClient) ListTemplates(ctx context.Context) ([]Template, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.ListTemplates(ctx)
}

func (a *autoClient) GetTemplate(ctx context.Context, templateID string) (*Template, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetTemplate(ctx, templateID)
}

func (a *autoClient) CreateTemplate(ctx context.Context, req TemplateCreateRequest) (*Template, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.CreateTemplate(ctx, req)
}

func (a *autoClient) UpdateTemplate(ctx context.Context, templateID string, req TemplateUpdateRequest) (*Template, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.UpdateTemplate(ctx, templateID, req)
}

func (a *autoClient) DeleteTemplate(ctx context.Context, templateID string) error {
	c, err := a.detect(ctx)
	if err != nil {
		return err
	}
	return c.DeleteTemplate(ctx, templateID)
}

func (a *autoClient) GetVersion(ctx context.Context) (*Version, error) {
	c, err := a.detect(ctx)
	if err != nil {
		return nil, err
	}
	return c.GetVersion(ctx)
}
