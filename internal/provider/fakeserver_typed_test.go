package provider

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The typed node resources' share of the fake: what a template-less POST and
// a PUT do for ethernet_switch, cloud, qemu and nat on a live 2.2.61 server
// (docs/api-drift.md, "Typed node resources"). nat is built from the docs
// only: the probe host has no vmnet8, so the live server never created one.

var (
	fakeSwitchPortTypes   = []string{"access", "dot1q", "qinq"}
	fakeSwitchEthertypes  = []string{"", "0x8100", "0x88A8", "0x9100", "0x9200"}
	fakeCloudPortTypes    = []string{"ethernet", "tap", "udp"}
	fakeRemoteConsoles    = []string{"telnet", "vnc", "spice", "http", "https", "none"}
	fakeQemuBootPriority  = []string{"c", "d", "n", "cn", "cd", "dn", "dc", "nc", "nd"}
	fakeQemuOnClose       = []string{"power_off", "shutdown_signal", "save_vm_state"}
	fakeQemuProcPriority  = []string{"realtime", "very high", "high", "normal", "low", "very low"}
	fakeQemuMAC           = regexp.MustCompile(`^([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}$`)
	fakeQemuBinary        = regexp.MustCompile(`^qemu-system-(.+?)w?(?:\.exe)?$`)
	fakeQemuImageKeys     = []string{"hda_disk_image", "hdb_disk_image", "hdc_disk_image", "hdd_disk_image", "cdrom_image", "kernel_image", "initrd", "bios_image"}
	fakeQemuDir           = "/usr/bin/"
	fakeHostInterfaceList = []any{
		map[string]any{"name": "Ethernet", "special": false, "type": "ethernet"},
		map[string]any{"name": "Wi-Fi", "special": true, "type": "ethernet"},
	}
)

type fakeProblem struct {
	status int
	msg    string
}

func badProp(format string, args ...any) *fakeProblem {
	return &fakeProblem{400, "JSON schema error with API request: " + fmt.Sprintf(format, args...)}
}

func oneOf(key string, v any, allowed []string) *fakeProblem {
	s, _ := v.(string)
	if !slices.Contains(allowed, s) {
		return badProp("%q is not one of %v (%s)", v, allowed, key)
	}
	return nil
}

// typedPre validates the properties of a create or update of a typed node
// type and fills in what the server fills in, by rewriting body["properties"].
// It changes nothing but body, so the caller can still refuse the request.
func (f *fakeGNS3) typedPre(n, body map[string]any, creating bool) *fakeProblem {
	nodeType, _ := n["node_type"].(string)
	props, _ := body["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
	}
	cur, _ := n["properties"].(map[string]any)
	var p *fakeProblem
	switch nodeType {
	case "ethernet_switch":
		p = f.typedSwitch(props, creating)
	case "cloud":
		p = f.typedCloud(props, creating)
	case "qemu":
		p = f.typedQemu(props, cur, creating)
	case "nat":
		if creating && f.natMissing {
			return &fakeProblem{409, "NAT interface vmnet8 is missing. You need to install VMware or use the NAT node on GNS3 VM"}
		}
		if _, ok := props["ports_mapping"]; ok {
			return badProp("ports_mapping is not valid for a nat node")
		}
		return nil
	default:
		return nil
	}
	if p != nil {
		return p
	}
	body["properties"] = props
	return nil
}

