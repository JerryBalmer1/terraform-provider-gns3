terraform {
  required_providers {
    gns3 = {
      source  = "JerryBalmer1/gns3"
      version = "0.3.0"
    }
  }
}

# Empty: the provider defaults to http://127.0.0.1:3080 (GNS3_HOST and
# GNS3_PORT override it).
provider "gns3" {}

resource "gns3_project" "lab" {
  name = "tf-scenario-drawing-basic"
}

# Only the svg and a position: z defaults to 2, rotation to 0, locked to false.
resource "gns3_drawing" "caption" {
  project_id = gns3_project.lab.project_id
  svg        = "<svg height=\"30\" width=\"200\"><text x=\"0\" y=\"20\" font-size=\"18\">Core network</text></svg>"
  x          = -100
  y          = -120
}

# Every field set, and locked: GNS3 refuses to delete a locked drawing, so the
# destroy at the end of the run has to unlock it first.
resource "gns3_drawing" "box" {
  project_id = gns3_project.lab.project_id
  svg        = "<svg height=\"160\" width=\"360\"><rect width=\"360\" height=\"160\" fill=\"none\" stroke=\"#808080\" stroke-width=\"2\" /></svg>"
  x          = -180
  y          = -80
  z          = 0
  rotation   = 15
  locked     = true
}

output "project_id" {
  value = gns3_project.lab.project_id
}

output "drawings" {
  value = {
    caption = gns3_drawing.caption.drawing_id
    box     = gns3_drawing.box.drawing_id
  }
}
