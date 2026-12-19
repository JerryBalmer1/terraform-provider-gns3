package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	fwpath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// Enums the 2.2.61 compute reports for qemu nodes (docs/api-drift.md, "Typed
// node resources").
var (
	qemuPlatforms = []string{
		"aarch64", "alpha", "arm", "cris", "i386", "lm32", "m68k", "microblaze", "microblazeel", "mips", "mips64",
		"mips64el", "mipsel", "moxie", "or32", "ppc", "ppc64", "ppcemb", "s390x", "sh4", "sh4eb", "sparc", "sparc64",
		"tricore", "unicore32", "x86_64", "xtensa", "xtensaeb",
	}
	qemuBootPriorities    = []string{"c", "d", "n", "cn", "cd", "dn", "dc", "nc", "nd"}
	qemuOnClose           = []string{"power_off", "shutdown_signal", "save_vm_state"}
	qemuProcessPriorities = []string{"realtime", "very high", "high", "normal", "low", "very low"}
	qemuMACAddress        = regexp.MustCompile(`^([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}$`)
	qemuBinaryName        = regexp.MustCompile(`^qemu-system-(.+?)w?(?:\.exe)?$`)
)

type qemuModel struct {
	nodeCommon
	QemuPath         types.String `tfsdk:"qemu_path"`
	Platform         types.String `tfsdk:"platform"`
	RAM              types.Int64  `tfsdk:"ram"`
	CPUs             types.Int64  `tfsdk:"cpus"`
	Adapters         types.Int64  `tfsdk:"adapters"`
	AdapterType      types.String `tfsdk:"adapter_type"`
	MACAddress       types.String `tfsdk:"mac_address"`
	Options          types.String `tfsdk:"options"`
	BootPriority     types.String `tfsdk:"boot_priority"`
	OnClose          types.String `tfsdk:"on_close"`
	ProcessPriority  types.String `tfsdk:"process_priority"`
	CPUThrottling    types.Int64  `tfsdk:"cpu_throttling"`
	KernelImage      types.String `tfsdk:"kernel_image"`
	KernelCommand    types.String `tfsdk:"kernel_command_line"`
	Initrd           types.String `tfsdk:"initrd"`
	BiosImage        types.String `tfsdk:"bios_image"`
	CdromImage       types.String `tfsdk:"cdrom_image"`
	HdaDiskImage     types.String `tfsdk:"hda_disk_image"`
	HdaDiskInterface types.String `tfsdk:"hda_disk_interface"`
	HdbDiskImage     types.String `tfsdk:"hdb_disk_image"`
	HdbDiskInterface types.String `tfsdk:"hdb_disk_interface"`
	HdcDiskImage     types.String `tfsdk:"hdc_disk_image"`
	HdcDiskInterface types.String `tfsdk:"hdc_disk_interface"`
	HddDiskImage     types.String `tfsdk:"hdd_disk_image"`
	HddDiskInterface types.String `tfsdk:"hdd_disk_interface"`
	LegacyNetworking types.Bool   `tfsdk:"legacy_networking"`
	ReplicateState   types.Bool   `tfsdk:"replicate_network_connection_state"`
	UEFI             types.Bool   `tfsdk:"uefi"`
	TPM              types.Bool   `tfsdk:"tpm"`
	Usage            types.String `tfsdk:"usage"`
}

