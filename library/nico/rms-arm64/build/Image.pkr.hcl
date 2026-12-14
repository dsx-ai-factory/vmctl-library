# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

# Adds the Rack Management Service to an ARM64 NICo control-plane image. The
# parent is the caller's: build with `vm image build --from <control plane>`.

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
  vm_name = "library/nico-rms-arm64"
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

# The RMS API server compiles from source inside the build VM.
variable "nico_build_cpus" {
  type    = number
  default = 16
}

variable "nico_build_memory_mib" {
  type    = number
  default = 32768
}

# The name RMS installs on every switch and NICo verifies on NMX-C.
variable "nico_rms_switch_dns_domain" {
  type    = string
  default = "nvswitch.nico.test"
}

variable "qemu_accelerator" {
  type    = string
  default = ""
}

variable "qemu_cpu_model" {
  type    = string
  default = ""
}

source "qemu" "nico_rms" {
  accelerator          = var.qemu_accelerator
  iso_url              = var.vm_parent_url
  iso_checksum         = var.vm_parent_checksum
  disk_image           = true
  qemu_binary          = "qemu-system-aarch64"
  machine_type         = "virt"
  cpu_model            = var.qemu_cpu_model != "" ? var.qemu_cpu_model : (var.vm_cpu_model)
  efi_boot             = true
  efi_firmware_code    = "/usr/share/AAVMF/AAVMF_CODE.fd"
  efi_firmware_vars    = "/usr/share/AAVMF/AAVMF_VARS.fd"
  efi_drop_efivars     = true
  headless             = true
  format               = "qcow2"
  use_backing_file     = true
  skip_compaction      = true
  disk_discard         = "unmap"
  disk_detect_zeroes   = "unmap"
  disk_size            = "220G"
  output_directory     = "output/nico-rms"
  vm_name              = "nico-rms.qcow2"
  memory               = var.nico_build_memory_mib
  cpus                 = var.nico_build_cpus
  ssh_username         = "vm"
  ssh_private_key_file = var.vm_ssh_private_key_file
  ssh_timeout          = "45m"
  shutdown_command     = "sudo shutdown -P now"
  cd_label             = "cidata"
  cd_content = {
    "meta-data" = "instance-id: vm-library-nico-rms-build\nlocal-hostname: nico-control-plane\n"
    "user-data" = <<-CLOUD
      #cloud-config
      users:
        - name: vm
          groups: [adm, sudo]
          shell: /bin/bash
          sudo: ALL=(ALL) NOPASSWD:ALL
          ssh_authorized_keys:
            - ${var.vm_ssh_authorized_key}
      write_files:
        - path: /etc/vm/environment
          owner: root:root
          permissions: '0600'
          content: |
            NICO_CONFIGURE_RUNTIME=false
      disable_root: true
      ssh_pwauth: false
    CLOUD
  }
}

build {
  sources = ["source.qemu.nico_rms"]

  provisioner "shell" {
    inline = ["install -d -m 0755 /tmp/nico-rms"]
  }

  provisioner "file" {
    sources = [
      "source.env",
      "Containerfile",
      "build-rms.sh",
      "rms_values.py",
      "prepare-core-values.py",
    ]
    destination = "/tmp/nico-rms/"
  }

  provisioner "file" {
    source      = "inputs/site-config.toml"
    destination = "/tmp/nico-rms/site-config.toml"
  }

  provisioner "file" {
    content     = "${var.nico_rms_switch_dns_domain}\n"
    destination = "/tmp/nico-rms/switch-dns-domain"
  }

  provisioner "shell" {
    execute_command = "chmod +x '{{ .Path }}'; sudo -E '{{ .Path }}'"
    script          = "provision.sh"
  }
}

locals {
  vm_format     = "qcow2"
  vm_arch       = "aarch64"
  vm_cpus       = "16"
  vm_memory_mib = "32768"
  vm_ssh_user   = "vm"
  vm_probes     = jsonencode({ version = 1, readiness = { provider = "ssh", timeout = "30s", user = "vm", command = ["sh", "-ceu", "test -f /run/vm-nico-control-plane-ready; /snap/bin/microk8s status --wait-ready >/dev/null; /snap/bin/microk8s kubectl rollout status deployment/nico-api -n nico-system --timeout=10s >/dev/null; /snap/bin/microk8s kubectl rollout status deployment/nico-rest-api -n nico-rest --timeout=10s >/dev/null; /snap/bin/microk8s kubectl rollout status deployment/rms-api-server -n rack-manager --timeout=10s >/dev/null; if test -x /usr/local/libexec/nico-local-check-published-services; then sudo /usr/local/libexec/nico-local-check-published-services >/dev/null; fi"], attempts = 100, interval = "20s" } })
}
