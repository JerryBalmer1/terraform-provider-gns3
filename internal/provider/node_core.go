package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// This file is the node logic shared by gns3_node and the typed node
// resources (gns3_ethernet_switch, gns3_nat, gns3_cloud, gns3_qemu): the
// attributes every node has, identity, and create, read, update, delete and
// import around them. A resource supplies only what differs: how the node is
// created, which properties it sends, and what it reads back beyond the
// common fields.

// nodeCommon holds the attributes every node resource has, under the same
// names and with the same meaning in all of them. A resource model embeds it.
type nodeCommon struct {
	ProjectID     types.String `tfsdk:"project_id"`
	ComputeID     types.String `tfsdk:"compute_id"`
	Name          types.String `tfsdk:"name"`
	X             types.Int64  `tfsdk:"x"`
	Y             types.Int64  `tfsdk:"y"`
	Z             types.Int64  `tfsdk:"z"`
	Symbol        types.String `tfsdk:"symbol"`
	ConsoleType   types.String `tfsdk:"console_type"`
	StartOnCreate types.Bool   `tfsdk:"start_on_create"`
	NodeID        types.String `tfsdk:"node_id"`
	Console       types.Int64  `tfsdk:"console"`
	Status        types.String `tfsdk:"status"`
	Ports         types.List   `tfsdk:"ports"`
}

// nodeIdentityModel is the identity of every node resource.
type nodeIdentityModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	NodeID    types.String `tfsdk:"node_id"`
}

var portAttrTypes = map[string]attr.Type{
	"adapter_number": types.Int64Type,
	"port_number":    types.Int64Type,
	"name":           types.StringType,
	"link_type":      types.StringType,
}

// commonNodeAttributes is the schema of nodeCommon. A resource adds its own
// attributes to a copy.
func commonNodeAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"project_id": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "Project UUID. Changing it replaces the node.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"compute_id": schema.StringAttribute{
			Optional: true,
			Computed: true,
			MarkdownDescription: "Compute to run the node on. When unset, `local` is sent; a template with " +
				"its own compute keeps it. Changing it replaces the node.",
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
				stringplanmodifier.RequiresReplaceIfConfigured(),
			},
		},
		"name": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "Node name, unique within the project.",
		},
		"x": schema.Int64Attribute{
			Optional: true, Computed: true, Default: int64default.StaticInt64(0),
			MarkdownDescription: "X position on the drawing area. Default `0`.",
		},
		"y": schema.Int64Attribute{
			Optional: true, Computed: true, Default: int64default.StaticInt64(0),
			MarkdownDescription: "Y position on the drawing area. Default `0`.",
		},
		"z": schema.Int64Attribute{
			Optional: true, Computed: true, Default: int64default.StaticInt64(1),
			MarkdownDescription: "Z order on the drawing area. Default `1`.",
		},
		"symbol": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			MarkdownDescription: "Symbol path, for example `:/symbols/computer.svg`. The template or node type default when unset.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"console_type": schema.StringAttribute{
			Optional:            true,
			Computed:            true,
			MarkdownDescription: "Console type: one of `" + joinTicks(consoleTypes) + "`. The template or node type default when unset.",
			Validators:          []validator.String{stringvalidator.OneOf(consoleTypes...)},
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"start_on_create": schema.BoolAttribute{
			Optional: true, Computed: true, Default: booldefault.StaticBool(false),
			MarkdownDescription: "Start the node right after it is created. Only acts at create; later changes are recorded but do not start or stop the node. Default `false`.",
		},
		"node_id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Node UUID assigned by the server.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"console": schema.Int64Attribute{
			Computed:            true,
			MarkdownDescription: "Console TCP port, null when the node has no console.",
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "`stopped`, `started` or `suspended`, as last read from the server.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"ports": schema.ListNestedAttribute{
			Computed:            true,
			MarkdownDescription: "The node's ports as reported by the server.",
			PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"adapter_number": schema.Int64Attribute{Computed: true, MarkdownDescription: "Adapter number."},
					"port_number":    schema.Int64Attribute{Computed: true, MarkdownDescription: "Port number on the adapter."},
					"name":           schema.StringAttribute{Computed: true, MarkdownDescription: "Port name, for example `Ethernet0`."},
					"link_type":      schema.StringAttribute{Computed: true, MarkdownDescription: "`ethernet` or `serial`."},
				},
			},
		},
	}
}

func nodeIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"project_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "UUID of the project that holds the node.",
			},
			"node_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Node UUID.",
			},
		},
	}
}

// setNodeIdentity writes the identity of the node projectID/nodeID. id is nil
// when Terraform does not send identity.
func setNodeIdentity(ctx context.Context, id *tfsdk.ResourceIdentity, projectID, nodeID types.String, diags *diag.Diagnostics) {
	if id == nil {
		return
	}
	diags.Append(id.Set(ctx, nodeIdentityModel{ProjectID: projectID, NodeID: nodeID})...)
}

// fromAPI copies the server's values for the common attributes into c.
func (c *nodeCommon) fromAPI(n *gns3.Node, diags *diag.Diagnostics) {
	c.ProjectID = types.StringValue(n.ProjectID)
	c.NodeID = types.StringValue(n.NodeID)
	c.ComputeID = types.StringValue(n.ComputeID)
	c.Name = types.StringValue(n.Name)
	c.X = types.Int64Value(n.X)
	c.Y = types.Int64Value(n.Y)
	c.Z = types.Int64Value(n.Z)
	c.Symbol = stringOrNull(n.Symbol)
	c.ConsoleType = stringOrNull(n.ConsoleType)
	c.Status = types.StringValue(n.Status)
	if n.Console == nil {
		c.Console = types.Int64Null()
	} else {
		c.Console = types.Int64Value(*n.Console)
	}
	ports := make([]attr.Value, 0, len(n.Ports))
	for _, p := range n.Ports {
		obj, d := types.ObjectValue(portAttrTypes, map[string]attr.Value{
			"adapter_number": types.Int64Value(p.AdapterNumber),
			"port_number":    types.Int64Value(p.PortNumber),
			"name":           types.StringValue(p.Name),
			"link_type":      types.StringValue(p.LinkType),
		})
		diags.Append(d...)
		ports = append(ports, obj)
	}
	list, d := types.ListValue(types.ObjectType{AttrTypes: portAttrTypes}, ports)
	diags.Append(d...)
	c.Ports = list
}

// commonChanged reports whether a PUT is needed for a change in the common
// attributes the API takes.
func commonChanged(plan, state *nodeCommon) bool {
	return !plan.Name.Equal(state.Name) || !plan.X.Equal(state.X) || !plan.Y.Equal(state.Y) ||
		!plan.Z.Equal(state.Z) || !plan.Symbol.Equal(state.Symbol) || !plan.ConsoleType.Equal(state.ConsoleType)
}

// markPortsConsoleUnknown makes ports and console unknown in the plan, because
// an in-place change can alter them and UseStateForUnknown would otherwise
// promise the old values (CLAUDE.md, "Behaviour rules").
func markPortsConsoleUnknown(ctx context.Context, resp *resource.ModifyPlanResponse, ports, console bool) {
	if ports {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("ports"), types.ListUnknown(types.ObjectType{AttrTypes: portAttrTypes}))...)
	}
	if console {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("console"), types.Int64Unknown())...)
	}
}

// nodeStep is one call after a create or update: summary is the diagnostic
// summary when it fails.
type nodeStep struct {
	summary string
	run     func(n *gns3.Node) error
}

// nodeCore is the node logic shared by every node resource.
type nodeCore struct{ client gns3.Client }

// nodeCreate describes one create.
type nodeCreate struct {
	model  any         // pointer to the plan model; written to state at the end
	common *nodeCommon // inside model
	// post makes the create call.
	post func() (*gns3.Node, error)
	// steps run in order after post, before start_on_create.
	steps []nodeStep
	// fill sets what the model holds beyond the common attributes, from the
	// node as read back after create.
	fill func(n *gns3.Node)
}

