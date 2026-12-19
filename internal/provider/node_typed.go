package provider

import (
	"context"
	"encoding/json"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// A typed node resource manages one node_type with real attributes instead of
// gns3_node's JSON properties. Everything every node has (create, read,
// update, delete, ports read-back, start_on_create, the closed-project
// helper, identity, import) is nodeCore; a typedNodeKind supplies what is
// specific to the type, and typedNodeResource wires the two into a
// resource.Resource. M is the resource's model and embeds nodeCommon.
type typedNodeKind[M any] struct {
	// resourceName is the type name without the provider prefix, for example
	// "ethernet_switch"; the node_type is the same word.
	resourceName string
	description  string
	attributes   map[string]schema.Attribute
	blocks       map[string]schema.Block

	common func(m *M) *nodeCommon
	// validate checks the configuration (values may be unknown).
	validate func(cfg *M, diags *diag.Diagnostics)
	// createProps returns the properties to send at create, from the plan:
	// only values that are known.
	createProps func(plan *M, diags *diag.Diagnostics) map[string]json.RawMessage
	// updateProps returns the properties to send on update: only what changed
	// from state. An empty result means the PUT carries no properties.
	updateProps func(plan, state *M, diags *diag.Diagnostics) map[string]json.RawMessage
	// fill sets what the model holds beyond the common attributes from the
	// node as the server reports it. m holds the plan or state it replaces.
	fill func(m *M, n *gns3.Node, diags *diag.Diagnostics)
	// planDefaults sets computed values that follow from the configuration
	// alone (a switch port's name and number come from its position), on
	// create and update alike. It reports whether it changed the plan.
	planDefaults func(plan *M) bool
	// modifyPlan marks computed attributes unknown when an in-place change
	// can alter them. It reports whether ports, and console, can change.
	modifyPlan func(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, plan, state *M) (ports, console bool)

	// v3 says the type is ported to GNS3 3.x: it was probed, and the acceptance
	// tests ran it, against a 3.0.6 server (docs/api-drift-v3.md, "Typed nodes").
	// A type with v3 false is refused on a 3.x server with the not-ported error.
	v3 bool
	// toV3 rewrites the properties createProps or updateProps built for 2.2 into
	// what a 3.x server takes, or reports an error for a configuration 3.x
	// cannot represent. nil when the two are the same.
	toV3 func(props map[string]json.RawMessage, diags *diag.Diagnostics)
}

type typedNodeResource[M any] struct {
	kind   *typedNodeKind[M]
	client gns3.Client
}

var (
	_ resource.ResourceWithConfigure      = (*typedNodeResource[struct{}])(nil)
	_ resource.ResourceWithImportState    = (*typedNodeResource[struct{}])(nil)
	_ resource.ResourceWithModifyPlan     = (*typedNodeResource[struct{}])(nil)
	_ resource.ResourceWithValidateConfig = (*typedNodeResource[struct{}])(nil)
	_ resource.ResourceWithIdentity       = (*typedNodeResource[struct{}])(nil)
)

func (r *typedNodeResource[M]) core() nodeCore { return nodeCore{client: r.client} }

func (r *typedNodeResource[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.kind.resourceName
}

func (r *typedNodeResource[M]) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := commonNodeAttributes()
	maps.Copy(attrs, r.kind.attributes)
	resp.Schema = schema.Schema{
		MarkdownDescription: r.kind.description,
		Attributes:          attrs,
		Blocks:              r.kind.blocks,
	}
}

func (r *typedNodeResource[M]) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = nodeIdentitySchema()
}

func (r *typedNodeResource[M]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *typedNodeResource[M]) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	if r.kind.validate == nil {
		return
	}
	var cfg M
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.kind.validate(&cfg, &resp.Diagnostics)
}

func (r *typedNodeResource[M]) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.kind.planDefaults != nil && r.kind.planDefaults(&plan) {
		resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	}
	if req.State.Raw.IsNull() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var ports, console bool
	if r.kind.modifyPlan != nil {
		ports, console = r.kind.modifyPlan(ctx, req, resp, &plan, &state)
	}
	pc, sc := r.kind.common(&plan), r.kind.common(&state)
	markPortsConsoleUnknown(ctx, resp, ports, console || !pc.ConsoleType.Equal(sc.ConsoleType))
}

