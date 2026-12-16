package gns3

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// These tests replay fixtures recorded from GNS3 3.0.6 (pkg/gns3/testdata/v3,
// docs/api-drift-v3.md) against the v3 client.

const v3Project = "ef370130-2641-4a30-bbd1-f95b48d293d3"

func replayV3(t *testing.T, names ...string) Client {
	t.Helper()
	_, cfg := replayServer(t, names...)
	return NewV3(cfg)
}

// fixtureSegment is path segment i (split on "/", after the leading empty one)
// of a fixture's request path, so a test uses the IDs the server really issued.
func fixtureSegment(t *testing.T, name string, i int) string {
	t.Helper()
	return strings.Split(loadFixture(t, name).Request.Path, "/")[i]
}

// "/v3/projects/<p>/nodes/<n>" -> n is segment 5; links likewise.
func nodeIDOf(t *testing.T, fixture string) string { return fixtureSegment(t, fixture, 5) }

func TestV3StartNodeSendsABodyAndReadsTheNodeBack(t *testing.T) {
	// 3.0.6: single start without a JSON body is 422 (nodes/start_no_body_422);
	// with {} it is 204 and no node, so the client reads it with GET.
	n := nodeIDOf(t, "v3/nodes/start")
	node, err := replayV3(t, "v3/nodes/start", "v3/nodes/get_started").StartNode(context.Background(), v3Project, n)
	if err != nil {
		t.Fatal(err)
	}
	if node.Status != "started" || node.NodeID != n {
		t.Fatalf("got %+v, want the started node %s", node, n)
	}
}

func TestV3StopNodeReadsTheNodeBack(t *testing.T) {
	n := nodeIDOf(t, "v3/nodes/stop")
	node, err := replayV3(t, "v3/nodes/stop", "v3/nodes/get_stopped").StopNode(context.Background(), v3Project, n)
	if err != nil {
		t.Fatal(err)
	}
	if node.Status != "stopped" {
		t.Fatalf("status %q, want stopped", node.Status)
	}
}

