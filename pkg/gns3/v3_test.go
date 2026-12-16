package gns3

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func cfgFor(t *testing.T, srv *httptest.Server) Config {
	t.Helper()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.ParseInt(u.Port(), 10, 64)
	return Config{Scheme: "http", Host: u.Hostname(), Port: port}
}

// v3Server is a minimal 3.x controller: /v2/* is 404, /v3/version needs no
// token, everything else needs "Bearer <token>", and the login form accepts
// admin / secret.
func v3Server(t *testing.T, token string, logins *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/"):
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		case r.URL.Path == "/v3/version":
			_, _ = w.Write([]byte(`{"version":"3.0.6","local":true,"controller_host":"x"}`))
		case r.URL.Path == "/v3/access/users/login":
			logins.Add(1)
			_ = r.ParseForm()
			if r.PostForm.Get("username") != "admin" || r.PostForm.Get("password") != "secret" {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"message":"Incorrect username or password"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"` + token + `","token_type":"bearer"}`))
		case r.Header.Get("Authorization") != "Bearer "+token:
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"message":"Not authenticated"}`))
		case r.URL.Path == "/v3/projects":
			_, _ = w.Write([]byte(`[{"project_id":"p1","name":"n","status":"opened"}]`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDetectsV3AfterV2NotFound(t *testing.T) {
	var logins atomic.Int64
	srv := v3Server(t, "tok", &logins)
	cfg := cfgFor(t, srv)
	cfg.Token = "tok"
	c := New(cfg)
	if got := c.APIVersion(); got != "" {
		t.Fatalf("APIVersion before any call = %q, want empty", got)
	}
	ps, err := c.ListProjects(context.Background())
	if err != nil || len(ps) != 1 || ps[0].ProjectID != "p1" {
		t.Fatalf("ListProjects = %v, %v", ps, err)
	}
	if got := c.APIVersion(); got != "v3" {
		t.Fatalf("APIVersion = %q, want v3", got)
	}
	if logins.Load() != 0 {
		t.Fatal("a configured token must not trigger a login")
	}
}

func TestDetectsV2(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/version" {
			_, _ = w.Write([]byte(`{"version":"2.2.61","local":true}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := New(cfgFor(t, srv))
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.APIVersion(); got != "v2" {
		t.Fatalf("APIVersion = %q, want v2", got)
	}
}

// A 2.2 server with auth answers GET /v2/version with 401: still a 2.2 server.
func TestDetectsV2WhenVersionNeedsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/v2/version" {
			_, _ = w.Write([]byte(`{"version":"2.2.61","local":true}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	cfg := cfgFor(t, srv)
	cfg.Username, cfg.Password = "u", "p"
	c := New(cfg)
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.APIVersion() != "v2" {
		t.Fatalf("APIVersion = %q", c.APIVersion())
	}
}

func TestDetectionFailureIsNotRemembered(t *testing.T) {
	var up atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close() // nothing usable answers
			return
		}
		if r.URL.Path == "/v2/version" {
			_, _ = w.Write([]byte(`{"version":"2.2.61"}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := New(cfgFor(t, srv))
	if _, err := c.ListProjects(context.Background()); err == nil {
		t.Fatal("want an error while the server is down")
	}
	up.Store(true)
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatalf("after the server came up: %v", err)
	}
}

func TestV3LogsInWithUsernameAndPasswordOnce(t *testing.T) {
	var logins atomic.Int64
	srv := v3Server(t, "jwt-from-login", &logins)
	cfg := cfgFor(t, srv)
	cfg.Username, cfg.Password = "admin", "secret"
	c := New(cfg)
	for range 3 {
		if _, err := c.ListProjects(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if logins.Load() != 1 {
		t.Fatalf("logged in %d times, want 1", logins.Load())
	}
}

func TestV3BadCredentialsAreAnError(t *testing.T) {
	var logins atomic.Int64
	srv := v3Server(t, "tok", &logins)
	cfg := cfgFor(t, srv)
	cfg.Username, cfg.Password = "admin", "wrong"
	_, err := NewV3(cfg).ListProjects(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("err = %v, want a 401 that does not quote the password", err)
	}
}

func TestV3NoCredentialsIs401(t *testing.T) {
	var logins atomic.Int64
	srv := v3Server(t, "tok", &logins)
	_, err := NewV3(cfgFor(t, srv)).ListProjects(context.Background())
	var apiErr *APIError
	if err == nil || !asAPIError(err, &apiErr) || apiErr.StatusCode != 401 {
		t.Fatalf("err = %v, want APIError 401", err)
	}
}

func TestV3UnportedAPIsSayWhat(t *testing.T) {
	c := NewV3(Config{Host: "127.0.0.1", Port: 1})
	for name, err := range map[string]error{
		"snapshots": func() error { _, e := c.ListSnapshots(context.Background(), "p"); return e }(),
		"drawings":  func() error { _, e := c.GetDrawing(context.Background(), "p", "d"); return e }(),
		"images":    func() error { _, e := c.ListImages(context.Background(), "local", "qemu"); return e }(),
		"computes":  func() error { _, e := c.ListComputes(context.Background()); return e }(),
	} {
		if !IsNotOnV3(err) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v, want a not-on-3.x error naming it", name, err)
		}
	}
}

func asAPIError(err error, target **APIError) bool { return errorsAs(err, target) }
func errorsAs(err error, t **APIError) bool        { return errors.As(err, t) }
