package provider

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// The capture and drawing endpoints of the fake. Behaviour is from the docs
// pages (https://gns3-server.readthedocs.io/en/stable/api/v2/controller/link/projectsprojectidlinkslinkidstartcapture.html,
// .../drawing/projectsprojectiddrawings.html) as corrected by the 2.2.61 probe
// in docs/api-drift.md, "Packet capture, drawings and the dynamips private
// config (2.2.61)".

func (f *fakeGNS3) registerCaptureAndDrawings(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/projects/{pid}/links/{lid}/start_capture", f.withLink(f.startCapture))
	mux.HandleFunc("POST /v2/projects/{pid}/links/{lid}/stop_capture", f.withLink(func(w http.ResponseWriter, _ *http.Request, l map[string]any) {
		l["capturing"] = false // file name and path stay (2.2.61)
		reply(w, 201, l)
	}))
	mux.HandleFunc("POST /v2/projects/{pid}/drawings", f.withProject(func(w http.ResponseWriter, r *http.Request, p map[string]any) {
		if p["status"] != "opened" && f.rejectClosed(w) {
			return
		}
		f.createDrawing(w, r, p)
	}))
	mux.HandleFunc("GET /v2/projects/{pid}/drawings/{did}", f.withDrawing(func(w http.ResponseWriter, _ *http.Request, d map[string]any) { reply(w, 200, d) }))
	mux.HandleFunc("PUT /v2/projects/{pid}/drawings/{did}", f.withDrawing(f.updateDrawing))
	mux.HandleFunc("DELETE /v2/projects/{pid}/drawings/{did}", f.withDrawing(func(w http.ResponseWriter, _ *http.Request, d map[string]any) {
		if d["locked"] == true {
			fail(w, 409, "Drawing ID %s cannot be deleted because it is locked", d["drawing_id"])
			return
		}
		delete(f.drawings, d["drawing_id"].(string))
		w.WriteHeader(204)
	}))
}

func (f *fakeGNS3) startCapture(w http.ResponseWriter, r *http.Request, l map[string]any) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	if v, ok := body["data_link_type"].(string); ok && !slices.Contains(gns3.CaptureDataLinkTypes, v) {
		fail(w, 400, "JSON schema error with API request: '%s' is not one of %v", v, gns3.CaptureDataLinkTypes)
		return
	}
	running := false
	for _, e := range l["nodes"].([]any) {
		if f.nodes[e.(map[string]any)["node_id"].(string)]["status"] == "started" {
			running = true
		}
	}
	if !running {
		fail(w, 409, "Cannot capture because there is no running device on this link")
		return
	}
	if l["capturing"] == true {
		fail(w, 409, "Packet capture is already active on port 0")
		return
	}
	name, _ := body["capture_file_name"].(string)
	if name == "" {
		name = "capture-" + time.Now().Format("150405") + ".pcap"
	}
	l["capturing"] = true
	l["capture_file_name"] = name
	l["capture_file_path"] = "/fake/project-files/captures/" + name
	l["capture_compute_id"] = "local"
	reply(w, 201, l)
}

func (f *fakeGNS3) withDrawing(h func(http.ResponseWriter, *http.Request, map[string]any)) http.HandlerFunc {
	return f.withProject(func(w http.ResponseWriter, r *http.Request, p map[string]any) {
		d, ok := f.drawings[r.PathValue("did")]
		if p["status"] != "opened" && f.rejectClosed(w) {
			return
		}
		if !ok || d["project_id"] != p["project_id"] {
			fail(w, 404, "Drawing ID %s doesn't exist", r.PathValue("did"))
			return
		}
		h(w, r, d)
	})
}

// fakeSVG is what 2.2.61 stores for an svg value that is not SVG.
func fakeSVG(s string) string {
	if !strings.Contains(s, "<svg") {
		return "<svg></svg>"
	}
	return s
}

// applyDrawing copies the fields of a POST or PUT body onto d, answering 400
// for a rotation outside 0 to 360 (probed on 2.2.61).
func applyDrawing(w http.ResponseWriter, body, d map[string]any) bool {
	if v, ok := body["rotation"].(float64); ok && (v < 0 || v > 360) {
		fail(w, 400, "JSON schema error with API request: %v is greater than the maximum of 360", v)
		return false
	}
	for _, k := range []string{"x", "y", "z", "rotation", "locked"} {
		if v, ok := body[k]; ok {
			d[k] = v
		}
	}
	if v, ok := body["svg"].(string); ok {
		d["svg"] = fakeSVG(v)
	}
	return true
}

func (f *fakeGNS3) createDrawing(w http.ResponseWriter, r *http.Request, p map[string]any) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	d := map[string]any{
		"drawing_id": newUUID(), "project_id": p["project_id"], "svg": "<svg></svg>",
		"x": float64(0), "y": float64(0), "z": float64(2), "rotation": float64(0), "locked": false,
	}
	if !applyDrawing(w, body, d) {
		return
	}
	f.drawings[d["drawing_id"].(string)] = d
	reply(w, 201, d)
}

func (f *fakeGNS3) updateDrawing(w http.ResponseWriter, r *http.Request, d map[string]any) {
	body, ok := decode(w, r)
	if !ok {
		return
	}
	if !applyDrawing(w, body, d) {
		return
	}
	reply(w, 201, d)
}
