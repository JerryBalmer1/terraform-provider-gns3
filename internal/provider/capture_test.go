package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// captureIDs records the IDs a capture test needs outside Terraform: the
// project and link from state, so PreConfig can start and stop captures with
// the API client (the same calls against the fake and a live server).
type captureIDs struct{ project, link string }

func (c *captureIDs) record(s *terraform.State) error {
	c.project = s.RootModule().Resources["gns3_project.test"].Primary.Attributes["project_id"]
	c.link = s.RootModule().Resources["gns3_link.test"].Primary.Attributes["link_id"]
	return nil
}

// startCapture starts the project's nodes (a capture needs a running device)
// and a capture on the link, as the GNS3 GUI would: Terraform is not asked.
func (c *captureIDs) startCapture(t *testing.T, env testEnv, name string) {
	t.Helper()
	ctx := context.Background()
	if err := env.client.StartAllNodes(ctx, c.project); err != nil {
		t.Fatalf("starting nodes: %v", err)
	}
	if _, err := env.client.StartCapture(ctx, c.project, c.link, gns3.CaptureStartRequest{CaptureFileName: name}); err != nil {
		t.Fatalf("starting capture: %v", err)
	}
}

func (c *captureIDs) stopCapture(t *testing.T, env testEnv) {
	t.Helper()
	if _, err := env.client.StopCapture(context.Background(), c.project, c.link); err != nil {
		t.Fatalf("stopping capture: %v", err)
	}
}

// checkCapture checks the link's capture state on the server.
func (c *captureIDs) checkCapture(env testEnv, capturing bool, fileName string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		l, err := env.client.GetLink(context.Background(), c.project, c.link)
		if err != nil {
			return err
		}
		got := ""
		if l.CaptureFileName != nil {
			got = *l.CaptureFileName
		}
		if l.Capturing != capturing || got != fileName {
			return fmt.Errorf("server link: capturing %t, capture_file_name %q; want %t and %q", l.Capturing, got, capturing, fileName)
		}
		return nil
	}
}

// linkCaptureTestCase: the four capture attributes of gns3_link are read
// only and never a diff. A capture is started and stopped behind Terraform's
// back (PreConfig), and the plan stays empty each time; an unrelated update
// plans the capture attributes with the refreshed values, not as "known after
// apply".
func linkCaptureTestCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-linkcap")
	const addr = "gns3_link.test"
	ids := &captureIDs{}
	// The plan checks run on an unrelated change to the link (suspend).
	updatePlan := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
			plancheck.ExpectKnownValue(addr, tfjsonpath.New("capturing"), knownvalue.Bool(true)),
			plancheck.ExpectKnownValue(addr, tfjsonpath.New("capture_file_name"), knownvalue.StringExact("tf-link.pcap")),
			plancheck.ExpectKnownValue(addr, tfjsonpath.New("capture_compute_id"), knownvalue.NotNull()),
		},
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				// Idle link: false and null.
				Config: env.providerBlock + linkConfig(project, "pc2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					ids.record,
					resource.TestCheckResourceAttr(addr, "capturing", "false"),
					resource.TestCheckNoResourceAttr(addr, "capture_file_name"),
					resource.TestCheckNoResourceAttr(addr, "capture_file_path"),
					resource.TestCheckNoResourceAttr(addr, "capture_compute_id"),
				),
			},
			{
				// A capture started outside Terraform: no change to apply, and the
				// refresh reads it into state.
				PreConfig: func() { ids.startCapture(t, env, "tf-link.pcap") },
				Config:    env.providerBlock + linkConfig(project, "pc2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "capturing", "true"),
					resource.TestCheckResourceAttr(addr, "capture_file_name", "tf-link.pcap"),
					resource.TestCheckResourceAttrSet(addr, "capture_file_path"),
					resource.TestCheckResourceAttrSet(addr, "capture_compute_id"),
					ids.checkCapture(env, true, "tf-link.pcap"),
				),
			},
			{
				// An unrelated update while the capture runs: the capture
				// attributes are planned with their current values.
				Config:           env.providerBlock + linkConfig(project, "pc2", "  suspend = true\n"),
				ConfigPlanChecks: updatePlan,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "suspend", "true"),
					resource.TestCheckResourceAttr(addr, "capturing", "true"),
					ids.checkCapture(env, true, "tf-link.pcap"),
				),
			},
			{
				// Stopped outside Terraform: still no change; the file name stays.
				PreConfig: func() { ids.stopCapture(t, env) },
				Config:    env.providerBlock + linkConfig(project, "pc2", "  suspend = true\n"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "capturing", "false"),
					resource.TestCheckResourceAttr(addr, "capture_file_name", "tf-link.pcap"),
					ids.checkCapture(env, false, "tf-link.pcap"),
				),
			},
			{
				ResourceName:                         addr,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    attrFromState(addr, "project_id", "link_id"),
				ImportStateVerifyIdentifierAttribute: "link_id",
			},
		},
	}
}

