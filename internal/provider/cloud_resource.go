package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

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
	v3:           true,
	toV3:         cloudPropsToV3,
	description: "A cloud node, the built-in GNS3 node that connects a lab to the GNS3 server's own network: a host network " +
		"interface, a tap device or a UDP tunnel. Use it to bridge a lab to a physical or virtual host network.\n\n" +
		"`gns3_node` is the catch-all for everything else: any node type, and any setting this resource does not model. " +
		"A property that is not an attribute here cannot be reached from this resource; use `gns3_node` with `node_type = \"cloud\"` for it.\n\n" +
		"Each `port` block is one port of the node and maps it to something on the server's host. The server does not " +
		"check that the host interface exists when it creates the node (it accepts any name), so the mapping is only as good as " +
		"the name you give. Without `port` blocks the server maps every interface it finds on its host, which differs from host to " +
		"host, so the provider leaves that default alone (it is not drift) and `ports` shows what the server made. " +
		"With `port` blocks, those blocks are the node's whole port list and are applied in place. " +
		"Removing every `port` block stops managing the ports and leaves them as they are.\n\n" +
		"**GNS3 3.x.** A 3.x server numbers a cloud's ports by their position, where 2.2 kept the number it was given, so on 3.x each `port_number` " +
		"must equal the block's position (0, 1, 2, ...) and the apply fails, before anything is sent, when it does not. " +
		"A `udp` port is still written `interface = \"udp:<lport>:<rhost>:<rport>\"` (plain numbers, no leading zeros); " +
		"the provider turns it into the `lport`, `rhost` and `rport` the 3.x server wants and back. " +
		"(`docs/api-drift-v3.md`, \"Typed nodes\".)",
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
				// A 3.x server describes a udp port with these three and no interface.
				LPort *int64 `json:"lport"`
				RHost string `json:"rhost"`
				RPort *int64 `json:"rport"`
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
			iface := e.Interface
			if e.Type == "udp" && iface == "" && e.LPort != nil && e.RPort != nil {
				iface = fmt.Sprintf("udp:%d:%s:%d", *e.LPort, e.RHost, *e.RPort)
			}
			out = append(out, cloudPortModel{
				Name: types.StringValue(e.Name), PortNumber: types.Int64Value(e.PortNumber),
				Type: types.StringValue(e.Type), Interface: types.StringValue(iface),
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

// cloudPropsToV3 rewrites a cloud's ports_mapping for a 3.x server, which differs
// from 2.2.61 in two ways (docs/api-drift-v3.md, "Typed nodes"):
//   - it numbers the ports by position, whatever port_number was sent, where 2.2
//     kept the numbers; a configuration whose port_number is not its position
//     would come back different from the plan, so it is refused here;
//   - a udp port is {lport, rhost, rport} with no interface, where 2.2 stored
//     the interface string "udp:<lport>:<rhost>:<rport>" as given.
func cloudPropsToV3(props map[string]json.RawMessage, diags *diag.Diagnostics) {
	raw, ok := props["ports_mapping"]
	if !ok {
		return
	}
	var ports []map[string]any
	if err := json.Unmarshal(raw, &ports); err != nil {
		diags.AddError("Error preparing GNS3 cloud ports", err.Error())
		return
	}
	for i, p := range ports {
		at := path.Root("port").AtListIndex(i)
		if n, _ := p["port_number"].(float64); int(n) != i {
			diags.AddAttributeError(at.AtName("port_number"), "port_number must be the position on GNS3 3.x",
				fmt.Sprintf("A GNS3 3.x server numbers a cloud's ports by their position, so the port in position %d must have port_number = %d, not %d. "+
					"GNS3 2.2 kept the number a port was given.", i, i, int(n)))
			continue
		}
		if p["type"] != "udp" {
			continue
		}
		iface, _ := p["interface"].(string)
		parts := strings.Split(iface, ":")
		if len(parts) < 4 || parts[0] != "udp" {
			diags.AddAttributeError(at.AtName("interface"), "A udp port needs interface = \"udp:<lport>:<rhost>:<rport>\"",
				fmt.Sprintf("interface is %q. A GNS3 3.x server stores a udp port as a local port, a remote host and a remote port, so the provider reads them from this form.", iface))
			continue
		}
		lport, lerr := strconv.Atoi(parts[1])
		rport, rerr := strconv.Atoi(parts[len(parts)-1])
		rhost := strings.Join(parts[2:len(parts)-1], ":")
		if lerr != nil || rerr != nil || rhost == "" || fmt.Sprintf("udp:%d:%s:%d", lport, rhost, rport) != iface {
			diags.AddAttributeError(at.AtName("interface"), "A udp port needs interface = \"udp:<lport>:<rhost>:<rport>\"",
				fmt.Sprintf("interface is %q: <lport> and <rport> must be plain numbers and <rhost> a host name or address, for example udp:10000:127.0.0.1:10001.", iface))
			continue
		}
		delete(p, "interface")
		p["lport"], p["rhost"], p["rport"] = lport, rhost, rport
	}
	if !diags.HasError() {
		props["ports_mapping"] = rawJSON(ports)
	}
}