// create is the shared Create: post, record the node in state and identity
// before anything else can fail, run the steps, start the node when asked,
// read it back so ports, console and status are what the server now reports.
func (k nodeCore) create(ctx context.Context, resp *resource.CreateResponse, f nodeCreate) {
	projectID := f.common.ProjectID.ValueString()
	n, err := f.post()
	if err != nil {
		resp.Diagnostics.AddError("Error creating GNS3 node", err.Error())
		return
	}
	nodeID := n.NodeID
	// From here on the node exists; record it before any further call can fail.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("node_id"), nodeID)...)
	setNodeIdentity(ctx, resp.Identity, types.StringValue(projectID), types.StringValue(nodeID), &resp.Diagnostics)

	for _, s := range f.steps {
		if err := s.run(n); err != nil {
			resp.Diagnostics.AddError(s.summary, err.Error())
			return
		}
	}
	if f.common.StartOnCreate.ValueBool() {
		if _, err := k.client.StartNode(ctx, projectID, nodeID); err != nil {
			resp.Diagnostics.AddError("Error starting GNS3 node (start_on_create)", err.Error())
			return
		}
	}

	n, err = k.client.GetNode(ctx, projectID, nodeID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 node after create", err.Error())
		return
	}
	f.common.fromAPI(n, &resp.Diagnostics)
	f.fill(n)
	resp.Diagnostics.Append(resp.State.Set(ctx, f.model)...)
	setNodeIdentity(ctx, resp.Identity, f.common.ProjectID, f.common.NodeID, &resp.Diagnostics)
}

// read is the shared Read: GET the node (opening a closed project when the
// provider allows it), or remove it from state when it is gone. It returns nil
// when the caller has nothing to fill.
func (k nodeCore) read(ctx context.Context, state *nodeCommon, resp *resource.ReadResponse) *gns3.Node {
	projectID, nodeID := state.ProjectID.ValueString(), state.NodeID.ValueString()
	var n *gns3.Node
	err := openerOf(k.client).retry(ctx, projectID, "node "+nodeID, &resp.Diagnostics, func() (e error) {
		n, e = k.client.GetNode(ctx, projectID, nodeID)
		return e
	})
	if gns3.IsNotFound(err) {
		if explainMissing(ctx, k.client, projectID, "node "+nodeID, &resp.Diagnostics) {
			resp.State.RemoveResource(ctx)
		}
		return nil
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 node", err.Error())
		return nil
	}
	return n
}

// finishRead writes a node resource's refreshed state and identity.
func finishRead(ctx context.Context, resp *resource.ReadResponse, model any, c *nodeCommon) {
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
	setNodeIdentity(ctx, resp.Identity, c.ProjectID, c.NodeID, &resp.Diagnostics)
}

// nodeUpdate describes one update.
type nodeUpdate struct {
	model       any // pointer to the plan model; written to state at the end
	plan, state *nodeCommon
	nodeType    string
	// extra reports a change outside the common attributes that needs the PUT.
	extra bool
	// prepare runs only when a PUT is needed. It returns the properties to
	// send and the steps to run after the PUT, or false after adding a
	// diagnostic.
	prepare func() (map[string]json.RawMessage, []nodeStep, bool)
	// afterRead runs after the node is read back.
	afterRead []nodeStep
	// fill sets what the model holds beyond the common attributes, from the
	// node as read back.
	fill func(n *gns3.Node)
}

