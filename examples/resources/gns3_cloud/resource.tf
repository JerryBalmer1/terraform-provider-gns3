resource "gns3_project" "lab" {
  name = "tf-example-cloud"
}

# A cloud node that bridges a lab to the GNS3 server's network. The server
# does not check that a host interface exists when it creates the node, so the
# name is only as good as what you type. ethernet maps a host network
# interface, tap a tap device, udp a tunnel.
resource "gns3_cloud" "uplink" {
  project_id = gns3_project.lab.project_id
  name       = "Uplink"

  port {
    name        = "host-tap"
    port_number = 0
    type        = "tap"
    interface   = "tap-lab0"
  }

  port {
    name        = "tunnel"
    port_number = 1
    type        = "udp"
    interface   = "udp:10000:127.0.0.1:10001"
  }
}

output "cloud_ports" {
  value = gns3_cloud.uplink.ports
}
