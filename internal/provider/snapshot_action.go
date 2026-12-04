package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// snapshotAction is gns3_snapshot: create a project snapshot, or restore or
// delete one by name.
type snapshotAction struct {
	client gns3.Client
}

var (
	_ action.Action              = (*snapshotAction)(nil)
	_ action.ActionWithConfigure = (*snapshotAction)(nil)

	_ action.ActionWithValidateConfig = (*snapshotAction)(nil)
)

type snapshotActionModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	Restore   types.Bool   `tfsdk:"restore"`
	Delete    types.Bool   `tfsdk:"delete"`
}

func NewSnapshotAction() action.Action { return &snapshotAction{} }

func (a *snapshotAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_snapshot"
}

func (a *snapshotAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates a snapshot of a GNS3 project, or restores or deletes one by name. " +
			"With `restore` and `delete` both false (the default) it calls `POST /v2/projects/{project_id}/snapshots` with `name`. " +
			"With `restore = true` it lists the project's snapshots, picks the one called `name` and calls " +
			"`POST /v2/projects/{project_id}/snapshots/{snapshot_id}/restore`. With `delete = true` it picks the snapshot " +
			"the same way and calls `DELETE /v2/projects/{project_id}/snapshots/{snapshot_id}`. Restore and delete fail " +
			"when no snapshot or more than one snapshot has that name. The action changes no state and has no outputs.\n\n" +
			"Actions need Terraform 1.14 or later. Invoke it from a resource's `lifecycle { action_trigger { ... } }` " +
			"block or with `terraform apply -invoke=action.gns3_snapshot.<name>`.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the project to snapshot, restore or delete from. A closed project is opened first when the provider's `open_closed_projects` is true (the default) and the project's `auto_start` is false.",
			},
			"name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Snapshot name. GNS3 does not require names to be unique, but a restore or delete " +
					"needs exactly one snapshot with this name.",
			},
			"restore": schema.BoolAttribute{
				Optional: true,
				MarkdownDescription: "`false` (default) does not restore. `true` restores the " +
					"existing snapshot called `name`, replacing the project's current topology. On GNS3 2.2.61 a " +
					"restore leaves every node stopped (node IDs are kept); start them again with `gns3_start_nodes`. " +
					"Cannot be combined with `delete = true`.",
			},
			"delete": schema.BoolAttribute{
				Optional: true,
				MarkdownDescription: "`false` (default) does not delete. `true` deletes the one snapshot called `name`; " +
					"it is an error when there is none or more than one, so a repeated run fails once the snapshot is gone. " +
					"Cannot be combined with `restore = true`.",
			},
		},
	}
}

func (a *snapshotAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	a.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (a *snapshotAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var m snapshotActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, name := m.ProjectID.ValueString(), m.Name.ValueString()
	if err := openerOf(a.client).ensureOpen(ctx, projectID, "the snapshot action", &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Error opening GNS3 project for snapshot", err.Error())
		return
	}

	restore, del := m.Restore.ValueBool(), m.Delete.ValueBool()
	if !restore && !del {
		s, err := a.client.CreateSnapshot(ctx, projectID, name)
		if err != nil {
			resp.Diagnostics.AddError("Error creating GNS3 snapshot", err.Error())
			return
		}
		sendProgress(resp, fmt.Sprintf("created snapshot %q (%s) in project %s", name, s.SnapshotID, projectID))
		return
	}

	verb := "restore"
	if del {
		verb = "delete"
	}
	snaps, err := a.client.ListSnapshots(ctx, projectID)
	if err != nil {
		resp.Diagnostics.AddError("Error listing GNS3 snapshots", err.Error())
		return
	}
	var ids []string
	for _, s := range snaps {
		if s.Name == name {
			ids = append(ids, s.SnapshotID)
		}
	}
	switch len(ids) {
	case 0:
		resp.Diagnostics.AddError("GNS3 snapshot not found",
			fmt.Sprintf("Project %s has no snapshot named %q, so there is nothing to %s.", projectID, name, verb))
		return
	case 1:
	default:
		resp.Diagnostics.AddError("GNS3 snapshot name is ambiguous",
			fmt.Sprintf("Project %s has %d snapshots named %q (%s). Delete all but one in GNS3, then %s again.",
				projectID, len(ids), name, strings.Join(ids, ", "), verb))
		return
	}
	if del {
		if err := a.client.DeleteSnapshot(ctx, projectID, ids[0]); err != nil {
			resp.Diagnostics.AddError("Error deleting GNS3 snapshot", err.Error())
			return
		}
		sendProgress(resp, fmt.Sprintf("deleted snapshot %q (%s) in project %s", name, ids[0], projectID))
		return
	}
	if err := a.client.RestoreSnapshot(ctx, projectID, ids[0]); err != nil {
		resp.Diagnostics.AddError("Error restoring GNS3 snapshot", err.Error())
		return
	}
	sendProgress(resp, fmt.Sprintf("restored snapshot %q (%s) in project %s", name, ids[0], projectID))
}

// ValidateConfig refuses restore and delete together at plan time. Either one
// may be set to false, or be unknown until apply, without a conflict.
func (a *snapshotAction) ValidateConfig(ctx context.Context, req action.ValidateConfigRequest, resp *action.ValidateConfigResponse) {
	var m snapshotActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if m.Restore.ValueBool() && m.Delete.ValueBool() {
		resp.Diagnostics.AddError("restore and delete conflict",
			"gns3_snapshot cannot restore and delete in one invocation: set only one of restore and delete to true.")
	}
}
