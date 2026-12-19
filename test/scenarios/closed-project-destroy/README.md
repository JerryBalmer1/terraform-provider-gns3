# closed-project-destroy

Up: [Scenario tests](../README.md)

See also: [closed-project-refresh](../closed-project-refresh/README.md), [two-nodes-one-link](../two-nodes-one-link/README.md), [manual check list 1.13](../../../manual-check-list.md), [typed-nat](../typed-nat/README.md), [typed-switch-lab](../typed-switch-lab/README.md)

Builds a project `tf-scenario-closed-project-destroy` with `auto_start = true` and one VPCS node `PC1` from the built-in `VPCS` template. `checks.ps1` then closes the project through the API and tries `terraform destroy`.

Opening a project with `auto_start = true` starts its nodes, and a plan or destroy must not boot a lab, so the provider (0.4.0 and later) never opens such a project: the destroy fails with an error that names `auto_start`. The way out is `terraform apply -target=gns3_project.lab` with `auto_start = false` (the PUT works on a closed project and does not open it); after that the project has `auto_start = false`, so the destroy that `Gns3Range` runs next opens it, deletes the node and removes the project. `main.tf` takes `auto_start` from a variable (default `true`) so `checks.ps1` can pass `-var auto_start=false`. It pins the current release like the other scenarios and `scenario.json` sets `"minVersion": "0.4.0"`, so a published run with an older pin would skip it; `-Dev` always runs it.

## What checks.ps1 verifies

- After apply the project is `opened` with `auto_start` true; after `POST /v2/projects/{project_id}/close` it is `closed`.
- `terraform destroy` exits non-zero, mentions `auto_start`, and the project is still `closed` (nothing opened it).
- `terraform apply -target=gns3_project.lab -var auto_start=false` succeeds and leaves the project `closed` with `auto_start` false.

The script uses `$env:TERRAFORM_EXE` if it is set, then `%LOCALAPPDATA%\Programs\Terraform\terraform.exe`, then `terraform` on `PATH`, and inherits the CLI config `Gns3Range` sets.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a GNS3 GUI session: run `Invoke-Build Gns3Range -Dev -Scenario closed-project-destroy -Inspect`, then `-Destroy`.

What should show: `-Inspect` ends with the project closed behind the scenario's back and its `auto_start` off; open it in the GUI to see PC1 alone, stopped.
