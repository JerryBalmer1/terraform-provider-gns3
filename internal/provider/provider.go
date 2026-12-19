// Package provider implements the gns3 Terraform provider on
// terraform-plugin-framework.
package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

const (
	defaultHost   = "127.0.0.1"
	defaultPort   = 3080
	defaultScheme = "http"
)

var _ provider.Provider = (*gns3Provider)(nil)

type gns3Provider struct {
	version string
	// newClient builds the API client; tests can replace it.
	newClient func(gns3.Config) gns3.Client
}

// New returns a provider factory for providerserver.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &gns3Provider{version: version, newClient: gns3.New}
	}
}

type providerModel struct {
	Host               types.String `tfsdk:"host"`
	Port               types.Int64  `tfsdk:"port"`
	Scheme             types.String `tfsdk:"scheme"`
	Username           types.String `tfsdk:"username"`
	Password           types.String `tfsdk:"password"`
	Token              types.String `tfsdk:"token"`
	InsecureSkipVerify types.Bool   `tfsdk:"insecure_skip_verify"`
	OpenClosedProjects types.Bool   `tfsdk:"open_closed_projects"`
}

func (p *gns3Provider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "gns3"
	resp.Version = p.version
}

func (p *gns3Provider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages projects, nodes, links, templates and emulator images on a GNS3 server through its REST API. " +
			"It talks to GNS3 server 2.2.x over the v2 API (`/v2/...`) and to a GNS3 3.x server over the v3 API (`/v3/...`); the provider asks the server which one it speaks on first use, and a server that does not answer while planning is a warning, not an error. " +
			"On a 3.x server (tested on 3.0.6) these work: the resources `gns3_project`, `gns3_template`, `gns3_node`, `gns3_ethernet_switch`, `gns3_cloud`, `gns3_link`, `gns3_drawing` and `gns3_image`; the data sources `gns3_project`, `gns3_template`, `gns3_image` and `gns3_version`; the list resources `gns3_project`, `gns3_node` and `gns3_template`; the actions `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes`, `gns3_reload_nodes`, `gns3_start_capture`, `gns3_stop_capture` and `gns3_snapshot`; and the functions. " +
			"Nothing else is ported to 3.x: `gns3_nat`, `gns3_qemu` (the 3.0.6 test server cannot create either) and the data source `gns3_compute` fail on a 3.x server with an error that says so (see the v2 to v3 map in the repository's `docs/api-v3-map.md`). A 3.x server needs a login: set `token`, or `username` and `password`. " +
			"It also provides actions for node power state (start, stop, suspend, reload) and snapshots (Terraform 1.14+), " +
			"list resources for `terraform query` (Terraform 1.14+), and the functions `console_address` and `node_name` (Terraform 1.8+); resource identity needs Terraform 1.12+. " +
			"A closed project hides its nodes and links from the API, so by default the provider opens a closed project (unless its `auto_start` is true) when a node, link or action needs it; see `open_closed_projects`. " +
			"Each argument falls back to its environment variable, then to its default.",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "GNS3 server host name or address. Environment: `GNS3_HOST`. Default `127.0.0.1`.",
			},
			"port": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "GNS3 server port. Environment: `GNS3_PORT`. Default `3080`.",
			},
			"scheme": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "`http` or `https`. Default `http`.",
				Validators:          []validator.String{stringvalidator.OneOf("http", "https")},
			},
			"username": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "User for HTTP Basic auth on a 2.2.x server (the `user` setting under `[Server]` with `auth = True` in `gns3_server.conf`), or the user to log in as on a 3.x server when `token` is empty. Environment: `GNS3_USERNAME`.",
			},
			"password": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Password for HTTP Basic auth. Environment: `GNS3_PASSWORD`.",
			},
			"token": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "JWT bearer token for the GNS3 3.x v3 API. Environment: `GNS3_TOKEN`. " +
					"Used only against a 3.x server; when empty, `username` and `password` are used to log in (`POST /v3/access/users/login`). A 2.2.x server ignores it. " +
					"A `token` alone is never refreshed. GNS3 3.0.6 issues tokens that last 24 hours (the server setting `jwt_access_token_expire_minutes`, default 1440), so a normal run does not outlive one; an expired `token` makes the call fail with `GNS3 API <method> <endpoint> returned HTTP 401: Could not validate credentials`. With `username` and `password` set, a 401 on a request that can be sent again makes the provider log in once more and repeat that request once; a file upload is not repeated.",
			},
			"insecure_skip_verify": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Skip TLS certificate verification when `scheme` is `https`. Default `false`.",
			},
			"open_closed_projects": schema.BoolAttribute{
				Optional: true,
				MarkdownDescription: "Open a closed project when a read, update or delete of a `gns3_node` or `gns3_link`, or a node or snapshot action, needs it. " +
					"GNS3 2.2.61 refuses every call on a node or link of a closed project (HTTP 403 `The project is not opened`), so without this a `terraform plan` fails on a closed project. " +
					"Default `true`. The provider never opens a project whose `auto_start` is `true`, because opening it starts all of its nodes and a plan must not boot a lab; those fail with an error that says how to proceed. " +
					"Each project opened this way adds one warning to the plan output. `false` never opens a project and keeps the plain error. " +
					"`gns3_project` itself never opens anything: its `status` shows what the server reports.",
			},
		},
	}
}

