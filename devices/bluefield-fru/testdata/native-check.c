/* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: MIT */
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

static uint32_t (*transfer)(uint64_t, uint32_t, uint8_t);
static void send_request(uint64_t handle, const uint8_t *bytes, size_t length)
{
    assert(transfer(handle, 0, 0) == 0);
    for (size_t i = 0; i < length; ++i) {
        assert(transfer(handle, 2, bytes[i]) == 0);
    }
    assert(transfer(handle, 5, 0) == 0);
}

int main(int argc, char **argv)
{
    assert(argc == 5);
    void *lib = dlopen(argv[1], RTLD_NOW);
    if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 1; }
    uint64_t (*open_device)(char *, char *, uint32_t) = dlsym(lib, "VMDeviceOpen");
    void (*close_device)(uint64_t) = dlsym(lib, "VMDeviceClose");
    void (*reset_device)(uint64_t) = dlsym(lib, "VMDeviceReset");
    uint32_t (*reply)(uint64_t, uint8_t *, uint8_t *, uint32_t) = dlsym(lib, "VMDeviceI2CReply1");
    transfer = dlsym(lib, "VMDeviceI2CTransfer1");
    assert(open_device && close_device && reset_device && reply && transfer);
    char error[1024] = {0};
    uint64_t fru = open_device(argv[2], error, sizeof(error));
    if (!fru) { fprintf(stderr, "%s\n", error); return 1; }
    assert(transfer(fru, 0, 0) == 0);
    assert(transfer(fru, 2, 0) == 0);
    assert(transfer(fru, 2, 0x79) == 0);
    assert(transfer(fru, 2, 0xff) == 1); /* Read-only after the two-byte offset. */
    assert(transfer(fru, 1, 0) == 0);    /* Repeated START preserves the offset. */
    const uint8_t mac[] = {2, 0, 0, 2, 0, 1};
    for (size_t i = 0; i < sizeof(mac); ++i) { assert(transfer(fru, 3, 0) == mac[i]); }
    assert(transfer(fru, 4, 0) == 0);
    assert(transfer(fru, 5, 0) == 0);
    reset_device(fru);
    assert(transfer(fru, 1, 0) == 0);
    assert(transfer(fru, 3, 0) == 1); /* Header, after reset discarded the cursor. */

    uint64_t ipmb = open_device(argv[3], error, sizeof(error));
    if (!ipmb) { fprintf(stderr, "%s\n", error); return 1; }
    const uint8_t info[] = {0x28, 0x78, 0x40, 0x04, 0x10, 18, 0x9a};
    const uint8_t expected[] = {0x2c, 0x94, 0x60, 4, 0x10, 0, 0x9b, 0, 0, 0xf1};
    uint8_t dest = 0, bytes[255] = {0};
    send_request(ipmb, info, sizeof(info));
    assert(reply(ipmb, &dest, bytes, sizeof(bytes)) == sizeof(expected));
    assert(dest == 0x20 && memcmp(bytes, expected, sizeof(expected)) == 0);
    assert(reply(ipmb, &dest, bytes, sizeof(bytes)) == 0);
    send_request(ipmb, info, sizeof(info));
    reset_device(ipmb);
    assert(reply(ipmb, &dest, bytes, sizeof(bytes)) == 0);
    uint8_t read[] = {0x28, 0x78, 0x40, 0x04, 0x11, 18, 0, 0, 255, 0};
    for (size_t i = 2; i < sizeof(read) - 1; ++i) { read[sizeof(read)-1] -= read[i]; }
    send_request(ipmb, read, sizeof(read));
    const size_t length = reply(ipmb, &dest, bytes, sizeof(bytes));
    assert(length == 163);
    assert(dest == 0x20 && bytes[5] == 0 && bytes[6] == 155);
    uint8_t sum = dest << 1;
    for (size_t i = 0; i < 2; ++i) { sum += bytes[i]; }
    assert(sum == 0);
    sum = 0;
    for (size_t i = 2; i < length; ++i) { sum += bytes[i]; }
    assert(sum == 0);
    assert(open_device(argv[4], error, sizeof(error)) == 0);
    assert(strstr(error, "pf0_mac"));
    close_device(ipmb);
    close_device(fru);
    return 0;
}
