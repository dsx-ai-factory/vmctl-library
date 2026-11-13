# T093 capture-read fixture

AppArmor denied root tcpdump reading the tcpdump-owned /tmp/tcpdump capture. The original helper piped the read failure through wc, obtained0, and incorrectly passed its upper-bound check. Raw output is retained; the first regression is classified supplementalFAIL.

Add the exact read-only rule `/tmp/tcpdump r,` through the existing local policy include. The profile remains enabled and unchanged elsewhere. An independent offline capture read fails before and succeeds after reload; its evidence and original policy are preserved.

The unchanged original test then PASSes with126captured and124UDP packets counted against maximum210, with no permission error. No device or OVS changes belong to this fixture patch. Script apply.py records before/after policy and read controls; its fixed output directory intentionally prevents accidental reuse.
