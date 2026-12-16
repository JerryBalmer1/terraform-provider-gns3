# closed-project-refresh

Up: [Scenario tests](../README.md)

See also: [actions-start-stop](../actions-start-stop/README.md), [closed-project-destroy](../closed-project-destroy/README.md), [image-upload](../image-upload/README.md), [project-only](../project-only/README.md), [query-adopt](../query-adopt/README.md), [template-roundtrip](../template-roundtrip/README.md), [two-nodes-one-link](../two-nodes-one-link/README.md), [vpcs-startup-config](../vpcs-startup-config/README.md), [typed-nat](../typed-nat/README.md), [typed-switch-lab](../typed-switch-lab/README.md), [capture-on-link](../capture-on-link/README.md), [drawing-basic](../drawing-basic/README.md)

Builds a project `tf-scenario-closed-project-refresh` with two VPCS nodes, `PC1` at (-150, 0) and `PC2` at (150, 0), made from the built-in `VPCS` template, joined by one `gns3_link` (the shape of [two-nodes-one-link](../two-nodes-one-link/README.md)). `checks.ps1` then closes the project through the API and runs `terraform plan`.

GNS3 2.2.61 hides the nodes and links of a closed project (every call answers 403 `The project is not opened`, see [docs/api-drift.md](../../../docs/api-drift.md)), so before provider 0.4.0 that plan failed. From 0.4.0 the provider argument `open_closed_projects` defaults to `true`: the plan opens the project (its `auto_start` is false, so no node starts), warns that it did, and shows no changes. `main.tf` pins 0.3.0 like the other scenarios and `scenario.json` sets `"minVersion": "0.4.0"`, so a published run skips it until the pin moves to the release that has the argument; `-Dev` always runs it.

## What checks.ps1 verifies

- `GET /v2/projects/{project_id}` reports `opened` after apply, and `closed` after `POST /v2/projects/{project_id}/close`.
- `terraform plan -detailed-exitcode` in this folder exits 0 (success, no changes), its output says `No changes`, and it carries the warning `Opened closed GNS3 project`. The script uses `$env:TERRAFORM_EXE` if it is set, then `%LOCALAPPDATA%\Programs\Terraform\terraform.exe`, then `terraform` on `PATH`, and inherits the CLI config `Gns3Range` sets.
- Afterwards the project reports `opened` and both nodes report `stopped`.

`Gns3Range` then destroys the scenario as usual.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a GNS3 GUI session: run `Invoke-Build Gns3Range -Dev -Scenario closed-project-refresh -Inspect`, then `-Destroy`.

What should show: `-Inspect` ends with the project opened (the plan opened it), PC1 and PC2 joined by one cable. Nothing was running before `-Inspect` started the nodes. After `destroy` the project is gone.
