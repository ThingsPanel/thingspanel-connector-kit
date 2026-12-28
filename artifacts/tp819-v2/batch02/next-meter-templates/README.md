# TP-819-v2 next read-only meter templates

T032 ABB A/B: 3 usage profiles, 30 field configurations. FC03, voltage/current magnitude, signed power; manufacturer missing sentinels rejected. 64-bit energy not supported by existing stock serializer, omitted; no inferred current direction. ABB COMLI is a different connector protocol.
T035 Acrel ADW300: 6 usage/transport profiles, 66 configurations. Vendor integer table and unsigned energy, not upstream signed interpretation. Confirm firmware, CT/PT ratio and orientation against display before deployment.
T036 ADA P1: 1 profile, 9 numeric fields, documented local GET /json (default port 8989). Import and export kept separate; P001 cannot subtract two values in released version. No control. Restrict gateway destination and exact read-only path; no arbitrary endpoint exposed. Replace placeholders at installation.

All FREE device-template drafts reusing existing connectors; no new plugin/repository. Native model draft naming/fields and exact parser/HTTP fixture tests passed offline. These are not platform-import exports, not official v1.4.10 end-to-end results, not hardware acceptance, and not marketplace publication. Use verification script with locally authorized backend checkout; private source not bundled or published.

**Stock Modbus deployment block:** pinned driver accepts self-consistent short PDU then panics; a read command may derive writes. Enforce FC03-only transport and deny tenant writes, and validate response byte count, transaction ID, slave, function, frame completeness. Native schema read-only alone does not prove wire-level write isolation. RTU encoder tested, response fixture parsed using TCP MBAP; no serial hardware assertion.

Source evcc MIT fixed 458a0261dd771587cf944ce4dc2971eade9f9942, sponsor exclusions apply. ABB dependency mbmd BSD-3-Clause af19f17edbe0c8fa404813d70428d620db44a622 from `meters/rs485/abb.go` and `meters/rs485/transform.go`; licenses preserved. Reference point facts only; no manufacturer documents copied. Vendor refs inside each JSON. T031 held: MQTT broker bridge/strict freshness and contact semantics not proven; no FNN command. T033/34 held separately (local my-PV source license/API publication permission pending), not included in this draft.

Verification: `MODBUS_REPO=/path/... P001_REPO=/path/... ENCORE_DIR=/authorized/backend/encore-api ./verify.sh`.
Exact tested stock Modbus bc604b09f31aaeb49a4fe587094c11886f64614b; P001 cb80cab0f874824e4af2f2d309614c023914072f; authorized native contract checkout 3b1377269b15d02d6ca272e60b5503ca4fc32b8e. Tests use Go overlay, no source changes.
