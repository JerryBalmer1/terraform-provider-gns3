# Resource (with identity)

Up: [tf-provider-kinds](../SKILL.md)

See also: [data-source](data-source.md), [ephemeral-resource](ephemeral-resource.md), [function](function.md), [action](action.md), [list-resource](list-resource.md)

## Skeleton

Worked example, labelled as such: copied from [project_resource.go](../../../../internal/provider/project_resource.go) in terraform-provider-gns3. Most attributes and the delete retry are cut, and the cuts are marked `// ...`. `// [gns3]` marks what is specific to this provider; replace those parts in another provider.

```go
var (
	_ resource.Resource                = (*projectResource)(nil)
	_ resource.ResourceWithConfigure   = (*projectResource)(nil)
	_ resource.ResourceWithImportState = (*projectResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*projectResource)(nil)
	_ resource.ResourceWithIdentity    = (*projectResource)(nil)
)

func NewProjectResource() resource.Resource { return &projectResource{} }

type projectResource struct{ client gns3.Client } // [gns3] the client interface from pkg/gns3

type projectResourceModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	// ...
	Filename  types.String `tfsdk:"filename"`
}

type projectIdentityModel struct {
	ProjectID types.String `tfsdk:"project_id"`
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project" // [gns3] gives gns3_project
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A GNS3 project. ...", // [gns3]
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{Required: true},
			"auto_close": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(true), // [gns3] server default, cited in source
			},
			// ...
		},
	}
}

func (r *projectResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"project_id": identityschema.StringAttribute{RequiredForImport: true, Description: "Project UUID."},
		},
	}
}

// id is nil when Terraform does not send identity.
func setProjectIdentity(ctx context.Context, id *tfsdk.ResourceIdentity, m projectResourceModel, diags *diag.Diagnostics) {
	if id == nil {
		return
	}
	diags.Append(id.Set(ctx, projectIdentityModel{ProjectID: m.ProjectID})...)
}

func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() { // create or destroy: nothing to adjust
		return
	}
	// [gns3] a rename can change filename, so mark it unknown
	var planName, stateName types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("name"), &planName)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("name"), &stateName)...)
	if !planName.Equal(stateName) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("filename"), types.StringUnknown())...)
	}
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics) // shared helper in provider.go
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.CreateProject(ctx, gns3.ProjectCreateRequest{ /* ... */ }) // [gns3]
	if err != nil {
		resp.Diagnostics.AddError("Error creating GNS3 project", err.Error())
		return
	}
	plan.fromAPI(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	setProjectIdentity(ctx, resp.Identity, plan, &resp.Diagnostics)
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetProject(ctx, state.ProjectID.ValueString())
	if gns3.IsNotFound(err) { // 404 on read: drop from state
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 project", err.Error())
		return
	}
	state.fromAPI(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	setProjectIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
}

// Update: same shape as Create, with req.Plan and req.State, then setProjectIdentity(ctx, resp.Identity, ...).
// Delete: a 404 counts as "already gone".

func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("project_id"), path.Root("project_id"), req, resp)
}
```

## Notes

- **Compound keys.** `gns3_node` and `gns3_link` have two-part identities (`project_id` plus `node_id` or `link_id`). Their `ImportState` parses `<a>/<b>` with `splitImportID` in [provider.go](../../../../internal/provider/provider.go) instead of the passthrough helper. `gns3_image` has a three-part identity. Its `ImportState` reads `req.Identity` when `req.ID` is empty, and otherwise parses `<compute_id>/<emulator>/<filename>`. Read [node_resource.go](../../../../internal/provider/node_resource.go) and [image_resource.go](../../../../internal/provider/image_resource.go) before you write one.
- **Identity rules** (pinned go doc, `resource.ResourceWithIdentity`): primitive attributes or lists of primitives only. The identity must not change during the object's life, except through `ResourceWithUpgradeIdentity`.
- **State written before identity existed** gains it on the next refresh, and the plan stays empty (`TestAccIdentityUpgradeFrom020` in [upgrade_identity_test.go](../../../../internal/provider/upgrade_identity_test.go)).
- **Write-only attributes.** This repo has none, so the code side is unverified here. The pinned go doc for `resource/schema.StringAttribute.WriteOnly` says: Terraform 1.11+, `Optional` or `Required` must be set, `Computed` must not be, and the value is not stored in plan or state.
- **Examples.** Each resource has `examples/resources/<type>/resource.tf`, `import.sh` and `import-by-identity.tf`.
