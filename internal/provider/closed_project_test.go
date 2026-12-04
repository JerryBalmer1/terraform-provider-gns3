package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// Closed projects and open_closed_projects. The Test* functions run on the
// fake, the TestAcc* ones run the same steps on a live server. plugin-testing
// has no check for warning diagnostics, so the "one warning" requirement is
// asserted by the direct tests (TestClosedProjectOpener, TestClosedProjectActions),
// which call the opener and the actions with a diag.Diagnostics of their own.

// closedProjectConfig: a project (auto_start as given) and two template-less
// VPCS nodes joined by a link.
func closedProjectConfig(project string, autoStart bool) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name       = %q
  auto_start = %t
}

resource "gns3_node" "pc1" {
  project_id = gns3_project.test.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC1"
}

resource "gns3_node" "pc2" {
  project_id = gns3_project.test.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC2"
  x          = 200
}

resource "gns3_link" "test" {
  project_id = gns3_project.test.project_id

  node {
    node_id        = gns3_node.pc1.node_id
    adapter_number = gns3_node.pc1.ports[0].adapter_number
    port_number    = gns3_node.pc1.ports[0].port_number
  }

  node {
    node_id        = gns3_node.pc2.node_id
    adapter_number = gns3_node.pc2.ports[0].adapter_number
    port_number    = gns3_node.pc2.ports[0].port_number
  }
}
`, project, autoStart)
}

// manyNodesConfig: a project and n VPCS nodes, refreshed in parallel.
func manyNodesConfig(project string, n int) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_node" "pc" {
  count      = %d
  project_id = gns3_project.test.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC${count.index + 1}"
  x          = count.index * 20
}
`, project, n)
}

// closeProjectStep closes the project recorded by the first step (through
// the API, like closing it in the GUI), and returns what the later steps use.
type closedProject struct {
	env testEnv
	id  string
}

func (c *closedProject) remember(s *terraform.State) error {
	c.id = s.RootModule().Resources["gns3_project.test"].Primary.Attributes["project_id"]
	return nil
}

func (c *closedProject) close(t *testing.T) func() {
	return func() {
		if err := c.env.client.CloseProject(context.Background(), c.id); err != nil {
			t.Fatalf("closing project: %v", err)
		}
	}
}

func (c *closedProject) open(t *testing.T) func() {
	return func() {
		if _, err := c.env.client.OpenProject(context.Background(), c.id); err != nil {
			t.Fatalf("opening project: %v", err)
		}
	}
}

func (c *closedProject) checkStatus(want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		p, err := c.env.client.GetProject(context.Background(), c.id)
		if err != nil {
			return err
		}
		if p.Status != want {
			return fmt.Errorf("project %s is %q on the server, want %q", c.id, p.Status, want)
		}
		return nil
	}
}

// checkOpens requires want POST .../open calls on the fake; a live server
// does not count them.
func (c *closedProject) checkOpens(want int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if c.env.fake == nil {
			return nil
		}
		if got := c.env.fake.opens(c.id); got != want {
			return fmt.Errorf("project %s received %d open calls, want %d", c.id, got, want)
		}
		return nil
	}
}

var emptyPlan = resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

// closedRefreshCase: close the project behind Terraform's back; with the
// flag on (default) a plan refreshes the nodes and the link, opens the
// project once and shows no change.
func closedRefreshCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-closed")
	cp := &closedProject{env: env}
	cfg := env.providerBlock + closedProjectConfig(project, false)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{Config: cfg, Check: cp.remember},
			{
				PreConfig:        cp.close(t),
				Config:           cfg,
				ConfigPlanChecks: emptyPlan,
				Check:            resource.ComposeAggregateTestCheckFunc(cp.checkStatus("opened"), cp.checkOpens(1)),
			},
		},
	}
}

func TestClosedProjectRefresh(t *testing.T)    { resource.UnitTest(t, closedRefreshCase(t, unitEnv(t))) }
func TestAccClosedProjectRefresh(t *testing.T) { resource.Test(t, closedRefreshCase(t, accEnv(t))) }

