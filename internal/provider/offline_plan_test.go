package provider

import (
	"context"
	"fmt"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// configure runs the provider's Configure with the given raw argument values
// (anything not listed is null) and returns the response.
func configure(t *testing.T, args map[string]tftypes.Value) *provider.ConfigureResponse {
	t.Helper()
	p := &gns3Provider{version: "test", newClient: gns3.NewV2}
	var sresp provider.SchemaResponse
	p.Schema(context.Background(), provider.SchemaRequest{}, &sresp)
	objType := sresp.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	vals := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(typ, nil)
	}
	for k, v := range args {
		vals[k] = v
	}
	resp := &provider.ConfigureResponse{}
	p.Configure(context.Background(), provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: sresp.Schema, Raw: tftypes.NewValue(objType, vals)},
	}, resp)
	return resp
}

func strVal(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
func portVal(p int64) tftypes.Value { return tftypes.NewValue(tftypes.Number, p) }
func unknownString() tftypes.Value  { return tftypes.NewValue(tftypes.String, tftypes.UnknownValue) }
func hostPort(t *testing.T, srv *httptest.Server) (string, int64) {
	t.Helper()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.ParseInt(u.Port(), 10, 64)
	return u.Hostname(), port
}

// versionServer answers GET /v2/version with version, GET /v2/projects with [],
// and counts both.
func versionServer(t *testing.T, version string) (srv *httptest.Server, versionCalls, otherCalls *atomic.Int64) {
	t.Helper()
	versionCalls, otherCalls = new(atomic.Int64), new(atomic.Int64)
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v2/version" {
			versionCalls.Add(1)
			_, _ = w.Write([]byte(`{"version":"` + version + `","local":true}`))
			return
		}
		otherCalls.Add(1)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	return srv, versionCalls, otherCalls
}

func clientOf(t *testing.T, resp *provider.ConfigureResponse) gns3.Client {
	t.Helper()
	c, ok := resp.ResourceData.(gns3.Client)
	if !ok {
		t.Fatalf("ResourceData is %T, not a client", resp.ResourceData)
	}
	return c
}

// Lane A point 1: a server that does not answer is one warning naming the
// address and where each part came from, never an error.
func TestConfigureUnreachableIsOneWarning(t *testing.T) {
	t.Setenv("GNS3_HOST", "127.0.0.1")
	t.Setenv("GNS3_PORT", "")
	resp := configure(t, map[string]tftypes.Value{"port": portVal(1)})
	if resp.Diagnostics.HasError() {
		t.Fatalf("unreachable server must not be an error: %v", resp.Diagnostics)
	}
	if len(resp.Diagnostics) != 1 {
		t.Fatalf("want exactly one diagnostic, got %v", resp.Diagnostics)
	}
	d := resp.Diagnostics[0]
	for _, want := range []string{"http://127.0.0.1:1", "host from environment variable GNS3_HOST", "port from argument", "scheme from default"} {
		if !strings.Contains(d.Detail(), want) {
			t.Errorf("warning detail lacks %q:\n%s", want, d.Detail())
		}
	}
	if resp.ResourceData == nil {
		t.Error("an unreachable server must still hand out a client")
	}
}

func TestConfigureReachableHasNoDiagnostics(t *testing.T) {
	srv, _, _ := versionServer(t, "2.2.61")
	host, port := hostPort(t, srv)
	resp := configure(t, map[string]tftypes.Value{"host": strVal(host), "port": portVal(port)})
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %v", resp.Diagnostics)
	}
}

// Lane A point 2: an unknown connection argument skips the check and is no
// longer an error.
func TestConfigureUnknownArgumentsSkipTheCheck(t *testing.T) {
	srv, versionCalls, otherCalls := versionServer(t, "2.2.61")
	host, port := hostPort(t, srv)
	for name, args := range map[string]map[string]tftypes.Value{
		"host":     {"host": unknownString(), "port": portVal(port)},
		"port":     {"host": strVal(host), "port": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)},
		"scheme":   {"host": strVal(host), "port": portVal(port), "scheme": unknownString()},
		"password": {"host": strVal(host), "port": portVal(port), "username": strVal("u"), "password": unknownString()},
		"token":    {"host": strVal(host), "port": portVal(port), "token": unknownString()},
	} {
		t.Run(name, func(t *testing.T) {
			resp := configure(t, args)
			if len(resp.Diagnostics) != 0 {
				t.Fatalf("diagnostics = %v", resp.Diagnostics)
			}
			c := clientOf(t, resp)
			_, err := c.ListProjects(context.Background())
			if err == nil || !strings.Contains(err.Error(), "not known until apply") || !strings.Contains(err.Error(), "GET /v2/projects") {
				t.Fatalf("operation error = %v, want one naming the unknown argument and the request", err)
			}
		})
	}
	if n := versionCalls.Load() + otherCalls.Load(); n != 0 {
		t.Fatalf("server received %d requests while arguments were unknown", n)
	}
}

