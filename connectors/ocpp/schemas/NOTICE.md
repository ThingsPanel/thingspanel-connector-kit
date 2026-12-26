# OCA Schema attribution

Copyright Open Charge Alliance (OCA). OCPP protocol materials are made available under the [Creative Commons Attribution-NoDerivatives 4.0 International Public License](https://creativecommons.org/licenses/by-nd/4.0/legalcode). These files are protocol definitions, separate from the MIT-licensed Python library that distributes them.

The 24 JSON files in v16/, v201/, v21/ are copied byte-for-byte without modification from [mobilityhouse/ocpp, tag 2.1.0](https://github.com/mobilityhouse/ocpp/tree/2.1.0/ocpp). Path template:

`https://raw.githubusercontent.com/mobilityhouse/ocpp/2.1.0/ocpp/{v16|v201|v21}/schemas/{filename}`

Included actions: BootNotification, Heartbeat, StatusNotification, MeterValues; each action includes its request and response. v16 requests have no Request suffix. v201 files identify OCPP 2.0.1 FINAL; v21 files explicitly identify OCPP 2.1 Edition 1, © OCA 2025, CC BY-ND 4.0. Original descriptions and copyright comments remain intact. Schema edits or adaptations are not distributed.

`SHA256SUMS` lists the original bytes. To verify locally:

```sh
cd schemas
shasum -a 256 -c SHA256SUMS
```

Official protocol source: [OCA download page](https://openchargealliance.org/my-oca/ocpp/). OCA is the protocol author; The Mobility House is the distributor of the pinned schema copy. `mobilityhouse-LICENSE` retains the distributor's MIT notice. Neither OCA nor The Mobility House endorses this connector.
