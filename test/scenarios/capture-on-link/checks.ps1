# Asserts that the after_create actions started both nodes and a capture on the link, then invokes
# the gns3_stop_capture action with terraform apply -invoke and asserts that the capture stopped
# and kept its file name.
# GET /v2/projects/{project_id}/links/{link_id}: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/link/projectsprojectidlinkslinkid.html
# start_capture / stop_capture: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/link/projectsprojectidlinkslinkidstartcapture.html
# terraform apply -invoke: https://developer.hashicorp.com/terraform/language/invoke-actions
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
$linkId = $Outputs.link_id
if (-not $linkId) { throw 'Output link_id is empty.' }
$fileName = 'capture-on-link.pcap'

function Get-Link { Invoke-RestMethod -Uri "$Server/v2/projects/$id/links/$linkId" }

# (a) apply ran gns3_start_nodes, then gns3_start_capture.
foreach ($name in 'PC1', 'PC2') {
    $nodeId = $Outputs.nodes.$name
    if (-not $nodeId) { throw "Output nodes has no entry for $name." }
    $node = Invoke-RestMethod -Uri "$Server/v2/projects/$id/nodes/$nodeId"
    Assert-Equal "$name status after apply" 'started' $node.status
}
$link = Get-Link
Assert-Equal 'capturing after apply (action_trigger after_create on the link)' $true $link.capturing
Assert-Equal 'capture_file_name after apply' $fileName $link.capture_file_name
if (-not $link.capture_file_path -or -not "$($link.capture_file_path)".EndsWith($fileName)) {
    throw "capture_file_path after apply: expected a path ending in '$fileName', server has '$($link.capture_file_path)'"
}
Assert-Equal 'capture_compute_id after apply' 'local' $link.capture_compute_id

# (b) Invoke the stop action. Gns3Range calls checks.ps1 in its own process, so TF_CLI_CONFIG_FILE
# (the dev override under -Dev), GNS3_HOST and GNS3_PORT are already set; -chdir picks this folder
# whatever the current directory is.
$tf = Get-TerraformExe
& $tf "-chdir=$PSScriptRoot" apply '-invoke=action.gns3_stop_capture.pc1_pc2' -auto-approve -input=false -no-color | ForEach-Object { Write-Host $_ }
if ($LASTEXITCODE -ne 0) {
    throw "terraform apply -invoke=action.gns3_stop_capture.pc1_pc2 failed with exit code $LASTEXITCODE"
}

# (c) The capture stopped; GNS3 keeps the file name and path on the link.
$link = Get-Link
Assert-Equal 'capturing after stop_capture' $false $link.capturing
Assert-Equal 'capture_file_name after stop_capture' $fileName $link.capture_file_name

Write-Host "Project ${id}: link ${linkId} was captured into $fileName after the nodes started, and stopped by the invoked action."