func (f *fakeGNS3) typedSwitch(props map[string]any, creating bool) *fakeProblem {
	for k := range props {
		if k != "ports_mapping" {
			return badProp("Additional properties are not allowed ('%s' was unexpected)", k)
		}
	}
	mapping, has := props["ports_mapping"].([]any)
	if !has {
		if creating {
			for i := 0; i < 8; i++ {
				mapping = append(mapping, map[string]any{"name": fmt.Sprintf("Ethernet%d", i), "port_number": i, "type": "access", "vlan": 1})
			}
			props["ports_mapping"] = mapping
		}
		return nil
	}
	if !creating {
		// A PUT keeps the number of entries and each entry's type, vlan and
		// ethertype by position, and ignores name and port_number: the ports
		// come back as Ethernet0.. in order (seen on 2.2.61, docs/api-drift.md).
		for i, e := range mapping {
			port, _ := e.(map[string]any)
			port["name"], port["port_number"] = fmt.Sprintf("Ethernet%d", i), float64(i)
		}
	}
	for _, e := range mapping {
		port, _ := e.(map[string]any)
		for _, k := range []string{"name", "port_number", "type"} {
			if _, ok := port[k]; !ok {
				return badProp("'%s' is a required property", k)
			}
		}
		if p := oneOf("type", port["type"], fakeSwitchPortTypes); p != nil {
			return p
		}
		if v, ok := port["vlan"].(float64); ok && v < 1 {
			return badProp("%v is less than the minimum of 1", v)
		}
		if v, ok := port["vlan"]; !ok || v == nil {
			port["vlan"] = float64(1)
		}
		if v, ok := port["ethertype"]; ok {
			if p := oneOf("ethertype", v, fakeSwitchEthertypes); p != nil {
				return p
			}
		}
	}
	return nil
}

func (f *fakeGNS3) typedCloud(props map[string]any, creating bool) *fakeProblem {
	if v, ok := props["remote_console_type"]; ok {
		if p := oneOf("remote_console_type", v, fakeRemoteConsoles); p != nil {
			return p
		}
	}
	if v, ok := props["remote_console_port"].(float64); ok && (v < 1 || v > 65535) {
		return badProp("%v is outside 1 to 65535", v)
	}
	mapping, _ := props["ports_mapping"].([]any)
	for _, e := range mapping {
		port, _ := e.(map[string]any)
		if _, ok := port["interface"]; !ok {
			return badProp("%v is not valid under any of the given schemas", port)
		}
		if p := oneOf("type", port["type"], fakeCloudPortTypes); p != nil {
			return badProp("%v is not valid under any of the given schemas", port)
		}
	}
	// An empty or missing ports_mapping makes the server map the host's own
	// interfaces; the interface names differ from host to host.
	if creating && len(mapping) == 0 {
		props["ports_mapping"] = []any{
			map[string]any{"name": "Ethernet", "port_number": 0, "interface": "Ethernet", "type": "ethernet"},
			map[string]any{"name": "Wi-Fi", "port_number": 1, "interface": "Wi-Fi", "type": "ethernet"},
		}
	} else if !creating && has(props, "ports_mapping") && len(mapping) == 0 {
		props["ports_mapping"] = []any{
			map[string]any{"name": "Ethernet", "port_number": 0, "interface": "Ethernet", "type": "ethernet"},
		}
	}
	if creating {
		for k, v := range map[string]any{"remote_console_type": "none", "remote_console_host": "", "remote_console_port": float64(23), "remote_console_http_path": "/"} {
			if _, ok := props[k]; !ok {
				props[k] = v
			}
		}
		props["interfaces"] = fakeHostInterfaceList
	}
	return nil
}

func has(m map[string]any, k string) bool { _, ok := m[k]; return ok }

func (f *fakeGNS3) typedQemu(props, cur map[string]any, creating bool) *fakeProblem {
	if p := f.qemuValidate(props); p != nil {
		return p
	}
	// The server finds the binary by file name in its own directory, and keeps
	// platform and qemu_path in step: at create the binary wins, on update
	// the platform does (seen on 2.2.61).
	pathV, hasPath := props["qemu_path"].(string)
	platV, hasPlat := props["platform"].(string)
	switch {
	case creating && !hasPath && !hasPlat:
		return &fakeProblem{409, "QEMU binary path qemu-system-Nonew.exe is not found in the path"}
	case hasPath && (creating || !hasPlat):
		props["qemu_path"] = fakeQemuDir + path.Base(strings.ReplaceAll(pathV, "\\", "/"))
		if m := fakeQemuBinary.FindStringSubmatch(path.Base(strings.ToLower(strings.ReplaceAll(pathV, "\\", "/")))); m != nil {
			props["platform"] = m[1]
		}
	case hasPlat:
		props["qemu_path"] = fakeQemuDir + "qemu-system-" + platV
		props["platform"] = platV
	}
	if creating {
		defaults := map[string]any{
			"adapter_type": "e1000", "adapters": float64(1), "boot_priority": "c", "cpu_throttling": float64(0), "cpus": float64(1),
			"create_config_disk": false, "hda_disk_interface": "none", "hdb_disk_interface": "none", "hdc_disk_interface": "none",
			"hdd_disk_interface": "none", "kernel_command_line": "", "legacy_networking": false, "mac_address": "0c:00:00:00:00:00",
			"on_close": "power_off", "options": "", "process_priority": "low", "ram": float64(256),
			"replicate_network_connection_state": true, "tpm": false, "uefi": false, "usage": "",
		}
		for _, k := range fakeQemuImageKeys {
			defaults[k] = ""
		}
		for k, v := range defaults {
			if _, ok := props[k]; !ok {
				props[k] = v
			}
		}
	}
	return nil
}

