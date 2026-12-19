package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// checkNodeProp reads the node behind addr from the server and compares its
// property key with want (any JSON-encodable value, compared as JSON).
func (e testEnv) checkNodeProp(addr, key string, want any) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("%s not in state", addr)
		}
		n, err := e.client.GetNode(context.Background(), rs.Primary.Attributes["project_id"], rs.Primary.Attributes["node_id"])
		if err != nil {
			return err
		}
		var got, exp any
		if err := json.Unmarshal(n.Properties[key], &got); err != nil {
			return fmt.Errorf("%s: server property %s = %s: %v", addr, key, n.Properties[key], err)
		}
		buf, _ := json.Marshal(want)
		_ = json.Unmarshal(buf, &exp)
		if key == "ports_mapping" {
			dropDefaultEthertype(got, exp)
		}
		if !reflect.DeepEqual(got, exp) {
			return fmt.Errorf("%s: server property %s = %s, want %s", addr, key, n.Properties[key], buf)
		}
		return nil
	}
}

// dropDefaultEthertype removes the ethertype 0x8100 a GNS3 3.x server fills on
// a switch port from got when the expected port has none: the server shows it
// on every port after a create or a reopen (docs/api-drift-v3.md, "Typed nodes")
// and 2.2 never does.
func dropDefaultEthertype(got, exp any) {
	g, _ := got.([]any)
	e, _ := exp.([]any)
	for i := range g {
		gm, _ := g[i].(map[string]any)
		var em map[string]any
		if i < len(e) {
			em, _ = e[i].(map[string]any)
		}
		if gm != nil && gm["ethertype"] == "0x8100" && (em == nil || em["ethertype"] == nil) {
			delete(gm, "ethertype")
		}
	}
}

// typedCase is what the shared typed-node test runs for one resource type.
type typedCase struct {
	resourceType string
	addr         string
	// body returns the typed resource's configuration in project (a or b),
	// in the create or the update variant.
	create, update func(project string) string
	// checks run after each step.
	createChecks, updateChecks resource.TestCheckFunc
	// importIgnore lists attributes an import cannot know.
	importIgnore []string
	// skip runs first and may skip the test (the acceptance run on a host
	// that cannot make this node type).
	skip func(t *testing.T, env testEnv)
}

func typedBaseConfig(name string) string {
	return fmt.Sprintf(`
resource "gns3_project" "a" {
  name = "%[1]s-a"
}

resource "gns3_project" "b" {
  name = "%[1]s-b"
}

# A node of another type, to import into the wrong resource.
resource "gns3_node" "other" {
  project_id = gns3_project.a.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "other"
  x          = -200
}
`, name)
}

