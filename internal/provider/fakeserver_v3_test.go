package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// fakeV3 is a GNS3 3.0.6 stand-in for the v3 unit tests. It answers what the
// fixtures under pkg/gns3/testdata/v3 show:
//   - /v3/version and a 404 for /v2/version, so the client detects a 3.x server;
//   - /v3/images: the one image store, type detected from the ELF header,
//     500 for an upload over an existing name, 500 (GET) and 400 (DELETE) for a
//     bare name that exists in two folders, 409 for an image a template uses;
//   - everything else under /v3 is the v2 in-memory fake (fakeGNS3) behind a
//     translation of the two things the typed nodes see differently
//     (docs/api-drift-v3.md, "Typed nodes"): a cloud's udp port is
//     {lport, rhost, rport}, and every switch port answers ethertype 0x8100.
//
// It is a model of the fixtures, not a recording; the acceptance tests
// (TestAccV3) are what runs against the real server.
type fakeV3 struct {
	*fakeGNS3
	srv *httptest.Server

	mu      sync.Mutex
	images  []*v3Image
	uploads int
	deletes int
	usedBy  map[string][]string // file name -> templates that use it
}

type v3Image struct {
	filename, path, typ string
	md5                 string
	size                int64
}

const v3ImageRoot = "/root/GNS3/images/"

func newFakeV3(t *testing.T) *fakeV3 {
	t.Helper()
	f := &fakeV3{fakeGNS3: newFakeGNS3(t), usedBy: map[string][]string{}}
	target, _ := url.Parse(f.fakeGNS3.srv.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.URL.Path = "/v2" + strings.TrimPrefix(r.URL.Path, "/v3")
		r.URL.RawPath = ""
	}
	proxy.ModifyResponse = f.nodeResponseToV3
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v3/version":
			reply(w, 200, map[string]any{"version": "3.0.6", "local": true, "controller_host": "127.0.0.1"})
		case strings.HasPrefix(r.URL.Path, "/v2/"):
			reply(w, 404, map[string]any{"detail": "Not Found"})
		case strings.HasPrefix(r.URL.Path, "/v3/images"):
			f.serveImages(w, r)
		default:
			if !f.nodeRequestToV3(w, r) {
				return
			}
			proxy.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// providerBlock points the provider at the 3.x stand-in.
func (f *fakeV3) providerBlock() string {
	u, _ := url.Parse(f.srv.URL)
	return fmt.Sprintf("provider \"gns3\" {\n  host = %q\n  port = %s\n}\n", u.Hostname(), u.Port())
}

func (f *fakeV3) env(t *testing.T) testEnv {
	t.Helper()
	u, _ := url.Parse(f.srv.URL)
	port, _ := strconv.ParseInt(u.Port(), 10, 64)
	return testEnv{
		providerBlock: f.providerBlock(),
		providerWith: func(extra string) string {
			return strings.TrimSuffix(f.providerBlock(), "}\n") + "  " + extra + "\n}\n"
		},
		client: gns3.New(gns3.Config{Scheme: "http", Host: u.Hostname(), Port: port}),
		fake:   f.fakeGNS3,
	}
}

// ---- images

func detectV3ImageType(content []byte) string {
	switch {
	case bytes.HasPrefix(content, []byte("\x7fELF\x01\x02\x01")):
		return "ios"
	case bytes.HasPrefix(content, []byte("\x7fELF\x01\x01\x01")):
		return "iou"
	}
	return "qemu"
}

// putImage places an image as an upload would, without counting it.
func (f *fakeV3) putImage(name string, content []byte) *v3Image {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.putImageLocked(name, content)
}

func (f *fakeV3) putImageLocked(name string, content []byte) *v3Image {
	typ := detectV3ImageType(content)
	p := v3ImageRoot + name
	if !strings.Contains(name, "/") {
		p = v3ImageRoot + map[string]string{"qemu": "QEMU", "ios": "IOS", "iou": "IOU"}[typ] + "/" + name
	}
	img := &v3Image{filename: name[strings.LastIndex(name, "/")+1:], path: p, typ: typ, md5: md5Hex(string(content)), size: int64(len(content))}
	f.images = append(f.images, img)
	return img
}

func (f *fakeV3) imageCount() (uploads, deletes, held int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.uploads, f.deletes, len(f.images)
}

func (f *fakeV3) hasImage(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.images, func(i *v3Image) bool { return i.path == path })
}

func (i *v3Image) json() map[string]any {
	return map[string]any{
		"filename": i.filename, "path": i.path, "image_type": i.typ, "image_size": i.size,
		"checksum": i.md5, "checksum_algorithm": "md5", "created_at": "2026-12-16T02:53:19", "updated_at": "2026-12-16T02:53:19",
	}
}

// match is the images GET and DELETE take: an absolute path, a path under the
// images folder, or a bare file name.
func (f *fakeV3) match(p string) []*v3Image {
	var out []*v3Image
	for _, i := range f.images {
		if i.path == p || i.path == v3ImageRoot+p || (!strings.Contains(p, "/") && i.filename == p) {
			out = append(out, i)
		}
	}
	return out
}

