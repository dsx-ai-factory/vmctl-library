/* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: MIT
 * Direct DOCA Flow qualification, using the installed vendor switch sample main.
 */
#include <stdio.h>
#include <string.h>
#include <inttypes.h>
#include <doca_flow.h>
#include <flow_common.h>
#include <flow_switch_common.h>

#define CASES 4
static const char *names[CASES] = {"forward", "drop", "rewrite", "route"};
#define CHECK(call) do { result = (call); if (result != DOCA_SUCCESS) goto done; } while (0)

static doca_error_t create_case(struct doca_flow_port *port, unsigned index,
                               struct doca_flow_pipe **pipe, struct doca_flow_pipe_entry **entry,
                               struct entries_status *status, struct doca_flow_pipe *next)
{
    struct doca_flow_pipe_cfg *cfg = NULL;
    struct doca_flow_match match = {0};
    struct doca_flow_actions action = {0}, *actions[] = {&action};
    struct doca_flow_monitor monitor = {.counter_type = DOCA_FLOW_RESOURCE_TYPE_NON_SHARED};
    struct doca_flow_fwd fwd = {.type = DOCA_FLOW_FWD_PORT, .port_id = 1};
    struct doca_flow_fwd miss = {.type = DOCA_FLOW_FWD_DROP};
    struct doca_flow_action_desc desc = {0};
    struct doca_flow_action_descs descriptions = {.nb_action_desc = 1, .desc_array = &desc};
    struct doca_flow_action_descs *descs[] = {&descriptions};
    doca_error_t result, cleanup;
    match.parser_meta.outer_l3_type = DOCA_FLOW_L3_META_IPV4;
    match.parser_meta.outer_l4_type = DOCA_FLOW_L4_META_UDP;
    match.outer.l4_type_ext = DOCA_FLOW_L4_TYPE_EXT_UDP;
    match.outer.udp.l4_port.dst_port = DOCA_HTOBE16(10001 + index);
    if (next) { miss.type = DOCA_FLOW_FWD_PIPE; miss.next_pipe = next; }
    if (index == 0) fwd.port_id = UINT16_MAX;
    if (index == 1) fwd.type = DOCA_FLOW_FWD_DROP;
    if (index >= 2) {
        SET_MAC_ADDR(action.outer.eth.src_mac, 0x02, 0xdc, 0xa0, 0, 0, 0x55);
        SET_MAC_ADDR(action.outer.eth.dst_mac, 0x02, 0xdc, 0xa0, 0, 0, 0x10);
        action.outer.l3_type = DOCA_FLOW_L3_TYPE_IP4;
    }
    if (index == 2) {
        action.outer.ip4.src_ip = BE_IPV4_ADDR(203, 0, 113, 10);
        action.outer.ip4.dst_ip = BE_IPV4_ADDR(203, 0, 113, 20);
        action.outer.l4_type_ext = DOCA_FLOW_L4_TYPE_EXT_UDP;
        action.outer.udp.l4_port.src_port = DOCA_HTOBE16(20003);
        action.outer.udp.l4_port.dst_port = DOCA_HTOBE16(20004);
    }
    if (index == 3) {
        match.outer.l3_type = DOCA_FLOW_L3_TYPE_IP4;
        match.outer.ip4.dst_ip = BE_IPV4_ADDR(10, 20, 0, 2);
        desc.type = DOCA_FLOW_ACTION_ADD;
        desc.field_op.dst.field_string = "outer.ipv4.ttl";
        desc.field_op.width = 8;
        action.outer.ip4.ttl = UINT8_MAX;
    }
    CHECK(doca_flow_pipe_cfg_create(&cfg, port));
    CHECK(set_flow_pipe_cfg(cfg, names[index], DOCA_FLOW_PIPE_BASIC, index == 0));
    CHECK(doca_flow_pipe_cfg_set_nr_entries(cfg, 2));
    CHECK(doca_flow_pipe_cfg_set_match(cfg, &match, NULL));
    CHECK(doca_flow_pipe_cfg_set_actions(cfg, actions, NULL, index == 3 ? descs : NULL, 1));
    CHECK(doca_flow_pipe_cfg_set_monitor(cfg, &monitor));
    CHECK(doca_flow_pipe_create(cfg, &fwd, &miss, pipe));
    memset(&match, 0, sizeof(match));
    memset(&action, 0, sizeof(action));
    fwd.port_id = 1;
    CHECK(doca_flow_pipe_basic_add_entry(0, *pipe, &match, 0, &action, NULL, index == 0 ? &fwd : NULL, 0, status, entry));
done:
    if (cfg) {
        cleanup = doca_flow_pipe_cfg_destroy(cfg);
        if (result == DOCA_SUCCESS) result = cleanup;
        else if (cleanup != DOCA_SUCCESS)
            fprintf(stderr, "warning: DOCA cleanup failed: %s\n", doca_error_get_descr(cleanup));
    }
    return result;
}

