# Actions need Terraform 1.14 or later.
resource "gns3_project" "lab" {
  name = "tf-example-capture"
}

data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc1" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC1"
  x           = -150
}

resource "gns3_node" "pc2" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC2"
  x           = 150
}

action "gns3_start_nodes" "start" {
  config {
    project_id = gns3_project.lab.project_id
  }
}

# A capture needs a running device on the link, and the action never starts
# one: the same action_trigger lists gns3_start_nodes first.
action "gns3_start_capture" "pc1_pc2" {
  config {
    project_id        = gns3_project.lab.project_id
    link_id           = gns3_link.pc1_pc2.link_id
    capture_file_name = "pc1-pc2.pcap"
    data_link_type    = "DLT_EN10MB"
  }
}

resource "gns3_link" "pc1_pc2" {
  project_id = gns3_project.lab.project_id

  node {
    node_id        = gns3_node.pc1.node_id
    adapter_number = gns3_node.pc1.ports[0].adapter_number
    port_number    = gns3_node.pc1.ports[0].port_number
  }

  node {
    node_id        = gns3_node.pc2.node_id
    adapter_number = gns3_node.pc2.ports[0].adapter_number
    port_number    = gns3_node.pc2.ports[0].port_number
  }

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.gns3_start_nodes.start, action.gns3_start_capture.pc1_pc2]
    }
  }
}

# After a refresh the link reports the capture:
#   gns3_link.pc1_pc2.capturing          true while it runs
#   gns3_link.pc1_pc2.capture_file_path  where the pcap is on the GNS3 server