func (f *fakeV3) serveImages(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rest := strings.TrimPrefix(r.URL.Path, "/v3/images")
	switch {
	case rest == "" && r.Method == http.MethodGet:
		out := []map[string]any{}
		typ := r.URL.Query().Get("image_type")
		for _, i := range f.images {
			if typ == "" || i.typ == typ {
				out = append(out, i.json())
			}
		}
		reply(w, 200, out)
	case strings.HasPrefix(rest, "/upload/") && r.Method == http.MethodPost:
		name := strings.TrimPrefix(rest, "/upload/")
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(name, ".."):
			fail(w, 403, "Cannot write image, '%s' is forbidden", name)
		case len(body) < 7:
			fail(w, 409, "Could not save image '%s': The image content is empty or too small to be valid", name)
		default:
			typ := detectV3ImageType(body)
			p := v3ImageRoot + name
			if !strings.Contains(name, "/") {
				p = v3ImageRoot + map[string]string{"qemu": "QEMU", "ios": "IOS", "iou": "IOU"}[typ] + "/" + name
			}
			if len(f.match(p)) > 0 {
				fail(w, 500, "Database error detected, please check logs to find details")
				return
			}
			f.uploads++
			reply(w, 201, f.putImageLocked(name, body).json())
		}
	case strings.HasPrefix(rest, "/") && (r.Method == http.MethodGet || r.Method == http.MethodDelete):
		p := strings.TrimPrefix(rest, "/") // "//root/..." leaves the absolute path "/root/..."
		m := f.match(p)
		switch {
		case len(m) == 0:
			fail(w, 404, "Image '%s' not found", strings.TrimPrefix(p, "/"))
		case len(m) > 1 && r.Method == http.MethodGet:
			fail(w, 500, "Database error detected, please check logs to find details")
		case len(m) > 1:
			fail(w, 400, "Image '%s' matches multiple images. Please include the absolute path of the image", p)
		case r.Method == http.MethodGet:
			reply(w, 200, m[0].json())
		case len(f.usedBy[m[0].filename]) > 0:
			fail(w, 409, "Image '%s' is used by one or more templates: %s", m[0].filename, strings.Join(f.usedBy[m[0].filename], ", "))
		default:
			f.images = slices.DeleteFunc(f.images, func(i *v3Image) bool { return i == m[0] })
			f.deletes++
			w.WriteHeader(204)
		}
	default:
		fail(w, 405, "Method Not Allowed")
	}
}

// ---- typed nodes

// nodeRequestToV3 turns what the provider sends a 3.x server into what the
// 2.2-modelled fake takes, and refuses what 3.0.6 refuses: a udp port with an
// interface and no lport/rhost/rport, and an ethertype on a port that is not
// qinq (fixtures cloud_create_udp_interface_422, switch_update_access_ethertype_422).
func (f *fakeV3) nodeRequestToV3(w http.ResponseWriter, r *http.Request) bool {
	if (r.Method != http.MethodPost && r.Method != http.MethodPut) || !strings.Contains(r.URL.Path, "/nodes") {
		return true
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return true
	}
	if props, ok := body["properties"].(map[string]any); ok {
		if ports, ok := props["ports_mapping"].([]any); ok {
			for i, e := range ports {
				p, _ := e.(map[string]any)
				switch {
				case p["type"] == "udp":
					lport, rhost, rport := p["lport"], p["rhost"], p["rport"]
					if _, has := p["interface"]; has || lport == nil || rhost == nil || rport == nil {
						fail(w, 422, "HTTP error 422 received from compute for request %s %s: ports_mapping %d: a udp port needs lport, rhost and rport", r.Method, r.URL.Path, i)
						return false
					}
					p["interface"] = fmt.Sprintf("udp:%v:%v:%v", lport, rhost, rport)
					delete(p, "lport")
					delete(p, "rhost")
					delete(p, "rport")
				case p["ethertype"] != nil && p["type"] != "qinq":
					fail(w, 422, "HTTP error 422 received from compute for request %s %s: ports_mapping %d: Ethertype is only for QinQ port type", r.Method, r.URL.Path, i)
					return false
				}
			}
		}
	}
	raw, _ = json.Marshal(body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	r.ContentLength = int64(len(raw))
	return true
}

// nodeResponseToV3 rewrites a node answer the way 3.0.6 words it: ethertype
// 0x8100 on every switch port, and a cloud's udp interface string as
// lport/rhost/rport.
func (f *fakeV3) nodeResponseToV3(resp *http.Response) error {
	if !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		return nil
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	var node map[string]any
	if json.Unmarshal(raw, &node) == nil {
		if props, ok := node["properties"].(map[string]any); ok {
			if ports, ok := props["ports_mapping"].([]any); ok {
				for _, e := range ports {
					p, _ := e.(map[string]any)
					if node["node_type"] == "ethernet_switch" && p["ethertype"] == nil {
						p["ethertype"] = "0x8100"
					}
					if node["node_type"] == "cloud" && p["type"] == "udp" {
						if s, _ := p["interface"].(string); strings.HasPrefix(s, "udp:") {
							parts := strings.Split(s, ":")
							l, _ := strconv.Atoi(parts[1])
							rp, _ := strconv.Atoi(parts[len(parts)-1])
							p["lport"], p["rhost"], p["rport"] = l, strings.Join(parts[2:len(parts)-1], ":"), rp
							delete(p, "interface")
						}
					}
				}
			}
		}
		raw, _ = json.Marshal(node)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	resp.ContentLength = int64(len(raw))
	resp.Header.Set("Content-Length", strconv.Itoa(len(raw)))
	return nil
}
