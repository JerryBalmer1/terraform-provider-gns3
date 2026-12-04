# Actions need Terraform 1.14 or later.
#
# Stop the capture started by the gns3_start_capture example. Run it on demand:
#   terraform apply -invoke=action.gns3_stop_capture.pc1_pc2
# It is idempotent: stopping a link that is not capturing succeeds. The capture
# file name and path stay on the link (gns3_link.pc1_pc2.capture_file_path).
action "gns3_stop_capture" "pc1_pc2" {
  config {
    project_id = gns3_link.pc1_pc2.project_id
    link_id    = gns3_link.pc1_pc2.link_id
  }
}
