resource "gns3_project" "lab" {
  name = "tf-example-qemu"
}

# A QEMU VM. Set platform (the server picks its qemu-system-<platform>) or
# qemu_path. Every setting you leave out takes the server's default and is not
# drift. To boot from a disk, add hda_disk_image = "<file name>" for an image
# the server has (see gns3_image).
resource "gns3_qemu" "vm1" {
  project_id    = gns3_project.lab.project_id
  name          = "VM1"
  platform      = "x86_64"
  ram           = 512
  cpus          = 2
  adapters      = 2
  adapter_type  = "virtio-net-pci"
  boot_priority = "cd"
}

# One entry per adapter; adapter N is adapter_number N, port_number 0.
output "vm1_ports" {
  value = gns3_qemu.vm1.ports
}