// typedNodeTestCase: create, update in place, import, import of a node of
// another type refused, replace by moving to another project, empty plan after
// every apply.
func typedNodeTestCase(env testEnv, c typedCase) resource.TestCase {
	name := acctest.RandomWithPrefix("tf-acc-typed")
	base := typedBaseConfig(name)
	empty := plancheck.PlanCheck(plancheck.ExpectEmptyPlan())
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy: resource.ComposeTestCheckFunc(
			env.checkGone(c.resourceType), env.checkGone("gns3_node"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config:           env.providerBlock + base + c.create("a"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{empty}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(c.addr, "node_id"),
					resource.TestCheckResourceAttrPair(c.addr, "project_id", "gns3_project.a", "project_id"),
					c.createChecks,
				),
			},
			{
				Config: env.providerBlock + base + c.update("a"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(c.addr, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{empty},
				},
				Check: c.updateChecks,
			},
			{
				ResourceName:                         c.addr,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateIdFunc:                    attrFromState(c.addr, "project_id", "node_id"),
				ImportStateVerifyIdentifierAttribute: "node_id",
				// start_on_create only acts at create, and which blocks and
				// optional values are managed comes from configuration.
				ImportStateVerifyIgnore: append([]string{"start_on_create"}, c.importIgnore...),
			},
			{
				// A vpcs node is not this resource's type.
				ResourceName:      c.addr,
				ImportState:       true,
				ImportStateIdFunc: attrFromState("gns3_node.other", "project_id", "node_id"),
				ExpectError:       errRe(`is a vpcs node, and ` + c.resourceType + ` manages \S+ nodes\. Import it with gns3_node\.`),
			},
			{
				// Another project forces a new node.
				Config: env.providerBlock + base + c.update("b"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(c.addr, plancheck.ResourceActionDestroyBeforeCreate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{empty},
				},
				Check: c.updateChecks,
			},
		},
	}
}

// runTyped runs a typed case as a unit test (fake) and as an acceptance test
// twin (live server, TF_ACC=1).
func runTypedUnit(t *testing.T, c typedCase) {
	env := unitEnv(t)
	if c.skip != nil {
		c.skip(t, env)
	}
	resource.UnitTest(t, typedNodeTestCase(env, c))
	if p, n, l := env.fake.counts(); p+n+l != 0 {
		t.Errorf("fake still holds %d projects, %d nodes, %d links after destroy", p, n, l)
	}
}

func runTypedAcc(t *testing.T, c typedCase) {
	env := accEnv(t)
	if c.skip != nil {
		c.skip(t, env)
	}
	resource.Test(t, typedNodeTestCase(env, c))
}

// skipWithoutNAT skips on a live server that cannot create a NAT node: on a
// Windows server without VMware it answers 409 "NAT interface vmnet8 is
// missing" (docs/api-drift.md, "Typed node resources"). The fake never does
// unless a test asks.
func skipWithoutNAT(t *testing.T, env testEnv) {
	t.Helper()
	if env.fake != nil {
		return
	}
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set, so no live server is probed")
	}
	ctx := context.Background()
	p, err := env.client.CreateProject(ctx, gns3.ProjectCreateRequest{Name: acctest.RandomWithPrefix("tf-acc-nat-probe")})
	if err != nil {
		t.Fatalf("creating a probe project: %v", err)
	}
	defer func() {
		if err := env.client.CloseProject(ctx, p.ProjectID); err != nil {
			t.Logf("closing probe project: %v", err)
		}
		if err := env.client.DeleteProject(ctx, p.ProjectID); err != nil {
			t.Logf("deleting probe project %s: %v", p.ProjectID, err)
		}
	}()
	n, err := env.client.CreateNode(ctx, p.ProjectID, gns3.NodeCreateRequest{ComputeID: "local", Name: "nat-probe", NodeType: "nat"})
	if err != nil {
		if strings.Contains(err.Error(), "NAT interface") {
			t.Skipf("this GNS3 server cannot create a NAT node: %v", err)
		}
		t.Fatalf("creating a probe NAT node: %v", err)
	}
	_ = env.client.DeleteNode(ctx, p.ProjectID, n.NodeID)
}

// ---- gns3_ethernet_switch

var switchCase = typedCase{
	resourceType: "gns3_ethernet_switch",
	addr:         "gns3_ethernet_switch.sw",
	create: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.%s.project_id
  name       = "SW1"

  port {
    vlan = 10
  }

  port {
    type = "dot1q"
  }

  port {
    type      = "qinq"
    vlan      = 5
    ethertype = "0x88A8"
  }
}
`, p)
	},
	update: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_ethernet_switch" "sw" {
  project_id   = gns3_project.%s.project_id
  name         = "SW1-renamed"
  x            = 100
  y            = -50
  console_type = "telnet"

  port {
    type = "dot1q"
  }

  port {
    vlan = 30
  }
}
`, p)
	},
	createChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.#", "3"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.0.type", "access"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.0.vlan", "10"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.1.vlan", "1"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.2.ethertype", "0x88A8"),
		// Name and number come from the position.
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.2.name", "Ethernet2"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.2.port_number", "2"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "3"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.2.port_number", "2"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.2.adapter_number", "0"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "compute_id", "local"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "start_on_create", "false"),
	),
	updateChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "name", "SW1-renamed"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "x", "100"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "console_type", "telnet"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.#", "2"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.0.type", "dot1q"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.1.vlan", "30"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.1.name", "Ethernet1"),
		resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "2"),
	),
	importIgnore: []string{"port."},
}

