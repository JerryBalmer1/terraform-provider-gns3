# Closes the project through the API (as closing it in the GUI or restarting the server would), runs
# terraform plan, and asserts that the plan succeeds with no changes, opened the project, and said so.
# POST /v2/projects/{project_id}/close: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/project/projectsprojectidclose.html
# GET /v2/projects/{project_id}: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/project/projectsprojectid.html
# GNS3 2.2.61 answers every node and link call on a closed project with 403 (docs/api-drift.md, "Closed projects (2.2.61)").
param(
    [Parameter(Mandatory)] [string] $Server,
    [Parameter(Mandatory)] [hashtable] $Outputs
)
$ErrorActionPreference = 'Stop'

function Assert-Equal($What, $Expected, $Actual) {
    if ("$Expected" -ne "$Actual") {
        throw "${What}: expected '$Expected', server has '$Actual'"
    }
}

function Get-TerraformExe {
    # $env:TERRAFORM_EXE, then the per-user install, then PATH.
    if ($env:TERRAFORM_EXE) {
        if (-not (Test-Path -LiteralPath $env:TERRAFORM_EXE)) { throw "TERRAFORM_EXE is '$env:TERRAFORM_EXE', which does not exist." }
        return $env:TERRAFORM_EXE
    }
    if ($env:LOCALAPPDATA) {
        $local = Join-Path $env:LOCALAPPDATA 'Programs' 'Terraform' 'terraform.exe'
        if (Test-Path -LiteralPath $local) { return $local }
    }
    $cmd = Get-Command terraform -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $cmd) { throw 'terraform not found: set TERRAFORM_EXE, or put terraform on PATH.' }
    $cmd.Source
}

$id = $Outputs.project_id
if (-not $id) { throw 'Output project_id is empty.' }

Assert-Equal 'project status after apply' 'opened' (Invoke-RestMethod -Uri "$Server/v2/projects/$id").status

# (a) Close it behind Terraform's back.
Invoke-RestMethod -Uri "$Server/v2/projects/$id/close" -Method Post | Out-Null
Assert-Equal 'project status after close' 'closed' (Invoke-RestMethod -Uri "$Server/v2/projects/$id").status

# (b) Plan. Gns3Range calls checks.ps1 in its own process, so TF_CLI_CONFIG_FILE (the dev override under
# -Dev), GNS3_HOST and GNS3_PORT are already set; -chdir picks this folder whatever the current directory is.
# -detailed-exitcode: 0 = succeeded with no changes, 1 = error, 2 = changes.
$tf = Get-TerraformExe
$plan = & $tf "-chdir=$PSScriptRoot" plan -detailed-exitcode -input=false -no-color 2>&1 | ForEach-Object { "$_" }
$exit = $LASTEXITCODE
$plan | ForEach-Object { Write-Host $_ }
if ($exit -ne 0) {
    throw "terraform plan on a closed project exited with $exit (0 = no changes, 1 = error, 2 = changes); output above."
}
$text = $plan -join "`n"
if ($text -notmatch 'No changes') { throw "terraform plan exited 0 but did not say 'No changes'; output above." }
if ($text -notmatch 'Opened closed GNS3 project') { throw "terraform plan did not warn that it opened the project ('Opened closed GNS3 project'); output above." }

# (c) The project is opened now, and its nodes were not started by the open (auto_start is false).
Assert-Equal 'project status after plan' 'opened' (Invoke-RestMethod -Uri "$Server/v2/projects/$id").status
Invoke-RestMethod -Uri "$Server/v2/projects/$id/nodes" | ForEach-Object { $_ } | ForEach-Object {
    Assert-Equal "$($_.name) status after plan" 'stopped' $_.status
}

Write-Host "Project ${id}: closed through the API, then terraform plan opened it, reported no changes and started nothing."