/* Signature of the upstream flow_switch_single sample's workload. */
doca_error_t flow_switch(int nb_queues, int nb_ports, struct flow_switch_ctx *ctx)
{
    struct flow_resources resources = {.mode = DOCA_FLOW_RESOURCE_MODE_PORT, .nr_counters = 16};
    uint32_t shared[SHARED_RESOURCE_NUM_VALUES] = {0};
    uint32_t action_sizes[nb_ports];
    struct doca_flow_port *ports[nb_ports];
    struct doca_flow_pipe *pipes[CASES] = {0};
    struct doca_flow_pipe_entry *entries[CASES] = {0};
    struct entries_status status = {0};
    struct doca_flow_port *sw;
    doca_error_t result, cleanup;
    char command[64];
    bool ports_started = false;
    memset(ports, 0, sizeof(ports));
    result = init_doca_flow(nb_queues, "switch,hws", &resources, shared);
    if (result != DOCA_SUCCESS) return result;
    ARRAY_INIT(action_sizes, ACTIONS_MEM_SIZE(16));
    CHECK(init_doca_flow_switch_ports(ctx->devs_ctx.devs_manager, ctx->devs_ctx.nb_devs,
                                    ports, nb_ports, action_sizes, &resources));
    ports_started = true;
    sw = doca_flow_port_switch_get(NULL);
    for (int i = CASES - 1; i >= 0; --i) {
        printf("INSTALL %s\n", names[i]); fflush(stdout);
        CHECK(create_case(sw, i, &pipes[i], &entries[i], &status, i + 1 < CASES ? pipes[i + 1] : NULL));
        CHECK(doca_flow_entries_process(sw, 0, DEFAULT_TIMEOUT_US, 1));
        if (status.failure || status.nb_processed != CASES - i) {
            result = DOCA_ERROR_BAD_STATE; goto done;
        }
    }
    puts("MLX5_FLOW_READY"); fflush(stdout);
    while (fgets(command, sizeof(command), stdin)) {
        if (strcmp(command, "quit\n") == 0) break;
        if (strcmp(command, "remove\n") == 0 || strcmp(command, "add\n") == 0 ||
            strcmp(command, "host\n") == 0 || strcmp(command, "sf\n") == 0) {
            struct doca_flow_match match = {0};
            struct doca_flow_actions actions = {0};
            struct doca_flow_fwd fwd = {.type = DOCA_FLOW_FWD_PORT, .port_id = strcmp(command, "sf\n") == 0 ? 2 : 1};
            memset(&status, 0, sizeof(status));
            if (strcmp(command, "remove\n") == 0 && entries[0]) {
                CHECK(doca_flow_pipe_remove_entry(0, 0, entries[0]));
                entries[0] = NULL;
            } else if (strcmp(command, "add\n") == 0 && !entries[0]) {
                CHECK(doca_flow_pipe_basic_add_entry(0, pipes[0], &match, 0, &actions, NULL, &fwd, 0, &status, &entries[0]));
            } else if (entries[0] && (strcmp(command, "host\n") == 0 || strcmp(command, "sf\n") == 0)) {
                CHECK(doca_flow_pipe_basic_update_entry(0, pipes[0], 0, &actions, NULL, &fwd, 0, entries[0]));
            } else { result = DOCA_ERROR_BAD_STATE; goto done; }
            CHECK(doca_flow_entries_process(sw, 0, DEFAULT_TIMEOUT_US, 1));
            if (status.failure || status.nb_processed != 1) { result = DOCA_ERROR_BAD_STATE; goto done; }
            printf("MLX5_FLOW_CHANGED %s", command); fflush(stdout);
            continue;
        }
        if (strcmp(command, "stats\n") != 0) { result = DOCA_ERROR_INVALID_VALUE; goto done; }
        for (unsigned i = 0; i < CASES; ++i) {
            if (!entries[i]) continue;
            struct doca_flow_resource_query query = {0};
            CHECK(doca_flow_resource_query_entry(entries[i], &query));
            printf("COUNTER %s packets=%" PRIu64 " bytes=%" PRIu64 "\n", names[i], query.counter.total_pkts, query.counter.total_bytes);
        }
        puts("MLX5_FLOW_STATS_DONE"); fflush(stdout);
    }
    if (ferror(stdin)) result = DOCA_ERROR_IO_FAILED;
done:
    if (ports_started) {
        cleanup = stop_doca_flow_ports(nb_ports, ports);
        if (result == DOCA_SUCCESS) result = cleanup;
        else if (cleanup != DOCA_SUCCESS)
            fprintf(stderr, "warning: DOCA cleanup failed: %s\n", doca_error_get_descr(cleanup));
    }
    doca_flow_destroy();
    return result;
}
