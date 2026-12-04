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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// cloudPortTypes and cloudRemoteConsoleTypes are the enums the 2.2.61 compute
// reports (docs/api-drift.md, "Typed node resources").
var (
	cloudPortTypes          = []string{"ethernet", "tap", "udp"}
	cloudRemoteConsoleTypes = []string{"telnet", "vnc", "spice", "http", "https", "none"}
)

type cloudModel struct {
	nodeCommon
	RemoteConsoleType     types.String     `tfsdk:"remote_console_type"`
	RemoteConsoleHost     types.String     `tfsdk:"remote_console_host"`
	RemoteConsolePort     types.Int64      `tfsdk:"remote_console_port"`
	RemoteConsoleHTTPPath types.String     `tfsdk:"remote_console_http_path"`
	Port                  []cloudPortModel `tfsdk:"port"`
}

type cloudPortModel struct {
	Name       types.String `tfsdk:"name"`
	PortNumber types.Int64  `tfsdk:"port_number"`
	Type       types.String `tfsdk:"type"`
	Interface  types.String `tfsdk:"interface"`
}

// NewCloudResource is the gns3_cloud resource.
func NewCloudResource() resource.Resource {
	return &typedNodeResource[cloudModel]{kind: &cloudKind}
}

var cloudKind = typedNodeKind[cloudModel]{
	resourceName: "cloud",
	description: "A cloud node, the built-in GNS3 node that connects a lab to the GNS3 server's own network: a host network " +
		"interface, a tap device or a UDP tunnel. Use it to bridge a lab to a physical or virtual host network.\n\n" +
		"`gns3_node` is the catch-all for everything else: any node type, and any setting this resource does not model. " +
		"A property that is not an attribute here cannot be reached from this resource; use `gns3_node` with `node_type = \"cloud\"` for it.\n\n" +
		"Each `port` block is one port of the node and maps it to something on the server's host. The server does not " +
		"check that the host interface exists when it creates the node (it accepts any name), so the mapping is only as good as " +
		"the name you give. Without `port` blocks the server maps every interface it finds on its host, which differs from host to " +
		"host, so the provider leaves that default alone (it is not drift) and `ports` shows what the server made. " +
		"With `port` blocks, those blocks are the node's whole port list and are applied in place. " +
		"Removing every `port` block stops managing the ports and leaves them as they are.",
	attributes: map[string]schema.Attribute{
		"remote_console_type": schema.StringAttribute{
			Optional: true, Computed: true,
			MarkdownDescription: "How the GNS3 GUI reaches a remote console behind the cloud: one of `" + joinTicks(cloudRemoteConsoleTypes) + "`. The server default (`none`) when unset.",
			Validators:          []validator.String{stringvalidator.OneOf(cloudRemoteConsoleTypes...)},
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"remote_console_host": schema.StringAttribute{
			Optional: true, Computed: true,
			MarkdownDescription: "Host of that remote console. Empty when unset.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"remote_console_port": schema.Int64Attribute{
			Optional: true, Computed: true,
			MarkdownDescription: "Port of that remote console, 1 to 65535. The server default (`23`) when unset.",
			Validators:          []validator.Int64{int64validator.Between(1, 65535)},
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"remote_console_http_path": schema.StringAttribute{
			Optional: true, Computed: true,
			MarkdownDescription: "HTTP path of that remote console for `http` and `https`. The server default (`/`) when unset.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	},
	blocks: map[string]schema.Block{
		"port": schema.ListNestedBlock{
			MarkdownDescription: "A port of the cloud node and what it connects to. When any `port` block is set, the blocks replace the node's default ports. " +
				"`gns3_link` reaches a port by `adapter_number = 0` and its `port_number`.",
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{Required: true, MarkdownDescription: "Port name."},
					"port_number": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Port number on the node (adapter 0). Unique among the `port` blocks.",
						Validators:          []validator.Int64{int64validator.AtLeast(0)},
					},
					"type": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "What the port connects to: one of `" + joinTicks(cloudPortTypes) + "`.",
						Validators:          []validator.String{stringvalidator.OneOf(cloudPortTypes...)},
					},
					"interface": schema.StringAttribute{
						Required: true,
						MarkdownDescription: "For `ethernet`, the name of a network interface on the GNS3 server's host (as listed in its `properties.interfaces`); " +
							"for `tap`, the name of a tap device; for `udp`, the tunnel description the server stores as given, " +
							"for example `udp:10000:127.0.0.1:10001`. The server does not check any of them at create.",
						Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
					},
				},
			},
		},
	},
	common: func(m *cloudModel) *nodeCommon { return &m.nodeCommon },
	validate: func(cfg *cloudModel, diags *diag.Diagnostics) {
		seen := map[int64]bool{}
		for i, p := range cfg.Port {
			if p.PortNumber.IsNull() || p.PortNumber.IsUnknown() {
				continue
			}
			if seen[p.PortNumber.ValueInt64()] {
				diags.AddAttributeError(path.Root("port").AtListIndex(i).AtName("port_number"), "Duplicate port number",
					fmt.Sprintf("port_number %d is used by more than one port block.", p.PortNumber.ValueInt64()))
			}
			seen[p.PortNumber.ValueInt64()] = true
		}
	},
	createProps: func(plan *cloudModel, _ *diag.Diagnostics) map[string]json.RawMessage {
		props := cloudRemoteProps(plan, nil)
		if len(plan.Port) > 0 {
			props["ports_mapping"] = rawJSON(cloudPortsToAPI(plan.Port))
		}
		return props
	},
	updateProps: func(plan, state *cloudModel, _ *diag.Diagnostics) map[string]json.RawMessage {
		props := cloudRemoteProps(plan, state)
		if len(plan.Port) > 0 && !reflect.DeepEqual(plan.Port, state.Port) {
			props["ports_mapping"] = rawJSON(cloudPortsToAPI(plan.Port))
		}
		return props
	},
	fill: func(m *cloudModel, n *gns3.Node, diags *diag.Diagnostics) {
		var p struct {
			RemoteConsoleType     *string `json:"remote_console_type"`
			RemoteConsoleHost     *string `json:"remote_console_host"`
			RemoteConsolePort     *int64  `json:"remote_console_port"`
			RemoteConsoleHTTPPath *string `json:"remote_console_http_path"`
			Ports                 []struct {
				Name       string `json:"name"`
				PortNumber int64  `json:"port_number"`
				Type       string `json:"type"`
				Interface  string `json:"interface"`
			} `json:"ports_mapping"`
		}
		buf, _ := json.Marshal(n.Properties)
		if err := json.Unmarshal(buf, &p); err != nil {
			diags.AddError("Error reading GNS3 cloud properties", err.Error())
			return
		}
		m.RemoteConsoleType = stringOrNull(p.RemoteConsoleType)
		m.RemoteConsoleHost = stringOrNull(p.RemoteConsoleHost)
		m.RemoteConsoleHTTPPath = stringOrNull(p.RemoteConsoleHTTPPath)
		m.RemoteConsolePort = types.Int64Null()
		if p.RemoteConsolePort != nil {
			m.RemoteConsolePort = types.Int64Value(*p.RemoteConsolePort)
		}
		// Ports are read back only where the model manages them (not after an
		// import, and not when no port block is configured).
		if len(m.Port) == 0 {
			return
		}
		out := make([]cloudPortModel, 0, len(p.Ports))
		for _, e := range p.Ports {
			out = append(out, cloudPortModel{
				Name: types.StringValue(e.Name), PortNumber: types.Int64Value(e.PortNumber),
				Type: types.StringValue(e.Type), Interface: types.StringValue(e.Interface),
			})
		}
		m.Port = out
	},
	modifyPlan: func(_ context.Context, _ resource.ModifyPlanRequest, _ *resource.ModifyPlanResponse, plan, state *cloudModel) (bool, bool) {
		return len(plan.Port) > 0 && !reflect.DeepEqual(plan.Port, state.Port), false
	},
}

