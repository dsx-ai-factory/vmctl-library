# T090 baseline and passive packet diagnosis

See `patches/t090-wire-serialization/README.md` for the qualified device fix and full results. Baseline current run had positive completed traffic; repeat had one zero-summary stream on PF1 (port45496). Header-capture diagnostics completed positive streams, while full capture3 reproduced two zero-summary streams on PF0 (ports60636 and60780). No zero-stream waiver was used.

Capture1 started host tcpdump before reset; reset killed those host captures and the collector stop phase failed. Its four outer-wire captures remain valid and have zero kernel capture drops. Capture2/3 start host captures after meter setup; all seven captures complete with zero kernel capture drops. The original upstream files and assertions remain unchanged. Traced runs are diagnostic experiments and do not replace untraced qualification.

Header comparison can differ with GRO/TSO. `tcp-payload-ranges.json` merges TCP payload sequence intervals for capture2 and confirms matching wire/receiver byte coverage. `tcp-ack-hops.json` matches ACK-only records across the path. `zero-stream-packet-timeline.json` preserves full-capture3 observations for the failing streams. Missing retransmissions are present at sender host and absent from both wire ends/receiving host. Full wire checksums are valid; `check-checksums.py` verifies them without trusting offload metadata.

Driver counters are cumulative snapshots, not before/after deltas; they do not establish which run incurred a counter. Fixture-current records exact PF1 selector hashes and pre-update transparent wire state. Final-health records the updated retained lab. All raw capture bytes and unsuccessful collector logs are preserved.