func TestConfigureUnknownOpenClosedProjectsIsNotAnError(t *testing.T) {
	srv, _, _ := versionServer(t, "2.2.61")
	host, port := hostPort(t, srv)
	resp := configure(t, map[string]tftypes.Value{
		"host": strVal(host), "port": portVal(port),
		"open_closed_projects": tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue),
	})
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %v", resp.Diagnostics)
	}
}

// Lane A point 3: the version check runs once, on the first operation, and
// its error says what was being attempted; a failed check is retried.
func TestVersionCheckRunsOnceOnFirstOperation(t *testing.T) {
	srv, versionCalls, otherCalls := versionServer(t, "2.2.61")
	host, port := hostPort(t, srv)
	resp := configure(t, map[string]tftypes.Value{"host": strVal(host), "port": portVal(port)})
	c := clientOf(t, resp)
	atConfigure := versionCalls.Load() // the reachability probe
	for range 3 {
		if _, err := c.ListProjects(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := versionCalls.Load() - atConfigure; got != 1 {
		t.Fatalf("version checked %d times by operations, want exactly 1", got)
	}
	if otherCalls.Load() != 3 {
		t.Fatalf("operations sent %d requests, want 3", otherCalls.Load())
	}
}

func TestOperationErrorNamesWhatWasAttempted(t *testing.T) {
	resp := configure(t, map[string]tftypes.Value{"host": strVal("127.0.0.1"), "port": portVal(1)})
	c := clientOf(t, resp)
	_, err := c.GetProject(context.Background(), "abc")
	if err == nil {
		t.Fatal("want an error with nothing listening")
	}
	for _, want := range []string{"cannot reach the GNS3 server at http://127.0.0.1:1", "while attempting GET /v2/projects/abc"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
}

// Lane A point 3, retry: the server comes up after Configure; the same
// client then works.
func TestVersionCheckRetriesAfterServerComesUp(t *testing.T) {
	srv, _, _ := versionServer(t, "2.2.61")
	host, port := hostPort(t, srv)
	srv.Close() // nothing listening on that port now
	resp := configure(t, map[string]tftypes.Value{"host": strVal(host), "port": portVal(port)})
	c := clientOf(t, resp)
	if _, err := c.ListProjects(context.Background()); err == nil {
		t.Fatal("want an error while the server is down")
	}
	// A new server on the same port.
	l, err := listenOn(host, port)
	if err != nil {
		t.Skipf("cannot reuse port %d: %v", port, err)
	}
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/version" {
			_, _ = w.Write([]byte(`{"version":"2.2.61","local":true}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	up.Listener = l
	up.Start()
	defer up.Close()
	if _, err := c.ListProjects(context.Background()); err != nil {
		t.Fatalf("after the server came up: %v", err)
	}
}

// Lane A point 5: a version other than 2.2.x is not an error, at configure or
// at the first operation (the warning goes to the provider log).
func TestUnsupportedVersionIsNotAnError(t *testing.T) {
	srv, _, _ := versionServer(t, "4.0.0")
	host, port := hostPort(t, srv)
	resp := configure(t, map[string]tftypes.Value{"host": strVal(host), "port": portVal(port)})
	if len(resp.Diagnostics) != 0 {
		t.Fatalf("configure diagnostics = %v", resp.Diagnostics)
	}
	if _, err := clientOf(t, resp).ListProjects(context.Background()); err != nil {
		t.Fatalf("first operation: %v", err)
	}
}

func listenOn(host string, port int64) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort(host, strconv.FormatInt(port, 10)))
}

// Planning a create needs no server: with nothing listening, validate-time
// and plan-time hooks of every managed type succeed. Create is not run.
func TestPlanCreateNeedsNoServer(t *testing.T) {
	cfg := `provider "gns3" {
  host = "127.0.0.1"
  port = 1
}
resource "gns3_project" "p" { name = "offline" }
resource "gns3_template" "t" {
  name          = "t"
  template_type = "vpcs"
  properties    = jsonencode({ base_script_file = "vpcs_base_config.txt" })
}
resource "gns3_node" "n" {
  project_id     = gns3_project.p.project_id
  name           = "n"
  template_id    = gns3_template.t.template_id
  startup_config = "set pcname a"
}
resource "gns3_node" "typed" {
  project_id = gns3_project.p.project_id
  name       = "typed"
  node_type  = "vpcs"
}
resource "gns3_ethernet_switch" "s" {
  project_id = gns3_project.p.project_id
  name       = "s"
}
resource "gns3_link" "l" {
  project_id = gns3_project.p.project_id
  node {
    node_id        = gns3_node.n.node_id
    adapter_number = 0
    port_number    = 0
  }
  node {
    node_id        = gns3_ethernet_switch.s.node_id
    adapter_number = 0
    port_number    = 0
  }
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config:             cfg,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		}},
	})
}

// TestAccPlanBeforeServerExists is Lane A's acceptance test: the provider is
// pointed at a port with nothing listening, plan succeeds (with the
// "server does not answer" warning, asserted by TestConfigureUnreachableIsOneWarning),
// then a real server is started on that port and apply creates a project.
// It starts and stops the server itself through Invoke-Build, so it runs only
// from `Invoke-Build TestAccLateStart`, which sets GNS3_LATE_START_PORT.
func TestAccPlanBeforeServerExists(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test: set TF_ACC=1 (Invoke-Build TestAccLateStart)")
	}
	portStr := os.Getenv("GNS3_LATE_START_PORT")
	if portStr == "" {
		t.Skip("GNS3_LATE_START_PORT is not set; run Invoke-Build TestAccLateStart")
	}
	port, err := strconv.ParseInt(portStr, 10, 64)
	if err != nil {
		t.Fatalf("GNS3_LATE_START_PORT=%q: %v", portStr, err)
	}
	client := gns3.NewV2(gns3.Config{Scheme: "http", Host: "127.0.0.1", Port: port})
	if _, err := client.GetVersion(context.Background()); err == nil {
		t.Fatalf("something already answers on port %d; this test needs it empty", port)
	}
	runBuild := func(args ...string) {
		t.Helper()
		// Output goes to a file, not a pipe: the server Gns3Start leaves running
		// inherits a pipe, and CombinedOutput would wait for it to close.
		log, err := os.CreateTemp("", "tf-gns3-invoke-build-*.log")
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		cmd := exec.Command("pwsh", "-NoProfile", "-Command", "Invoke-Build "+strings.Join(args, " "))
		cmd.Dir = filepath.Join("..", "..")
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Run(); err != nil {
			out, _ := os.ReadFile(log.Name())
			t.Fatalf("Invoke-Build %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	started := false
	t.Cleanup(func() {
		if started {
			runBuild("Gns3Stop", "-Gns3Port", portStr)
		}
	})
	cfg := fmt.Sprintf("provider \"gns3\" {\n  host = \"127.0.0.1\"\n  port = %d\n}\nresource \"gns3_project\" \"late\" {\n  name = \"tf-late-start\"\n}\n", port)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy: func(*terraform.State) error {
			if _, err := client.GetProject(context.Background(), "00000000-0000-0000-0000-000000000000"); err != nil && !gns3.IsNotFound(err) {
				return err
			}
			return nil
		},
		Steps: []resource.TestStep{
			{Config: cfg, PlanOnly: true, ExpectNonEmptyPlan: true},
			{
				PreConfig: func() { runBuild("Gns3Start", "-Gns3Port", portStr); started = true },
				Config:    cfg,
				Check: func(s *terraform.State) error {
					id := s.RootModule().Resources["gns3_project.late"].Primary.Attributes["project_id"]
					p, err := client.GetProject(context.Background(), id)
					if err != nil {
						return err
					}
					if p.Name != "tf-late-start" {
						return fmt.Errorf("project name = %q", p.Name)
					}
					return nil
				},
			},
		},
	})
}
