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
  name = "tf-scenario-typed-switch-lab"
}

# Built-in template on every GNS3 2.2 server: no image needed.
data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc1" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC1"
  x           = -200
  y           = 100
}

resource "gns3_node" "pc2" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC2"
  x           = 200
  y           = 100
}

# Two access ports in VLAN 10. Port name and number follow the block's position.
resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.lab.project_id
  name       = "SW1"
  x          = 0
  y          = 0

  port {
    type = "access"
    vlan = 10
  }
  port {
    type = "access"
    vlan = 10
  }
}

resource "gns3_link" "pc1_sw" {
  project_id = gns3_project.lab.project_id
  node {
    node_id        = gns3_node.pc1.node_id
    adapter_number = gns3_node.pc1.ports[0].adapter_number
    port_number    = gns3_node.pc1.ports[0].port_number
  }
  node {
    node_id        = gns3_ethernet_switch.sw.node_id
    adapter_number = gns3_ethernet_switch.sw.ports[0].adapter_number
    port_number    = gns3_ethernet_switch.sw.ports[0].port_number
  }
}

resource "gns3_link" "pc2_sw" {
  project_id = gns3_project.lab.project_id
  node {
    node_id        = gns3_node.pc2.node_id
    adapter_number = gns3_node.pc2.ports[0].adapter_number
    port_number    = gns3_node.pc2.ports[0].port_number
  }
  node {
    node_id        = gns3_ethernet_switch.sw.node_id
    adapter_number = gns3_ethernet_switch.sw.ports[1].adapter_number
    port_number    = gns3_ethernet_switch.sw.ports[1].port_number
  }
}

output "project_id" {
  value = gns3_project.lab.project_id
}

output "switch_id" {
  value = gns3_ethernet_switch.sw.node_id
}
