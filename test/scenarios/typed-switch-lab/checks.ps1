# Checks through the GNS3 v2 API that the switch has two access ports in VLAN 10 and that PC1 and PC2
# are each cabled to one of them.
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
Assert-Equal 'node count' 3 $nodes.Count
$sw = $nodes | Where-Object { $_.node_id -eq $Outputs.switch_id }
if (-not $sw) { throw "Switch $($Outputs.switch_id) not found in the project." }
Assert-Equal 'switch node_type' 'ethernet_switch' $sw.node_type
Assert-Equal 'switch name' 'SW1' $sw.name
$map = @($sw.properties.ports_mapping)
Assert-Equal 'switch port count' 2 $map.Count
foreach ($i in 0..1) {
    Assert-Equal "port $i number" $i $map[$i].port_number
    Assert-Equal "port $i name" "Ethernet$i" $map[$i].name
    Assert-Equal "port $i type" 'access' $map[$i].type
    Assert-Equal "port $i vlan" 10 $map[$i].vlan
}

$links = @(Invoke-RestMethod -Uri "$Server/v2/projects/$id/links" | ForEach-Object { $_ })
Assert-Equal 'link count' 2 $links.Count
$onSwitch = foreach ($l in $links) {
    $end = @($l.nodes) | Where-Object { $_.node_id -eq $sw.node_id }
    if (-not $end) { throw "Link $($l.link_id) does not touch the switch." }
    $other = @($l.nodes) | Where-Object { $_.node_id -ne $sw.node_id }
    $name = ($nodes | Where-Object { $_.node_id -eq $other.node_id }).name
    "$name=$($end.port_number)"
}
Assert-Equal 'links to switch ports' 'PC1=0 PC2=1' ((@($onSwitch) | Sort-Object) -join ' ')

Write-Host "Project ${id}: SW1 has two access ports in VLAN 10; PC1 and PC2 are cabled to ports 0 and 1."
