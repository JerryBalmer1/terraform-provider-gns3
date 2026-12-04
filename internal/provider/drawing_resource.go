package provider

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

var (
	_ resource.Resource                = (*drawingResource)(nil)
	_ resource.ResourceWithConfigure   = (*drawingResource)(nil)
	_ resource.ResourceWithImportState = (*drawingResource)(nil)
	_ resource.ResourceWithIdentity    = (*drawingResource)(nil)
)

// NewDrawingResource is the gns3_drawing resource.
func NewDrawingResource() resource.Resource { return &drawingResource{} }

type drawingResource struct{ client gns3.Client }

type drawingResourceModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	SVG       types.String `tfsdk:"svg"`
	X         types.Int64  `tfsdk:"x"`
	Y         types.Int64  `tfsdk:"y"`
	Z         types.Int64  `tfsdk:"z"`
	Rotation  types.Int64  `tfsdk:"rotation"`
	Locked    types.Bool   `tfsdk:"locked"`
	DrawingID types.String `tfsdk:"drawing_id"`
}

// drawingIdentityModel is the gns3_drawing resource identity.
type drawingIdentityModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	DrawingID types.String `tfsdk:"drawing_id"`
}

// svgValidator checks that a value is SVG, loosely: after any XML
// declaration, comments, processing instructions and a doctype, the first
// element is `svg`. 2.2.61 replaces anything else with "<svg></svg>" (probed:
// docs/api-drift.md, "Packet capture, drawings and the dynamips private
// config (2.2.61)"), which could never plan clean. A value unknown at plan
// time is skipped. Well-formedness after the root element is not checked.
type svgValidator struct{}

func (svgValidator) Description(context.Context) string { return "value must be an SVG document" }
func (svgValidator) MarkdownDescription(ctx context.Context) string {
	return "value must be an SVG document (an `svg` root element)"
}

func (svgValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if why := checkSVG(req.ConfigValue.ValueString()); why != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "svg is not SVG",
			why+" GNS3 would replace the value with \"<svg></svg>\", and the resource could never plan clean.")
	}
}

// checkSVG returns why s is not an SVG document, "" when its root element is
// svg.
func checkSVG(s string) string {
	d := xml.NewDecoder(strings.NewReader(s))
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		tok, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "The value has no svg element."
			}
			return fmt.Sprintf("The value is not XML (%v).", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "svg" {
				return fmt.Sprintf("The root element is <%s>, not <svg>.", t.Name.Local)
			}
			return ""
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" {
				return "The value starts with text, not an <svg> element."
			}
		}
	}
}

func (r *drawingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_drawing"
}

func (r *drawingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	const defaults = " Default from GNS3 2.2.61 ([drawing docs](https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawings.html), probed in `docs/api-drift.md`)."
	resp.Schema = schema.Schema{
		MarkdownDescription: "A drawing on a GNS3 project's canvas: an SVG shape or text label, such as a box around a " +
			"group of nodes or a caption. Create, update (all fields in place), delete and import are supported. " +
			"Destroying a locked drawing unlocks it first, because GNS3 refuses to delete a locked drawing.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Project UUID. Changing it replaces the drawing.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"svg": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "The drawing as an SVG document, for example `<svg height=\"60\" width=\"200\"><text>Core</text></svg>`. " +
					"It is stored and read back byte for byte, so keep it in a file with `file(\"${path.module}/box.svg\")` if it is long. " +
					"A value that is not SVG is refused at plan time (loose check: the first element must be `svg`), because GNS3 " +
					"would replace it with `<svg></svg>`.",
				Validators: []validator.String{svgValidator{}},
			},
			"x": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(0),
				MarkdownDescription: "X position on the canvas (negative values are stored)." + defaults,
			},
			"y": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(0),
				MarkdownDescription: "Y position on the canvas (negative values are stored)." + defaults,
			},
			"z": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(2),
				MarkdownDescription: "Stacking order: higher values draw on top (negative values are stored)." + defaults,
			},
			"rotation": schema.Int64Attribute{
				Optional: true, Computed: true, Default: int64default.StaticInt64(0),
				MarkdownDescription: "Rotation in degrees, 0 to 360." + defaults,
				Validators:          []validator.Int64{int64validator.Between(0, 360)},
			},
			"locked": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				MarkdownDescription: "Whether the drawing is locked in the GNS3 GUI (it cannot be moved there)." + defaults,
			},
			"drawing_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Drawing UUID assigned by the server.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *drawingResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"project_id": identityschema.StringAttribute{RequiredForImport: true, Description: "UUID of the project that holds the drawing."},
			"drawing_id": identityschema.StringAttribute{RequiredForImport: true, Description: "Drawing UUID."},
		},
	}
}