func TestEthernetSwitchResource(t *testing.T)    { runTypedUnit(t, switchCase) }
func TestAccEthernetSwitchResource(t *testing.T) { runTypedAcc(t, switchCase) }

func switchPortsConfig(name string, ports ...string) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.test.project_id
  name       = "SW"
%s}
`, name, strings.Join(ports, ""))
}

const (
	switchPortAccess10 = "\n  port {\n    vlan = 10\n  }\n"
	switchPortAccess   = "\n  port {\n  }\n"
	switchPortTrunk    = "\n  port {\n    type = \"dot1q\"\n  }\n"
)

// switchPortsTestCase: ports are changed in place, by position, in both
// directions, and what the server then holds is exactly the blocks, with the
// names and numbers the server resets them to (docs/api-drift.md, "Typed node
// resources").
func switchPortsTestCase(env testEnv) resource.TestCase {
	name := acctest.RandomWithPrefix("tf-acc-switch-ports")
	inPlace := resource.ConfigPlanChecks{
		PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("gns3_ethernet_switch.sw", plancheck.ResourceActionUpdate)},
		PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	mapping := func(ports ...map[string]any) resource.TestCheckFunc {
		for i, p := range ports {
			p["name"], p["port_number"] = fmt.Sprintf("Ethernet%d", i), i
		}
		return env.checkNodeProp("gns3_ethernet_switch.sw", "ports_mapping", ports)
	}
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_ethernet_switch"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config: env.providerBlock + switchPortsConfig(name, switchPortAccess10, switchPortAccess),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "2"),
					mapping(map[string]any{"type": "access", "vlan": 10}, map[string]any{"type": "access", "vlan": 1}),
				),
			},
			{
				// Two more ports, and the first one's vlan changes.
				Config:           env.providerBlock + switchPortsConfig(name, switchPortAccess, switchPortAccess, switchPortTrunk, switchPortAccess10),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "4"),
					resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.3.name", "Ethernet3"),
					mapping(map[string]any{"type": "access", "vlan": 1}, map[string]any{"type": "access", "vlan": 1},
						map[string]any{"type": "dot1q", "vlan": 1}, map[string]any{"type": "access", "vlan": 10}),
				),
			},
			{
				// Down to one port.
				Config:           env.providerBlock + switchPortsConfig(name, switchPortTrunk),
				ConfigPlanChecks: inPlace,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "1"),
					mapping(map[string]any{"type": "dot1q", "vlan": 1}),
				),
			},
		},
	}
}

func TestEthernetSwitchPorts(t *testing.T)    { resource.UnitTest(t, switchPortsTestCase(unitEnv(t))) }
func TestAccEthernetSwitchPorts(t *testing.T) { resource.Test(t, switchPortsTestCase(accEnv(t))) }

func switchDefaultPortsConfig(name string) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.test.project_id
  name       = "SW"
}
`, name)
}

// TestEthernetSwitchDefaultPorts: with no port block the server's eight default
// ports are not drift.
func switchDefaultPortsTestCase(env testEnv) resource.TestCase {
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_ethernet_switch"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{{
			Config: env.providerBlock + switchDefaultPortsConfig(acctest.RandomWithPrefix("tf-acc-switch")),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "ports.#", "8"),
				resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.#", "0"),
			),
		}},
	}
}

func TestEthernetSwitchDefaultPorts(t *testing.T) {
	resource.UnitTest(t, switchDefaultPortsTestCase(unitEnv(t)))
}

func TestAccEthernetSwitchDefaultPorts(t *testing.T) {
	resource.Test(t, switchDefaultPortsTestCase(accEnv(t)))
}