// cloudRemoteProps returns the remote_console_* properties that are known in
// plan and, when state is not nil, differ from it.
func cloudRemoteProps(plan, state *cloudModel) map[string]json.RawMessage {
	props := map[string]json.RawMessage{}
	strs := []struct {
		key   string
		plan  types.String
		state types.String
	}{
		{"remote_console_type", plan.RemoteConsoleType, stateString(state, func(s *cloudModel) types.String { return s.RemoteConsoleType })},
		{"remote_console_host", plan.RemoteConsoleHost, stateString(state, func(s *cloudModel) types.String { return s.RemoteConsoleHost })},
		{"remote_console_http_path", plan.RemoteConsoleHTTPPath, stateString(state, func(s *cloudModel) types.String { return s.RemoteConsoleHTTPPath })},
	}
	for _, s := range strs {
		if v := knownString(s.plan); v != nil && (state == nil || !s.plan.Equal(s.state)) {
			props[s.key] = rawJSON(*v)
		}
	}
	if v := knownInt64(plan.RemoteConsolePort); v != nil && (state == nil || !plan.RemoteConsolePort.Equal(state.RemoteConsolePort)) {
		props["remote_console_port"] = rawJSON(*v)
	}
	return props
}

func stateString(state *cloudModel, get func(*cloudModel) types.String) types.String {
	if state == nil {
		return types.StringNull()
	}
	return get(state)
}

func cloudPortsToAPI(ports []cloudPortModel) []map[string]any {
	out := make([]map[string]any, 0, len(ports))
	for _, p := range ports {
		out = append(out, map[string]any{
			"name": p.Name.ValueString(), "port_number": p.PortNumber.ValueInt64(),
			"type": p.Type.ValueString(), "interface": p.Interface.ValueString(),
		})
	}
	return out
}
