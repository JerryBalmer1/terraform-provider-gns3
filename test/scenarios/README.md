# Scenario tests

Up: [README](../../README.md)

See also: [CLAUDE.md "Scenario tests"](../../CLAUDE.md#scenario-tests), [manual check list](../../manual-check-list.md), [Looking at a scenario in the GUI](../../docs/manual-steps.md)

Each folder is one Terraform root that uses the published `JerryBalmer1/gns3` from the Registry, plus a `checks.ps1` that checks the result through the GNS3 v2 API. `Invoke-Build Gns3Range [-Scenario <name>]` runs them against a live server: init, apply, output, checks, destroy.

## Inspect a scenario

```powershell
Invoke-Build Gns3Range -Scenario vpcs-startup-config -Inspect    # add -Dev for a build of this checkout
Invoke-Build Gns3Range -Scenario vpcs-startup-config -Destroy    # the command -Inspect prints last
```

`-Inspect` runs init, apply and `checks.ps1`, then skips destroy. It starts every node (`POST /v2/projects/{project_id}/nodes/start`), opens the project in gns3.exe (when gns3.exe is already running it says to use **File > Open project**; it prints the web UI address when gns3.exe is not installed or the server is remote) and leaves the server running. It then prints a numbered "what to do now" block: one `telnet://host:port` line per node, read from the API; the scenario's `inspect` commands and expected results; and the teardown command.

`-Destroy` destroys the scenario, checks that its state is empty and removes `terraform.tfstate` and its backup. It stops the server only when the `-Inspect` run started it and no other scenario is still inspected. A default run on a scenario still left up fails at `state` and names the `-Destroy` command. Both runs appear in the summary table, in the `Action` column (`inspect`, `destroy`; `run` for a default run). [docs/manual-steps.md](../../docs/manual-steps.md) lists which manual steps this replaces.

`scenario.json` `requires` lists what the scenario needs: `server`, `image` (a generated dummy image is written first) and `nat`. For `nat`, `Gns3Range` creates and deletes a `nat` node in a throwaway project (`tf-probe-nat-...`) before the scenario starts; when the server refuses, the scenario is reported `SKIP` with the server's answer, in published and `-Dev` runs alike, and a skip does not fail the run.

`scenario.json` may carry an optional `"minVersion": "X.Y.Z"`, the first provider release with what the scenario uses. A published run skips the scenario (`SKIP`, `requires provider >= X, pinned Y`) while its `main.tf` pins an older version; `-Dev` always runs it.

`scenario.json` may also carry an optional `inspect` array, printed by `-Inspect` and never run by the build:

```json
"inspect": [
  { "node": "PC1", "command": "show ip", "expect": "IP/MASK     : 10.0.0.1/24" }
]
```

| Scenario | Requires | What it builds |
|---|---|---|
| [actions-start-stop](actions-start-stop/README.md) | server | Two linked VPCS nodes started by a `gns3_start_nodes` action on the link's `after_create`, then stopped with `terraform apply -invoke` (`minVersion` 0.3.0: published runs skip it until then) |
| [capture-on-link](capture-on-link/README.md) | server | Two linked VPCS nodes started by `gns3_start_nodes`, a packet capture started on the link by `gns3_start_capture`, checked through the API, then stopped with `terraform apply -invoke` (`minVersion` 0.4.0: published runs skip it until then) |
| [closed-project-destroy](closed-project-destroy/README.md) | server | A project with `auto_start = true` and one VPCS node, closed through the API; `terraform destroy` is refused until `auto_start = false` is applied with `-target` (`minVersion` 0.4.0: published runs skip it until then) |
| [closed-project-refresh](closed-project-refresh/README.md) | server | Two linked VPCS nodes in a project closed through the API; `terraform plan` opens it, reports no changes and starts nothing (`minVersion` 0.4.0: published runs skip it until then) |
| [drawing-basic](drawing-basic/README.md) | server | An empty project with two `gns3_drawing` resources, one of them locked so that destroy has to unlock it (`minVersion` 0.4.0: published runs skip it until then) |
| [image-upload](image-upload/README.md) | server, image | A generated 1 MiB dummy file uploaded to the local compute's qemu images with `gns3_image` |
| [project-only](project-only/README.md) | server | One empty `gns3_project` with non-default grid and scene settings |
| [query-adopt](query-adopt/README.md) | server | One empty project that `terraform query` finds through the `gns3_project` list resource, with an empty `gns3_node` list (`minVersion` 0.3.0: published runs skip it until then) |
| [template-roundtrip](template-roundtrip/README.md) | server | A user VPCS template from `gns3_template` and one node created from it (`minVersion` 0.3.0: published runs skip it until then) |
| [two-nodes-one-link](two-nodes-one-link/README.md) | server | A project with two VPCS nodes from the built-in VPCS template, joined by one link |
| [typed-nat](typed-nat/README.md) | server, nat | A `gns3_nat` linked to a `gns3_ethernet_switch`; `SKIP` (with the server's answer) on a compute that cannot create a NAT node. Passed under `-Dev` on 2026-12-04 against a server whose config names a host adapter as `default_nat_interface` (API calls only, not traffic) (`minVersion` 0.4.0) |
| [typed-switch-lab](typed-switch-lab/README.md) | server | Two VPCS `gns3_node`s joined through a `gns3_ethernet_switch` whose two ports are access ports in VLAN 10 (`minVersion` 0.4.0) |
| [vpcs-startup-config](vpcs-startup-config/README.md) | server | Two linked VPCS nodes whose `startup.vpc` is set through `startup_config` |
