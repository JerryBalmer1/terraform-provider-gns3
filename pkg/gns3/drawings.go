package gns3

import (
	"context"
	"net/http"
)

// DrawingsAPI covers /v2/projects/{project_id}/drawings.
type DrawingsAPI interface {
	GetDrawing(ctx context.Context, projectID, drawingID string) (*Drawing, error)
	CreateDrawing(ctx context.Context, projectID string, req DrawingRequest) (*Drawing, error)
	UpdateDrawing(ctx context.Context, projectID, drawingID string, req DrawingRequest) (*Drawing, error)
	DeleteDrawing(ctx context.Context, projectID, drawingID string) error
}

// Drawing is the drawing object. SVG is the element text; 2.2.61 replaces a
// value that is not SVG with "<svg></svg>" (docs/api-drift.md).
type Drawing struct {
	DrawingID string `json:"drawing_id"`
	ProjectID string `json:"project_id"`
	SVG       string `json:"svg"`
	X         int64  `json:"x"`
	Y         int64  `json:"y"`
	Z         int64  `json:"z"`
	Rotation  int64  `json:"rotation"`
	Locked    bool   `json:"locked"`
}

// DrawingRequest is the POST and PUT body. A nil field is left out: on create
// the server's default applies, on update the stored value is kept.
type DrawingRequest struct {
	SVG      *string `json:"svg,omitempty"`
	X        *int64  `json:"x,omitempty"`
	Y        *int64  `json:"y,omitempty"`
	Z        *int64  `json:"z,omitempty"`
	Rotation *int64  `json:"rotation,omitempty"`
	Locked   *bool   `json:"locked,omitempty"`
}

func drawingsPath(projectID string) string {
	return "/v2/projects/" + pathEscape(projectID) + "/drawings"
}

func drawingPath(projectID, drawingID string) string {
	return drawingsPath(projectID) + "/" + pathEscape(drawingID)
}

// GetDrawing is GET /v2/projects/{project_id}/drawings/{drawing_id} (200).
// 2.2.61 answers 403 "The project is not opened" on a closed project.
// https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawingsdrawingid.html
func (c *v2Client) GetDrawing(ctx context.Context, projectID, drawingID string) (*Drawing, error) {
	var out Drawing
	if err := c.do(ctx, http.MethodGet, drawingPath(projectID, drawingID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateDrawing is POST /v2/projects/{project_id}/drawings (201).
// https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawings.html
func (c *v2Client) CreateDrawing(ctx context.Context, projectID string, req DrawingRequest) (*Drawing, error) {
	var out Drawing
	if err := c.do(ctx, http.MethodPost, drawingsPath(projectID), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateDrawing is PUT /v2/projects/{project_id}/drawings/{drawing_id} (201):
// any subset of the fields, the rest is kept.
// https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawingsdrawingid.html
func (c *v2Client) UpdateDrawing(ctx context.Context, projectID, drawingID string, req DrawingRequest) (*Drawing, error) {
	var out Drawing
	if err := c.do(ctx, http.MethodPut, drawingPath(projectID, drawingID), req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteDrawing is DELETE /v2/projects/{project_id}/drawings/{drawing_id}
// (204). 2.2.61 answers 409 "Drawing ID ... cannot be deleted because it is
// locked" for a locked drawing.
// https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawingsdrawingid.html
func (c *v2Client) DeleteDrawing(ctx context.Context, projectID, drawingID string) error {
	return c.do(ctx, http.MethodDelete, drawingPath(projectID, drawingID), nil, nil)
}