func (r *drawingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func setDrawingIdentity(ctx context.Context, id *tfsdk.ResourceIdentity, m drawingResourceModel, diags *diag.Diagnostics) {
	if id == nil {
		return
	}
	diags.Append(id.Set(ctx, drawingIdentityModel{ProjectID: m.ProjectID, DrawingID: m.DrawingID})...)
}

func (m *drawingResourceModel) fromAPI(d *gns3.Drawing) {
	m.ProjectID = types.StringValue(d.ProjectID)
	m.DrawingID = types.StringValue(d.DrawingID)
	m.SVG = types.StringValue(d.SVG)
	m.X, m.Y, m.Z = types.Int64Value(d.X), types.Int64Value(d.Y), types.Int64Value(d.Z)
	m.Rotation = types.Int64Value(d.Rotation)
	m.Locked = types.BoolValue(d.Locked)
}

func (m drawingResourceModel) toRequest() gns3.DrawingRequest {
	return gns3.DrawingRequest{
		SVG: knownString(m.SVG), X: knownInt64(m.X), Y: knownInt64(m.Y), Z: knownInt64(m.Z),
		Rotation: knownInt64(m.Rotation), Locked: knownBool(m.Locked),
	}
}

// checkSVGKept adds an error when the server stored a different svg than the
// one sent: the plan promised the configured value.
func checkSVGKept(sent types.String, got *gns3.Drawing, diags *diag.Diagnostics) {
	if sent.ValueString() != got.SVG {
		diags.AddAttributeError(path.Root("svg"), "GNS3 changed the svg",
			fmt.Sprintf("GNS3 stored a different svg than the one sent (it keeps SVG as written and replaces anything else with \"<svg></svg>\"). Sent: %q. Stored: %q.", sent.ValueString(), got.SVG))
	}
}

func (r *drawingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan drawingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID := plan.ProjectID.ValueString()
	var d *gns3.Drawing
	err := openerOf(r.client).retry(ctx, projectID, "a new drawing", &resp.Diagnostics, func() (e error) {
		d, e = r.client.CreateDrawing(ctx, projectID, plan.toRequest())
		return e
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating GNS3 drawing", err.Error())
		return
	}
	sent := plan.SVG
	plan.fromAPI(d)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	setDrawingIdentity(ctx, resp.Identity, plan, &resp.Diagnostics)
	checkSVGKept(sent, d, &resp.Diagnostics) // after the state is saved, so the drawing is tainted rather than lost
}

func (r *drawingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state drawingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, drawingID := state.ProjectID.ValueString(), state.DrawingID.ValueString()
	var d *gns3.Drawing
	err := openerOf(r.client).retry(ctx, projectID, "drawing "+drawingID, &resp.Diagnostics, func() (e error) {
		d, e = r.client.GetDrawing(ctx, projectID, drawingID)
		return e
	})
	if gns3.IsNotFound(err) {
		if explainMissing(ctx, r.client, projectID, "drawing "+drawingID, &resp.Diagnostics) {
			resp.State.RemoveResource(ctx)
		}
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading GNS3 drawing", err.Error())
		return
	}
	state.fromAPI(d)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	setDrawingIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
}

func (r *drawingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state drawingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, drawingID := state.ProjectID.ValueString(), state.DrawingID.ValueString()
	var d *gns3.Drawing
	err := openerOf(r.client).retry(ctx, projectID, "drawing "+drawingID, &resp.Diagnostics, func() (e error) {
		d, e = r.client.UpdateDrawing(ctx, projectID, drawingID, plan.toRequest())
		return e
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating GNS3 drawing", err.Error())
		return
	}
	sent := plan.SVG
	plan.fromAPI(d)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	setDrawingIdentity(ctx, resp.Identity, plan, &resp.Diagnostics)
	checkSVGKept(sent, d, &resp.Diagnostics)
}

func (r *drawingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state drawingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, drawingID := state.ProjectID.ValueString(), state.DrawingID.ValueString()
	what := "drawing " + drawingID
	unlocked := false
	// GNS3 refuses to delete a locked drawing (409), so unlock it first. The
	// state is fresh: destroy refreshes before it deletes.
	err := openerOf(r.client).retry(ctx, projectID, what, &resp.Diagnostics, func() error {
		if state.Locked.ValueBool() {
			if _, err := r.client.UpdateDrawing(ctx, projectID, drawingID, gns3.DrawingRequest{Locked: &unlocked}); err != nil {
				return err
			}
		}
		return r.client.DeleteDrawing(ctx, projectID, drawingID)
	})
	if err != nil && !gns3.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting GNS3 drawing", err.Error())
	}
}

// ImportState takes "<project_id>/<drawing_id>" (terraform import, or an
// import block's id) or an import block's identity.
func (r *drawingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var id drawingIdentityModel
	if req.ID == "" && req.Identity != nil {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &id)...)
	} else {
		projectID, drawingID, ok := splitImportID(req.ID, "<project_id>/<drawing_id>", &resp.Diagnostics)
		if !ok {
			return
		}
		id = drawingIdentityModel{ProjectID: types.StringValue(projectID), DrawingID: types.StringValue(drawingID)}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), id.ProjectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("drawing_id"), id.DrawingID)...)
	if resp.Identity != nil {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, id)...)
	}
}
