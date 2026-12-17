/* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: MIT
 * Read-only vport queries through unmodified rdma-core/DEVX.
 */
#include <errno.h>
#include <stdio.h>
#include <string.h>
#include <infiniband/verbs.h>
#include <infiniband/mlx5dv.h>

int main(int argc, char **argv)
{
    if (argc != 3 || (strcmp(argv[2], "local") && strcmp(argv[2], "remote") &&
                     strcmp(argv[2], "denied") && strcmp(argv[2], "absent") && strcmp(argv[2], "policy") &&
                     strcmp(argv[2], "localcaps") && strcmp(argv[2], "remotecaps") &&
                     strcmp(argv[2], "deniedcaps") && strcmp(argv[2], "absentcaps") &&
                     strcmp(argv[2], "esw") && strcmp(argv[2], "deniedesw") && strcmp(argv[2], "manager") && strcmp(argv[2], "localstates") && strcmp(argv[2], "deniedstates") && strcmp(argv[2], "uplink") && strcmp(argv[2], "denieduplink") && strcmp(argv[2], "switchcaps") && strcmp(argv[2], "deniedswitchcaps")))
        return 2;
    int count = 0, result = 1;
    struct ibv_device **devices = ibv_get_device_list(&count);
    struct ibv_context *ctx = NULL;
    struct mlx5dv_context_attr attr = { .flags = MLX5DV_CONTEXT_FLAGS_DEVX };
    unsigned char in[16] = {7, 0x54}, out[272] = {0}, state[16] = {0};
    if (!devices) return 1;
    for (int i = 0; i < count; ++i)
        if (!strcmp(ibv_get_device_name(devices[i]), argv[1])) {
            ctx = mlx5dv_open_device(devices[i], &attr);
            break;
        }
    if (!ctx) { perror("mlx5dv_open_device"); goto done; }
    in[8] = strcmp(argv[2], "local") ? 0x80 : 0;
    if (!strcmp(argv[2], "manager")) { in[10] = 0xff; in[11] = 0xfe; }
    int uplink = !strcmp(argv[2], "uplink") || !strcmp(argv[2], "denieduplink");
    if (uplink) { in[10] = 0xff; in[11] = 0xff; }
    int rc;
    if (!strcmp(argv[2], "localstates") || !strcmp(argv[2], "deniedstates")) {
        for (unsigned selector = 0; selector < 3; ++selector) {
            memset(in, 0, sizeof(in)); memset(state, 0, sizeof(state));
            in[0] = 7; in[1] = 0x50; in[7] = selector == 2 ? 2 : 1;
            if (selector == 1) { in[8] = 0x80; in[10] = 0xff; in[11] = 0xfe; }
            rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), state, sizeof(state));
            printf("selector=%u status=%u admin=%u up=%u rc=%d\n", selector, state[0], state[15] >> 4, state[15] & 15, rc);
            if (!strcmp(argv[2], "deniedstates")) {
                if (!rc || state[0] != 3) goto done;
            } else if (rc || state[0] || state[15] != 0x21) goto done;
        }
        result = 0;
        goto done;
    }
    if (!strcmp(argv[2], "esw") || !strcmp(argv[2], "deniedesw")) {
        const unsigned ports[] = {0, 0, 0xfffe, 0xffff, 1};
        for (unsigned i = 0; i < 5; ++i) {
            unsigned expected = !strcmp(argv[2], "deniedesw") || i == 4 ? 3 : 0;
            memset(in, 0, sizeof(in)); memset(out, 0, sizeof(out));
            in[0] = 7; in[1] = 0x52;
            in[8] = i == 0 ? 0 : 0x80;
            in[10] = ports[i] >> 8; in[11] = ports[i] & 255;
            rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), out, sizeof(out));
            printf("selector=%u port=%u status=%u rc=%d\n", i, ports[i], out[0], rc);
            if (out[0] != expected || (expected == 0 ? rc != 0 : rc == 0)) goto done;
            if (!expected)
                for (unsigned j = 16; j < sizeof(out); ++j)
                    if (out[j] != 0) { fprintf(stderr, "unexpected ESW context field\n"); goto done; }
        }
        result = 0;
        goto done;
    }
    if (strstr(argv[2], "caps")) {
        int switchcaps = strstr(argv[2], "switchcaps") != NULL;
        unsigned char caps[4112];
        in[0] = 1; in[1] = 0;
        in[8] = switchcaps || !strcmp(argv[2], "localcaps") ? 0 : 0x80;
        const unsigned modifiers[] = {0, 1, 0x40, 0x41};
        for (unsigned index = 0; index < 4; ++index) {
            unsigned mod = switchcaps ? 16 + index : modifiers[index];
            memset(caps, 0, sizeof(caps)); in[7] = mod;
            rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), caps, sizeof(caps));
            if (!strcmp(argv[2], "absentcaps") && !(mod & 1)) {
                if (rc || caps[0]) goto done;
                printf("configured maximum mod=%u available without host\n", mod);
                continue;
            }
            if (!strcmp(argv[2], "deniedcaps") || !strcmp(argv[2], "absentcaps") || !strcmp(argv[2], "deniedswitchcaps")) {
                unsigned expected = switchcaps ? 2 : !strcmp(argv[2], "deniedcaps") ? 3 : 5;
                printf("status=%u rc=%d\n", caps[0], rc);
                if (!(rc != 0 && caps[0] == expected)) goto done;
                continue;
            }
            if (rc || caps[0]) {
                fprintf(stderr, "caps query mod=%u rc=%d status=%u\n", mod, rc, caps[0]);
                goto done;
            }
            for (unsigned j = 16; j < sizeof(caps); ++j) printf("%02x", caps[j]);
            printf("\n");
        }
        result = 0;
        goto done;
    }
    if (!strcmp(argv[2], "policy")) {
        in[1] = 0x50; in[7] = 1;
        rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), state, sizeof(state));
        printf("{\"status\":%u,\"admin\":%u,\"up\":%u}\n", state[0], state[15] >> 4, state[15] & 15);
        result = !!(rc || state[0]);
        goto done;
    }
    rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), out, sizeof(out));
    if (!strcmp(argv[2], "denied") || !strcmp(argv[2], "absent") || !strcmp(argv[2], "denieduplink")) {
        int expected = !strcmp(argv[2], "absent") ? 5 : 3;
        printf("{\"status\":%u,\"rc\":%d}\n", out[0], rc);
        result = !(rc != 0 && out[0] == expected);
        goto done;
    }
    if (rc || out[0]) {
        fprintf(stderr, "context query rc=%d status=%u\n", rc, out[0]);
        goto done;
    }
    in[1] = 0x50;
    if (uplink) { in[7] = 2; in[8] = in[10] = in[11] = 0; }
    rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), state, sizeof(state));
    if (rc || state[0]) {
        fprintf(stderr, "state query rc=%d status=%u\n", rc, state[0]);
        goto done;
    }
    printf("{\"mtu\":%u,\"mac\":\"%02x:%02x:%02x:%02x:%02x:%02x\",\"admin\":%u,\"up\":%u",
           (out[54] << 8) | out[55], out[262], out[263], out[264], out[265],
           out[266], out[267], state[15] >> 4, state[15] & 0xf);
    const char *names[] = {"uc", "mc", "vlan"};
    for (unsigned kind = 0; kind < 3; ++kind) {
        unsigned char lists[784] = {0};
        unsigned stride = kind == 2 ? 4 : 8;
        in[1] = 0x54; in[12] = kind;
        if (uplink) { in[7] = 0; in[8] = 0x80; in[10] = in[11] = 0xff; }
        rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), lists, 272 + 64 * stride);
        unsigned n = ((lists[258] & 15) << 8) | lists[259];
        if (rc || lists[0] || n > 64) {
            fprintf(stderr, "list query kind=%u rc=%d status=%u count=%u\n", kind, rc, lists[0], n);
            goto done;
        }
        printf(",\"%s\":\"", names[kind]);
        for (unsigned j = 0; j < n * stride; ++j) printf("%02x", lists[272+j]);
        printf("\"");
    }
    printf("}\n");
    result = 0;
 done:
    if (ctx) ibv_close_device(ctx);
    ibv_free_device_list(devices);
    return result;
}