// closedFlagOffCase: open_closed_projects = false keeps today's error and
// leaves the project closed.
func closedFlagOffCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-closed-off")
	cp := &closedProject{env: env}
	cfg := env.providerWith("open_closed_projects = false") + closedProjectConfig(project, false)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{Config: cfg, Check: cp.remember},
			{
				PreConfig:   cp.close(t),
				Config:      cfg,
				ExpectError: regexp.MustCompile(`\b403\b`),
			},
			{
				// The project is still closed; reopen it so the test can destroy.
				PreConfig: func() {
					if err := cp.checkStatus("closed")(nil); err != nil {
						t.Error(err)
					}
					cp.open(t)()
				},
				Config: cfg,
			},
		},
	}
}

func TestClosedProjectFlagOff(t *testing.T)    { resource.UnitTest(t, closedFlagOffCase(t, unitEnv(t))) }
func TestAccClosedProjectFlagOff(t *testing.T) { resource.Test(t, closedFlagOffCase(t, accEnv(t))) }

// closedAutoStartCase: a closed project with auto_start = true is never
// opened by a plan; the error says why and how to go on.
func closedAutoStartCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-closed-auto")
	cp := &closedProject{env: env}
	cfg := env.providerBlock + closedProjectConfig(project, true)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{Config: cfg, Check: cp.remember},
			{
				PreConfig:   cp.close(t),
				Config:      cfg,
				ExpectError: regexp.MustCompile(`open_closed_projects`),
				// Still closed, and nothing sent an open.
				Check: resource.ComposeAggregateTestCheckFunc(cp.checkStatus("closed"), cp.checkOpens(0)),
			},
			{
				PreConfig: func() {
					if err := cp.checkStatus("closed")(nil); err != nil {
						t.Error(err)
					}
					if env.fake != nil && env.fake.opens(cp.id) != 0 {
						t.Errorf("project was opened %d times", env.fake.opens(cp.id))
					}
					cp.open(t)()
				},
				Config: cfg,
			},
		},
	}
}

func TestClosedProjectAutoStart(t *testing.T) {
	resource.UnitTest(t, closedAutoStartCase(t, unitEnv(t)))
}
func TestAccClosedProjectAutoStart(t *testing.T) { resource.Test(t, closedAutoStartCase(t, accEnv(t))) }

// closedDestroyCase: the documented way out of "terraform destroy on a closed
// project with auto_start = true" (README, CHANGELOG). The destroy stops with
// the new error and the project stays closed. Setting auto_start = false
// applies to a closed project without opening it (PUT works on a closed
// project, docs/api-drift.md), and then the destroy opens the project and
// removes everything. plugin-testing has no -target, so the apply of
// auto_start = false is the PUT the provider sends, made through the API; the
// -target apply itself was run by hand against 2.2.61.
func closedDestroyCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-closed-destroy")
	cp := &closedProject{env: env}
	ctx := context.Background()
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy: func(*terraform.State) error {
			if _, err := env.client.GetProject(ctx, cp.id); !gns3.IsNotFound(err) {
				return fmt.Errorf("project %s still exists after destroy (GetProject error: %v)", cp.id, err)
			}
			return cp.checkOpens(1)(nil)
		},
		Steps: []resource.TestStep{
			{Config: env.providerBlock + closedProjectConfig(project, true), Check: cp.remember},
			{
				PreConfig:   cp.close(t),
				Config:      env.providerBlock + closedProjectConfig(project, true),
				Destroy:     true,
				ExpectError: regexp.MustCompile(`open_closed_projects`),
			},
			{
				PreConfig: func() {
					if err := cp.checkStatus("closed")(nil); err != nil {
						t.Error(err)
					}
					off := false
					if _, err := env.client.UpdateProject(ctx, cp.id, gns3.ProjectUpdateRequest{AutoStart: &off}); err != nil {
						t.Fatalf("setting auto_start = false on a closed project: %v", err)
					}
					if err := cp.checkStatus("closed")(nil); err != nil {
						t.Errorf("the auto_start change opened the project: %v", err)
					}
					if env.fake != nil && env.fake.opens(cp.id) != 0 {
						t.Errorf("project was opened %d times before the destroy", env.fake.opens(cp.id))
					}
				},
				Config:  env.providerBlock + closedProjectConfig(project, false),
				Destroy: true,
			},
		},
	}
}