// TestEthernetSwitchValidation: plan-time errors, with nothing created.
func TestEthernetSwitchValidation(t *testing.T) {
	env := unitEnv(t)
	cfg := func(port string) string {
		return env.providerBlock + `
resource "gns3_project" "test" {
  name = "tf-switch-validation"
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.test.project_id
  name       = "SW"
` + port + `
}
`
	}
	cases := map[string]struct{ port, want string }{
		"vlan above 4094": {`
  port {
    vlan = 5000
  }`, `(?s)vlan.*between 1 and 4094`},
		"vlan 0": {`
  port {
    vlan = 0
  }`, `(?s)vlan.*between 1 and 4094`},
		"bad type": {`
  port {
    type = "trunk"
  }`, `(?s)type.*one of`},
		"bad ethertype": {`
  port {
    type      = "qinq"
    ethertype = "0x1234"
  }`, `(?s)ethertype.*one of`},
		"ethertype on access": {`
  port {
    ethertype = "0x8100"
  }`, `ethertype is the outer tag of a qinq port; this port is type "access"`},
		"port name is read-only": {`
  port {
    name = "uplink"
  }`, `(?s)name.*read-only`},
		"port number is read-only": {`
  port {
    port_number = 4
  }`, `(?s)port_number.*read-only`},
		"property that is not an attribute": {`
  properties = "{}"`, `(?s)Unsupported argument.*properties`},
		"template_id is not an attribute": {`
  template_id = "x"`, `(?s)Unsupported argument.*template_id`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6Factories,
				Steps: []resource.TestStep{{
					Config:      cfg(c.port),
					ExpectError: errRe(c.want),
					PlanOnly:    true,
				}},
			})
		})
	}
	if p, n, l := env.fake.counts(); p+n+l != 0 {
		t.Errorf("fake holds %d projects, %d nodes, %d links after validation errors", p, n, l)
	}
}

// TestTypedNodesLink: gns3_link takes a typed resource's node_id and ports
// exactly as it takes gns3_node's: two VPCS nodes joined through a switch,
// and a link from the switch to a cloud and a qemu node.
func linkedTypedConfig(name string) string {
	end := func(res string, port int) string {
		return fmt.Sprintf(`
  node {
    node_id        = %[1]s.node_id
    adapter_number = %[1]s.ports[%[2]d].adapter_number
    port_number    = %[1]s.ports[%[2]d].port_number
  }
`, res, port)
	}
	link := func(label, a string, ap int, b string, bp int) string {
		return fmt.Sprintf("\nresource \"gns3_link\" %q {\n  project_id = gns3_project.test.project_id\n%s%s}\n", label, end(a, ap), end(b, bp))
	}
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_node" "pc1" {
  project_id = gns3_project.test.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC1"
  x          = -200
}

resource "gns3_node" "pc2" {
  project_id = gns3_project.test.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC2"
  x          = 200
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.test.project_id
  name       = "SW1"

  # Ports are addressed by position: 0 to pc1, 1 to pc2, 2 to the cloud, 3 to the VM.
  port {
    vlan = 10
  }

  port {
    vlan = 10
  }

  port {
    type = "dot1q"
  }

  port {
    vlan = 10
  }
}

resource "gns3_cloud" "net" {
  project_id = gns3_project.test.project_id
  name       = "Net"
  y          = 150

  port {
    name        = "uplink"
    port_number = 0
    type        = "tap"
    interface   = "tf-test-tap0"
  }
}

