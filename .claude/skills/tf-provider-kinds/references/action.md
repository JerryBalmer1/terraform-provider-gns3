# Action

Up: [tf-provider-kinds](../SKILL.md)

See also: [resource](resource.md), [data-source](data-source.md), [ephemeral-resource](ephemeral-resource.md), [function](function.md), [list-resource](list-resource.md)

## Skeleton

Worked example, labelled as such: copied from [nodes_action.go](../../../../internal/provider/nodes_action.go) and [actions_provider.go](../../../../internal/provider/actions_provider.go) in terraform-provider-gns3. Only the start verb is kept, and the suspend check is cut. `// [gns3]` marks what is specific to this provider.

```go
var (
	_ action.Action              = (*nodesAction)(nil)
	_ action.ActionWithConfigure = (*nodesAction)(nil)
)

// [gns3] one type serves four actions, parameterised by verb and client calls
type nodesAction struct {
	client  gns3.Client
	verb    string // "start", "stop", "suspend", "reload"
	past    string
	all     func(c gns3.Client, ctx context.Context, projectID string) error
	perNode func(c gns3.Client, ctx context.Context, projectID, nodeID string) error
}

type nodesActionModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	NodeIDs   types.Set    `tfsdk:"node_ids"`
}

func NewStartNodesAction() action.Action {
	return &nodesAction{
		verb: "start", past: "started",
		all: func(c gns3.Client, ctx context.Context, pid string) error { return c.StartAllNodes(ctx, pid) },
		perNode: func(c gns3.Client, ctx context.Context, pid, nid string) error {
			_, err := c.StartNode(ctx, pid, nid)
			return err
		},
	}
}

func (a *nodesAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + a.verb + "_nodes" // [gns3] gives gns3_start_nodes
}

func (a *nodesAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{ // package action/schema
		MarkdownDescription: "...",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{Required: true},
			"node_ids":   schema.SetAttribute{ElementType: types.StringType, Optional: true},
		},
	}
}

func (a *nodesAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	a.client = clientFrom(req.ProviderData, &resp.Diagnostics) // from resp.ActionData in provider Configure
}

func (a *nodesAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var m nodesActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID := m.ProjectID.ValueString()
	var nodeIDs []string
	if !m.NodeIDs.IsNull() && !m.NodeIDs.IsUnknown() {
		resp.Diagnostics.Append(m.NodeIDs.ElementsAs(ctx, &nodeIDs, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if len(nodeIDs) == 0 {
		if err := a.all(a.client, ctx, projectID); err != nil {
			resp.Diagnostics.AddError(fmt.Sprintf("Error trying to %s GNS3 nodes", a.verb), err.Error())
			return
		}
		sendProgress(resp, fmt.Sprintf("%s all nodes in project %s", a.past, projectID))
		return
	}
	slices.Sort(nodeIDs)
	for _, id := range nodeIDs {
		if err := a.perNode(a.client, ctx, projectID, id); err != nil {
			resp.Diagnostics.AddError(fmt.Sprintf("Error trying to %s GNS3 node %s", a.verb, id), err.Error())
			return
		}
		sendProgress(resp, fmt.Sprintf("%s node %s in project %s", a.past, id, projectID))
	}
}

// actions_provider.go
func (p *gns3Provider) Actions(_ context.Context) []func() action.Action {
	return []func() action.Action{
		NewStartNodesAction, NewStopNodesAction, NewSuspendNodesAction, NewReloadNodesAction, NewSnapshotAction,
	}
}

// The framework always sets SendProgress during Invoke; the nil check keeps direct calls in tests safe.
func sendProgress(resp *action.InvokeResponse, msg string) {
	if resp.SendProgress != nil {
		resp.SendProgress(action.InvokeProgressEvent{Message: msg})
	}
}
```

## Notes

- **No state.** An action has no state and no outputs. To surface something that didn't happen, warn with `resp.Diagnostics.AddWarning`, as the suspend check does (the VPCS no-effect warning, `docs/api-drift.md`).
- **Triggering in tests.** Put `lifecycle { action_trigger { events = [after_create] actions = [action.<type>.<name>] } }` on a resource in the config (see [nodes_action_test.go](../../../../internal/provider/nodes_action_test.go)), then check the server with a `TestCheckFunc`.
- **Minimum.** Terraform 1.14 (pinned go doc for `provider.ProviderWithActions`). Tests gate on `tfversion.SkipBelow(tfversion.Version1_14_0)`.
- **Scenarios.** `Gns3Range` has no `-invoke` step, so scenarios trigger actions from `action_trigger` during apply (see [add-scenario](../../add-scenario/SKILL.md)).
- **Example.** `examples/actions/<type>/action.tf`.
