# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Reads the output of `udevadm monitor --kernel`. Sourced by fault-guest.sh
# in the guest and by selftest.sh.
# shellcheck shell=bash

# count_changes FILE DEVPATH prints how many kernel `change` uevents in FILE
# are for exactly the PCI device at DEVPATH. A monitor line is
#
#   KERNEL[1234.567890] change   /devices/pci0000:00/0000:00:05.0 (pci)
#
# Other actions, other devices, devices below DEVPATH and udev's own (UDEV)
# events do not count.
count_changes() {
    awk -v devpath="$2" '
        $1 ~ /^KERNEL\[[0-9.]+\]$/ && $2 == "change" && $3 == devpath && $4 == "(pci)" { n++ }
        END { print n + 0 }
    ' "$1"
}
