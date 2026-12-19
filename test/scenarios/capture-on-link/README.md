# capture-on-link

Up: [Scenario tests](../README.md)

See also: [actions-start-stop](../actions-start-stop/README.md), [two-nodes-one-link](../two-nodes-one-link/README.md), [drawing-basic](../drawing-basic/README.md)

Builds a project `tf-scenario-capture-on-link` with two VPCS nodes, `PC1` at (-150, 0) and `PC2` at (150, 0), made from the built-in `VPCS` template, joined by one `gns3_link`. Three actions are declared:

- `action.gns3_start_nodes.start` and `action.gns3_start_capture.pc1_pc2` (file name `capture-on-link.pcap`, `DLT_EN10MB`), which `lifecycle { action_trigger { events = [after_create] } }` on the link runs in that order. GNS3 refuses a capture while no device on the link is running (409 "Cannot capture because there is no running device on this link"), and the capture action never starts nodes itself, so the nodes are started first. The trigger is on the link because it is the last resource created, as in [actions-start-stop](../actions-start-stop/README.md).
- `action.gns3_stop_capture.pc1_pc2`, which nothing in the configuration triggers. `checks.ps1` invokes it.

The actions need Terraform 1.14 or later and first ship in provider 0.4.0. `main.tf` pins the current release like the other scenarios, and `scenario.json` sets `"minVersion": "0.4.0"`, so a published run with an older pin would skip it.

## What checks.ps1 verifies

- After apply, `GET /v2/projects/{project_id}/nodes/{node_id}` reports `started` for `PC1` and `PC2`.
- `GET /v2/projects/{project_id}/links/{link_id}` reports `capturing` true, `capture_file_name` `capture-on-link.pcap`, a `capture_file_path` that ends with that name and `capture_compute_id` `local`.
- `terraform apply -invoke=action.gns3_stop_capture.pc1_pc2 -auto-approve -input=false` in this folder exits 0. The script uses `$env:TERRAFORM_EXE` if it is set, then `%LOCALAPPDATA%\Programs\Terraform\terraform.exe`, then `terraform` on `PATH`, and inherits the CLI config `Gns3Range` sets.
- Afterwards the link reports `capturing` false and still has `capture_file_name` `capture-on-link.pcap`.

`Gns3Range` then destroys the scenario as usual.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a GNS3 GUI session while the scenario is applied: run `Invoke-Build Gns3Range -Dev -Scenario capture-on-link -Inspect`, then `-Destroy`.

What should show: the project `tf-scenario-capture-on-link` (**File > Open project**) shows PC1 and PC2 joined by one cable, both started. `checks.ps1` has already stopped the capture, so the link shows no capture indicator. Right-click the link and **Start capture** works while the nodes run. The capture file written by the scenario is `capture-on-link.pcap` under the project's `project-files/captures` folder on the server. After `destroy` the project is gone.
