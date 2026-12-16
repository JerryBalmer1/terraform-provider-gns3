package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// dynamipsPlaceholderELF is a file GNS3 2.2 lists as a dynamips image: the
// first seven bytes of a 32-bit big-endian ELF (docs/api-drift.md, "Same,
// emulator = dynamips"), padded to 60 bytes as in the 2026-12-04 probe. It is
// never started, so it never needs to be a real IOS.
func dynamipsPlaceholderELF() string {
	b := make([]byte, 60)
	copy(b, "\x7fELF\x01\x02\x01")
	return string(b)
}

// checkConfigFile reads one of the node's config files (the path comes from
// file) through the API and compares it with want.
func (e testEnv) checkConfigFile(name string, file func(*gns3.Node) (string, error), want string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not in state", name)
		}
		ctx := context.Background()
		n, err := e.client.GetNode(ctx, rs.Primary.Attributes["project_id"], rs.Primary.Attributes["node_id"])
		if err != nil {
			return err
		}
		path, err := file(n)
		if err != nil {
			return err
		}
		got, err := e.client.ReadNodeFile(ctx, n.ProjectID, n.NodeID, path)
		if err != nil {
			return err
		}
		if string(got) != want {
			return fmt.Errorf("%s %s = %q, want %q", name, path, got, want)
		}
		return nil
	}
}

// dynamipsPrivateConfig: a placeholder IOS image, and a dynamips router that
// is never started. startup and private are the attribute lines to splice in
// (empty for none).
func dynamipsPrivateConfig(project, image, source, name, lines string) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_image" "ios" {
  emulator    = "dynamips"
  filename    = %q
  source_path = %q
}

resource "gns3_node" "r" {
  project_id = gns3_project.test.project_id
  node_type  = "dynamips"
  compute_id = "local"
  name       = %q
  properties = jsonencode({ platform = "c7200", image = gns3_image.ios.filename, ram = 256 })
%s
}
`, project, image, source, name, lines)
}

func nodePrivateConfigTestCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-private")
	image := acctest.RandomWithPrefix("tf-acc-ios") + ".image"
	source := writeTempImage(t, dynamipsPlaceholderELF())
	const addr = "gns3_node.r"
	private1 := "enable secret 5 $1$abcd$efgh\n"
	private2 := "enable secret 5 $1$ijkl$mnop\nusername admin\n"
	// No startup_config here: a live 2.2.61 server rewrites the hostname line of
	// the startup file (and its line ends) when a dynamips router is renamed
	// (docs/api-drift.md), which is not what this test is about.
	cfg := func(name, private string) string {
		lines := ""
		if private != "" {
			lines = fmt.Sprintf("  private_config = %q\n", private)
		}
		return env.providerBlock + dynamipsPrivateConfig(project, image, source, name, lines)
	}
	empty := []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}
	update := plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config:           cfg("R1", private1),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: empty},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "private_config", private1),
					env.checkConfigFile(addr, privateConfigFile, private1),
				),
			},
			{
				// A rename and a private config change in one update: the
				// rename must not be refused (the cached *_config_content
				// properties would do that) and the file takes the new content.
				Config: cfg("R1-renamed", private2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{update},
					PostApplyPostRefresh: empty,
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "R1-renamed"),
					env.checkConfigFile(addr, privateConfigFile, private2),
				),
			},
			{
				// The file changed on the server: drift, and the apply writes it back.
				PreConfig: func() {
					ctx := context.Background()
					nodes, err := env.client.ListNodes(ctx, firstProject(t, env, project))
					if err != nil || len(nodes) != 1 {
						t.Fatalf("listing nodes: %v (%d)", err, len(nodes))
					}
					file, err := privateConfigFile(&nodes[0])
					if err != nil {
						t.Fatal(err)
					}
					if err := env.client.WriteNodeFile(ctx, nodes[0].ProjectID, nodes[0].NodeID, file, []byte("tampered\n")); err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg("R1-renamed", private2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{update},
					PostApplyPostRefresh: empty,
				},
				Check: env.checkConfigFile(addr, privateConfigFile, private2),
			},
			{
				// Removing the attribute stops managing the file and leaves its content.
				Config:           cfg("R1-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: empty},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(addr, "private_config"),
					env.checkConfigFile(addr, privateConfigFile, private2),
				),
			},
		},
	}
}

// nodeStartupRenameTestCase: renaming a dynamips router that has
// startup_config and private_config set. GNS3 2.2.61 rewrites the startup
// file's hostname line and line ends on a rename; the provider writes the
// configured file again in the same apply, so the plan afterwards is empty
// (docs/api-drift.md, "Dynamips rename rewrites the startup and private config").
func nodeStartupRenameTestCase(t *testing.T, env testEnv) resource.TestCase {
	project := acctest.RandomWithPrefix("tf-acc-rename")
	image := acctest.RandomWithPrefix("tf-acc-ios") + ".image"
	source := writeTempImage(t, dynamipsPlaceholderELF())
	const addr = "gns3_node.r"
	startup := func(host string) string { return "hostname " + host + "\n!\ninterface FastEthernet0/0\n" }
	private := "enable secret 5 $1$abcd$efgh\n"
	cfg := func(name, host string) string {
		lines := fmt.Sprintf("  startup_config = %q\n  private_config = %q\n", startup(host), private)
		return env.providerBlock + dynamipsPrivateConfig(project, image, source, name, lines)
	}
	empty := []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}
	update := plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config:           cfg("R1", "R1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: empty},
				Check:            env.checkConfigFile(addr, startupConfigFile, startup("R1")),
			},
			{
				// Rename only: startup_config is unchanged in the configuration.
				Config: cfg("R1-renamed", "R1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{update},
					PostApplyPostRefresh: empty,
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "R1-renamed"),
					env.checkConfigFile(addr, startupConfigFile, startup("R1")),
					env.checkConfigFile(addr, privateConfigFile, private),
				),
			},
			{
				// Rename and a new startup_config together.
				Config: cfg("R1-again", "R1-again"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{update},
					PostApplyPostRefresh: empty,
				},
				Check: env.checkConfigFile(addr, startupConfigFile, startup("R1-again")),
			},
		},
	}
}

func TestNodeStartupConfigDynamipsRename(t *testing.T) {
	resource.UnitTest(t, nodeStartupRenameTestCase(t, unitEnv(t)))
}
func TestAccNodeStartupConfigDynamipsRename(t *testing.T) {
	resource.Test(t, nodeStartupRenameTestCase(t, accEnv(t)))
}

// firstProject finds the project a test created by name.
func firstProject(t *testing.T, env testEnv, name string) string {
	t.Helper()
	projects, err := env.client.ListProjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		if p.Name == name {
			return p.ProjectID
		}
	}
	t.Fatalf("project %q not found", name)
	return ""
}

func TestNodePrivateConfig(t *testing.T) {
	resource.UnitTest(t, nodePrivateConfigTestCase(t, unitEnv(t)))
}
func TestAccNodePrivateConfig(t *testing.T) {
	resource.Test(t, nodePrivateConfigTestCase(t, accEnv(t)))
}

// TestNodePrivateConfigValidation: private_config is refused at plan time on
// every node type but dynamips, with a node_type in the configuration, with a
// template's type, and on update.
func TestNodePrivateConfigValidation(t *testing.T) {
	env := unitEnv(t)
	base := env.providerBlock + `
