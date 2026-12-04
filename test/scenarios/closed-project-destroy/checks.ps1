# Closes an auto_start = true project through the API, asserts that terraform destroy is refused and
# leaves the project closed (opening it would start its nodes), then applies auto_start = false with
# -target (the PUT works on a closed project) so that the destroy Gns3Range runs afterwards can open it.
# POST /v2/projects/{project_id}/close: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/project/projectsprojectidclose.html
# GET /v2/projects/{project_id}: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/project/projectsprojectid.html
# GNS3 2.2.61 answers every node call on a closed project with 403 (docs/api-drift.md, "Closed projects (2.2.61)").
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

$p = Invoke-RestMethod -Uri "$Server/v2/projects/$id"
Assert-Equal 'project status after apply' 'opened' $p.status
Assert-Equal 'project auto_start after apply' 'True' $p.auto_start

# (a) Close it behind Terraform's back.
Invoke-RestMethod -Uri "$Server/v2/projects/$id/close" -Method Post | Out-Null
Assert-Equal 'project status after close' 'closed' (Invoke-RestMethod -Uri "$Server/v2/projects/$id").status

$tf = Get-TerraformExe

# (b) Destroy must fail, say why, and leave the project closed.
$out = & $tf "-chdir=$PSScriptRoot" destroy -auto-approve -input=false -no-color 2>&1 | ForEach-Object { "$_" }
$exit = $LASTEXITCODE
$out | ForEach-Object { Write-Host $_ }
if ($exit -eq 0) { throw 'terraform destroy on a closed auto_start project succeeded; it should have been refused.' }
if (($out -join ' ') -notmatch 'auto_start') { throw "terraform destroy failed but did not mention auto_start; output above." }
Assert-Equal 'project status after the refused destroy' 'closed' (Invoke-RestMethod -Uri "$Server/v2/projects/$id").status

# (c) Apply auto_start = false to the project only; it must not open the project.
& $tf "-chdir=$PSScriptRoot" apply -auto-approve -input=false -no-color "-target=gns3_project.lab" "-var=auto_start=false" 2>&1 | ForEach-Object { Write-Host $_ }
if ($LASTEXITCODE -ne 0) { throw "terraform apply -target=gns3_project.lab -var auto_start=false exited with $LASTEXITCODE; output above." }
$p = Invoke-RestMethod -Uri "$Server/v2/projects/$id"
Assert-Equal 'project status after the -target apply' 'closed' $p.status
Assert-Equal 'project auto_start after the -target apply' 'False' $p.auto_start

Write-Host "Project ${id}: destroy was refused while auto_start was true, and auto_start = false was applied to the closed project; Gns3Range's destroy opens it and removes it."