resource "gns3_qemu" "vm" {
  project_id = gns3_project.test.project_id
  name       = "VM1"
  platform   = "x86_64"
  adapters   = 2
  y          = -150
}
`, name) +
		link("pc1_sw", "gns3_node.pc1", 0, "gns3_ethernet_switch.sw", 0) +
		link("pc2_sw", "gns3_node.pc2", 0, "gns3_ethernet_switch.sw", 1) +
		link("sw_cloud", "gns3_ethernet_switch.sw", 2, "gns3_cloud.net", 0) +
		link("sw_vm", "gns3_ethernet_switch.sw", 3, "gns3_qemu.vm", 1)
}

func typedLinkTestCase(env testEnv) resource.TestCase {
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_link"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{{
			Config: env.providerBlock + linkedTypedConfig(acctest.RandomWithPrefix("tf-acc-typed-link")),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("gns3_link.pc1_sw", "link_id"),
				resource.TestCheckResourceAttrSet("gns3_link.pc2_sw", "link_id"),
				resource.TestCheckResourceAttrSet("gns3_link.sw_cloud", "link_id"),
				resource.TestCheckResourceAttrSet("gns3_link.sw_vm", "link_id"),
				// The qemu node's second adapter is adapter 1, port 0.
				resource.TestCheckResourceAttr("gns3_qemu.vm", "ports.1.adapter_number", "1"),
			),
		}},
	}
}

func TestTypedNodesLink(t *testing.T) { resource.UnitTest(t, typedLinkTestCase(unitEnv(t))) }

func TestAccTypedNodesLink(t *testing.T) { resource.Test(t, typedLinkTestCase(accEnv(t))) }

// ---- gns3_cloud

var cloudCase = typedCase{
	resourceType: "gns3_cloud",
	addr:         "gns3_cloud.net",
	create: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_cloud" "net" {
  project_id          = gns3_project.%s.project_id
  name                = "Net"
  remote_console_type = "telnet"
  remote_console_host = "10.0.0.1"
  remote_console_port = 2000

  port {
    name        = "tap0"
    port_number = 0
    type        = "tap"
    interface   = "tf-test-tap0"
  }

  port {
    name        = "tunnel"
    port_number = 1
    type        = "udp"
    interface   = "udp:10000:127.0.0.1:10001"
  }

  port {
    name        = "host"
    port_number = 2
    type        = "ethernet"
    interface   = "tf-test-nic0"
  }
}
`, p)
	},
	update: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_cloud" "net" {
  project_id          = gns3_project.%s.project_id
  name                = "Net-renamed"
  x                   = 40
  remote_console_type = "vnc"
  remote_console_host = "10.0.0.1"
  remote_console_port = 5900

  port {
    name        = "tap1"
    port_number = 0
    type        = "tap"
    interface   = "tf-test-tap1"
  }
}
`, p)
	},
	createChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_cloud.net", "port.#", "3"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "port.1.interface", "udp:10000:127.0.0.1:10001"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "ports.#", "3"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "ports.1.name", "tunnel"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "remote_console_type", "telnet"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "remote_console_port", "2000"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "remote_console_http_path", "/"),
	),
	updateChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_cloud.net", "name", "Net-renamed"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "port.#", "1"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "ports.#", "1"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "remote_console_type", "vnc"),
		resource.TestCheckResourceAttr("gns3_cloud.net", "remote_console_port", "5900"),
	),
	importIgnore: []string{"port."},
}

func TestCloudResource(t *testing.T)    { runTypedUnit(t, cloudCase) }
func TestAccCloudResource(t *testing.T) { runTypedAcc(t, cloudCase) }

// TestCloudValidation: plan-time errors, with nothing created.
func TestCloudValidation(t *testing.T) {
	env := unitEnv(t)
	cfg := func(body string) string {
		return env.providerBlock + `
resource "gns3_project" "test" {
  name = "tf-cloud-validation"
}