// requireSupported stops a typed node resource that is not ported on a GNS3
// 3.x server, with the same error as the other types that are not ported
// (gns3_nat and gns3_qemu: the 3.0.6 test server cannot create either, so
// their v3 behaviour was not seen; docs/api-drift-v3.md, "Typed nodes").
// GetVersion makes the client detect the server's generation first. It reports
// whether the server is a 3.x one.
func (r *typedNodeResource[M]) requireSupported(ctx context.Context, diags *diag.Diagnostics) (v3 bool) {
	if _, err := r.client.GetVersion(ctx); err != nil {
		diags.AddError("Cannot reach the GNS3 server", err.Error())
		return false
	}
	if r.client.APIVersion() != "v3" {
		return false
	}
	if !r.kind.v3 {
		diags.AddError("Not supported on GNS3 3.x", gns3.NotOnV3("gns3_"+r.kind.resourceName).Error())
	}
	return true
}

// v3Props applies the type's 3.x rewrite to props.
func (r *typedNodeResource[M]) v3Props(v3 bool, props map[string]json.RawMessage, diags *diag.Diagnostics) {
	if v3 && r.kind.toV3 != nil && len(props) > 0 {
		r.kind.toV3(props, diags)
	}
}

func (r *typedNodeResource[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v3 := r.requireSupported(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	c := r.kind.common(&plan)
	computeID := defaultComputeID
	if v := knownString(c.ComputeID); v != nil {
		computeID = *v
	}
	props := r.kind.createProps(&plan, &resp.Diagnostics)
	r.v3Props(v3, props, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.core().create(ctx, resp, nodeCreate{
		model: &plan, common: c,
		post: func() (*gns3.Node, error) {
			return r.client.CreateNode(ctx, c.ProjectID.ValueString(), gns3.NodeCreateRequest{
				ComputeID: computeID, Name: c.Name.ValueString(), NodeType: r.kind.resourceName,
				ConsoleType: knownString(c.ConsoleType), Symbol: knownString(c.Symbol),
				X: knownInt64(c.X), Y: knownInt64(c.Y), Z: knownInt64(c.Z), Properties: props,
			})
		},
		fill: func(n *gns3.Node) { r.kind.fill(&plan, n, &resp.Diagnostics) },
	})
}

func (r *typedNodeResource[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.requireSupported(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	c := r.kind.common(&state)
	n := r.core().read(ctx, c, resp)
	if n == nil {
		return
	}
	c.fromAPI(n, &resp.Diagnostics)
	r.kind.fill(&state, n, &resp.Diagnostics)
	if c.StartOnCreate.IsNull() || c.StartOnCreate.IsUnknown() {
		c.StartOnCreate = types.BoolValue(false) // after import
	}
	finishRead(ctx, resp, &state, c)
}

func (r *typedNodeResource[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v3 := r.requireSupported(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	props := r.kind.updateProps(&plan, &state, &resp.Diagnostics)
	r.v3Props(v3, props, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.core().update(ctx, resp, nodeUpdate{
		model: &plan, plan: r.kind.common(&plan), state: r.kind.common(&state), nodeType: r.kind.resourceName,
		extra: len(props) > 0,
		prepare: func() (map[string]json.RawMessage, []nodeStep, bool) {
			return props, nil, true
		},
		fill: func(n *gns3.Node) { r.kind.fill(&plan, n, &resp.Diagnostics) },
	})
}

func (r *typedNodeResource[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.core().delete(ctx, r.kind.common(&state), resp)
}

func (r *typedNodeResource[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	r.core().importState(ctx, req, resp, r.kind.resourceName, "gns3_"+r.kind.resourceName)
}

// rawJSON marshals v for a properties map.
func rawJSON(v any) json.RawMessage {
	buf, err := json.Marshal(v)
	if err != nil {
		panic(err) // v is always a string, a number, a bool or a map of those
	}
	return buf
}
