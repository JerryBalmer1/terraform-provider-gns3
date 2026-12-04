terraform {
  required_providers {
    gns3 = {
      source  = "JerryBalmer1/gns3"
      version = "0.3.0"
    }
  }
}

# Empty: the provider defaults to http://127.0.0.1:3080 (GNS3_HOST and GNS3_PORT override it).
provider "gns3" {}

resource "gns3_project" "lab" {
  name = "tf-scenario-typed-nat"
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.lab.project_id
  name       = "SW1"
  x          = 0
  y          = 0

  port {
    type = "access"
    vlan = 1
  }
  port {
    type = "access"
    vlan = 1
  }
}

# Creating a NAT node needs a NAT-capable compute (docs/api-drift.md, "Typed node resources").
resource "gns3_nat" "internet" {
  project_id = gns3_project.lab.project_id
  name       = "NAT1"
  x          = 0
  y          = -150
}

resource "gns3_link" "nat_sw" {
  project_id = gns3_project.lab.project_id
  node {
    node_id        = gns3_nat.internet.node_id
    adapter_number = gns3_nat.internet.ports[0].adapter_number
    port_number    = gns3_nat.internet.ports[0].port_number
  }
  node {
    node_id        = gns3_ethernet_switch.sw.node_id
    adapter_number = gns3_ethernet_switch.sw.ports[0].adapter_number
    port_number    = gns3_ethernet_switch.sw.ports[0].port_number
  }
}

output "project_id" {
  value = gns3_project.lab.project_id
}

output "switch_id" {
  value = gns3_ethernet_switch.sw.node_id
}

output "nat_id" {
  value = gns3_nat.internet.node_id
}
