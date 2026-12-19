package provider

import (
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

type natModel struct {
	nodeCommon
}

// NewNatResource is the gns3_nat resource.
func NewNatResource() resource.Resource {
	return &typedNodeResource[natModel]{kind: &natKind}
}

// natKind has no type-specific attributes: a nat node takes only the common
// ones (docs/api-drift.md, "Typed node resources": the 2.2.61 compute rejects
// a ports_mapping on a nat node, so there is nothing else to set).
var natKind = typedNodeKind[natModel]{
	resourceName: "nat",
	description: "A NAT node, the built-in GNS3 node that connects a lab to the outside world through the GNS3 server's host " +
		"(Windows: the VMware `vmnet8` interface; Linux: `virbr0`; or the GNS3 VM). Use it to give a lab a way out. " +
		"It has no settings of its own: only the attributes every node has.\n\n" +
		"`gns3_node` is the catch-all for everything else: any node type, and any setting this resource does not model. " +
		"A property that is not an attribute here cannot be reached from this resource; use `gns3_node` with `node_type = \"nat\"` for it.\n\n" +
		"**Host requirement.** The GNS3 server binds the NAT node to a network interface of its own host, chosen from the server configuration and never from this resource: " +
		"the interface named by `default_nat_interface` in the `[Server]` section of the server config (default `vmnet8` on Windows and macOS, `virbr0` on Linux), " +
		"matched against the host's adapter names. On Windows that means VMware (which installs `vmnet8`), or the GNS3 VM. " +
		"On a host without that interface the server refuses to create the node with HTTP 409 (`NAT interface vmnet8 is missing. You need to install VMware or use the NAT node on GNS3 VM`; " +
		"on Linux `NAT interface virbr0 is missing, please install libvirt`), and this resource's create fails with that error. The interface cannot be set per node.\n\n" +
		"**What has been run against a live server.** On 2026-12-04 the create, read, update (rename and move), import and delete calls and a link to a switch " +
		"ran against GNS3 2.2.61 on Windows, with the server config naming an existing host adapter as `default_nat_interface` " +
		"(`TestAccNatResource` and the `typed-nat` scenario passed). That proves the provider's API calls, **not that traffic is NATed**: nothing was started " +
		"with a real client behind the link, and what the interface does on the host was not checked. " +
		"Whether `console_type` can be changed on a NAT node, and the VMware `vmnet8` and Linux `virbr0` cases, have not been seen; " +
		"see `docs/api-drift.md`, \"Typed node resources\".\n\n" +
		"**Not supported on GNS3 3.x.** A 3.x server's NAT node was never created in the test container (it has no `virbr0` interface: HTTP 409), " +
		"so what it accepts and returns is unknown and this resource fails there with an error that says so. Use `gns3_node` with `node_type = \"nat\"`. " +
		"(`docs/api-drift-v3.md`, \"Typed nodes\".)",
	attributes: map[string]schema.Attribute{},
	common:     func(m *natModel) *nodeCommon { return &m.nodeCommon },
	createProps: func(*natModel, *diag.Diagnostics) map[string]json.RawMessage {
		return nil
	},
	updateProps: func(_, _ *natModel, _ *diag.Diagnostics) map[string]json.RawMessage {
		return nil
	},
	fill: func(*natModel, *gns3.Node, *diag.Diagnostics) {},
}
