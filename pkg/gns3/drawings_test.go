package gns3

import (
	"context"
	"testing"
)

const (
	drawingProject = "c3cb9a7c-7311-48ed-80b1-e217c9f5b4eb"
	drawingID      = "ed5c2fed-da73-4bda-8fb9-272906a65e85"
	drawingSVG     = `<svg height="60" width="200"><text x="10" y="35">Core</text></svg>`
)

func TestCreateDrawing(t *testing.T) {
	d, err := replay(t, "drawings/create").CreateDrawing(context.Background(), drawingProject, DrawingRequest{
		SVG: ptr(drawingSVG), X: ptr(int64(-50)), Y: ptr(int64(40)), Z: ptr(int64(5)), Rotation: ptr(int64(90)), Locked: ptr(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Drawing{DrawingID: drawingID, ProjectID: drawingProject, SVG: drawingSVG, X: -50, Y: 40, Z: 5, Rotation: 90, Locked: true}
	if *d != want {
		t.Fatalf("got %+v, want %+v", *d, want)
	}
}

func TestGetDrawing(t *testing.T) {
	d, err := replay(t, "drawings/get").GetDrawing(context.Background(), drawingProject, drawingID)
	if err != nil {
		t.Fatal(err)
	}
	if d.SVG != drawingSVG || d.X != -50 || !d.Locked {
		t.Fatalf("got %+v", d)
	}
}

func TestGetDrawingNotFound(t *testing.T) {
	_, err := replay(t, "drawings/get_404").GetDrawing(context.Background(), drawingProject, drawingID)
	if !IsNotFound(err) {
		t.Fatalf("err = %v, want 404", err)
	}
}

func TestUpdateDrawing(t *testing.T) {
	d, err := replay(t, "drawings/update").UpdateDrawing(context.Background(), drawingProject, drawingID,
		DrawingRequest{X: ptr(int64(100)), Rotation: ptr(int64(180))})
	if err != nil {
		t.Fatal(err)
	}
	if d.X != 100 || d.Rotation != 180 || d.SVG != drawingSVG || d.Y != 40 {
		t.Fatalf("got %+v", d) // the fields not sent are kept
	}
}

// TestDeleteLockedDrawing replays the 409 for a locked drawing, the unlock and
// the delete that then works: the sequence gns3_drawing's destroy follows.
func TestDeleteLockedDrawing(t *testing.T) {
	c := replay(t, "drawings/delete_locked_409", "drawings/update_unlock", "drawings/delete")
	ctx := context.Background()
	if err := c.DeleteDrawing(ctx, drawingProject, drawingID); err == nil {
		t.Fatal("deleting a locked drawing succeeded")
	}
	d, err := c.UpdateDrawing(ctx, drawingProject, drawingID, DrawingRequest{Locked: ptr(false)})
	if err != nil || d.Locked {
		t.Fatalf("unlock: %+v, %v", d, err)
	}
	if err := c.DeleteDrawing(ctx, drawingProject, drawingID); err != nil {
		t.Fatal(err)
	}
}