func TestV3SuspendReloadAndBulkAreSendNoBodyTolerant(t *testing.T) {
	ctx := context.Background()
	n := nodeIDOf(t, "v3/nodes/suspend")
	c := replayV3(t, "v3/nodes/suspend", "v3/nodes/reload", "v3/nodes/start_all", "v3/nodes/stop_all", "v3/nodes/suspend_all", "v3/nodes/reload_all")
	for name, err := range map[string]error{
		"suspend":     c.SuspendNode(ctx, v3Project, n),
		"reload":      c.ReloadNode(ctx, v3Project, n),
		"start all":   c.StartAllNodes(ctx, v3Project),
		"stop all":    c.StopAllNodes(ctx, v3Project),
		"suspend all": c.SuspendAllNodes(ctx, v3Project),
		"reload all":  c.ReloadAllNodes(ctx, v3Project),
	} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestV3CaptureStartAndStop(t *testing.T) {
	ctx := context.Background()
	l := fixtureSegment(t, "v3/links/capture_start", 5)
	c := replayV3(t, "v3/links/capture_start", "v3/links/capture_stop", "v3/links/get")
	link, err := c.StartCapture(ctx, v3Project, l, CaptureStartRequest{CaptureFileName: "tf-probe.pcap", DataLinkType: "DLT_EN10MB"})
	if err != nil {
		t.Fatal(err)
	}
	if !link.Capturing {
		t.Fatalf("start: capturing = %v, want true", link.Capturing)
	}
	// stop answers 204 with no body; the client reads the link back.
	if _, err := c.StopCapture(ctx, v3Project, l); err != nil {
		t.Fatal(err)
	}
}

func TestV3ErrorBodies(t *testing.T) {
	ctx := context.Background()
	t.Run("message without status", func(t *testing.T) {
		_, err := replayV3(t, "v3/projects/create_duplicate_409").CreateProject(ctx, ProjectCreateRequest{Name: "tf-probe-p1"})
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 409 || ae.Message != `Project "tf-probe-p1" already exists` {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("unknown route uses detail", func(t *testing.T) {
		c := replayV3(t, "v3/links/start_capture_v2_path").(*v3Client)
		err := c.do(ctx, http.MethodPost, "/v2/projects/"+v3Project+"/links/"+fixtureSegment(t, "v3/links/start_capture_v2_path", 5)+"/start_capture", struct{}{}, nil)
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 404 || ae.Message != "Not Found" {
			t.Fatalf("err = %v, want 404 with the detail text as the message", err)
		}
	})
	t.Run("non-UUID id is 422 and not a missing object", func(t *testing.T) {
		_, err := replayV3(t, "v3/nodes/get_non_uuid_422").GetNode(ctx, v3Project, "notauuid")
		var ae *APIError
		if !asAPIError(err, &ae) || ae.StatusCode != 422 || IsNotFound(err) {
			t.Fatalf("err = %v, want 422 that IsNotFound does not accept", err)
		}
	})
	t.Run("missing id is 404", func(t *testing.T) {
		_, err := replayV3(t, "v3/nodes/get_missing_404").GetNode(ctx, v3Project, "00000000-0000-0000-0000-000000000000")
		if !IsNotFound(err) {
			t.Fatalf("err = %v, want not found", err)
		}
	})
}

func TestV3ClosedProjectAnswers403OnCreate(t *testing.T) {
	// 2.2.61 answered 409 for these; 3.0.6 answers 403 like every other call
	// on a closed project (the provider's closedCandidate accepts 403).
	_, err := replayV3(t, "v3/closed/node_create").CreateNode(context.Background(), v3Project,
		NodeCreateRequest{Name: "PCZ", NodeType: "vpcs", ComputeID: "local"})
	var ae *APIError
	if !asAPIError(err, &ae) || ae.StatusCode != 403 || ae.Message != "The project is not opened" {
		t.Fatalf("err = %v", err)
	}
}

func TestV3RenameLeavesFilename(t *testing.T) {
	p, err := replayV3(t, "v3/projects/update").UpdateProject(context.Background(), v3Project,
		ProjectUpdateRequest{Name: ptr("tf-probe-p1b"), AutoClose: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "tf-probe-p1b" || p.Filename != "tf-probe-p1.gns3" {
		t.Fatalf("name %q filename %q: v3 keeps the old filename after a rename", p.Name, p.Filename)
	}
}

func TestV3SnapshotsListCreateRestoreDelete(t *testing.T) {
	ctx := context.Background()
	c := replayV3(t, "v3/snapshots/create", "v3/snapshots/restore", "v3/snapshots/delete")
	s, err := c.CreateSnapshot(ctx, v3Project, "snap1")
	if err != nil || s.Name != "snap1" || s.SnapshotID == "" {
		t.Fatalf("create: %+v %v", s, err)
	}
	if err := c.RestoreSnapshot(ctx, v3Project, fixtureSegment(t, "v3/snapshots/restore", 5)); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteSnapshot(ctx, v3Project, fixtureSegment(t, "v3/snapshots/delete", 5)); err != nil {
		t.Fatal(err)
	}
	got, err := replayV3(t, "v3/snapshots/list_after_reopen").ListSnapshots(ctx, v3Project)
	if err != nil || len(got) != 3 || got[0].Name != "snap1" {
		t.Fatalf("list: %+v %v", got, err)
	}
	_, err = replayV3(t, "v3/snapshots/create_running_409").CreateSnapshot(ctx, v3Project, "snap1")
	var ae *APIError
	if !asAPIError(err, &ae) || ae.StatusCode != 409 || !strings.Contains(ae.Message, "must be stopped") {
		t.Fatalf("create with a node started: %v", err)
	}
}

func TestV3Drawings(t *testing.T) {
	ctx := context.Background()
	d := fixtureSegment(t, "v3/drawings/get", 5)
	c := replayV3(t, "v3/drawings/create", "v3/drawings/get", "v3/drawings/delete_locked")
	svg := `<svg height="60" width="200"><text x="10" y="35">Core</text></svg>`
	made, err := c.CreateDrawing(ctx, v3Project, DrawingRequest{SVG: ptr(svg), X: ptr(int64(-50)), Y: ptr(int64(40)), Z: ptr(int64(5)), Rotation: ptr(int64(90)), Locked: ptr(true)})
	if err != nil || made.SVG != svg || made.Z != 5 {
		t.Fatalf("create: %+v %v", made, err)
	}
	if _, err := c.GetDrawing(ctx, v3Project, d); err != nil {
		t.Fatal(err)
	}
	err = c.DeleteDrawing(ctx, v3Project, d)
	var ae *APIError
	if !asAPIError(err, &ae) || ae.StatusCode != 409 {
		t.Fatalf("delete of a locked drawing: %v, want 409", err)
	}
}

// 3.0.6 creates a template and silently drops a key its type does not have
// (templates/create_unknown_key); the client reports it the way 2.2.61's 400
// did, and deletes the template it just made.
func TestV3TemplateCreateReportsDroppedKeys(t *testing.T) {
	f := loadFixture(t, "v3/templates/create_unknown_key")
	var deleted atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/templates":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(f.Response.Status)
			_, _ = w.Write(f.Response.Body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v3/templates/"):
			deleted.Store(true)
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	cfg := cfgFor(t, srv)
	_, err := NewV3(cfg).CreateTemplate(context.Background(), TemplateCreateRequest{
		Name: "tf-probe-unk", TemplateType: "vpcs", Properties: map[string]json.RawMessage{"ram": json.RawMessage("256"), "bogus": json.RawMessage("1")}})
	if err == nil || !strings.Contains(err.Error(), "'bogus', 'ram' was unexpected") && !strings.Contains(err.Error(), "'bogus'") {
		t.Fatalf("err = %v, want the dropped keys named", err)
	}
	if !deleted.Load() {
		t.Error("the template that was created was not deleted")
	}
}

// 3.0.6 ignores the requested name when a node is created from a template
// (nodes/create_from_template: asked for MYPC, got PC1) and, when a node is
// renamed, takes a free name; the client renames until it holds the name.
func TestV3CreateNodeFromTemplateAppliesTheRequestedName(t *testing.T) {
	f := loadFixture(t, "v3/nodes/create_from_template")
	var mu sync.Mutex
	var names []string
	var node map[string]any
	_ = json.Unmarshal(f.Response.Body, &node)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(201)
			_, _ = w.Write(f.Response.Body)
		case http.MethodPut:
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			node["name"] = req["name"]
			names = append(names, req["name"].(string))
			_ = json.NewEncoder(w).Encode(node)
		}
	}))
	defer srv.Close()
	cfg := cfgFor(t, srv)
	n, err := NewV3(cfg).CreateNodeFromTemplate(context.Background(), v3Project, "52136454-1f50-590a-94e4-816bd02d1062",
		NodeFromTemplateRequest{X: 100, Y: 100, Name: ptr("MYPC"), ComputeID: ptr("local")})
	if err != nil || n.Name != "MYPC" {
		t.Fatalf("got %+v, %v; want the node named MYPC", n, err)
	}
	if len(names) != 2 || names[1] != "MYPC" {
		t.Fatalf("renames %v, want a holding name and then MYPC", names)
	}
}

// A token that expires, or a server that restarts with a new key, makes the
// next request 401. With a username the client logs in again and sends the
// request once more; with only a token a 401 is final.
func TestV3ReloginAfter401(t *testing.T) {
	var logins atomic.Int64
	var current atomic.Value
	current.Store("tok-1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v3/access/users/login":
			logins.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"` + current.Load().(string) + `","token_type":"bearer"}`))
		case r.Header.Get("Authorization") != "Bearer "+current.Load().(string):
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"message":"Could not validate credentials"}`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	cfg := cfgFor(t, srv)
	cfg.Username, cfg.Password = "admin", "secret"
	c := NewV3(cfg)
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	current.Store("tok-2") // the first token stops working
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatalf("after the token changed: %v", err)
	}
	if logins.Load() != 2 {
		t.Fatalf("logged in %d times, want 2 (first use, then after the 401)", logins.Load())
	}

	cfg.Username, cfg.Token = "", "tok-1"
	_, err := NewV3(cfg).ListProjects(context.Background())
	var ae *APIError
	if !asAPIError(err, &ae) || ae.StatusCode != 401 || logins.Load() != 2 {
		t.Fatalf("token only: err = %v (logins %d), want a final 401", err, logins.Load())
	}
}

// The form login the client uses (POST /v3/access/users/login), replayed from
// what 3.0.6 answered.
func TestV3FormLoginReplay(t *testing.T) {
	_, cfg := replayServer(t, "v3/auth/login_form", "v3/projects/list")
	cfg.Username, cfg.Password = "admin", "admin"
	got, err := NewV3(cfg).ListProjects(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}

	_, cfg = replayServer(t, "v3/auth/login_form_wrong_401")
	cfg.Username, cfg.Password = "admin", "wrong"
	_, err = NewV3(cfg).ListProjects(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Authentication was unsuccessful.") || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("err = %v, want the server's 401 text without the password", err)
	}
}
