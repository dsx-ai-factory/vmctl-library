# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

packer {
  required_version = ">= 1.14.0"
  required_plugins {
    qemu = {
      version = "= 1.1.5"
      source  = "github.com/hashicorp/qemu"
    }
  }
}

locals {
  vm_name = "library/nvswitch-amd64"
  vm_from = "library/ubuntu-26.04-amd64:latest"
}

variable "vm_ssh_authorized_key" {
  type      = string
  sensitive = true
}

variable "vm_ssh_private_key_file" {
  type      = string
  sensitive = true
}

variable "vm_parent_url" { type = string }
variable "vm_parent_checksum" { type = string }
variable "vm_parent_virtual_size_bytes" { type = string }

variable "qemu_accelerator" {
  type    = string
  default = ""
}

variable "qemu_cpu_model" {
  type    = string
  default = "host"
}

source "qemu" "nvswitch" {
  accelerator          = var.qemu_accelerator
  iso_url              = var.vm_parent_url
  iso_checksum         = var.vm_parent_checksum
  disk_image           = true
  qemu_binary          = "qemu-system-x86_64"
  machine_type         = "q35"
  cpu_model            = var.qemu_cpu_model
  headless             = true
  format               = "qcow2"
  use_backing_file     = true
  skip_compaction      = true
  disk_size            = "40G"
  output_directory     = "output/nvswitch"
  vm_name              = "nvswitch.qcow2"
  memory               = 8192
  cpus                 = 4
  ssh_username         = "vm"
  ssh_private_key_file = var.vm_ssh_private_key_file
  ssh_timeout          = "10m"
  shutdown_command     = "sudo shutdown -P now"
  cd_label             = "cidata"
  cd_content = {
    "meta-data" = "instance-id: vm-library-nvswitch\nlocal-hostname: nvswitch\n"
    "user-data" = <<-CLOUD
      #cloud-config
      users:
        - name: vm
          groups: [adm, sudo]
          shell: /bin/bash
          sudo: ALL=(ALL) NOPASSWD:ALL
          ssh_authorized_keys:
            - ${var.vm_ssh_authorized_key}
      disable_root: true
      ssh_pwauth: false
    CLOUD
  }
}

build {
  sources = ["source.qemu.nvswitch"]

  provisioner "file" {
    source      = "inputs"
    destination = "/tmp/nvswitch-source"
  }
  provisioner "shell" {
    execute_command = "chmod +x '{{ .Path }}'; sudo -E '{{ .Path }}'"
    script          = "inputs/provision.sh"
  }
}

locals {
  vm_format     = "qcow2"
  vm_arch       = "x86_64"
  vm_cpus       = "2"
  vm_memory_mib = "1024"
  vm_ssh_user   = "vm"
  vm_probes     = jsonencode({ version = 1, readiness = { provider = "ssh", attempts = 60, interval = "2s", timeout = "30s", user = "vm", command = ["bash", "-ceu", "systemctl is-active --quiet nvos-sim.service; curl --silent --insecure --output /dev/null https://127.0.0.1/nvue_v1/system"] } })
}
