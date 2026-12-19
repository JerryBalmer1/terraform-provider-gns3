# typed-switch-lab

Up: [Scenario tests](../README.md)

See also: [typed-nat](../typed-nat/README.md), [two-nodes-one-link](../two-nodes-one-link/README.md), [closed-project-refresh](../closed-project-refresh/README.md), [gns3_ethernet_switch](../../../docs/resources/ethernet_switch.md)

Builds a project `tf-scenario-typed-switch-lab` with two VPCS nodes (`PC1`, `PC2`, from the built-in `VPCS` template, through `gns3_node`) and a `gns3_ethernet_switch` `SW1` whose two `port` blocks are access ports in VLAN 10. Two `gns3_link`s cable PC1 and PC2 to switch ports 0 and 1, using the typed resource's `node_id` and `ports`. It shows the typed resource and `gns3_node` side by side. The NAT half lives in [typed-nat](../typed-nat/README.md), because it needs a NAT-capable compute. `main.tf` pins the current release like the other scenarios and `scenario.json` sets `"minVersion": "0.4.0"`, so a published run with an older pin would skip it; `-Dev` always runs it.

## What checks.ps1 verifies

- The project has three nodes. `SW1` is an `ethernet_switch` with two ports in `ports_mapping`, numbered 0 and 1, named `Ethernet0` and `Ethernet1`, type `access`, VLAN 10.
- The project has two links, each with one end on `SW1`; the other ends are PC1 on port 0 and PC2 on port 1.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a GNS3 GUI session: run `Invoke-Build Gns3Range -Dev -Scenario typed-switch-lab -Inspect`, then `-Destroy`.

What should show: SW1 in the middle with two cables, to PC1 and PC2. Right-click SW1 > Configure: two ports, both access, VLAN 10. PC1 and PC2 can ping each other once started (`ip 10.0.0.1/24` and `ip 10.0.0.2/24`).
