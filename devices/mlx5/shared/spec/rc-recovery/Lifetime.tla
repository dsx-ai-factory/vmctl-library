\* SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
\* SPDX-License-Identifier: MIT

----------------------------- MODULE Lifetime -----------------------------
EXTENDS Naturals, FiniteSets
CONSTANT BadReuse
VARIABLES connection, wire, retired, written, invalid
vars == <<connection,wire,retired,written,invalid>>
Init == /\ connection=0 /\ wire={} /\ retired=FALSE /\ written={} /\ invalid=FALSE
WireQP(g) == IF BadReuse THEN 0 ELSE g
Send == /\ ~retired /\ wire'=wire \cup {connection}
        /\ UNCHANGED <<connection,retired,written,invalid>>
Deliver(g) == /\ g \in wire /\ ~retired /\ ~invalid /\ WireQP(g)=WireQP(connection)
              /\ written'=written \cup {<<g,connection>>}
              /\ UNCHANGED <<connection,wire,retired,invalid>>
Reset == /\ ~retired /\ retired'=TRUE /\ UNCHANGED <<connection,wire,written,invalid>>
Create == /\ retired /\ connection=0 /\ connection'=1 /\ retired'=FALSE /\ invalid'=FALSE
          /\ UNCHANGED <<wire,written>>
Invalidate == /\ ~invalid /\ invalid'=TRUE /\ UNCHANGED <<connection,wire,retired,written>>
Next == Send \/ (\E g \in 0..1: Deliver(g)) \/ Reset \/ Create \/ Invalidate \/ UNCHANGED vars
NoOldConnectionDMA == \A pair \in written: pair[1]=pair[2]
Spec == Init /\ [][Next]_vars
=============================================================================
