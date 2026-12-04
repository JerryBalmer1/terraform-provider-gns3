package gns3

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// TestStartAllNodesClosedProject: 2.2.61 answers 403 to the bulk node
// endpoints on a closed project (not in the docs, docs/api-drift.md).
func TestStartAllNodesClosedProject(t *testing.T) {
	err := replay(t, "nodes/start_all_403").StartAllNodes(context.Background(), "1f3db850-1612-46a1-8fce-127b55f7e606")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 || apiErr.Message != "The project is not opened" {
		t.Fatalf("err = %v, want 403 \"The project is not opened\"", err)
	}
}

var vpcsPorts = []Port{{AdapterNumber: 0, PortNumber: 0, Name: "Ethernet0", ShortName: "e0", LinkType: "ethernet"}}

func TestListNodes(t *testing.T) {
	got, err := replay(t, "nodes/list").ListNodes(context.Background(), "1af687e8-af70-40b8-87a9-ee9625c9360b")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].NodeID != "0000895b-c1fc-49a7-90b6-60b6e998c3d0" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetNode(t *testing.T) {
	n, err := replay(t, "nodes/get").GetNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "0000895b-c1fc-49a7-90b6-60b6e998c3d0")
	if err != nil {
		t.Fatal(err)
	}
	if n.Name != "test" || n.NodeType != "vpcs" || n.ComputeID != "local" || n.Status != "stopped" {
		t.Errorf("got %+v", n)
	}
	if n.TemplateID != nil {
		t.Errorf("template_id = %q, want null", *n.TemplateID)
	}
	if n.Console == nil || *n.Console != 5000 || n.ConsoleType == nil || *n.ConsoleType != "telnet" {
		t.Errorf("console = %v / %v", n.Console, n.ConsoleType)
	}
	if n.Symbol == nil || *n.Symbol != ":/symbols/computer.svg" || n.Z != 1 {
		t.Errorf("symbol/z = %v / %d", n.Symbol, n.Z)
	}
	if !reflect.DeepEqual(n.Ports, vpcsPorts) {
		t.Errorf("ports = %+v", n.Ports)
	}
	if string(n.Properties["startup_script"]) != `"echo test"` {
		t.Errorf("properties = %v", n.Properties)
	}
}

func TestGetNodeNotFound(t *testing.T) {
	_, err := replay(t, "nodes/get_404").GetNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "00000000-0000-0000-0000-000000000000")
	if !IsNotFound(err) {
		t.Fatalf("err = %v, want 404", err)
	}
}

