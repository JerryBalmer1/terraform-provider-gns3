resource "gns3_project" "lab" {
  name = "tf-example-ethernet-switch"
}

# A switch with three ports: an access port in VLAN 10, a trunk, and a
# QinQ port. Ports are addressed by position: the first block is port 0
# (Ethernet0), the second port 1, and so on; their names and numbers are read
# back from the server and cannot be set. Without any port block the server
# makes eight access ports in VLAN 1 and the provider leaves them alone.
resource "gns3_ethernet_switch" "sw1" {
  project_id = gns3_project.lab.project_id
  name       = "SW1"

  port {
    vlan = 10
  }

  port {
    type = "dot1q"
  }

  port {
    type      = "qinq"
    vlan      = 5
    ethertype = "0x88A8"
  }
}

# gns3_link reaches a switch port by adapter_number 0 and its port_number:
# gns3_ethernet_switch.sw1.ports[0].port_number.
output "switch_ports" {
  value = gns3_ethernet_switch.sw1.ports
}
