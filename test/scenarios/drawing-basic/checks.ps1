# Asserts that both drawings exist with the configured svg, position, stacking, rotation and lock.
# GET /v2/projects/{project_id}/drawings/{drawing_id}: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawingsdrawingid.html
# GET /v2/projects/{project_id}/drawings: https://gns3-server.readthedocs.io/en/stable/api/v2/controller/drawing/projectsprojectiddrawings.html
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

$expected = @{
    caption = @{
        svg = '<svg height="30" width="200"><text x="0" y="20" font-size="18">Core network</text></svg>'
        x = -100; y = -120; z = 2; rotation = 0; locked = $false
    }
    box = @{
        svg = '<svg height="160" width="360"><rect width="360" height="160" fill="none" stroke="#808080" stroke-width="2" /></svg>'
        x = -180; y = -80; z = 0; rotation = 15; locked = $true
    }
}

$listed = @(Invoke-RestMethod -Uri "$Server/v2/projects/$id/drawings" | ForEach-Object { $_ })
Assert-Equal 'drawings in the project' 2 $listed.Count

foreach ($name in $expected.Keys) {
    $drawingId = $Outputs.drawings.$name
    if (-not $drawingId) { throw "Output drawings has no entry for $name." }
    $d = Invoke-RestMethod -Uri "$Server/v2/projects/$id/drawings/$drawingId"
    $want = $expected[$name]
    Assert-Equal "$name project_id" $id $d.project_id
    Assert-Equal "$name svg" $want.svg $d.svg
    foreach ($field in 'x', 'y', 'z', 'rotation', 'locked') {
        Assert-Equal "$name $field" $want[$field] $d.$field
    }
}

Write-Host "Project ${id}: the caption and the locked box match their configuration."