// update is the shared Update: PUT when something the API takes changed, read
// the node back, then write state.
func (k nodeCore) update(ctx context.Context, resp *resource.UpdateResponse, f nodeUpdate) {
	projectID, nodeID := f.state.ProjectID.ValueString(), f.state.NodeID.ValueString()
	if commonChanged(f.plan, f.state) || f.extra {
		props, steps, ok := f.prepare()
		if !ok {
			return
		}
		if err := openerOf(k.client).retry(ctx, projectID, "node "+nodeID, &resp.Diagnostics, func() error {
			_, e := k.client.UpdateNode(ctx, projectID, nodeID, gns3.NodeUpdateRequest{
				ComputeID: f.state.ComputeID.ValueString(), Name: f.plan.Name.ValueString(), NodeType: f.nodeType,
				X: knownInt64(f.plan.X), Y: knownInt64(f.plan.Y), Z: knownInt64(f.plan.Z),
				Symbol: knownString(f.plan.Symbol), ConsoleType: knownString(f.plan.ConsoleType), Properties: props,
			})
			return e
		}); err != nil {
			resp.Diagnostics.AddError("Error updating GNS3 node", err.Error())
			return
		}
		for _, s := range steps {
			if err := s.run(nil); err != nil {
				resp.Diagnostics.AddError(s.summary, err.Error())
				return
			}
		}
	}
	var n *gns3.Node
	err := openerOf(k.client).retry(ctx, projectID, "node "+nodeID, &resp.Diagnostics, func() (e error) {
		n, e = k.client.GetNode(ctx, projectID, nodeID)
		return e
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 node after update", err.Error())
		return
	}
	for _, s := range f.afterRead {
		if err := s.run(n); err != nil {
			resp.Diagnostics.AddError(s.summary, err.Error())
			return
		}
	}
	f.plan.fromAPI(n, &resp.Diagnostics)
	f.fill(n)
	resp.Diagnostics.Append(resp.State.Set(ctx, f.model)...)
	setNodeIdentity(ctx, resp.Identity, f.plan.ProjectID, f.plan.NodeID, &resp.Diagnostics)
}

// delete is the shared Delete; a node that is already gone counts as deleted.
func (k nodeCore) delete(ctx context.Context, state *nodeCommon, resp *resource.DeleteResponse) {
	projectID, nodeID := state.ProjectID.ValueString(), state.NodeID.ValueString()
	err := openerOf(k.client).retry(ctx, projectID, "node "+nodeID, &resp.Diagnostics, func() error {
		return k.client.DeleteNode(ctx, projectID, nodeID)
	})
	if err != nil && !gns3.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting GNS3 node", err.Error())
	}
}

// typedNodeResources maps a node_type to the resource that manages it with a
// typed schema. Every other type is managed by gns3_node.
var typedNodeResources = map[string]string{
	"ethernet_switch": "gns3_ethernet_switch",
	"nat":             "gns3_nat",
	"cloud":           "gns3_cloud",
	"qemu":            "gns3_qemu",
}

// resourceForNodeType names the resource to import a node of nodeType with.
func resourceForNodeType(nodeType string) string {
	if r, ok := typedNodeResources[nodeType]; ok {
		return r
	}
	return "gns3_node"
}

// importState is the shared ImportState: "<project_id>/<node_id>" (terraform
// import, or an import block's id) or an import block's identity. A resource
// that manages one node type passes it as wantType, and the node is read
// first so a node of another type is refused with the resource to use; gns3_node
// passes "" and does not read the node.
func (k nodeCore) importState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, wantType, thisResource string) {
	var id nodeIdentityModel
	if req.ID == "" && req.Identity != nil {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &id)...)
	} else {
		projectID, nodeID, ok := splitImportID(req.ID, "<project_id>/<node_id>", &resp.Diagnostics)
		if !ok {
			return
		}
		id = nodeIdentityModel{ProjectID: types.StringValue(projectID), NodeID: types.StringValue(nodeID)}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if wantType != "" {
		projectID, nodeID := id.ProjectID.ValueString(), id.NodeID.ValueString()
		var n *gns3.Node
		err := openerOf(k.client).retry(ctx, projectID, "node "+nodeID, &resp.Diagnostics, func() (e error) {
			n, e = k.client.GetNode(ctx, projectID, nodeID)
			return e
		})
		if err != nil {
			resp.Diagnostics.AddError("Error reading GNS3 node to import", err.Error())
			return
		}
		if n.NodeType != wantType {
			resp.Diagnostics.AddError("Node type does not match "+thisResource,
				fmt.Sprintf("Node %s (%q) in project %s is a %s node, and %s manages %s nodes. Import it with %s.",
					nodeID, n.Name, projectID, n.NodeType, thisResource, wantType, resourceForNodeType(n.NodeType)))
			return
		}
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), id.ProjectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("node_id"), id.NodeID)...)
	setNodeIdentity(ctx, resp.Identity, id.ProjectID, id.NodeID, &resp.Diagnostics)
}
