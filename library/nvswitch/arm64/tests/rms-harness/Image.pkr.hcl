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
  vm_name = "library-test/nvswitch-rms-arm64"
  vm_from = "library/ubuntu-26.04-arm64:latest"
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

variable "vm_cpu_model" {
  type    = string
  default = "host"
}

# Public build arguments: vm_* names are reserved by the vm CLI.
variable "rms_cpu_model" {
  type = string
  default = ""
}

variable "qemu_accelerator" {
  type    = string
  default = ""
}

variable "qemu_cpu_model" {
  type    = string
  default = ""
}

source "qemu" "rms" {
  accelerator          = var.qemu_accelerator
  iso_url              = var.vm_parent_url
  iso_checksum         = var.vm_parent_checksum
  disk_image           = true
  qemu_binary          = "qemu-system-aarch64"
  machine_type         = "virt"
  cpu_model            = var.qemu_cpu_model != "" ? var.qemu_cpu_model : (var.rms_cpu_model != "" ? var.rms_cpu_model : var.vm_cpu_model)
  efi_boot             = true
  efi_firmware_code    = "/usr/share/AAVMF/AAVMF_CODE.fd"
  efi_firmware_vars    = "/usr/share/AAVMF/AAVMF_VARS.fd"
  efi_drop_efivars     = true
  headless             = true
  format               = "qcow2"
  use_backing_file     = true
  skip_compaction      = true
  disk_size            = "60G"
  output_directory     = "output/rms"
  vm_name              = "rms.qcow2"
  memory               = 8192
  cpus                 = 4
  ssh_username         = "vm"
  ssh_private_key_file = var.vm_ssh_private_key_file
  ssh_timeout          = "30m"
  shutdown_command     = "sudo shutdown -P now"
  cd_label             = "cidata"
  cd_content = {
    "meta-data" = "instance-id: vm-library-nvswitch-rms-arm64\nlocal-hostname: rms\n"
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
  sources = ["source.qemu.rms"]

  provisioner "file" {
    source      = "files"
    destination = "/tmp/rms-source"
  }
  provisioner "shell" {
    execute_command = "chmod +x '{{ .Path }}'; sudo -E '{{ .Path }}'"
    script          = "files/provision.sh"
  }
}

locals {
  vm_format     = "qcow2"
  vm_arch       = "aarch64"
  vm_cpus       = "2"
  vm_memory_mib = "1024"
  vm_ssh_user   = "vm"
  vm_probes     = jsonencode({ version = 1, readiness = { provider = "ssh", attempts = 60, interval = "2s", timeout = "30s", user = "vm", command = ["bash", "-ceu", "systemctl is-active --quiet rms.service; rack_manager_client 127.0.0.1 8801 --insecure version >/dev/null"] } })
}
