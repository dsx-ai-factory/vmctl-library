<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. -->
<!-- SPDX-License-Identifier: MIT -->

# BF4 and CX9 resource parameters

Both devices accept these optional strings in their existing `parameters` map:

```yaml
parameters:
  max_stc: "16384"
  max_ste: "1048576"
  max_flow_counters: "524288"
```

Values are decimal counts or byte sizes, rather than base-two exponents.
They must be positive powers of two, except `max_eq`, which accepts any
integer from 1 through 255. `max_hairpin_bytes` must be at least 1024.
Invalid values fail device setup before guest initialization.

Omitting a parameter preserves its profile's default. STC capacity defaults
to **16,384**, increased from 8,192. All other defaults are retained.
An override applies to each attachment and is inherited by its SFs/VFs.
It does not create a device-wide pool shared by independent attachments.
Within a function, steering pools remain shared across owners and domains;
per-type and per-table limits continue to apply together.

| Parameters | Default | Maximum accepted |
| --- | --- | --- |
| `max_stc` | 16,384 slots | 1,048,576 |
| `max_ste` | 1,048,576 slots | 16,777,216 |
| `max_rtc`, `max_definers`, `max_header_modify_patterns` | 256 each | 1,048,576 each |
| `max_header_modify_arguments` | 2,097,152 slots | 16,777,216 |
| `max_stc_alloc` | 1,024 slots per allocation | 65,536 |
| `max_ste_alloc` | 65,536 slots per allocation | 1,048,576 |
| `max_flow_counters` | 524,288 | 8,388,608 |
| `max_meters` | 8,192 | 1,048,576 |
| `max_umem` | 256 registrations | 1,048,576 |
| `max_umem_pages` | 4,096 per registration | 1,048,576 |
| `max_given_pages` | 1,048,576 firmware pages | 16,777,216 |
| `max_modify_headers` | 128 contexts | 1,048,576 |
| `max_ingress_metadata` | 64 contexts; shares modify-header IDs | 1,048,576 |
| `max_q_counters` | 64 | 512 |
| `max_uctx`, `max_pd`, `max_td`, `max_xrcd` | 64 IDs, including reserved zero | 32,768 contexts; 1,048,576 for other domains |
| `max_uar` | BAR geometry, normally 256 IDs including reserved pages | 256 |
| `max_mkeys` | 64; 512 for PCC physical functions | 1,048,576 |
| `max_free_mkeys` | 64; 256 for PCC physical functions | 1,048,576, within total keys |
| `max_translation_bytes` | 67,108,864 translation-array bytes | 1,073,741,824 |
| `max_cq`, `max_tir`, `max_tis`, `max_rqt`, `max_rq`, `max_sq` | Existing role/port geometry; 64 on ordinary functions | 1,048,576 each |
| `max_eq` | 228 queues | 255 |
| `max_qp` | 64 RDMA QPs | 1,048,576 |
| `max_eq_size`, `max_cq_size` | 32,768 entries | 32,768 |
| `max_wq_size` | Advertised 1,024; existing queue paths retain their admission bounds when omitted | 32,768 entries |
| `max_qp_size` | Advertised 1,024; 2,048 for PCC, with existing transport admission bounds when omitted | 32,768 entries |
| `max_rqt_size` | 128 entries | 4,096 |
| `max_flow_tables` | 64 per namespace; 512 on manager namespaces except NIC RX RDMA | 1,048,576 |
| `max_fdb_tables` | Manager `max_flow_tables`, normally 512 | 1,048,576 |
| `max_flow_table_size` | 65,536 addressable entries per table | 16,777,216 |
| `max_fdb_table_size` | 1,048,576 addressable entries per embedded FDB table | 16,777,216 |
| `max_flow_groups` | 64 per table | 1,048,576 |
| `max_flow_entries` | 4,096 installed entries per table | 1,048,576 |
| `max_hairpin_queues` | 64 per SQ/RQ type, sharing ordinary queue IDs | 1,048,576 |
| `max_hairpin_bytes` | 65,536 per queue | 16,777,216 |
| `max_hairpin_packets` | 1,024 per queue | 1,048,576 |

Allocation sizes are clamped to their configured pool capacity. Free-key
capacity defaults to the smaller of its profile default and total key capacity;
an explicit free-key capacity above total capacity is rejected.
Reserved IDs and other objects' references can reduce immediately available
capacity. Raising a limit permits more backing memory to be allocated as the
guest requests resources.

Guest capability queries report the configured limits where the firmware
interface provides a capacity field. Parameters persist through device resets
and checkpoints. Restore rejects a checkpoint whose resource parameter map
differs from the destination attachment; use the same parameters on restore.

`num_vfs`, `num_sfs`, and `sf_bar_size` retain their existing device-specific
interfaces. DPA/PCC execution budgets, protocol field widths, interrupt-vector
geometry, and internal packet/traversal safety bounds remain fixed.
