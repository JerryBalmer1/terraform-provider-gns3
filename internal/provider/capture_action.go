package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// captureAction is gns3_start_capture and gns3_stop_capture: packet capture
// on one link, through POST .../links/{link_id}/start_capture and
// .../stop_capture (docs/api-drift.md, "Packet capture, drawings and the
// dynamips private config (2.2.61)").
type captureAction struct {
	client gns3.Client
	start  bool
}

var (
	_ action.Action              = (*captureAction)(nil)
	_ action.ActionWithConfigure = (*captureAction)(nil)
)

type stopCaptureModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	LinkID    types.String `tfsdk:"link_id"`
}

type captureActionModel struct {
	stopCaptureModel
	CaptureFileName types.String `tfsdk:"capture_file_name"`
	DataLinkType    types.String `tfsdk:"data_link_type"`
}

func NewStartCaptureAction() action.Action { return &captureAction{start: true} }
func NewStopCaptureAction() action.Action  { return &captureAction{} }

func (a *captureAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	if a.start {
		resp.TypeName = req.ProviderTypeName + "_start_capture"
		return
	}
	resp.TypeName = req.ProviderTypeName + "_stop_capture"
}

func (a *captureAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"project_id": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "ID of the project that holds the link. A closed project is opened first when the provider's `open_closed_projects` is true (the default) and the project's `auto_start` is false.",
		},
		"link_id": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "ID of the link to " + map[bool]string{true: "capture", false: "stop capturing"}[a.start] + ", for example `gns3_link.pc1_pc2.link_id`.",
		},
	}
	desc := "Stops the packet capture on a GNS3 link with `POST /v2/projects/{project_id}/links/{link_id}/stop_capture`. " +
		"It is idempotent, as the server is: stopping a link that is not capturing succeeds. GNS3 keeps the capture " +
		"file name and path on the link after a stop. The action changes no state and has no outputs."
	if a.start {
		desc = "Starts a packet capture on a GNS3 link with `POST /v2/projects/{project_id}/links/{link_id}/start_capture`. " +
			"**A device on the link must be running.** GNS3 answers 409 \"Cannot capture because there is no running device on this link\" " +
			"while both ends are stopped, and the action passes that error through with one extra line telling you to run " +
			"`gns3_start_nodes` first. The action never starts nodes itself: list `gns3_start_nodes` before it in the same " +
			"`action_trigger`, or invoke it separately. Starting a capture that is already running is also a 409 from the server.\n\n" +
			"The capture file is written on the machine the GNS3 server runs on, under `<project dir>/project-files/captures/`. " +
			"Read its name and path from `gns3_link` (`capture_file_name`, `capture_file_path`) after a refresh. " +
			"The action changes no state and has no outputs."
		attrs["capture_file_name"] = schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: "Name of the capture file. When unset the server picks one.",
		}
		attrs["data_link_type"] = schema.StringAttribute{
			Optional: true,
			MarkdownDescription: "Link type written to the pcap header, one of `" + joinTicks(gns3.CaptureDataLinkTypes) +
				"`. When unset the server decides from the link (`DLT_EN10MB` for Ethernet).",
			Validators: []validator.String{stringvalidator.OneOf(gns3.CaptureDataLinkTypes...)},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: desc + "\n\nActions need Terraform 1.14 or later. Invoke it from a resource's " +
			"`lifecycle { action_trigger { ... } }` block or with `terraform apply -invoke=action.gns3_" +
			map[bool]string{true: "start", false: "stop"}[a.start] + "_capture.<name>`.",
		Attributes: attrs,
	}
}

func (a *captureAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	a.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

// noRunningDevice reports whether err is the 409 start_capture answers while
// no node on the link is running.
func noRunningDevice(err error) bool {
	var apiErr *gns3.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict &&
		strings.Contains(apiErr.Message, "no running device")
}

func (a *captureAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var m captureActionModel
	if a.start {
		resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	} else {
		resp.Diagnostics.Append(req.Config.Get(ctx, &m.stopCaptureModel)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, linkID := m.ProjectID.ValueString(), m.LinkID.ValueString()
	verb := "the stop_capture action"
	if a.start {
		verb = "the start_capture action"
	}
	if err := openerOf(a.client).ensureOpen(ctx, projectID, verb, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Error opening GNS3 project for packet capture", err.Error())
		return
	}

	if !a.start {
		l, err := a.client.StopCapture(ctx, projectID, linkID)
		if err != nil {
			resp.Diagnostics.AddError("Error stopping GNS3 packet capture", err.Error())
			return
		}
		sendProgress(resp, fmt.Sprintf("stopped capture on link %s in project %s (capturing: %t)", linkID, projectID, l.Capturing))
		return
	}

	l, err := a.client.StartCapture(ctx, projectID, linkID, gns3.CaptureStartRequest{
		CaptureFileName: m.CaptureFileName.ValueString(), DataLinkType: m.DataLinkType.ValueString(),
	})
	if err != nil {
		detail := err.Error()
		if noRunningDevice(err) {
			detail += "\nNo device on this link is running, and this action never starts nodes: run gns3_start_nodes first " +
				"(for example earlier in the same action_trigger)."
		}
		resp.Diagnostics.AddError("Error starting GNS3 packet capture", detail)
		return
	}
	file := ""
	if l.CaptureFilePath != nil {
		file = " into " + *l.CaptureFilePath
	}
	sendProgress(resp, fmt.Sprintf("started capture on link %s in project %s%s", linkID, projectID, file))
}