resource "gns3_cloud" "net" {
  project_id = gns3_project.test.project_id
  name       = "Net"
` + body + `
}
`
	}
	cases := map[string]struct{ body, want string }{
		"bad port type": {`
  port {
    name        = "a"
    port_number = 0
    type        = "bridge"
    interface   = "x"
  }`, `(?s)type.*one of`},
		"missing interface": {`
  port {
    name        = "a"
    port_number = 0
    type        = "tap"
  }`, `(?s)interface.*required`},
		"duplicate port number": {`
  port {
    name        = "a"
    port_number = 0
    type        = "tap"
    interface   = "x"
  }
  port {
    name        = "b"
    port_number = 0
    type        = "tap"
    interface   = "y"
  }`, `port_number 0 is used by more than one port block`},
		"remote console port": {`
  remote_console_port = 70000`, `(?s)remote_console_port.*between 1 and 65535`},
		"remote console type": {`
  remote_console_type = "ssh"`, `(?s)remote_console_type.*one of`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6Factories,
				Steps:                    []resource.TestStep{{Config: cfg(c.body), ExpectError: errRe(c.want), PlanOnly: true}},
			})
		})
	}
}

// ---- gns3_nat

var natCase = typedCase{
	resourceType: "gns3_nat",
	addr:         "gns3_nat.out",
	create: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_nat" "out" {
  project_id = gns3_project.%s.project_id
  name       = "NAT1"
}
`, p)
	},
	update: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_nat" "out" {
  project_id = gns3_project.%s.project_id
  name       = "NAT1-renamed"
  x          = 80
  y          = -20
}
`, p)
	},
	createChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_nat.out", "name", "NAT1"),
		resource.TestCheckResourceAttr("gns3_nat.out", "ports.#", "1"),
		resource.TestCheckResourceAttr("gns3_nat.out", "compute_id", "local"),
	),
	updateChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_nat.out", "name", "NAT1-renamed"),
		resource.TestCheckResourceAttr("gns3_nat.out", "x", "80"),
		resource.TestCheckResourceAttr("gns3_nat.out", "y", "-20"),
	),
	skip: skipWithoutNAT,
}

func TestNatResource(t *testing.T)    { runTypedUnit(t, natCase) }
func TestAccNatResource(t *testing.T) { runTypedAcc(t, natCase) }

// TestNatResourceUnavailable: on a server without the vmnet8 interface the
// create fails with the server's own message, and nothing is left in state.
func TestNatResourceUnavailable(t *testing.T) {
	env := unitEnv(t)
	env.fake.setNATMissing(true)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config:      env.providerBlock + typedBaseConfig("tf-nat-missing") + natCase.create("a"),
			ExpectError: errRe(`Error creating GNS3 node.*NAT interface vmnet8 is missing`),
		}},
	})
}

// ---- gns3_qemu

var qemuCase = typedCase{
	resourceType: "gns3_qemu",
	addr:         "gns3_qemu.vm",
	create: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_qemu" "vm" {
  project_id    = gns3_project.%s.project_id
  name          = "VM1"
  platform      = "x86_64"
  ram           = 512
  cpus          = 2
  adapters      = 2
  adapter_type  = "virtio-net-pci"
  boot_priority = "cd"
  options       = "-nographic"
}
`, p)
	},
	update: func(p string) string {
		return fmt.Sprintf(`
resource "gns3_qemu" "vm" {
  project_id    = gns3_project.%s.project_id
  name          = "VM1-renamed"
  x             = 30
  platform      = "x86_64"
  console_type  = "vnc"
  ram           = 1024
  cpus          = 4
  adapters      = 3
  adapter_type  = "virtio-net-pci"
  boot_priority = "c"
  on_close      = "shutdown_signal"
  mac_address   = "0c:00:00:00:00:00"
}
`, p)
	},
	createChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_qemu.vm", "platform", "x86_64"),
		resource.TestCheckResourceAttrSet("gns3_qemu.vm", "qemu_path"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ram", "512"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ports.#", "2"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ports.1.adapter_number", "1"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ports.1.port_number", "0"),
		// A server default that was not set is not drift.
		resource.TestCheckResourceAttr("gns3_qemu.vm", "on_close", "power_off"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "hda_disk_image", ""),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "uefi", "false"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "status", "stopped"),
	),
	updateChecks: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr("gns3_qemu.vm", "name", "VM1-renamed"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ram", "1024"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "cpus", "4"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "ports.#", "3"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "console_type", "vnc"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "console", "5900"),
		resource.TestCheckResourceAttr("gns3_qemu.vm", "on_close", "shutdown_signal"),
	),
}

