package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// switchPortTypes and switchEthertypes are the enums the 2.2.61 compute
// reports for ports_mapping (docs/api-drift.md, "Typed node resources").
var (
	switchPortTypes  = []string{"access", "dot1q", "qinq"}
	switchEthertypes = []string{"0x8100", "0x88A8", "0x9100", "0x9200"}
)

// switchDefaultEthertype is the outer tag a switch port gets when none is set.
const switchDefaultEthertype = "0x8100"

type ethernetSwitchModel struct {
	nodeCommon
	Port []switchPortModel `tfsdk:"port"`
}

type switchPortModel struct {
	Name       types.String `tfsdk:"name"`
	PortNumber types.Int64  `tfsdk:"port_number"`
	Type       types.String `tfsdk:"type"`
	VLAN       types.Int64  `tfsdk:"vlan"`
	Ethertype  types.String `tfsdk:"ethertype"`
}

// NewEthernetSwitchResource is the gns3_ethernet_switch resource.
func NewEthernetSwitchResource() resource.Resource {
	return &typedNodeResource[ethernetSwitchModel]{kind: &ethernetSwitchKind}
}

var ethernetSwitchKind = typedNodeKind[ethernetSwitchModel]{
	resourceName: "ethernet_switch",
	v3:           true,
	description: "An Ethernet switch node, the built-in GNS3 switch that joins VPCS, Dynamips, QEMU and cloud nodes " +
		"on VLAN-aware ports. Use it to give each port a VLAN and a mode (access, dot1q, qinq) with attributes the " +
		"provider checks at plan time.\n\n" +
		"`gns3_node` is the catch-all for everything else: any node type, and any setting this resource does not model. " +
		"A property that is not an attribute here cannot be reached from this resource; use `gns3_node` with `node_type = \"ethernet_switch\"` for it.\n\n" +
		"Without `port` blocks the server creates eight access ports, `Ethernet0` to `Ethernet7`, all in VLAN 1, and the provider " +
		"leaves them alone (they are not drift). With `port` blocks, those blocks are the switch's whole port list: " +
		"a port you leave out does not exist. Ports are addressed by position: the Nth `port` block (counting from 0) is port number N, named `EthernetN`. " +
		"A port's name and number cannot be set, because GNS3 2.2 resets them to those values every time the ports change " +
		"(see `docs/api-drift.md`, \"Typed node resources\"); they are read-only attributes of the block. " +
		"Adding, removing and changing `port` blocks is applied in place, and `ports` is re-read afterwards. " +
		"Removing every `port` block stops managing the ports and leaves them as they are.\n\n" +
		"**GNS3 3.x.** Works as described. A 3.x server answers `ethertype` `0x8100` on every port after a create, a reopen of the project and some updates, " +
		"access and dot1q ports included, and the server rejects an `ethertype` on a port that is not `qinq`. The provider reads `ethertype` back " +
		"only for `qinq` ports, and as unset where it is `0x8100` and the configuration did not set it, so that default is not drift. " +
		"(`docs/api-drift-v3.md`, \"Typed nodes\".)",
	attributes: map[string]schema.Attribute{},
	blocks: map[string]schema.Block{
		"port": schema.ListNestedBlock{
			MarkdownDescription: "A switch port. When any `port` block is set, the blocks replace the switch's default ports. " +
				"The block's position is the port number. `gns3_link` reaches a port by `adapter_number = 0` and its `port_number`, for example `gns3_ethernet_switch.sw.ports[0]`.",
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Port name, `Ethernet<N>` for the port in position N (counting from 0). Read-only: GNS3 resets it on every change of the ports.",
					},
					"port_number": schema.Int64Attribute{
						Computed:            true,
						MarkdownDescription: "Port number on the switch (adapter 0): the position of the block, counting from 0. Read-only.",
					},
					"type": schema.StringAttribute{
						Optional: true, Computed: true, Default: stringdefault.StaticString("access"),
						MarkdownDescription: "Port mode: one of `" + joinTicks(switchPortTypes) + "`. Default `access`.",
						Validators:          []validator.String{stringvalidator.OneOf(switchPortTypes...)},
					},
					"vlan": schema.Int64Attribute{
						Optional: true, Computed: true, Default: int64default.StaticInt64(1),
						MarkdownDescription: "VLAN ID, 1 to 4094. For an `access` port the VLAN of the port, for `dot1q` the native VLAN, for `qinq` the outer VLAN. Default `1`. " +
							"The server itself accepts any number from 1 up; the upper bound is the 802.1Q limit.",
						Validators: []validator.Int64{int64validator.Between(1, 4094)},
					},
					"ethertype": schema.StringAttribute{
						Optional: true,
						MarkdownDescription: "Outer tag ethertype of a `qinq` port: one of `" + joinTicks(switchEthertypes) + "`. " +
							"Only valid on `qinq` ports; the server uses its own default when unset.",
						Validators: []validator.String{stringvalidator.OneOf(switchEthertypes...)},
					},
				},
			},
		},
	},
	common: func(m *ethernetSwitchModel) *nodeCommon { return &m.nodeCommon },
	validate: func(cfg *ethernetSwitchModel, diags *diag.Diagnostics) {
		for i, p := range cfg.Port {
			at := path.Root("port").AtListIndex(i)
			typ := p.Type.ValueString()
			if p.Type.IsNull() {
				typ = "access" // the default
			}
			if !p.Ethertype.IsNull() && !p.Ethertype.IsUnknown() && !p.Type.IsUnknown() && typ != "qinq" {
				diags.AddAttributeError(at.AtName("ethertype"), "ethertype needs a qinq port",
					fmt.Sprintf("ethertype is the outer tag of a qinq port; this port is type %q.", typ))
			}
		}
	},
	createProps: func(plan *ethernetSwitchModel, _ *diag.Diagnostics) map[string]json.RawMessage {
		if len(plan.Port) == 0 {
			return nil
		}
		return map[string]json.RawMessage{"ports_mapping": rawJSON(switchPortsToAPI(plan.Port))}
	},
	updateProps: func(plan, state *ethernetSwitchModel, _ *diag.Diagnostics) map[string]json.RawMessage {
		// No port blocks in the plan: nothing to send; the server keeps its ports.
		if len(plan.Port) == 0 || reflect.DeepEqual(plan.Port, state.Port) {
			return nil
		}
		return map[string]json.RawMessage{"ports_mapping": rawJSON(switchPortsToAPI(plan.Port))}
	},
	fill: func(m *ethernetSwitchModel, n *gns3.Node, diags *diag.Diagnostics) {
		// Ports are read back only where the model manages them (not after an
		// import, and not when no port block is configured).
		if len(m.Port) == 0 {
			return
		}
		var ports []struct {
			Name       string  `json:"name"`
			PortNumber int64   `json:"port_number"`
			Type       string  `json:"type"`
			VLAN       int64   `json:"vlan"`
			Ethertype  *string `json:"ethertype"`
		}
		raw, ok := n.Properties["ports_mapping"]
		if !ok {
			return
		}
		if err := json.Unmarshal(raw, &ports); err != nil {
			diags.AddError("Error reading GNS3 switch ports", "properties.ports_mapping: "+err.Error())
			return
		}
		out := make([]switchPortModel, 0, len(ports))
		for i, p := range ports {
			eth := types.StringNull()
			if p.Ethertype != nil && *p.Ethertype != "" {
				eth = types.StringValue(*p.Ethertype)
			}
			// A 3.x server fills ethertype 0x8100 on every port, access and dot1q
			// included, after a create, a reopen of the project and some updates
			// (docs/api-drift-v3.md, "Typed nodes"); 2.2 leaves it unset. The
			// attribute only means something on a qinq port, and there 0x8100 is the
			// server's default: it is kept only when the configuration or state had
			// it set (m.Port holds the plan or the state being refreshed).
			if p.Type != "qinq" {
				eth = types.StringNull()
			} else if eth.ValueString() == switchDefaultEthertype && (i >= len(m.Port) || m.Port[i].Ethertype.IsNull()) {
				eth = types.StringNull()
			}
			out = append(out, switchPortModel{
				Name: types.StringValue(p.Name), PortNumber: types.Int64Value(p.PortNumber),
				Type: types.StringValue(p.Type), VLAN: types.Int64Value(p.VLAN), Ethertype: eth,
			})
		}
		m.Port = out
	},
	planDefaults: func(plan *ethernetSwitchModel) bool {
		for i := range plan.Port {
			plan.Port[i].Name = types.StringValue(fmt.Sprintf("Ethernet%d", i))
			plan.Port[i].PortNumber = types.Int64Value(int64(i))
		}
		return len(plan.Port) > 0
	},
	modifyPlan: func(_ context.Context, _ resource.ModifyPlanRequest, _ *resource.ModifyPlanResponse, plan, state *ethernetSwitchModel) (bool, bool) {
		return len(plan.Port) > 0 && !reflect.DeepEqual(plan.Port, state.Port), false
	},
}

func switchPortsToAPI(ports []switchPortModel) []map[string]any {
	out := make([]map[string]any, 0, len(ports))
	for i, p := range ports {
		// The server resets name and port_number to these on every change, so they are
		// what is sent at create too.
		e := map[string]any{
			"name": fmt.Sprintf("Ethernet%d", i), "port_number": i,
			"type": p.Type.ValueString(), "vlan": p.VLAN.ValueInt64(),
		}
		if v := knownString(p.Ethertype); v != nil {
			e["ethertype"] = *v
		}
		out = append(out, e)
	}
	return out
}
