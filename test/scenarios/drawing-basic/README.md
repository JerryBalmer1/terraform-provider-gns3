# drawing-basic

Up: [Scenario tests](../README.md)

See also: [project-only](../project-only/README.md), [capture-on-link](../capture-on-link/README.md)

Builds a project `tf-scenario-drawing-basic` with two `gns3_drawing` resources and no nodes:

- `caption`, a text label "Core network" at (-100, -120) with only `svg`, `x` and `y` set, so `z` is 2, `rotation` 0 and `locked` false (the server's defaults).
- `box`, a grey rectangle at (-180, -80) with `z` 0, `rotation` 15 and `locked` true.

`box` is locked on purpose. GNS3 refuses to delete a locked drawing (409 "cannot be deleted because it is locked"), so the destroy that `Gns3Range` runs at the end only succeeds because the provider unlocks it first.

Drawings first ship in provider 0.4.0. `main.tf` pins the current release like the other scenarios, and `scenario.json` sets `"minVersion": "0.4.0"`, so a published run with an older pin would skip it.

## What checks.ps1 verifies

- `GET /v2/projects/{project_id}/drawings` lists exactly two drawings.
- `GET /v2/projects/{project_id}/drawings/{drawing_id}` for each id in the `drawings` output reports the configured `svg` byte for byte, and `x`, `y`, `z`, `rotation` and `locked` as listed above.

## In the GNS3 GUI

Not yet seen in the GUI. This needs a GNS3 GUI session while the scenario is applied: run `Invoke-Build Gns3Range -Dev -Scenario drawing-basic -Inspect`, then `-Destroy`.

What should show: the project `tf-scenario-drawing-basic` (**File > Open project**) shows an empty canvas with the text "Core network" in the upper middle and a thin grey rectangle, tilted by 15 degrees, with a lock icon in its context menu (it cannot be dragged). After `destroy` the project is gone.