resource "gns3_project" "test" {
  name = "private-validation"
}
`
	node := func(body string) string {
		return base + "resource \"gns3_node\" \"n\" {\n  project_id = gns3_project.test.project_id\n  name = \"n\"\n" + body + "\n}\n"
	}
	steps := []resource.TestStep{}
	for _, nodeType := range []string{"vpcs", "qemu", "iou", "ethernet_switch"} {
		steps = append(steps, resource.TestStep{
			Config:      node(fmt.Sprintf("node_type = %q\nprivate_config = \"x\"", nodeType)),
			ExpectError: regexp.MustCompile(`private_config not supported for node type ` + nodeType),
		})
	}
	steps = append(steps, resource.TestStep{
		// The template's type is looked up at plan time.
		Config:      node(`template_id = "b4503ea9-d6b6-3695-9fe4-1db3b39290b0"` + "\n" + `private_config = "x"`),
		ExpectError: regexp.MustCompile(`private_config not supported for node type ethernet_hub`),
	})
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: protoV6Factories, Steps: steps})
	if p, n, l := env.fake.counts(); p+n+l != 0 {
		t.Errorf("validation left %d projects, %d nodes, %d links", p, n, l)
	}
}

// TestNodePrivateConfigRefusedOnUpdate: a vpcs node that gains private_config
// is refused at plan time, from the node type in state.
func TestNodePrivateConfigRefusedOnUpdate(t *testing.T) {
	env := unitEnv(t)
	node := func(extra string) string {
		return env.providerBlock + `
resource "gns3_project" "test" {
  name = "private-update"
}

data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "n" {
  project_id  = gns3_project.test.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "n"
` + extra + `
}
`
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{Config: node("")},
			{Config: node(`private_config = "x"`), ExpectError: regexp.MustCompile(`private_config not supported for node type vpcs`)},
		},
	})
}

func TestPrivateConfigFile(t *testing.T) {
	cases := []struct {
		name, nodeType, dynamipsID, want, wantErr string
	}{
		{name: "dynamips", nodeType: "dynamips", dynamipsID: "3", want: "configs/i3_private-config.cfg"},
		{name: "dynamips no id", nodeType: "dynamips", wantErr: "reports no dynamips_id"},
		{name: "vpcs", nodeType: "vpcs", wantErr: "private_config is supported on dynamips nodes only"},
		{name: "qemu", nodeType: "qemu", wantErr: "a qemu node has no private configuration"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := &gns3.Node{NodeID: "n1", NodeType: c.nodeType, Properties: map[string]json.RawMessage{}}
			if c.dynamipsID != "" {
				n.Properties["dynamips_id"] = json.RawMessage(c.dynamipsID)
			}
			got, err := privateConfigFile(n)
			switch {
			case c.wantErr != "":
				if err == nil || !regexp.MustCompile(c.wantErr).MatchString(err.Error()) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
			case err != nil || got != c.want:
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}
