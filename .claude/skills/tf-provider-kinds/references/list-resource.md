# List resource

Up: [tf-provider-kinds](../SKILL.md)

See also: [resource](resource.md), [data-source](data-source.md), [ephemeral-resource](ephemeral-resource.md), [function](function.md), [action](action.md)

## Skeleton

Worked example, labelled as such: copied whole from [project_list.go](../../../../internal/provider/project_list.go) and [list_provider.go](../../../../internal/provider/list_provider.go) in terraform-provider-gns3. The only change is the `// [gns3]` markers.

```go
var (
	_ list.ListResource              = (*projectResource)(nil)
	_ list.ListResourceWithConfigure = (*projectResource)(nil)
)

// The list resource reuses the managed resource's struct, so Metadata (type
// name gns3_project) and Configure (resource.ConfigureRequest) serve both.
func NewProjectListResource() list.ListResource { return &projectResource{} }

func (r *projectResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{ // listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
		MarkdownDescription: "Lists every project on the GNS3 controller, opened or closed (`GET /v2/projects`). Takes no arguments.",
	}
}

func (r *projectResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	// GET /v2/projects, https://gns3-server.readthedocs.io/en/stable/api/v2/controller/project/projects.html   [gns3]
	projects, err := r.client.ListProjects(ctx)
	if err != nil {
		var diags diag.Diagnostics
		diags.AddError("Error listing GNS3 projects", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}
	stream.Results = func(push func(list.ListResult) bool) {
		for i := range projects {
			if listLimitReached(i, req.Limit) {
				return
			}
			p := &projects[i]
			result := req.NewListResult(ctx)
			result.DisplayName = p.Name
			var m projectResourceModel
			m.fromAPI(p) // the same mapping Read uses
			setProjectIdentity(ctx, result.Identity, m, &result.Diagnostics)
			if req.IncludeResource && result.Resource != nil {
				result.Diagnostics.Append(result.Resource.Set(ctx, &m)...)
			}
			if !push(result) {
				return
			}
		}
	}
}

// list_provider.go
func (p *gns3Provider) ListResources(_ context.Context) []func() list.ListResource {
	return []func() list.ListResource{
		NewProjectListResource,
		NewNodeListResource,
		NewTemplateListResource,
	}
}

// 0 means no limit.
func listLimitReached(n int, limit int64) bool {
	return limit > 0 && int64(n) >= limit
}
```

## Notes

- **Name.** The pinned go doc for `list.ListResource.Metadata` says the list resource's name must match the managed resource it lists. That is why this repo reuses the resource struct.
- **Results.** `stream.Results` is an `iter.Seq[list.ListResult]`. To report a fatal error, push a result that carries an error diagnostic (pinned go doc for `ListResultsStream`), or use `list.ListResultsStreamDiagnostics` as above.
- **Arguments.** [node_list.go](../../../../internal/provider/node_list.go) needs `project_id`. [template_list.go](../../../../internal/provider/template_list.go) has an optional `template_type` filter, validated with `stringvalidator.OneOf`, and leaves built-ins out unless `include_builtin = true`.
- **Minimum.** Terraform 1.14 for `terraform query`, per this repo (not stated in the pinned framework doc). Tests gate on `listQueryVersion`.
- **Example.** `examples/list-resources/<type>/list-resource.tfquery.hcl`.
