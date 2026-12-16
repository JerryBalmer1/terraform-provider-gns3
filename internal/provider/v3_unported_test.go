package provider

import (
	"context"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// TestAccV3NotPorted proves what docs/index.md and the README say: against a
// GNS3 3.x server (3.0.6 in the tests), every type this release has not ported
// fails with the "not supported on GNS3 3.x" error, and does not half-work.
// Terraform wraps long error lines, so the pattern allows any white space.
//
// It needs a 3.x server (Invoke-Build Gns3V3Start, then TestAccV3) and skips on
// a 2.2.x one.
func TestAccV3NotPorted(t *testing.T) {
	env := accEnv(t) // skips the rest unless TF_ACC is set
	if _, err := env.client.GetVersion(context.Background()); err != nil || env.client.APIVersion() != "v3" {
		t.Skipf("needs a GNS3 3.x server (api version %q, err %v)", env.client.APIVersion(), err)
	}
	project := acctest.RandomWithPrefix("tf-acc-v3-unported")
	base := env.providerBlock + `
resource "gns3_project" "lab" {
  name = "` + project + `"
}
`
	img := writeTempImage(t, "terraform-provider-gns3 not-ported image")
	notPorted := regexp.MustCompile(`(?is)not\s+supported\s+on\s+GNS3\s+3\.x`)

	cases := []struct{ name, config string }{
		{"gns3_ethernet_switch", `
resource "gns3_ethernet_switch" "t" {
  project_id = gns3_project.lab.project_id
  name       = "SW1"
  port { vlan = 10 }
}`},
		{"gns3_nat", `
resource "gns3_nat" "t" {
  project_id = gns3_project.lab.project_id
  name       = "NAT1"
}`},
		{"gns3_cloud", `
resource "gns3_cloud" "t" {
  project_id = gns3_project.lab.project_id
  name       = "Cloud1"
}`},
		{"gns3_qemu", `
resource "gns3_qemu" "t" {
  project_id = gns3_project.lab.project_id
  name       = "VM1"
  platform   = "x86_64"
  ram        = 256
}`},
		{"gns3_drawing", `
resource "gns3_drawing" "t" {
  project_id = gns3_project.lab.project_id
  svg        = "<svg height=\"30\" width=\"200\"><text x=\"0\" y=\"20\">x</text></svg>"
}`},
		{"gns3_image", `
resource "gns3_image" "t" {
  emulator    = "qemu"
  filename    = "tf-acc-v3-unported.img"
  source_path = "` + img + `"
}`},
		{"data.gns3_image", `
data "gns3_image" "t" {
  emulator = "qemu"
  filename = "tf-acc-v3-unported.img"
}`},
		{"data.gns3_compute", `
data "gns3_compute" "t" {
  compute_id = "local"
}`},
		{"action.gns3_snapshot", `
action "gns3_snapshot" "t" {
  config {
    project_id = gns3_project.lab.project_id
    name       = "baseline"
  }
}
resource "terraform_data" "trigger" {
  input = "x"
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.gns3_snapshot.t]
    }
  }
}`},
	}
	var steps []resource.TestStep
	for _, c := range cases {
		steps = append(steps, resource.TestStep{Config: base + c.config, ExpectError: notPorted})
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		Steps:                    steps,
	})
}
