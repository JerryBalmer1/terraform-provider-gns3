resource "gns3_project" "lab" {
  name = "tf-example-drawing"
}

# A caption on the canvas. Only svg is required: x and y default to 0, z to 2,
# rotation to 0 and locked to false.
resource "gns3_drawing" "caption" {
  project_id = gns3_project.lab.project_id
  svg        = "<svg height=\"30\" width=\"200\"><text x=\"0\" y=\"20\" font-size=\"18\">Core network</text></svg>"
  x          = -100
  y          = -120
}

# A box around a group of nodes, kept in a file next to the configuration:
#   svg = file("${path.module}/box.svg")
# It is drawn behind the nodes (z below theirs, which default to 1) and locked
# so it is not moved by accident in the GNS3 GUI. Destroying it unlocks it first.
resource "gns3_drawing" "box" {
  project_id = gns3_project.lab.project_id
  svg        = "<svg height=\"160\" width=\"360\"><rect width=\"360\" height=\"160\" fill=\"none\" stroke=\"#808080\" stroke-width=\"2\" /></svg>"
  x          = -180
  y          = -80
  z          = 0
  locked     = true
}
