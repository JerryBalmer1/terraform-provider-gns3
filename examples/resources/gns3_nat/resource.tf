resource "gns3_project" "lab" {
  name = "tf-example-nat"
}

# A NAT node gives a lab a way out through the GNS3 server's host. It needs
# that host's NAT interface: a Windows server without VMware (no vmnet8)
# refuses to create it.
resource "gns3_nat" "internet" {
  project_id = gns3_project.lab.project_id
  name       = "NAT1"
  x          = 200
  y          = 0
}

output "nat_ports" {
  value = gns3_nat.internet.ports
}
