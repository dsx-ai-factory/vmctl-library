// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
//
// Counts GPUs the way NICo's Scout decides whether to run nvidia-smi
// (crates/host-support/src/hardware_enumeration.rs at infra-controller
// 5bd234db): a libudev enumeration matching sysattr vendor=0x10de and
// driver=nvidia. Prints the count and each matching syspath.
#include <libudev.h>
#include <stdio.h>

int main(void)
{
	struct udev *udev = udev_new();
	struct udev_enumerate *enumerate;
	struct udev_list_entry *entry;
	int count = 0;

	if (!udev) {
		fprintf(stderr, "could not create a udev context\n");
		return 1;
	}
	enumerate = udev_enumerate_new(udev);
	if (!enumerate ||
	    udev_enumerate_add_match_sysattr(enumerate, "vendor", "0x10de") < 0 ||
	    udev_enumerate_add_match_sysattr(enumerate, "driver", "nvidia") < 0 ||
	    udev_enumerate_scan_devices(enumerate) < 0) {
		fprintf(stderr, "udev enumeration failed\n");
		return 1;
	}
	udev_list_entry_foreach(entry, udev_enumerate_get_list_entry(enumerate)) {
		printf("%s\n", udev_list_entry_get_name(entry));
		count++;
	}
	printf("count %d\n", count);
	udev_enumerate_unref(enumerate);
	udev_unref(udev);
	return 0;
}