func (f *fakeGNS3) qemuValidate(props map[string]any) *fakeProblem {
	for k, allowed := range map[string][]string{
		"boot_priority": fakeQemuBootPriority, "on_close": fakeQemuOnClose, "process_priority": fakeQemuProcPriority,
	} {
		if v, ok := props[k]; ok {
			if p := oneOf(k, v, allowed); p != nil {
				return p
			}
		}
	}
	if v, ok := props["platform"].(string); ok && v != "" && !slices.Contains([]string{"x86_64", "i386", "arm", "aarch64", "mips", "ppc"}, v) {
		return badProp("%q is not one of the platforms", v)
	}
	if v, ok := props["cpus"].(float64); ok && v < 1 {
		return badProp("%v is less than the minimum of 1", v)
	}
	if v, ok := props["cpu_throttling"].(float64); ok && v > 800 {
		return badProp("%v is greater than the maximum of 800", v)
	}
	if v, ok := props["adapters"].(float64); ok && v > 275 {
		return badProp("%v is greater than the maximum of 275", v)
	}
	if v, ok := props["mac_address"].(string); ok && !fakeQemuMAC.MatchString(v) {
		return badProp("%q does not match the MAC address pattern", v)
	}
	for _, k := range fakeQemuImageKeys {
		if v, ok := props[k].(string); ok && v != "" {
			if _, there := f.images["qemu"][v]; !there {
				return &fakeProblem{409, fmt.Sprintf("The image %s is missing", v)}
			}
		}
	}
	return nil
}

// typedPost recomputes what depends on the merged properties: the ports, and
// the console of a qemu node whose console_type changed.
func (f *fakeGNS3) typedPost(n map[string]any, consoleTypeBefore any) {
	props, _ := n["properties"].(map[string]any)
	switch n["node_type"] {
	case "ethernet_switch", "cloud":
		mapping, _ := props["ports_mapping"].([]any)
		ports := []any{}
		for _, e := range mapping {
			port, _ := e.(map[string]any)
			ports = append(ports, map[string]any{
				"adapter_number": 0, "port_number": port["port_number"], "name": port["name"],
				"short_name": port["name"], "link_type": "ethernet",
				"data_link_types": map[string]any{"Ethernet": "DLT_EN10MB"},
			})
		}
		n["ports"] = ports
		if n["node_type"] == "cloud" {
			n["console"] = nil
		}
	case "nat":
		n["ports"] = []any{map[string]any{
			"adapter_number": 0, "port_number": 0, "name": "nat0", "short_name": "nat0", "link_type": "ethernet",
			"data_link_types": map[string]any{"Ethernet": "DLT_EN10MB"},
		}}
		n["console"], n["console_type"] = nil, nil
	case "qemu":
		adapters := 1
		if v, ok := props["adapters"].(float64); ok {
			adapters = int(v)
		}
		ports := []any{}
		for i := 0; i < adapters; i++ {
			ports = append(ports, map[string]any{
				"adapter_number": i, "port_number": 0, "name": fmt.Sprintf("Ethernet%d", i),
				"short_name": fmt.Sprintf("e%d", i), "link_type": "ethernet",
				"data_link_types": map[string]any{"Ethernet": "DLT_EN10MB"},
			})
		}
		n["ports"] = ports
		if ct := n["console_type"]; ct != consoleTypeBefore || n["console"] == nil && ct != "none" {
			switch ct {
			case "vnc":
				n["console"] = 5900
			case "none":
				n["console"] = nil
			default:
				n["console"] = f.console
				f.console++
			}
		}
	}
}