func TestCreateNode(t *testing.T) {
	n, err := replay(t, "nodes/create").CreateNode(context.Background(), "1af687e8-af70-40b8-87a9-ee9625c9360b", NodeCreateRequest{
		ComputeID: "local", Name: "test", NodeType: "vpcs",
		Properties: map[string]json.RawMessage{"startup_script": json.RawMessage(`"echo test"`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.NodeID != "0000895b-c1fc-49a7-90b6-60b6e998c3d0" || !reflect.DeepEqual(n.Ports, vpcsPorts) {
		t.Fatalf("got %+v", n)
	}
}

func TestCreateNodeFromTemplate(t *testing.T) {
	n, err := replay(t, "nodes/create_from_template").CreateNodeFromTemplate(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "19021f99-e36f-394d-b4a1-8aaa902ab9cc",
		NodeFromTemplateRequest{X: 100, Y: 200, Name: ptr("PC1"), ComputeID: ptr("local")})
	if err != nil {
		t.Fatal(err)
	}
	if n.TemplateID == nil || *n.TemplateID != "19021f99-e36f-394d-b4a1-8aaa902ab9cc" || n.X != 100 || n.Y != 200 {
		t.Fatalf("got %+v", n)
	}
}

func TestUpdateNode(t *testing.T) {
	n, err := replay(t, "nodes/update").UpdateNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d",
		NodeUpdateRequest{ComputeID: "local", Name: "PC1", NodeType: "vpcs", X: ptr[int64](10), Y: ptr[int64](20), Z: ptr[int64](1)})
	if err != nil {
		t.Fatal(err)
	}
	if n.X != 10 || n.Y != 20 {
		t.Fatalf("got %+v", n)
	}
}

func TestDeleteNode(t *testing.T) {
	err := replay(t, "nodes/delete").DeleteNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "0000895b-c1fc-49a7-90b6-60b6e998c3d0")
	if err != nil {
		t.Fatal(err)
	}
}

func TestStartNode(t *testing.T) {
	n, err := replay(t, "nodes/start").StartNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d")
	if err != nil {
		t.Fatal(err)
	}
	// 2.2.61 answers with the node as it was before the start ("stopped");
	// a GET right after reports "started" (docs/api-drift.md). Callers re-read.
	if n.NodeID != "115dbaac-1970-489a-a720-7e5085118c2d" || n.Status != "stopped" {
		t.Fatalf("got %+v", n)
	}
}

func TestWriteNodeFile(t *testing.T) {
	err := replay(t, "nodes/file_write").WriteNodeFile(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d", "startup.vpc", []byte("set pcname PC1"))
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadNodeFile(t *testing.T) {
	got, err := replay(t, "nodes/file_read").ReadNodeFile(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d", "startup.vpc")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "set pcname PC1" {
		t.Fatalf("got %q", got)
	}
}

func TestReadNodeFileNotFound(t *testing.T) {
	_, err := replay(t, "nodes/file_read_404").ReadNodeFile(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d", "missing.txt")
	if !IsNotFound(err) {
		t.Fatalf("err = %v, want 404", err)
	}
}

func TestStopNode(t *testing.T) {
	n, err := replay(t, "nodes/stop").StopNode(context.Background(),
		"1af687e8-af70-40b8-87a9-ee9625c9360b", "115dbaac-1970-489a-a720-7e5085118c2d")
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != "stopped" {
		t.Fatalf("status = %q", n.Status)
	}
}

func TestReloadNode(t *testing.T) {
	err := replay(t, "nodes/reload").ReloadNode(context.Background(),
		"1f3db850-1612-46a1-8fce-127b55f7e606", "7362707b-00a8-4fd4-b1af-772fd8267c48")
	if err != nil {
		t.Fatal(err)
	}
}

func TestSuspendNode(t *testing.T) {
	err := replay(t, "nodes/suspend").SuspendNode(context.Background(),
		"1f3db850-1612-46a1-8fce-127b55f7e606", "7362707b-00a8-4fd4-b1af-772fd8267c48")
	if err != nil {
		t.Fatal(err)
	}
}

func TestAllNodesActions(t *testing.T) {
	for _, tc := range []struct {
		fixture, projectID string
		call               func(Client, context.Context, string) error
	}{
		{"nodes/start_all", "1f3db850-1612-46a1-8fce-127b55f7e606", Client.StartAllNodes},
		{"nodes/stop_all", "1f3db850-1612-46a1-8fce-127b55f7e606", Client.StopAllNodes},
		{"nodes/suspend_all", "1f3db850-1612-46a1-8fce-127b55f7e606", Client.SuspendAllNodes},
		{"nodes/reload_all", "1f3db850-1612-46a1-8fce-127b55f7e606", Client.ReloadAllNodes},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			if err := tc.call(replay(t, tc.fixture), context.Background(), tc.projectID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestGetNodeClosedProject: 2.2.61 answers a single-node call on a closed
// project with 403, not 404 (docs/api-drift.md, "Closed projects (2.2.61)").
func TestGetNodeClosedProject(t *testing.T) {
	_, err := replay(t, "nodes/get_closed_403").GetNode(context.Background(),
		"4e0b7e4b-f6c4-4644-9de7-3297d37eb6d3", "6ecdf267-eb11-48cc-b166-45ca0b48acc9")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 || apiErr.Message != "The project is not opened" {
		t.Fatalf("err = %v, want 403 \"The project is not opened\"", err)
	}
	if IsNotFound(err) {
		t.Error("a 403 must not read as not found")
	}
}

// The typed node resources' fixtures: a template-less create and a PUT per
// node type, recorded from 2.2.61 (docs/api-drift.md, "Typed node resources").

const typedProject = "98a83f39-a567-409b-8353-1e88272c9a7c"

func rawProps(t *testing.T, m map[string]any) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	for k, v := range m {
		buf, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = buf
	}
	return out
}

func portNames(ports []Port) []string {
	var out []string
	for _, p := range ports {
		out = append(out, fmt.Sprintf("%d/%d:%s", p.AdapterNumber, p.PortNumber, p.Name))
	}
	return out
}

func TestCreateEthernetSwitch(t *testing.T) {
	n, err := replay(t, "nodes/create_ethernet_switch").CreateNode(context.Background(), typedProject, NodeCreateRequest{
		ComputeID: "local", Name: "SW1", NodeType: "ethernet_switch",
		Properties: rawProps(t, map[string]any{"ports_mapping": []map[string]any{
			{"name": "Ethernet0", "port_number": 0, "type": "access", "vlan": 10},
			{"name": "Ethernet1", "port_number": 1, "type": "dot1q", "vlan": 1},
			{"name": "Ethernet2", "port_number": 2, "type": "qinq", "vlan": 5, "ethertype": "0x88A8"},
		}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0/0:Ethernet0", "0/1:Ethernet1", "0/2:Ethernet2"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports = %v, want %v", portNames(n.Ports), want)
	}
	var mapping []map[string]any
	if err := json.Unmarshal(n.Properties["ports_mapping"], &mapping); err != nil || len(mapping) != 3 || mapping[2]["ethertype"] != "0x88A8" || mapping[0]["vlan"] != float64(10) {
		t.Errorf("ports_mapping = %s (%v)", n.Properties["ports_mapping"], err)
	}
}

func TestCreateEthernetSwitchDefaultPorts(t *testing.T) {
	n, err := replay(t, "nodes/create_ethernet_switch_default").CreateNode(context.Background(), typedProject, NodeCreateRequest{
		ComputeID: "local", Name: "SW-default", NodeType: "ethernet_switch",
	})
	if err != nil {
		t.Fatal(err)
	}
	var mapping []map[string]any
	if err := json.Unmarshal(n.Properties["ports_mapping"], &mapping); err != nil || len(mapping) != 8 || len(n.Ports) != 8 {
		t.Fatalf("ports = %d, ports_mapping = %s (%v)", len(n.Ports), n.Properties["ports_mapping"], err)
	}
	if mapping[7]["type"] != "access" || mapping[7]["vlan"] != float64(1) || mapping[7]["name"] != "Ethernet7" {
		t.Errorf("default port = %v", mapping[7])
	}
}

func TestUpdateEthernetSwitch(t *testing.T) {
	n, err := replay(t, "nodes/update_ethernet_switch").UpdateNode(context.Background(), typedProject2, "38d50de9-0b63-4ae6-afc0-3db0e4f17ebe", NodeUpdateRequest{
		ComputeID: "local", Name: "SW2b", NodeType: "ethernet_switch", X: ptr[int64](100), Y: ptr[int64](-50), ConsoleType: ptr("telnet"),
		Properties: rawProps(t, map[string]any{"ports_mapping": []map[string]any{
			{"name": "uplink", "port_number": 0, "type": "dot1q", "vlan": 1},
			{"name": "Ethernet1", "port_number": 1, "type": "access", "vlan": 30},
		}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	// The request renames port 0 to "uplink"; the server ignores it and keeps
	// the default names (docs/api-drift.md, "Typed node resources").
	if want := []string{"0/0:Ethernet0", "0/1:Ethernet1"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports after update = %v, want %v", portNames(n.Ports), want)
	}
	if n.Name != "SW2b" || n.X != 100 || n.ConsoleType == nil || *n.ConsoleType != "telnet" {
		t.Errorf("got %+v", n)
	}
}

func TestCreateCloud(t *testing.T) {
	n, err := replay(t, "nodes/create_cloud").CreateNode(context.Background(), typedProject, NodeCreateRequest{
		ComputeID: "local", Name: "Cloud1", NodeType: "cloud",
		Properties: rawProps(t, map[string]any{
			"remote_console_type": "telnet", "remote_console_host": "10.0.0.1", "remote_console_port": 2000,
			"ports_mapping": []map[string]any{
				{"name": "eth-a", "port_number": 0, "interface": "Ethernet", "type": "ethernet"},
				{"name": "tap-x", "port_number": 1, "interface": "tap-tf-probe", "type": "tap"},
				{"name": "udp-y", "port_number": 2, "interface": "udp:10000:127.0.0.1:10001", "type": "udp"},
			},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0/0:eth-a", "0/1:tap-x", "0/2:udp-y"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports = %v, want %v", portNames(n.Ports), want)
	}
	if n.Console != nil || n.ConsoleType != nil {
		t.Errorf("a cloud has no console: %v / %v", n.Console, n.ConsoleType)
	}
	if string(n.Properties["remote_console_type"]) != `"telnet"` || string(n.Properties["remote_console_port"]) != "2000" || string(n.Properties["remote_console_http_path"]) != `"/"` {
		t.Errorf("remote console = %s %s %s", n.Properties["remote_console_type"], n.Properties["remote_console_port"], n.Properties["remote_console_http_path"])
	}
}

// TestCreateCloudDefaultPorts: with no ports_mapping the server maps the
// host's own interfaces, so the default differs from host to host.
func TestCreateCloudDefaultPorts(t *testing.T) {
	n, err := replay(t, "nodes/create_cloud_default").CreateNode(context.Background(), typedProject, NodeCreateRequest{
		ComputeID: "local", Name: "Cloud-default", NodeType: "cloud",
	})
	if err != nil {
		t.Fatal(err)
	}
	var mapping []map[string]any
	if err := json.Unmarshal(n.Properties["ports_mapping"], &mapping); err != nil || len(mapping) == 0 || len(n.Ports) != len(mapping) {
		t.Fatalf("ports = %d, ports_mapping = %s (%v)", len(n.Ports), n.Properties["ports_mapping"], err)
	}
}

func TestUpdateCloud(t *testing.T) {
	n, err := replay(t, "nodes/update_cloud").UpdateNode(context.Background(), typedProject2, "e4c81e79-21c3-4619-af71-cd6fc98d9a2d", NodeUpdateRequest{
		ComputeID: "local", Name: "Cloud2b", NodeType: "cloud",
		Properties: rawProps(t, map[string]any{
			"remote_console_type": "vnc", "remote_console_port": 5900,
			"ports_mapping": []map[string]any{{"name": "eth-a", "port_number": 0, "interface": "Ethernet", "type": "ethernet"}},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0/0:eth-a"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports after update = %v, want %v", portNames(n.Ports), want)
	}
	if string(n.Properties["remote_console_type"]) != `"vnc"` || string(n.Properties["remote_console_port"]) != "5900" {
		t.Errorf("remote console = %s %s", n.Properties["remote_console_type"], n.Properties["remote_console_port"])
	}
}

func TestCreateQemu(t *testing.T) {
	n, err := replay(t, "nodes/create_qemu").CreateNode(context.Background(), typedProject, NodeCreateRequest{
		ComputeID: "local", Name: "Q1", NodeType: "qemu",
		Properties: rawProps(t, map[string]any{
			"qemu_path": `C:\Program Files\GNS3\qemu-3.1.0\qemu-system-x86_64w.exe`, "ram": 512, "cpus": 2, "adapters": 2,
			"adapter_type": "virtio-net-pci", "boot_priority": "cd", "options": "-nographic",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0/0:Ethernet0", "1/0:Ethernet1"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports = %v, want %v", portNames(n.Ports), want)
	}
	if string(n.Properties["platform"]) != `"x86_64"` || string(n.Properties["on_close"]) != `"power_off"` || string(n.Properties["hda_disk_interface"]) != `"none"` {
		t.Errorf("platform / on_close / hda_disk_interface = %s / %s / %s", n.Properties["platform"], n.Properties["on_close"], n.Properties["hda_disk_interface"])
	}
	if n.Status != "stopped" || n.Console == nil || n.ConsoleType == nil || *n.ConsoleType != "telnet" {
		t.Errorf("status / console = %s / %v / %v", n.Status, n.Console, n.ConsoleType)
	}
}

func TestUpdateQemu(t *testing.T) {
	n, err := replay(t, "nodes/update_qemu").UpdateNode(context.Background(), typedProject2, "cbeb2d48-875a-487f-8227-5a136347f83b", NodeUpdateRequest{
		ComputeID: "local", Name: "Q2b", NodeType: "qemu", X: ptr[int64](5), Y: ptr[int64](6), ConsoleType: ptr("vnc"),
		Properties: rawProps(t, map[string]any{"ram": 1024, "cpus": 4, "adapters": 3}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0/0:Ethernet0", "1/0:Ethernet1", "2/0:Ethernet2"}; !reflect.DeepEqual(portNames(n.Ports), want) {
		t.Errorf("ports after update = %v, want %v", portNames(n.Ports), want)
	}
	if n.Console == nil || *n.Console != 5900 {
		t.Errorf("a vnc console is on port 5900, got %v", n.Console)
	}
}

const typedProject2 = "739b8bc6-d39e-44ff-9d23-552e983c4a2b"

// TestTypedNodeRefusals: what the server answers when a typed node cannot be
// made or changed, as the provider shows it to the user.
func TestTypedNodeRefusals(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		call func(Client) error
		want string
	}{
		"nodes/create_nat_409": {func(c Client) error {
			_, err := c.CreateNode(ctx, typedProject, NodeCreateRequest{ComputeID: "local", Name: "NAT1", NodeType: "nat"})
			return err
		}, "NAT interface vmnet8 is missing. You need to install VMware or use the NAT node on GNS3 VM"},
		"nodes/create_qemu_no_binary_409": {func(c Client) error {
			_, err := c.CreateNode(ctx, typedProject, NodeCreateRequest{ComputeID: "local", Name: "Q-nobin", NodeType: "qemu"})
			return err
		}, "QEMU binary path qemu-system-Nonew.exe is not found in the path"},
		"nodes/update_qemu_missing_image_409": {func(c Client) error {
			_, err := c.UpdateNode(ctx, typedProject2, "cbeb2d48-875a-487f-8227-5a136347f83b", NodeUpdateRequest{
				ComputeID: "local", Name: "Q2b", NodeType: "qemu", Properties: rawProps(t, map[string]any{"hda_disk_image": "x.qcow2"}),
			})
			return err
		}, "The image x.qcow2 is missing"},
	}
	for fixture, c := range cases {
		t.Run(fixture, func(t *testing.T) {
			err := c.call(replay(t, fixture))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || apiErr.Message != c.want {
				t.Fatalf("err = %v, want 409 %q", err, c.want)
			}
		})
	}
}