// qemuFields lists every typed property by its GNS3 key, for create, update
// and read-back alike. Exactly one of str, num and flag is set per entry.
var qemuFields = []struct {
	key  string
	str  func(*qemuModel) *types.String
	num  func(*qemuModel) *types.Int64
	flag func(*qemuModel) *types.Bool
}{
	{key: "qemu_path", str: func(m *qemuModel) *types.String { return &m.QemuPath }},
	{key: "platform", str: func(m *qemuModel) *types.String { return &m.Platform }},
	{key: "ram", num: func(m *qemuModel) *types.Int64 { return &m.RAM }},
	{key: "cpus", num: func(m *qemuModel) *types.Int64 { return &m.CPUs }},
	{key: "adapters", num: func(m *qemuModel) *types.Int64 { return &m.Adapters }},
	{key: "adapter_type", str: func(m *qemuModel) *types.String { return &m.AdapterType }},
	{key: "mac_address", str: func(m *qemuModel) *types.String { return &m.MACAddress }},
	{key: "options", str: func(m *qemuModel) *types.String { return &m.Options }},
	{key: "boot_priority", str: func(m *qemuModel) *types.String { return &m.BootPriority }},
	{key: "on_close", str: func(m *qemuModel) *types.String { return &m.OnClose }},
	{key: "process_priority", str: func(m *qemuModel) *types.String { return &m.ProcessPriority }},
	{key: "cpu_throttling", num: func(m *qemuModel) *types.Int64 { return &m.CPUThrottling }},
	{key: "kernel_image", str: func(m *qemuModel) *types.String { return &m.KernelImage }},
	{key: "kernel_command_line", str: func(m *qemuModel) *types.String { return &m.KernelCommand }},
	{key: "initrd", str: func(m *qemuModel) *types.String { return &m.Initrd }},
	{key: "bios_image", str: func(m *qemuModel) *types.String { return &m.BiosImage }},
	{key: "cdrom_image", str: func(m *qemuModel) *types.String { return &m.CdromImage }},
	{key: "hda_disk_image", str: func(m *qemuModel) *types.String { return &m.HdaDiskImage }},
	{key: "hda_disk_interface", str: func(m *qemuModel) *types.String { return &m.HdaDiskInterface }},
	{key: "hdb_disk_image", str: func(m *qemuModel) *types.String { return &m.HdbDiskImage }},
	{key: "hdb_disk_interface", str: func(m *qemuModel) *types.String { return &m.HdbDiskInterface }},
	{key: "hdc_disk_image", str: func(m *qemuModel) *types.String { return &m.HdcDiskImage }},
	{key: "hdc_disk_interface", str: func(m *qemuModel) *types.String { return &m.HdcDiskInterface }},
	{key: "hdd_disk_image", str: func(m *qemuModel) *types.String { return &m.HddDiskImage }},
	{key: "hdd_disk_interface", str: func(m *qemuModel) *types.String { return &m.HddDiskInterface }},
	{key: "legacy_networking", flag: func(m *qemuModel) *types.Bool { return &m.LegacyNetworking }},
	{key: "replicate_network_connection_state", flag: func(m *qemuModel) *types.Bool { return &m.ReplicateState }},
	{key: "uefi", flag: func(m *qemuModel) *types.Bool { return &m.UEFI }},
	{key: "tpm", flag: func(m *qemuModel) *types.Bool { return &m.TPM }},
	{key: "usage", str: func(m *qemuModel) *types.String { return &m.Usage }},
}

// NewQemuResource is the gns3_qemu resource.
func NewQemuResource() resource.Resource {
	return &typedNodeResource[qemuModel]{kind: &qemuKind}
}