// resolveConfig applies config value, then environment variable, then
// default, for every provider argument. An unknown value is not an error: it
// resolves to the default here, and Configure (see unknownArgs) does not
// contact the server while any connection argument is unknown.
func resolveConfig(m providerModel, getenv func(string) string, diags *diag.Diagnostics) gns3.Config {
	unknown := func(string, string) {}
	str := func(v types.String, attr, env, def string) string {
		if v.IsUnknown() {
			return def
		}
		if !v.IsNull() {
			return v.ValueString()
		}
		if env != "" {
			if e := getenv(env); e != "" {
				return e
			}
		}
		return def
	}

	cfg := gns3.Config{
		Host:     str(m.Host, "host", "GNS3_HOST", defaultHost),
		Scheme:   str(m.Scheme, "scheme", "", defaultScheme),
		Username: str(m.Username, "username", "GNS3_USERNAME", ""),
		Password: str(m.Password, "password", "GNS3_PASSWORD", ""),
		Token:    str(m.Token, "token", "GNS3_TOKEN", ""),
		Port:     defaultPort,
	}
	switch {
	case m.Port.IsUnknown():
		unknown("port", "GNS3_PORT")
	case !m.Port.IsNull():
		cfg.Port = m.Port.ValueInt64()
	default:
		if e := getenv("GNS3_PORT"); e != "" {
			port, err := strconv.ParseInt(e, 10, 64)
			if err != nil {
				diags.AddAttributeError(path.Root("port"), "Invalid GNS3_PORT",
					fmt.Sprintf("GNS3_PORT=%q is not an integer: %v", e, err))
			} else {
				cfg.Port = port
			}
		}
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		diags.AddAttributeError(path.Root("port"), "Invalid GNS3 port", fmt.Sprintf("port %d is outside 1-65535.", cfg.Port))
	}
	if cfg.Scheme != "http" && cfg.Scheme != "https" {
		diags.AddAttributeError(path.Root("scheme"), "Invalid GNS3 scheme", fmt.Sprintf("scheme %q must be http or https.", cfg.Scheme))
	}
	switch {
	case m.InsecureSkipVerify.IsUnknown():
		unknown("insecure_skip_verify", "")
	case !m.InsecureSkipVerify.IsNull():
		cfg.InsecureSkipVerify = m.InsecureSkipVerify.ValueBool()
	}
	if cfg.Password != "" && cfg.Username == "" {
		diags.AddAttributeError(path.Root("username"), "GNS3 password without username",
			"password (or GNS3_PASSWORD) is set but username (or GNS3_USERNAME) is not.")
	}
	return cfg
}