func TestQemuResource(t *testing.T)    { runTypedUnit(t, qemuCase) }
func TestAccQemuResource(t *testing.T) { runTypedAcc(t, qemuCase) }

func qemuPlatformConfig(project, platform string) string {
	return fmt.Sprintf(`
resource "gns3_project" "test" {
  name = %q
}

resource "gns3_qemu" "vm" {
  project_id = gns3_project.test.project_id
  name       = "VM"
  platform   = %q
}
`, project, platform)
}

// qemuPlatformTestCase: the server picks the binary from the platform, so
// changing the platform changes qemu_path in the same apply.
func qemuPlatformTestCase(env testEnv) resource.TestCase {
	name := acctest.RandomWithPrefix("tf-acc-qemu-platform")
	empty := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	var first string
	return resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		CheckDestroy:             resource.ComposeTestCheckFunc(env.checkGone("gns3_qemu"), env.checkGone("gns3_project")),
		Steps: []resource.TestStep{
			{
				Config:           env.providerBlock + qemuPlatformConfig(name, "x86_64"),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith("gns3_qemu.vm", "qemu_path", func(v string) error {
						first = v
						if !strings.Contains(v, "x86_64") {
							return fmt.Errorf("qemu_path %q does not name the x86_64 binary", v)
						}
						return nil
					}),
				),
			},
			{
				Config: env.providerBlock + qemuPlatformConfig(name, "i386"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("gns3_qemu.vm", plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_qemu.vm", "platform", "i386"),
					resource.TestCheckResourceAttrWith("gns3_qemu.vm", "qemu_path", func(v string) error {
						if v == first || !strings.Contains(v, "i386") {
							return fmt.Errorf("qemu_path %q (was %q) does not name the i386 binary", v, first)
						}
						return nil
					}),
				),
			},
		},
	}
}

func TestQemuPlatformChange(t *testing.T)    { resource.UnitTest(t, qemuPlatformTestCase(unitEnv(t))) }
func TestAccQemuPlatformChange(t *testing.T) { resource.Test(t, qemuPlatformTestCase(accEnv(t))) }

// TestQemuPathKeepsConfiguredValue: the server answers with its own directory
// for the binary; the configured value is kept while the file name matches, so
// the plan stays empty.
func TestQemuPathKeepsConfiguredValue(t *testing.T) {
	env := unitEnv(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: env.providerBlock + `
resource "gns3_project" "test" {
  name = "tf-qemu-path"
}

resource "gns3_qemu" "vm" {
  project_id = gns3_project.test.project_id
  name       = "VM"
  qemu_path  = "C:\\Elsewhere\\qemu-system-i386w.exe"
}
`,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("gns3_qemu.vm", "qemu_path", `C:\Elsewhere\qemu-system-i386w.exe`),
				resource.TestCheckResourceAttr("gns3_qemu.vm", "platform", "i386"),
				env.checkNodeProp("gns3_qemu.vm", "qemu_path", "/usr/bin/qemu-system-i386w.exe"),
			),
		}},
	})
}

// TestQemuDisks: disk images and interfaces are sent and read back, an image
// the server does not have is refused, and a disk image is changed in place.
func TestQemuDisks(t *testing.T) {
	env := unitEnv(t)
	env.fake.putImage("qemu", "base.qcow2", []byte("base image bytes"))
	env.fake.putImage("qemu", "other.qcow2", []byte("other image bytes"))
	cfg := func(image, iface string) string {
		return env.providerBlock + fmt.Sprintf(`
resource "gns3_project" "test" {
  name = "tf-qemu-disks"
}

resource "gns3_qemu" "vm" {
  project_id         = gns3_project.test.project_id
  name               = "VM"
  platform           = "x86_64"
  hda_disk_image     = %q
  hda_disk_interface = %q
}
`, image, iface)
	}
	empty := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config:           cfg("base.qcow2", "virtio"),
				ConfigPlanChecks: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gns3_qemu.vm", "hda_disk_image", "base.qcow2"),
					env.checkNodeProp("gns3_qemu.vm", "hda_disk_interface", "virtio"),
				),
			},
			{
				Config:           cfg("other.qcow2", "ide"),
				ConfigPlanChecks: empty,
				Check:            env.checkNodeProp("gns3_qemu.vm", "hda_disk_image", "other.qcow2"),
			},
			{
				Config:      cfg("missing.qcow2", "ide"),
				ExpectError: errRe(`The image missing\.qcow2 is missing`),
			},
		},
	})
}