func TestClosedProjectDestroyAutoStart(t *testing.T) {
	resource.UnitTest(t, closedDestroyCase(t, unitEnv(t)))
}
func TestAccClosedProjectDestroyAutoStart(t *testing.T) {
	resource.Test(t, closedDestroyCase(t, accEnv(t)))
}

// closedManyNodesCase: twenty nodes are refreshed in parallel (Terraform
// refreshes ten at a time) and the project gets one open call.
func closedManyNodesCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-closed-many")
	cp := &closedProject{env: env}
	cfg := env.providerBlock + manyNodesConfig(project, 20)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{Config: cfg, Check: cp.remember},
			{
				PreConfig:        cp.close(t),
				Config:           cfg,
				ConfigPlanChecks: emptyPlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_node.pc.19", "name", "PC20"),
					cp.checkStatus("opened"), cp.checkOpens(1)),
			},
		},
	}
}

func TestClosedProjectManyNodes(t *testing.T) {
	resource.UnitTest(t, closedManyNodesCase(t, unitEnv(t)))
}
func TestAccClosedProjectManyNodes(t *testing.T) { resource.Test(t, closedManyNodesCase(t, accEnv(t))) }

// seedProject creates a project with n VPCS nodes through the API and
// deletes it when the test ends.
func seedProject(t *testing.T, env testEnv, autoStart bool, n int) (string, []string) {
	t.Helper()
	ctx := context.Background()
	p, err := env.client.CreateProject(ctx, gns3.ProjectCreateRequest{Name: acctest.RandomWithPrefix("tf-acc-closed-direct"), AutoStart: &autoStart})
	if err != nil {
		t.Fatalf("creating project: %v", err)
	}
	t.Cleanup(func() {
		_ = env.client.CloseProject(ctx, p.ProjectID)
		if err := deleteProjectRetrying(ctx, env.client, p.ProjectID); err != nil && !gns3.IsNotFound(err) {
			t.Errorf("deleting project %s: %v", p.ProjectID, err)
		}
	})
	var ids []string
	for i := range n {
		node, err := env.client.CreateNode(ctx, p.ProjectID, gns3.NodeCreateRequest{ComputeID: "local", Name: fmt.Sprintf("PC%d", i+1), NodeType: "vpcs"})
		if err != nil {
			t.Fatalf("creating node: %v", err)
		}
		ids = append(ids, node.NodeID)
	}
	return p.ProjectID, ids
}

// openerClient is env's client with an opener, as Configure builds it.
func (e testEnv) openerClient(enabled bool) *providerClient {
	return &providerClient{Client: e.client, opener: newProjectOpener(e.client, enabled)}
}

func mustClose(t *testing.T, env testEnv, projectID string) {
	t.Helper()
	if err := env.client.CloseProject(context.Background(), projectID); err != nil {
		t.Fatalf("closing project: %v", err)
	}
}