func (p *gns3Provider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cfg := resolveConfig(m, os.Getenv, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cfg.UserAgent = "terraform-provider-gns3/" + p.version
	// An unknown open_closed_projects keeps its default (true): it never
	// decides whether the server is contacted.
	openClosed := true
	if !m.OpenClosedProjects.IsNull() && !m.OpenClosedProjects.IsUnknown() {
		openClosed = m.OpenClosedProjects.ValueBool()
	}

	// Building the client makes no network call. The gate checks the server
	// version once, before the first request that needs the server.
	c := p.newClient(cfg)
	where := describeAddress(cfg, m, os.Getenv)
	gate := &serverGate{client: c, where: where, unknown: unknownArgs(m)}
	if g, ok := c.(gns3.Gated); ok {
		g.SetPreflight(gate.check)
	}
	if len(gate.unknown) == 0 {
		// One warning, never an error, when nothing answers yet: the server
		// may be created later in this same apply.
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err := c.GetVersion(probeCtx)
		cancel()
		if err != nil {
			resp.Diagnostics.AddWarning("GNS3 server does not answer",
				fmt.Sprintf("Nothing answered GET /v2/version at %s: %v\n\nPlanning does not need the server, so this is only a warning. "+
					"An operation that needs the server fails until it answers (for example, when the server is created in the same apply, "+
					"after it is up).", where, err))
		}
	}
	data := &providerClient{Client: c, opener: newProjectOpener(c, openClosed)}
	resp.ResourceData = data
	resp.DataSourceData = data
	// Actions, list resources and functions: see actions_provider.go, list_provider.go and functions_provider.go.
	resp.ActionData = data
	resp.ListResourceData = data
}

func (p *gns3Provider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewProjectResource,
		NewNodeResource,
		NewEthernetSwitchResource,
		NewNatResource,
		NewCloudResource,
		NewQemuResource,
		NewLinkResource,
		NewDrawingResource,
		NewImageResource,
		NewTemplateResource,
	}
}

func (p *gns3Provider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewTemplateDataSource,
		NewComputeDataSource,
		NewProjectDataSource,
		NewVersionDataSource,
		NewImageDataSource,
	}
}

// clientFrom extracts the client handed over by Configure. data is nil
// before Configure runs (validation); callers then return without error.
func clientFrom(data any, diags *diag.Diagnostics) gns3.Client {
	if data == nil {
		return nil
	}
	c, ok := data.(gns3.Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("expected gns3.Client, got %T. This is a provider bug.", data))
		return nil
	}
	return c
}

// splitImportID splits "<a>/<b>" import IDs.
func splitImportID(id, want string, diags *diag.Diagnostics) (string, string, bool) {
	parts := strings.Split(id, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		diags.AddError("Invalid import ID", fmt.Sprintf("import ID %q must be %s.", id, want))
		return "", "", false
	}
	return parts[0], parts[1], true
}

// explainMissing is called when a node or link GET returns 404. A closed
// project hides its nodes and links, so a 404 there is not proof the object
// is gone; that case is an error instead of a silent removal from state.
// It returns true when the object really is gone.
func explainMissing(ctx context.Context, c gns3.Client, projectID, what string, diags *diag.Diagnostics) bool {
	p, err := c.GetProject(ctx, projectID)
	if gns3.IsNotFound(err) {
		return true
	}
	if err != nil {
		diags.AddError(fmt.Sprintf("Error reading GNS3 project for %s", what), err.Error())
		return false
	}
	if p.Status == "closed" {
		diags.AddError(fmt.Sprintf("GNS3 project %s is closed", projectID),
			fmt.Sprintf("The %s could not be read because project %q (%s) is closed. Open it in GNS3, "+
				"or set open_closed_projects = true on the provider so it opens the project itself.", what, p.Name, projectID))
		return false
	}
	return true
}

func stringOrNull(s *string) types.String {
	if s == nil {
		return types.StringNull()
	}
	return types.StringValue(*s)
}

func knownString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func knownInt64(v types.Int64) *int64 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	i := v.ValueInt64()
	return &i
}

func knownBool(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}
