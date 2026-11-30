\* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
\* SPDX-License-Identifier: MIT

---------------------------- MODULE RCRecovery ----------------------------
EXTENDS Naturals, Integers, Sequences, FiniteSets
CONSTANTS Count, Window, Modulus, Start, MaxRetries, BadAck, BadReplay
ASSUME /\ Count > 0 /\ Window > 0 /\ Window < Modulus \div 2
       /\ Count <= Modulus \div 2 /\ MaxRetries > 0
VARIABLES base, sent, expected, buffered, wire, acks, history, completed,
          retries, failed, live, keyValid
vars == <<base, sent, expected, buffered, wire, acks, history, completed,
          retries, failed, live, keyValid>>
PSN(i) == (Start + i) % Modulus
Distance(a,b) == (a - b + Modulus) % Modulus
Init == /\ base = 0 /\ sent = 0 /\ expected = 0
        /\ buffered = {} /\ wire = {} /\ acks = {} /\ history = <<>>
        /\ completed = FALSE /\ retries = 0 /\ failed = FALSE
        /\ live = TRUE /\ keyValid = TRUE
Send == /\ live /\ ~failed /\ sent < Count /\ sent < base + Window
        /\ wire' = wire \cup {sent} /\ sent' = sent + 1
        /\ UNCHANGED <<base, expected, buffered, acks, history, completed,
                        retries, failed, live, keyValid>>
Receive(i) ==
 /\ live /\ ~failed /\ i \in wire
 /\ LET d == Distance(PSN(i),PSN(expected)) IN
    IF ~keyValid THEN /\ failed' = TRUE
                      /\ UNCHANGED <<buffered, acks, history>>
    ELSE IF d < Window /\ expected + d < Count
         THEN /\ buffered' = buffered \cup {expected+d}
              /\ acks' = IF BadAck THEN acks \cup {i} ELSE acks
              /\ UNCHANGED <<history, failed>>
         ELSE /\ acks' = IF d > Modulus \div 2 /\ expected > 0
                          THEN acks \cup {expected-1} ELSE acks
              /\ history' = IF BadReplay /\ i < expected
                             THEN Append(history,i) ELSE history
              /\ UNCHANGED <<buffered, failed>>
 /\ UNCHANGED <<base, sent, expected, wire, completed, retries, live, keyValid>>
Drain == /\ live /\ ~failed /\ keyValid /\ expected \in buffered
         /\ buffered' = buffered \ {expected}
         /\ history' = Append(history,expected)
         /\ acks' = acks \cup {expected}
         /\ expected' = expected + 1
         /\ UNCHANGED <<base,sent,wire,completed,retries,failed,live,keyValid>>
Ack(i) ==
 /\ live /\ ~failed /\ i \in acks
 /\ LET d == Distance(PSN(i),PSN(base)) IN
    /\ d < sent-base
    /\ base' = base+d+1 /\ retries' = 0
 /\ UNCHANGED <<sent,expected,buffered,wire,acks,history,completed,failed,live,keyValid>>
Timeout ==
 /\ live /\ ~failed /\ ~completed /\ base < Count
 /\ IF retries = MaxRetries
       THEN /\ failed' = TRUE /\ UNCHANGED <<wire,retries>>
       ELSE /\ retries' = retries+1
            /\ wire' = wire \cup (base..(sent-1))
            /\ UNCHANGED failed
 /\ UNCHANGED <<base,sent,expected,buffered,acks,history,completed,live,keyValid>>
Drop(i) == /\ i \in wire /\ wire' = wire \ {i}
           /\ UNCHANGED <<base,sent,expected,buffered,acks,history,completed,retries,failed,live,keyValid>>
DropAck(i) == /\ i \in acks /\ acks' = acks \ {i}
              /\ UNCHANGED <<base,sent,expected,buffered,wire,history,completed,retries,failed,live,keyValid>>
Publish == /\ live /\ ~failed /\ ~completed /\ base = Count
           /\ completed' = TRUE
           /\ UNCHANGED <<base,sent,expected,buffered,wire,acks,history,retries,failed,live,keyValid>>
Invalidate == /\ live /\ keyValid /\ keyValid' = FALSE
              /\ UNCHANGED <<base,sent,expected,buffered,wire,acks,history,completed,retries,failed,live>>
Reset == /\ live /\ live' = FALSE /\ buffered' = {}
         /\ UNCHANGED <<base,sent,expected,wire,acks,history,completed,retries,failed,keyValid>>
Terminal == completed \/ failed \/ ~live
Next == (Terminal /\ UNCHANGED vars) \/ Send \/ Drain \/ Timeout \/ Publish \/ Invalidate \/ Reset
        \/ (\E i \in 0..(Count-1): Receive(i) \/ Ack(i) \/ Drop(i) \/ DropAck(i))
TypeOK == /\ base \in 0..Count /\ sent \in 0..Count /\ expected \in 0..Count
          /\ buffered \subseteq 0..(Count-1) /\ wire \subseteq 0..(Count-1)
          /\ acks \subseteq 0..(Count-1) /\ retries \in 0..MaxRetries
          /\ completed \in BOOLEAN /\ failed \in BOOLEAN
          /\ live \in BOOLEAN /\ keyValid \in BOOLEAN
OrderedDMA == history = [i \in 1..expected |-> i-1]
AckNoHole == base <= expected
CompletionSafe == completed => expected = Count
Bounded == /\ Cardinality(buffered) <= Window /\ sent-base <= Window
Spec == Init /\ [][Next]_vars /\ WF_vars(Timeout) /\ WF_vars(Publish)
Terminates == <>Terminal
=============================================================================
