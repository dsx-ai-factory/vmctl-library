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
  vm_name = "library/mlx5-doca-benchmark"
  # Match the Ubuntu release supported by the pinned vendor DOCA packages.
  vm_from = "library/mlx5-doca:latest"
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

source "qemu" "benchmark" {
  iso_url      = var.vm_parent_url
  iso_checksum = var.vm_parent_checksum
  disk_image   = true
  qemu_binary  = "qemu-system-aarch64"
  machine_type = "virt"
  accelerator = "kvm"
  # QEMU 10 TCG can leave AAVMF spinning before disk boot with cpu=max.
  cpu_model            = var.vm_cpu_model
  efi_boot             = true
  efi_firmware_code    = "/usr/share/AAVMF/AAVMF_CODE.fd"
  efi_firmware_vars    = "/usr/share/AAVMF/AAVMF_VARS.fd"
  efi_drop_efivars     = true
  qemuargs             = [["-serial", "file:/tmp/vm-mlx5-benchmark-serial.log"]]
  headless             = true
  format               = "qcow2"
  use_backing_file     = true
  skip_compaction      = true
  disk_size            = "32G"
  output_directory     = "output/benchmark"
  vm_name              = "benchmark.qcow2"
  memory               = 8192
  cpus                 = 8
  ssh_username         = "vm"
  ssh_private_key_file = var.vm_ssh_private_key_file
  ssh_timeout          = "30m"
  shutdown_command     = "sudo shutdown -P now"
  cd_label             = "cidata"
  cd_content = {
    "meta-data" = "instance-id: vm-mlx5-benchmark\nlocal-hostname: dca\n"
    "user-data" = <<-CLOUD
      #cloud-config
      bootcmd:
        - systemctl mask --runtime apt-daily.service apt-daily-upgrade.service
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
  sources = ["source.qemu.benchmark"]
  provisioner "shell" {
    inline = ["mkdir -p /tmp/mlx5-benchmark"]
  }
  provisioner "file" {
    source = "./"
    destination = "/tmp/mlx5-benchmark"
  }
  provisioner "shell" {
    inline = ["sudo bash /tmp/mlx5-benchmark/provision.sh"]
  }
}

locals {
  vm_format     = "qcow2"
  vm_arch       = "aarch64"
  vm_cpus       = "4"
  vm_memory_mib = "8192"
  vm_ssh_user   = "vm"
  vm_probes = jsonencode({
    version = 1
    readiness = {
      provider = "ssh"
      attempts = 60
      interval = "2s"
      timeout = "10s"
      user = "vm"
      command = ["sh", "-ceu", "test -x /usr/local/bin/mlx5-flow-bench; test -x /usr/local/bin/mlx5-flow-qualify; test -x /usr/local/bin/doca_flow_switch_single; test -x /usr/local/sbin/mlx5-flow-prepare; test -x /usr/local/sbin/mlx5-ovs; test -f /usr/share/vm/mlx5-doca-runtime; command -v ovs-vsctl"]
    }
  })
}
