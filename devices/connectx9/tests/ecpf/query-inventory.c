/* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: MIT
 * Read-only QUERY_ESW_FUNCTIONS through the stock rdma-core DEVX API.
 */
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <infiniband/verbs.h>
#include <infiniband/mlx5dv.h>

int main(int argc, char **argv)
{
    int count = 0, result = 1;
    struct ibv_device **devices = ibv_get_device_list(&count);
    struct ibv_context *ctx = NULL;
    struct mlx5dv_context_attr attr = { .flags = MLX5DV_CONTEXT_FLAGS_DEVX };
    unsigned char in[16] = { 0x07, 0x40 }, out[128] = {0};
    if (argc != 3 || !devices) {
        fprintf(stderr, "usage: %s DEVICE enabled|disabled|denied\n", argv[0]);
        goto done;
    }
    for (int i = 0; i < count; ++i)
        if (!strcmp(ibv_get_device_name(devices[i]), argv[1])) {
            ctx = mlx5dv_open_device(devices[i], &attr);
            break;
        }
    if (!ctx) {
        perror("mlx5dv_open_device");
        goto done;
    }
    errno = 0;
    int rc = mlx5dv_devx_general_cmd(ctx, in, sizeof(in), out, sizeof(out));
    printf("device=%s rc=%d errno=%d status=0x%02x disabled=%u num_vfs=%u total_vfs=%u\n",
           argv[1], rc, errno, out[0], out[17] & 1,
           (out[18] << 8) | out[19], (out[20] << 8) | out[21]);
    if (!strcmp(argv[2], "denied"))
        result = !(rc != 0 && out[0] == 2);
    else if (!strcmp(argv[2], "enabled") || !strcmp(argv[2], "disabled"))
        result = !(rc == 0 && out[0] == 0 &&
                   (out[17] & 1) == (!strcmp(argv[2], "disabled")) &&
                   !(out[18] || out[19] || out[20] || out[21]));
    else
        fprintf(stderr, "invalid expectation: %s\n", argv[2]);
 done:
    if (ctx) ibv_close_device(ctx);
    if (devices) ibv_free_device_list(devices);
    return result;
}