func TestLinkCapture(t *testing.T)    { resource.UnitTest(t, linkCaptureTestCase(t, unitEnv(t))) }
func TestAccLinkCapture(t *testing.T) { resource.Test(t, linkCaptureTestCase(t, accEnv(t))) }

// captureActionConfig: a link between two VPCS nodes, the capture actions and
// a terraform_data trigger. after_create runs the actions in `create`
// (in order), after_update those in `update`. The trigger depends on the link,
// so the actions run once the link exists.
func captureActionConfig(project, input, create, update string) string {
	return linkConfig(project, "pc2", "") + fmt.Sprintf(`
action "gns3_start_nodes" "start" {
  config {
    project_id = gns3_project.test.project_id
  }
}

action "gns3_start_capture" "cap" {
  config {
    project_id        = gns3_project.test.project_id
    link_id           = gns3_link.test.link_id
    capture_file_name = "tf-action.pcap"
    data_link_type    = "DLT_EN10MB"
  }
}

action "gns3_stop_capture" "stop" {
  config {
    project_id = gns3_project.test.project_id
    link_id    = gns3_link.test.link_id
  }
}

resource "terraform_data" "trigger" {
  input      = %q
  depends_on = [gns3_link.test]

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [%s]
    }
    action_trigger {
      events  = [after_update]
      actions = [%s]
    }
  }
}
`, input, create, update)
}

func captureActionTestCase(env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-capaction")
	ids := &captureIDs{}
	both := "action.gns3_start_nodes.start, action.gns3_start_capture.cap"
	stop := "action.gns3_stop_capture.stop"
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				// gns3_start_nodes, then gns3_start_capture. The link in state was
				// written before the capture started and still plans clean.
				Config: env.providerBlock + captureActionConfig(project, "one", both, stop),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(ids.record, ids.checkCapture(env, true, "tf-action.pcap")),
			},
			{
				// gns3_stop_capture: stopped, the file name stays on the link.
				Config: env.providerBlock + captureActionConfig(project, "two", both, stop),
				Check:  ids.checkCapture(env, false, "tf-action.pcap"),
			},
			{
				// Stopping again, with nothing capturing, is not an error.
				Config: env.providerBlock + captureActionConfig(project, "three", both, stop),
				Check:  ids.checkCapture(env, false, "tf-action.pcap"),
			},
		},
	}
}

func TestCaptureAction(t *testing.T)    { resource.UnitTest(t, captureActionTestCase(unitEnv(t))) }
func TestAccCaptureAction(t *testing.T) { resource.Test(t, captureActionTestCase(accEnv(t))) }

// captureNeedsRunningDevice: with both nodes stopped the server's 409 comes
// through, followed by the line that names gns3_start_nodes. The action never
// starts a node itself, so the link is not capturing afterwards.
func captureNeedsRunningDeviceTestCase(env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-capstopped")
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config: env.providerBlock + captureActionConfig(project, "one", "action.gns3_start_capture.cap", "action.gns3_stop_capture.stop"),
				ExpectError: regexp.MustCompile(`(?s)409.*no\s+running\s+device\s+on\s+this\s+link.*` +
					`this\s+action\s+never\s+starts\s+nodes:\s+run\s+gns3_start_nodes\s+first`),
			},
		},
	}
}

func TestCaptureNeedsRunningDevice(t *testing.T) {
	resource.UnitTest(t, captureNeedsRunningDeviceTestCase(unitEnv(t)))
}
func TestAccCaptureNeedsRunningDevice(t *testing.T) {
	resource.Test(t, captureNeedsRunningDeviceTestCase(accEnv(t)))
}

// TestCaptureDataLinkTypeValidated: a data_link_type outside the five values
// of the docs is refused at plan time.
func TestCaptureDataLinkTypeValidated(t *testing.T) {
	env := unitEnv(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		Steps: []resource.TestStep{{
			Config: env.providerBlock + `
action "gns3_start_capture" "bad" {
  config {
    project_id     = "p"
    link_id        = "l"
    data_link_type = "DLT_NOPE"
  }
}
resource "terraform_data" "t" {
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.gns3_start_capture.bad]
    }
  }
}
`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?s)data_link_type.*DLT_ATM_RFC1483.*DLT_PPP_SERIAL.*DLT_NOPE`),
		}},
	})
}
