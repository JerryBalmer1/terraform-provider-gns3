# typed-nat

Up: [Scenario tests](../README.md)

See also: [typed-switch-lab](../typed-switch-lab/README.md), [two-nodes-one-link](../two-nodes-one-link/README.md), [gns3_nat](../../../docs/resources/nat.md), [gns3_ethernet_switch](../../../docs/resources/ethernet_switch.md)

Builds a project `tf-scenario-typed-nat` with a `gns3_ethernet_switch` `SW1` (two default-VLAN access ports), a `gns3_nat` `NAT1`, and one `gns3_link` from `NAT1` to switch port 0. `scenario.json` sets `"minVersion": "0.4.0"` (the first release with the typed resources) and `"requires": ["server", "nat"]`.

**Requires a NAT-capable compute.** Before it starts, `Gns3Range` creates a `nat` node in a throwaway project (`tf-probe-nat-...`) and deletes it. When the server answers 409 (GNS3 2.2.61 on Windows: `NAT interface vmnet8 is missing`, see [docs/api-drift.md](../../../docs/api-drift.md), "Typed node resources") the scenario is reported `SKIP` with that answer, in published and `-Dev` runs alike, and the run does not fail.

**This scenario has never run to completion.** It is written from the docs and the fake server; no live server available so far could create a NAT node, so the checks below are unverified.

## What checks.ps1 verifies

- The project has two nodes: `NAT1` (`node_type` `nat`) and `SW1` (`ethernet_switch`).
- The project has one link, joining `NAT1` and port 0 of `SW1`.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a NAT-capable compute and a GUI session: run `Invoke-Build Gns3Range -Dev -Scenario typed-nat -Inspect`, then `-Destroy`.

What should show: the NAT cloud icon joined by one cable to the switch.
