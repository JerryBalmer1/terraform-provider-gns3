terraform {
  required_providers {
    gns3 = {
      source  = "JerryBalmer1/gns3"
      version = "0.3.0"
    }
  }
}

# Empty: the provider defaults to http://127.0.0.1:3080 (GNS3_HOST and
# GNS3_PORT override it) and open_closed_projects defaults to true.
provider "gns3" {}

# checks.ps1 applies auto_start = false with -var; the default is what the first apply uses.
variable "auto_start" {
  type    = bool
  default = true
}

resource "gns3_project" "lab" {
  name       = "tf-scenario-closed-project-destroy"
  auto_start = var.auto_start
}

# Built-in template on every GNS3 2.2 server: no image needed.
data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc1" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC1"
  x           = 0
  y           = 0
}

output "project_id" {
  value = gns3_project.lab.project_id
}
