# Checks through the GNS3 v2 API that NAT1 is a nat node and that one link joins it to switch port 0.
# Passed against GNS3 2.2.61 on 2026-12-04 (server config naming a host adapter as default_nat_interface). Checks API state only, not that traffic is NATed.
# GET /v2/projects/{project_id}/nodes: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/node/projectsprojectidnodes.html
# GET /v2/projects/{project_id}/links: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/link/projectsprojectidlinks.html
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

$id = $Outputs.project_id
if (-not $id) { throw 'Output project_id is empty.' }

$nodes = @(Invoke-RestMethod -Uri "$Server/v2/projects/$id/nodes" | ForEach-Object { $_ })
Assert-Equal 'node count' 2 $nodes.Count
$nat = $nodes | Where-Object { $_.node_id -eq $Outputs.nat_id }
if (-not $nat) { throw "NAT node $($Outputs.nat_id) not found in the project." }
Assert-Equal 'NAT node_type' 'nat' $nat.node_type
Assert-Equal 'NAT name' 'NAT1' $nat.name
$sw = $nodes | Where-Object { $_.node_id -eq $Outputs.switch_id }
if (-not $sw) { throw "Switch $($Outputs.switch_id) not found in the project." }
Assert-Equal 'switch node_type' 'ethernet_switch' $sw.node_type

$links = @(Invoke-RestMethod -Uri "$Server/v2/projects/$id/links" | ForEach-Object { $_ })
Assert-Equal 'link count' 1 $links.Count
$ends = @($links[0].nodes)
$natEnd = $ends | Where-Object { $_.node_id -eq $nat.node_id }
$swEnd = $ends | Where-Object { $_.node_id -eq $sw.node_id }
if (-not $natEnd -or -not $swEnd) { throw "The link $($links[0].link_id) does not join NAT1 and SW1." }
Assert-Equal 'switch end port_number' 0 $swEnd.port_number

Write-Host "Project ${id}: NAT1 is a nat node and is cabled to port 0 of SW1."