func mustStatus(t *testing.T, env testEnv, projectID, want string) {
	t.Helper()
	p, err := env.client.GetProject(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != want {
		t.Errorf("project status is %q, want %q", p.Status, want)
	}
}

func checkOpens(t *testing.T, env testEnv, projectID string, want int) {
	t.Helper()
	if env.fake == nil {
		return
	}
	if got := env.fake.opens(projectID); got != want {
		t.Errorf("project received %d open calls, want %d", got, want)
	}
}

func closedProjectOpenerBody(t *testing.T, env testEnv) {
	ctx := context.Background()

	t.Run("parallel reads send one open and one warning", func(t *testing.T) {
		pid, nodes := seedProject(t, env, false, 20)
		mustClose(t, env, pid)
		c := env.openerClient(true)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var all diag.Diagnostics
		for _, nid := range nodes {
			wg.Go(func() {
				var diags diag.Diagnostics
				err := c.opener.retry(ctx, pid, "node "+nid, &diags, func() error {
					_, err := c.GetNode(ctx, pid, nid)
					return err
				})
				mu.Lock()
				defer mu.Unlock()
				all.Append(diags...)
				if err != nil {
					t.Errorf("GetNode %s: %v", nid, err)
				}
			})
		}
		wg.Wait()
		if n := len(all.Warnings()); n != 1 || all.HasError() {
			t.Errorf("want exactly one warning and no error, got %v", all)
		} else if w := all.Warnings()[0]; !strings.Contains(w.Summary(), "Opened closed GNS3 project") || !strings.Contains(w.Detail(), pid) {
			t.Errorf("warning does not name the project: %s: %s", w.Summary(), w.Detail())
		}
		checkOpens(t, env, pid, 1)
		mustStatus(t, env, pid, "opened")

		// Closed again in the same run: opened again, no second warning.
		mustClose(t, env, pid)
		var diags diag.Diagnostics
		err := c.opener.retry(ctx, pid, "node "+nodes[0], &diags, func() error { return c.DeleteNode(ctx, pid, nodes[0]) })
		if err != nil {
			t.Fatalf("DeleteNode on a closed project: %v", err)
		}
		if len(diags) != 0 {
			t.Errorf("second open in one run added diagnostics: %v", diags)
		}
		mustStatus(t, env, pid, "opened")
	})

	t.Run("flag off sends nothing and keeps the error", func(t *testing.T) {
		pid, nodes := seedProject(t, env, false, 1)
		mustClose(t, env, pid)
		c := env.openerClient(false)
		var diags diag.Diagnostics
		err := c.opener.retry(ctx, pid, "node", &diags, func() error { _, err := c.GetNode(ctx, pid, nodes[0]); return err })
		var apiErr *gns3.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 {
			t.Errorf("want the server's 403, got %v", err)
		}
		if len(diags) != 0 {
			t.Errorf("flag off added diagnostics: %v", diags)
		}
		checkOpens(t, env, pid, 0)
		mustStatus(t, env, pid, "closed")
	})

	t.Run("auto_start project is not opened", func(t *testing.T) {
		pid, nodes := seedProject(t, env, true, 1)
		mustClose(t, env, pid)
		c := env.openerClient(true)
		var diags diag.Diagnostics
		err := c.opener.retry(ctx, pid, "node "+nodes[0], &diags, func() error { _, err := c.GetNode(ctx, pid, nodes[0]); return err })
		var closed *closedProjectError
		if !errors.As(err, &closed) {
			t.Fatalf("want a closedProjectError, got %v", err)
		}
		for _, want := range []string{"auto_start = true", "start all of its nodes", "open the project yourself", "auto_start = false", "open_closed_projects = false"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error lacks %q: %v", want, err)
			}
		}
		checkOpens(t, env, pid, 0)
		mustStatus(t, env, pid, "closed")
	})

	t.Run("missing project keeps the original error", func(t *testing.T) {
		c := env.openerClient(true)
		var diags diag.Diagnostics
		err := c.opener.retry(ctx, "00000000-0000-4000-8000-000000000000", "node", &diags, func() error {
			_, err := c.GetNode(ctx, "00000000-0000-4000-8000-000000000000", "00000000-0000-4000-8000-000000000001")
			return err
		})
		if !gns3.IsNotFound(err) {
			t.Errorf("want the server's 404, got %v", err)
		}
	})

	if env.fake != nil {
		t.Run("404 on a closed project opens it too", func(t *testing.T) {
			env.fake.setClosedAs404(true)
			defer env.fake.setClosedAs404(false)
			pid, nodes := seedProject(t, env, false, 1)
			mustClose(t, env, pid)
			c := env.openerClient(true)
			var diags diag.Diagnostics
			err := c.opener.retry(ctx, pid, "node", &diags, func() error { _, err := c.GetNode(ctx, pid, nodes[0]); return err })
			if err != nil {
				t.Errorf("GetNode: %v", err)
			}
			checkOpens(t, env, pid, 1)
		})
	}
}

