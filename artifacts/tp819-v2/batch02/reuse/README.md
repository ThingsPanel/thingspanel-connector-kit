# TP-819-v2 read-only reuse candidates
These five free planned independent connector scopes are covered by existing P001 configuration or a candidate shared mapping enhancement, so no duplicate plugin repos are created. Do not count them as newly released independent plugins.
- P003 batterX: separate synthetic test branch c233bdb9e630937bb1943cd1ff2e31e1dde0c969, CI 52161283699 full official v1.4.10 synthetic test passed. Use strictly authorized path/query allowlist proxy because GET may otherwise mutate device state.
- P050 Sonnen: candidate weighted mapping branch 51e6da76e2129f59a1c72d9bd613b7a8f87b33a4, CI 52161072747 full four synthetic profiles passed. Draft PR #1; legacy weighted configuration requires reviewed candidate enhancement and is NOT in P001 v1.0.0.
- P049 Solplanet: all four simulated profiles and native backend model overlay pass; platform CI 52188803030 pending.
- P035 openWB Pro/P069 Zendure AC/Pro battery: synthetic profiles only, candidate platform CI 52188978445 pending. Real GET heartbeat may affect charging for P035: no live use without operator permission. P069 battery signed net and actual directions pending.
None of these scope-specific records establishes physical-device acceptance or a marketplace submission. All credentials/actual equipment addresses supplied privately by the operator.
