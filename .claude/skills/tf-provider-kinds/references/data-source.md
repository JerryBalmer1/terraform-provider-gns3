# Data source

Up: [tf-provider-kinds](../SKILL.md)

See also: [resource](resource.md), [ephemeral-resource](ephemeral-resource.md), [function](function.md), [action](action.md), [list-resource](list-resource.md)

## Skeleton

Worked example, labelled as such: copied whole from [version_data_source.go](../../../../internal/provider/version_data_source.go) in terraform-provider-gns3. The only change is the `// [gns3]` markers.

```go
var (
	_ datasource.DataSource              = (*versionDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*versionDataSource)(nil)
)

func NewVersionDataSource() datasource.DataSource { return &versionDataSource{} }

type versionDataSource struct{ client gns3.Client } // [gns3]

type versionDataSourceModel struct {
	Version    types.String `tfsdk:"version"`
	Local      types.Bool   `tfsdk:"local"`
	APIVersion types.String `tfsdk:"api_version"`
}

func (d *versionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_version" // [gns3] gives gns3_version
}

func (d *versionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The GNS3 server version.",
		Attributes: map[string]schema.Attribute{
			"version":     schema.StringAttribute{Computed: true, MarkdownDescription: "Server version, for example `2.2.52`."},
			"local":       schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the server runs with `--local` (local paths allowed)."},
			"api_version": schema.StringAttribute{Computed: true, MarkdownDescription: "REST API generation the provider uses, `v2` in this release."},
		},
	}
}

func (d *versionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (d *versionDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	v, err := d.client.GetVersion(ctx) // [gns3]
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 server version", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &versionDataSourceModel{
		Version:    types.StringValue(v.Version),
		Local:      types.BoolValue(v.Local),
		APIVersion: types.StringValue(d.client.APIVersion()),
	})...)
}
```

## Notes

- **Look up by one of several keys.** Use `ConfigValidators` with `datasourcevalidator.ExactlyOneOf(path.MatchRoot("template_id"), path.MatchRoot("name"))`, as in [template_data_source.go](../../../../internal/provider/template_data_source.go) and [compute_data_source.go](../../../../internal/provider/compute_data_source.go).
- **Example.** `examples/data-sources/<type>/data-source.tf`.