func TestClosedProjectOpener(t *testing.T) { closedProjectOpenerBody(t, unitEnv(t)) }
func TestAccClosedProjectOpener(t *testing.T) {
	requireAcc(t)
	closedProjectOpenerBody(t, accEnv(t))
}

// requireAcc skips a direct acceptance test (one that does not go through
// resource.Test, which does this itself) unless TF_ACC is set.
func requireAcc(t *testing.T) {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test: set TF_ACC=1 and the GNS3_* variables")
	}
}

// invokeAction runs an action's Invoke with config attributes set.
func invokeAction(t *testing.T, a action.Action, cfg map[string]tftypes.Value) action.InvokeResponse {
	t.Helper()
	ctx := context.Background()
	var sr action.SchemaResponse
	a.Schema(ctx, action.SchemaRequest{}, &sr)
	attrs := map[string]tftypes.Value{}
	for name, at := range sr.Schema.GetAttributes() {
		attrs[name] = tftypes.NewValue(at.GetType().TerraformType(ctx), nil)
	}
	for k, v := range cfg {
		attrs[k] = v
	}
	var resp action.InvokeResponse
	a.Invoke(ctx, action.InvokeRequest{Config: tfsdk.Config{Schema: sr.Schema, Raw: tftypes.NewValue(sr.Schema.Type().TerraformType(ctx), attrs)}}, &resp)
	return resp
}

func closedProjectActionsBody(t *testing.T, env testEnv) {
	ctx := context.Background()
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

	pid, nodes := seedProject(t, env, false, 2)
	mustClose(t, env, pid)

	// Start every node of a closed project.
	c := env.openerClient(true)
	start := NewStartNodesAction().(*nodesAction)
	start.client = c
	resp := invokeAction(t, start, map[string]tftypes.Value{"project_id": str(pid)})
	if resp.Diagnostics.HasError() {
		t.Fatalf("start on a closed project: %v", resp.Diagnostics)
	}
	if n := len(resp.Diagnostics.Warnings()); n != 1 {
		t.Errorf("want one warning, got %v", resp.Diagnostics)
	}
	checkOpens(t, env, pid, 1)
	mustStatus(t, env, pid, "opened")
	for _, nid := range nodes {
		n, err := env.client.GetNode(ctx, pid, nid)
		if err != nil || n.Status != "started" {
			t.Errorf("node %s: %v, %+v", nid, err, n)
		}
	}

	// Snapshot a closed project (a new opener: a new run).
	mustClose(t, env, pid)
	snap := NewSnapshotAction().(*snapshotAction)
	snap.client = env.openerClient(true)
	resp = invokeAction(t, snap, map[string]tftypes.Value{"project_id": str(pid), "name": str("closed-snap")})
	if resp.Diagnostics.HasError() {
		t.Fatalf("snapshot on a closed project: %v", resp.Diagnostics)
	}
	if n := len(resp.Diagnostics.Warnings()); n != 1 {
		t.Errorf("want one warning, got %v", resp.Diagnostics)
	}
	snaps, err := env.client.ListSnapshots(ctx, pid)
	if err != nil || len(snaps) != 1 || snaps[0].Name != "closed-snap" {
		t.Errorf("snapshots: %v, %+v", err, snaps)
	}

	// Flag off: the server's 403 comes through and the project stays closed.
	mustClose(t, env, pid)
	off := NewStopNodesAction().(*nodesAction)
	off.client = env.openerClient(false)
	resp = invokeAction(t, off, map[string]tftypes.Value{"project_id": str(pid)})
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "403") {
		t.Errorf("want the 403 with the flag off, got %v", resp.Diagnostics)
	}
	mustStatus(t, env, pid, "closed")
}

func TestClosedProjectActions(t *testing.T) { closedProjectActionsBody(t, unitEnv(t)) }
func TestAccClosedProjectActions(t *testing.T) {
	requireAcc(t)
	closedProjectActionsBody(t, accEnv(t))
}