func qemuStr(desc string, v ...validator.String) schema.StringAttribute {
	return schema.StringAttribute{
		Optional: true, Computed: true, MarkdownDescription: desc, Validators: v,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
}

func qemuNum(desc string, v ...validator.Int64) schema.Int64Attribute {
	return schema.Int64Attribute{
		Optional: true, Computed: true, MarkdownDescription: desc, Validators: v,
		PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

func qemuFlag(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional: true, Computed: true, MarkdownDescription: desc,
		PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func qemuDisk(letter string) (schema.StringAttribute, schema.StringAttribute) {
	img := qemuStr("Disk image for `hd" + letter + "`: the file name of an image on the GNS3 server (see `gns3_image`). " +
		"The server refuses a name it does not have (HTTP 409 `The image ... is missing`). Empty when unset.")
	iface := qemuStr("Interface `hd" + letter + "` is attached with, for example `ide`, `sata`, `scsi` or `virtio`. The server default (`none`) when unset; the server does not check the value.")
	return img, iface
}

var qemuKind = func() typedNodeKind[qemuModel] {
	attrs := map[string]schema.Attribute{
		"qemu_path": qemuStr("Path of the QEMU binary on the GNS3 server, for example `/usr/bin/qemu-system-x86_64`. " +
			"Set this or `platform`; with only `platform` the server picks its own `qemu-system-<platform>` binary and `qemu_path` shows the path it chose. " +
			"The server finds the binary by file name and may answer with another directory (a `C:\\...` path on a Windows server); " +
			"the provider keeps the value you wrote while the file name matches. Changing it changes `platform` to the platform in the file name."),
		"platform": qemuStr("QEMU platform, one of `"+joinTicks(qemuPlatforms)+"`. Set this or `qemu_path`. "+
			"Taken from the binary's file name when only `qemu_path` is set. Changing it makes the server choose another binary, so `qemu_path` changes with it unless you set both. "+
			"When both are set, the platform in `qemu_path`'s file name (`qemu-system-<platform>`) must be this one.",
			stringvalidator.OneOf(qemuPlatforms...)),
		"ram":  qemuNum("RAM in MiB, at least 1. The server default (`256`) when unset.", int64validator.AtLeast(1)),
		"cpus": qemuNum("Number of virtual CPUs, at least 1. The server default (`1`) when unset.", int64validator.AtLeast(1)),
		"adapters": qemuNum("Number of network adapters, 0 to 275. The server default (`1`) when unset. `ports` has one entry per adapter, each on its own `adapter_number`.",
			int64validator.Between(0, 275)),
		"adapter_type": qemuStr("Network adapter model, for example `e1000` or `virtio-net-pci`. The server default (`e1000`) when unset; the server does not check the value."),
		"mac_address": qemuStr("MAC address of the first adapter, `aa:bb:cc:dd:ee:ff`; the next adapters count up from it. The server makes one up when unset.",
			stringvalidator.RegexMatches(qemuMACAddress, "must be a MAC address like 0c:00:00:00:00:00")),
		"options": qemuStr("Additional arguments for the QEMU command line. Empty when unset."),
		"boot_priority": qemuStr("Boot order: one of `"+joinTicks(qemuBootPriorities)+"` (`c` disk, `d` CD-ROM, `n` network). The server default (`c`) when unset.",
			stringvalidator.OneOf(qemuBootPriorities...)),
		"on_close": qemuStr("What happens to a running VM when the project is closed: one of `"+joinTicks(qemuOnClose)+"`. The server default (`power_off`) when unset.",
			stringvalidator.OneOf(qemuOnClose...)),
		"process_priority": qemuStr("Priority of the QEMU process: one of `"+joinTicks(qemuProcessPriorities)+"`. The server default (`low`) when unset.",
			stringvalidator.OneOf(qemuProcessPriorities...)),
		"cpu_throttling":                     qemuNum("CPU throttling in percent, 0 to 800. The server default (`0`, off) when unset.", int64validator.Between(0, 800)),
		"kernel_image":                       qemuStr("Kernel image file name on the GNS3 server for a direct kernel boot. Empty when unset."),
		"kernel_command_line":                qemuStr("Kernel command line for a direct kernel boot. Empty when unset."),
		"initrd":                             qemuStr("Initial RAM disk file name on the GNS3 server for a direct kernel boot. Empty when unset."),
		"bios_image":                         qemuStr("BIOS image file name on the GNS3 server. Empty when unset."),
		"cdrom_image":                        qemuStr("CD-ROM image (ISO) file name on the GNS3 server. The server refuses a name it does not have. Empty when unset."),
		"legacy_networking":                  qemuFlag("Use QEMU's legacy `-net` networking. The server default (`false`) when unset."),
		"replicate_network_connection_state": qemuFlag("Replicate a link's up or down state into the VM. The server default (`true`) when unset."),
		"uefi":                               qemuFlag("Boot with UEFI firmware. The server default (`false`) when unset."),
		"tpm":                                qemuFlag("Attach a virtual TPM. The server default (`false`) when unset."),
		"usage":                              qemuStr("Free-text usage note for the node. Empty when unset."),
	}
	for _, l := range []string{"a", "b", "c", "d"} {
		img, iface := qemuDisk(l)
		attrs["hd"+l+"_disk_image"] = img
		attrs["hd"+l+"_disk_interface"] = iface
	}
	return typedNodeKind[qemuModel]{
		resourceName: "qemu",
		description: "A QEMU virtual machine node. Use it to run a VM from a disk image on the GNS3 server, with the settings a lab author " +
			"sets (CPU, RAM, network adapters, disk images, boot order) as attributes checked at plan time.\n\n" +
			"`gns3_node` is the catch-all for everything else: any node type, a node made from a template, and any setting this resource does not model " +
			"(for example `custom_adapters`, the `*_md5sum` fields and `create_config_disk`). A property that is not an attribute here cannot be reached " +
			"from this resource; use `gns3_node` with `node_type = \"qemu\"` for it.\n\n" +
			"Every attribute but `name` and `project_id` is optional, and a server default you leave unset is not drift: the attribute shows what the server chose. " +
			"Set `platform` or `qemu_path`; the server cannot create the node without one. " +
			"Every setting here is changed in place; `ports` and `console` are re-read after a change that can alter them. " +
			"There is no `startup_config`: GNS3 2.2 config disks do not work on Windows computes (see `gns3_node`).\n\n" +
			"**Not supported on GNS3 3.x.** The 3.0.6 test container has no QEMU (a qemu node create is HTTP 409 `QEMU binary 'qemu-system-None' cannot be found`), " +
			"so what a 3.x server accepts and returns for a qemu node was never seen and this resource fails there with an error that says so. " +
			"Use `gns3_node` with `node_type = \"qemu\"`. (`docs/api-drift-v3.md`, \"Typed nodes\".)",
		attributes: attrs,
		common:     func(m *qemuModel) *nodeCommon { return &m.nodeCommon },
		validate:   validateQemu,
		createProps: func(plan *qemuModel, _ *diag.Diagnostics) map[string]json.RawMessage {
			return qemuProps(plan, nil)
		},
		updateProps: func(plan, state *qemuModel, _ *diag.Diagnostics) map[string]json.RawMessage {
			return qemuProps(plan, state)
		},
		fill:       fillQemu,
		modifyPlan: modifyQemuPlan,
	}
}()

// qemuProps returns the properties that are known in plan and, when state is
// not nil, differ from it.
func qemuProps(plan, state *qemuModel) map[string]json.RawMessage {
	props := map[string]json.RawMessage{}
	for _, f := range qemuFields {
		switch {
		case f.str != nil:
			if v := knownString(*f.str(plan)); v != nil && (state == nil || !f.str(plan).Equal(*f.str(state))) {
				props[f.key] = rawJSON(*v)
			}
		case f.num != nil:
			if v := knownInt64(*f.num(plan)); v != nil && (state == nil || !f.num(plan).Equal(*f.num(state))) {
				props[f.key] = rawJSON(*v)
			}
		case f.flag != nil:
			if v := knownBool(*f.flag(plan)); v != nil && (state == nil || !f.flag(plan).Equal(*f.flag(state))) {
				props[f.key] = rawJSON(*v)
			}
		}
	}
	return props
}

// sameQemuBinary reports whether two qemu_path values name the same file,
// ignoring the directory (the server finds the binary by file name) and case.
func sameQemuBinary(a, b string) bool {
	return qemuBaseName(a) == qemuBaseName(b)
}

func qemuBaseName(p string) string {
	return strings.ToLower(path.Base(strings.ReplaceAll(p, "\\", "/")))
}

// platformOfBinary is the platform in a qemu-system-<platform>[w][.exe] file
// name, or "" when the name does not follow that pattern.
func platformOfBinary(p string) string {
	m := qemuBinaryName.FindStringSubmatch(qemuBaseName(p))
	if m == nil {
		return ""
	}
	return m[1]
}

func validateQemu(cfg *qemuModel, diags *diag.Diagnostics) {
	if cfg.QemuPath.IsUnknown() || cfg.Platform.IsUnknown() {
		return
	}
	if cfg.QemuPath.IsNull() && cfg.Platform.IsNull() {
		diags.AddAttributeError(fwpath.Root("platform"), "platform or qemu_path is required",
			"GNS3 cannot create a QEMU node without knowing which binary to run: the server answers HTTP 409 "+
				"\"QEMU binary path qemu-system-Nonew.exe is not found in the path\". Set platform (the server picks its qemu-system-<platform>) or qemu_path.")
		return
	}
	if cfg.QemuPath.IsNull() || cfg.Platform.IsNull() {
		return
	}
	if want := platformOfBinary(cfg.QemuPath.ValueString()); want != "" && want != cfg.Platform.ValueString() {
		diags.AddAttributeError(fwpath.Root("platform"), "platform does not match qemu_path",
			fmt.Sprintf("qemu_path %q is the %s binary but platform is %q. The server takes one from the other and ignores the disagreement, "+
				"so one of them would not be what you wrote. Set only one of them, or make them agree.", cfg.QemuPath.ValueString(), want, cfg.Platform.ValueString()))
	}
}

func fillQemu(m *qemuModel, n *gns3.Node, diags *diag.Diagnostics) {
	for _, f := range qemuFields {
		raw, present := n.Properties[f.key]
		switch {
		case f.str != nil:
			dst := f.str(m)
			var s *string
			if present {
				if err := json.Unmarshal(raw, &s); err != nil {
					diags.AddError("Error reading GNS3 qemu properties", fmt.Sprintf("properties.%s: %v", f.key, err))
					continue
				}
			}
			switch {
			case s == nil:
				*dst = types.StringNull()
			case f.key == "qemu_path" && !dst.IsNull() && !dst.IsUnknown() && sameQemuBinary(dst.ValueString(), *s):
				// The server answers with its own directory; keep what was written.
			default:
				*dst = types.StringValue(*s)
			}
		case f.num != nil:
			dst := f.num(m)
			var v *int64
			if present {
				if err := json.Unmarshal(raw, &v); err != nil {
					diags.AddError("Error reading GNS3 qemu properties", fmt.Sprintf("properties.%s: %v", f.key, err))
					continue
				}
			}
			if v == nil {
				*dst = types.Int64Null()
			} else {
				*dst = types.Int64Value(*v)
			}
		case f.flag != nil:
			dst := f.flag(m)
			var v *bool
			if present {
				if err := json.Unmarshal(raw, &v); err != nil {
					diags.AddError("Error reading GNS3 qemu properties", fmt.Sprintf("properties.%s: %v", f.key, err))
					continue
				}
			}
			if v == nil {
				*dst = types.BoolNull()
			} else {
				*dst = types.BoolValue(*v)
			}
		}
	}
}

// modifyQemuPlan marks what an in-place change can alter as unknown: the
// server derives platform from qemu_path and chooses qemu_path from platform,
// and the number of adapters sets the ports.
func modifyQemuPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, plan, state *qemuModel) (bool, bool) {
	var cfg qemuModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return false, false
	}
	if cfg.Platform.IsNull() && !cfg.QemuPath.IsNull() && !plan.QemuPath.Equal(state.QemuPath) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, fwpath.Root("platform"), types.StringUnknown())...)
	}
	if cfg.QemuPath.IsNull() && !cfg.Platform.IsNull() && !plan.Platform.Equal(state.Platform) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, fwpath.Root("qemu_path"), types.StringUnknown())...)
	}
	// Other node-level changes (a VNC console has its own port) are handled by
	// the console_type check in typedNodeResource.ModifyPlan.
	return !plan.Adapters.Equal(state.Adapters), false
}
