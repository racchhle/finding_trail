# M6 implementation plan
Approved scope: docs/m6-scanning.md; user approved implementation.
Order: target/egress policy and tests -> persisted manual queue/worker -> live result UI -> scheduler -> integration and resource measurement.
Use a local HTTP gateway per exact target and bundled HTTP-only templates. Nuclei sees only gateway addresses; the gateway enforces actual outbound scope and DNS/IP policy, disables redirect following, strips credentials and bounds response size. Templates are reviewed repository assets, not uploaded or downloaded at runtime.
Risks: unauthorized egress (gateway tests); double execution (session advisory lock plus lease recovery); changed permissions/scope (recheck before dispatch/results); workload (one worker, rate/timeout/output caps).
No changes to pre-existing FindingEditor.vue or ImportsPanel.vue edits.