// TestQemuValidation: plan-time errors, with nothing created.
func TestQemuValidation(t *testing.T) {
	env := unitEnv(t)
	cfg := func(body string) string {
		return env.providerBlock + `
resource "gns3_project" "test" {
  name = "tf-qemu-validation"
}

resource "gns3_qemu" "vm" {
  project_id = gns3_project.test.project_id
  name       = "VM"
` + body + `
}
`
	}
	cases := map[string]struct{ body, want string }{
		"neither platform nor qemu_path": {``, `platform or qemu_path is required`},
		"platform disagrees with path": {`
  platform  = "i386"
  qemu_path = "/usr/bin/qemu-system-x86_64"`, `platform does not match qemu_path.*is the x86_64 binary but platform is "i386"`},
		"unknown platform":   {`  platform = "z80"`, `(?s)platform.*one of`},
		"ram below 1":        {"  platform = \"x86_64\"\n  ram = 0", `(?s)ram.*at least 1`},
		"cpus below 1":       {"  platform = \"x86_64\"\n  cpus = 0", `(?s)cpus.*at least 1`},
		"too many adapters":  {"  platform = \"x86_64\"\n  adapters = 276", `(?s)adapters.*between 0 and 275`},
		"bad boot priority":  {"  platform = \"x86_64\"\n  boot_priority = \"cdn\"", `(?s)boot_priority.*one of`},
		"bad on_close":       {"  platform = \"x86_64\"\n  on_close = \"halt\"", `(?s)on_close.*one of`},
		"bad priority":       {"  platform = \"x86_64\"\n  process_priority = \"urgent\"", `(?s)process_priority.*one of`},
		"throttling too big": {"  platform = \"x86_64\"\n  cpu_throttling = 801", `(?s)cpu_throttling.*between 0 and 800`},
		"bad mac":            {"  platform = \"x86_64\"\n  mac_address = \"zz\"", `MAC address`},
		"startup_config is not an attribute": {`
  platform       = "x86_64"
  startup_config = "x"`, `(?s)Unsupported argument.*startup_config`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6Factories,
				Steps:                    []resource.TestStep{{Config: cfg(c.body), ExpectError: errRe(c.want), PlanOnly: true}},
			})
		})
	}
}

// TestTypedImportNamesTheRightResource: a node of another typed type is
// refused with the resource that manages it.
func TestTypedImportNamesTheRightResource(t *testing.T) {
	env := unitEnv(t)
	cfg := env.providerBlock + `
resource "gns3_project" "test" {
  name = "tf-typed-import"
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.test.project_id
  name       = "SW"
}

resource "gns3_cloud" "net" {
  project_id = gns3_project.test.project_id
  name       = "Net"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				ResourceName:      "gns3_cloud.net",
				ImportState:       true,
				ImportStateIdFunc: attrFromState("gns3_ethernet_switch.sw", "project_id", "node_id"),
				ExpectError:       errRe(`is a ethernet_switch node, and gns3_cloud manages cloud nodes. Import it with gns3_ethernet_switch\.`),
			},
		},
	})
	_ = env
}

// errRe compiles an error pattern in which any space matches the line break
// Terraform may put there when it wraps a diagnostic at 78 columns.
func errRe(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)` + strings.ReplaceAll(pattern, " ", `\s+`))
}
