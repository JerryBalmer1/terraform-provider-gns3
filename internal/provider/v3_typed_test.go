package provider

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// The typed node resources that are ported to GNS3 3.x (gns3_ethernet_switch
// and gns3_cloud) run their ordinary test cases against fakeV3, which words
// node answers the way the 3.0.6 fixtures do. The same cases run against the
// real 3.0.6 server in TestAccV3 (Invoke-Build TestAccV3).

func runTypedV3Unit(t *testing.T, c typedCase) {
	f := newFakeV3(t)
	env := f.env(t)
	resource.UnitTest(t, typedNodeTestCase(env, c))
	if p, n, l := f.counts(); p+n+l != 0 {
		t.Errorf("fake still holds %d projects, %d nodes, %d links after destroy", p, n, l)
	}
}

func TestV3EthernetSwitchResource(t *testing.T) { runTypedV3Unit(t, switchCase) }
func TestV3CloudResource(t *testing.T)          { runTypedV3Unit(t, cloudCase) }

func TestV3EthernetSwitchPorts(t *testing.T) {
	resource.UnitTest(t, switchPortsTestCase(newFakeV3(t).env(t)))
}

// qinq with no ethertype, and a qinq port that sets 0x8100 itself, both stay as
// configured when the server shows 0x8100 on every port: no diff after apply.
func TestV3SwitchEthertypeDefaultIsNotDrift(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: env.providerBlock + switchPortsConfig("tf-unit-v3-ethertype",
				"\n  port {\n    type = \"qinq\"\n    vlan = 4\n  }\n",
				"\n  port {\n    type      = \"qinq\"\n    vlan      = 5\n    ethertype = \"0x8100\"\n  }\n",
				"\n  port {\n    type = \"dot1q\"\n  }\n"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr("gns3_ethernet_switch.sw", "port.0.ethertype"),
				resource.TestCheckResourceAttr("gns3_ethernet_switch.sw", "port.1.ethertype", "0x8100"),
				resource.TestCheckNoResourceAttr("gns3_ethernet_switch.sw", "port.2.ethertype"),
			),
		}},
	})
}

// A cloud's port_number is its position on 3.x, and a udp port is written
// udp:<lport>:<rhost>:<rport>.
func TestV3CloudPortRules(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	cloud := func(ports string) string {
		return env.providerBlock + `
resource "gns3_project" "p" {
  name = "tf-unit-v3-cloud"
}

resource "gns3_cloud" "c" {
  project_id = gns3_project.p.project_id
  name       = "C"
` + ports + `
}
`
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{
			{
				Config: cloud(`
  port {
    name        = "a"
    port_number = 3
    type        = "tap"
    interface   = "tap0"
  }`),
				ExpectError: wrapped("the port in position 0 must have port_number = 0, not 3"),
			},
			{
				Config: cloud(`
  port {
    name        = "a"
    port_number = 0
    type        = "udp"
    interface   = "tunnel"
  }`),
				ExpectError: wrapped(`A udp port needs interface = "udp:<lport>:<rhost>:<rport>"`),
			},
			{
				Config: cloud(`
  port {
    name        = "a"
    port_number = 0
    type        = "udp"
    interface   = "udp:010000:127.0.0.1:10001"
  }`),
				ExpectError: wrapped("<lport> and <rport> must be plain numbers"),
			},
		},
	})
}

// gns3_nat and gns3_qemu are not ported: the 3.0.6 test server cannot create
// either (nodes/create_nat_409, nodes/create_qemu_409), so their 3.x behaviour
// was not seen. They fail with the not-ported error, and nothing is created.
func TestV3NatAndQemuAreRefused(t *testing.T) {
	f := newFakeV3(t)
	env := f.env(t)
	base := env.providerBlock + `
resource "gns3_project" "p" {
  name = "tf-unit-v3-refused"
}
`
	notPorted := regexp.MustCompile(`(?is)gns3_(nat|qemu)\s+is\s+not\s+supported\s+on\s+GNS3\s+3\.x`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		Steps: []resource.TestStep{
			{Config: base + "resource \"gns3_nat\" \"n\" {\n  project_id = gns3_project.p.project_id\n  name = \"N\"\n}\n", ExpectError: notPorted},
			{Config: base + "resource \"gns3_qemu\" \"q\" {\n  project_id = gns3_project.p.project_id\n  name = \"Q\"\n  platform = \"x86_64\"\n  ram = 256\n}\n", ExpectError: notPorted},
		},
	})
	if _, n, _ := f.counts(); n != 0 {
		t.Errorf("%d nodes were created", n)
	}
}

// fill alone: every shape of ethertype a 3.x server shows for the same ports.
func TestSwitchFillEthertype(t *testing.T) {
	str := types.StringValue
	null := types.StringNull()
	cases := []struct {
		name    string
		prior   []switchPortModel // what the plan or state holds
		mapping string            // properties.ports_mapping as the server shows it
		want    []types.String    // ethertype per port
	}{
		{"as sent: only a qinq port has one",
			[]switchPortModel{{}, {}, {Ethertype: str("0x9200")}},
			`[{"name":"Ethernet0","port_number":0,"type":"access","vlan":1},{"name":"Ethernet1","port_number":1,"type":"dot1q","vlan":1},{"name":"Ethernet2","port_number":2,"type":"qinq","vlan":1,"ethertype":"0x9200"}]`,
			[]types.String{null, null, str("0x9200")}},
		{"filled: 0x8100 everywhere, access and dot1q included",
			[]switchPortModel{{}, {}, {}, {Ethertype: str("0x8100")}},
			`[{"name":"Ethernet0","port_number":0,"type":"access","vlan":1,"ethertype":"0x8100"},{"name":"Ethernet1","port_number":1,"type":"dot1q","vlan":1,"ethertype":"0x8100"},{"name":"Ethernet2","port_number":2,"type":"qinq","vlan":1,"ethertype":"0x8100"},{"name":"Ethernet3","port_number":3,"type":"qinq","vlan":1,"ethertype":"0x8100"}]`,
			[]types.String{null, null, null, str("0x8100")}},
		{"a different ethertype on an unconfigured qinq port is drift and is shown",
			[]switchPortModel{{}},
			`[{"name":"Ethernet0","port_number":0,"type":"qinq","vlan":1,"ethertype":"0x9100"}]`,
			[]types.String{str("0x9100")}},
		{"more ports on the server than in the model",
			[]switchPortModel{{}},
			`[{"name":"Ethernet0","port_number":0,"type":"qinq","vlan":1,"ethertype":"0x8100"},{"name":"Ethernet1","port_number":1,"type":"qinq","vlan":1,"ethertype":"0x8100"}]`,
			[]types.String{null, null}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := ethernetSwitchModel{Port: c.prior}
			n := &gns3.Node{Properties: map[string]json.RawMessage{"ports_mapping": json.RawMessage(c.mapping)}}
			var diags diag.Diagnostics
			ethernetSwitchKind.fill(&m, n, &diags)
			if diags.HasError() {
				t.Fatal(diags)
			}
			if len(m.Port) != len(c.want) {
				t.Fatalf("%d ports, want %d", len(m.Port), len(c.want))
			}
			for i, w := range c.want {
				if !m.Port[i].Ethertype.Equal(w) {
					t.Errorf("port %d ethertype %v, want %v", i, m.Port[i].Ethertype, w)
				}
			}
		})
	}
}
