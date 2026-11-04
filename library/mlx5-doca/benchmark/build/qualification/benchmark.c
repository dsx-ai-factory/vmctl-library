/* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: MIT
 * Two bidirectional MAC-source rules for comparable iperf3 measurements.
 * Packet forwarding is performed by the device, not by this application.
 */
#include <stdio.h>
#include <string.h>
#include <inttypes.h>
#include <doca_flow.h>
#include <flow_common.h>
#include <flow_switch_common.h>

#define CHECK(call) do { result = (call); if (result != DOCA_SUCCESS) goto done; } while (0)
static const char *names[] = {"peer_to_host", "host_to_peer"};

/* Use the unmodified vendor switch sample's startup/argument handling. */
doca_error_t flow_switch(int nb_queues, int nb_ports, struct flow_switch_ctx *ctx)
{
    struct flow_resources resources = {.mode = DOCA_FLOW_RESOURCE_MODE_PORT, .nr_counters = 16};
    uint32_t shared[SHARED_RESOURCE_NUM_VALUES] = {0};
    uint32_t action_sizes[nb_ports];
    struct doca_flow_port *ports[nb_ports];
    struct doca_flow_pipe_cfg *cfg = NULL;
    struct doca_flow_pipe *pipe = NULL;
    struct doca_flow_pipe_entry *entries[2] = {0};
    struct entries_status status = {0};
    struct doca_flow_match match = {0};
    struct doca_flow_monitor monitor = {.counter_type = DOCA_FLOW_RESOURCE_TYPE_NON_SHARED};
    struct doca_flow_fwd fwd = {.type = DOCA_FLOW_FWD_PORT, .port_id = UINT16_MAX};
    struct doca_flow_fwd miss = {.type = DOCA_FLOW_FWD_DROP};
    struct doca_flow_port *sw;
    doca_error_t result, cleanup;
    bool ports_started = false;
    char command[64];
    memset(ports, 0, sizeof(ports));
    result = init_doca_flow(nb_queues, "switch,hws", &resources, shared);
    if (result != DOCA_SUCCESS) return result;
    ARRAY_INIT(action_sizes, ACTIONS_MEM_SIZE(16));
    CHECK(init_doca_flow_switch_ports(ctx->devs_ctx.devs_manager, ctx->devs_ctx.nb_devs,
                                    ports, nb_ports, action_sizes, &resources));
    ports_started = true;
    sw = doca_flow_port_switch_get(NULL);
    CHECK(doca_flow_pipe_cfg_create(&cfg, sw));
    CHECK(set_flow_pipe_cfg(cfg, "BENCHMARK_BIDIRECTIONAL", DOCA_FLOW_PIPE_BASIC, true));
    CHECK(doca_flow_pipe_cfg_set_nr_entries(cfg, 2));
    memset(match.outer.eth.src_mac, 0xff, sizeof(match.outer.eth.src_mac));
    CHECK(doca_flow_pipe_cfg_set_match(cfg, &match, NULL));
    CHECK(doca_flow_pipe_cfg_set_monitor(cfg, &monitor));
    CHECK(doca_flow_pipe_create(cfg, &fwd, &miss, &pipe));
    for (unsigned i = 0; i < 2; ++i) {
        memset(&match, 0, sizeof(match));
        if (i == 0) {
            SET_MAC_ADDR(match.outer.eth.src_mac, 0x02, 0xdc, 0xa0, 0, 1, 1);
            fwd.port_id = 1; /* host PF representor */
        } else {
            SET_MAC_ADDR(match.outer.eth.src_mac, 0x02, 0xdc, 0xa0, 0, 0, 0x10);
            fwd.port_id = 0; /* uplink/wire */
        }
        CHECK(doca_flow_pipe_basic_add_entry(0, pipe, &match, 0, NULL, NULL, &fwd, 0, &status, &entries[i]));
        CHECK(doca_flow_entries_process(sw, 0, DEFAULT_TIMEOUT_US, 1));
        if (status.failure || status.nb_processed != i + 1) { result = DOCA_ERROR_BAD_STATE; goto done; }
    }
    puts("MLX5_BENCH_READY mode=doca peer_to_host=1 host_to_wire=0"); fflush(stdout);
    while (fgets(command, sizeof(command), stdin)) {
        if (strcmp(command, "quit\n") == 0) break;
        if (strcmp(command, "stats\n") != 0) { result = DOCA_ERROR_INVALID_VALUE; goto done; }
        for (unsigned i = 0; i < 2; ++i) {
            struct doca_flow_resource_query query = {0};
            CHECK(doca_flow_resource_query_entry(entries[i], &query));
            printf("COUNTER %s packets=%" PRIu64 " bytes=%" PRIu64 "\n", names[i], query.counter.total_pkts, query.counter.total_bytes);
        }
        puts("MLX5_BENCH_STATS_DONE"); fflush(stdout);
    }
    if (ferror(stdin)) result = DOCA_ERROR_IO_FAILED;
done:
    if (cfg) {
        cleanup = doca_flow_pipe_cfg_destroy(cfg);
        if (result == DOCA_SUCCESS) result = cleanup;
        else if (cleanup != DOCA_SUCCESS) fprintf(stderr, "warning: DOCA configuration cleanup failed: %s\n", doca_error_get_descr(cleanup));
    }
    if (ports_started) {
        cleanup = stop_doca_flow_ports(nb_ports, ports);
        if (result == DOCA_SUCCESS) result = cleanup;
        else if (cleanup != DOCA_SUCCESS) fprintf(stderr, "warning: DOCA port cleanup failed: %s\n", doca_error_get_descr(cleanup));
    }
    doca_flow_destroy();
    return result;
}
