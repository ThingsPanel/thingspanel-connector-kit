# ThingsPanel OMS connector

This connector reads OMS meters over a local wired/wireless M-Bus receiver and delegates telegram framing, OMS security/decryption, and meter-specific value decoding to the established [`wmbusmeters`](https://github.com/wmbusmeters/wmbusmeters) program. The connector exposes each configured meter as a stable remote ID and forwards the decoded fields through the ThingsPanel connector SDK.

## Scope and constraints

- Production input is a receiver expression accepted by wmbusmeters, such as `/dev/ttyUSB0:im871a:c1,t1` or `rtlwmbus:868.95M:c1`. For fleet acceptance, `tcp://host:port` reads one real hex telegram from a network simulator and feeds it to wmbusmeters' `stdin:hex` decoder.
- This is a wireless M-Bus receiver integration. It is not a gateway API client, OMS over LoRaWAN adapter, or generic JSON collector.
- Each service access config supplies one receiver and a list of meter ID, driver, optional display name, and AES key. Use an exact known wmbusmeters driver in production. `auto` is useful for discovery, but its field mapping can change across upstream releases.
- Discover and Collect each start wmbusmeters for `listen_seconds` and return readings received in that period. Since many battery meters transmit periodically, a quiet window yields no result. Increase the window to cover the meter's reporting interval.
- Only configured IDs are returned. The runtime injects `remote_id` after discovery. Collect keys output by those same IDs.
- The receiver device must be accessible to the process. For containers, pass the receiver through and grant the runtime user the required device permissions. An already-running wmbusmeters daemon cannot share a serial dongle with this connector.
- OMS defines a broad system around M-Bus. Actual mode, meter driver, key, reporting interval, receiver support, and payload fields vary by device. Validate against the chosen meter and receiver before production.

## Configuration example

```json
{
  "source_id": "building-a-rx-1",
  "device": "/dev/ttyUSB0:im871a:c1,t1",
  "listen_seconds": 60,
  "meters": [
    {"id":"12345678", "name":"冷水表-1", "driver":"multical21:c1", "key":"00112233445566778899AABBCCDDEEFF"},
    {"id":"00010206", "name":"脉冲表-2", "driver":"lansenpu", "key":"NOKEY"}
  ]
}
```

`source_id` is used by the surrounding fleet runtime to create the ThingsPanel device number and must remain unchanged after binding. Meter `id` values are the remote IDs shared by Discover and Collect. `key` must be the authorized 16-byte meter key or `NOKEY` for unencrypted data. Treat keys as credentials and do not put real keys in source control or shared sample files.

The upstream decoder receives each configured key as a process argument, as in its documented CLI interface. On shared hosts, restrict process inspection and runtime access to authorized operators. This implementation does not persist keys to disk.

The schema is exported as Go `map[string]any`. The implementation does not expect `remote_id` in service-access input. SDK binding and telemetry publication are handled by the existing runtime.

## Install and run

### Install the decoder

On Debian Trixie, the connector image installs wmbusmeters from the Trixie backports repository:

```sh
sudo apt-get update
sudo apt-get install wmbusmeters
wmbusmeters --version
wmbusmeters --listdrivers=water
```

For other supported platforms, follow the [upstream installation instructions](https://github.com/wmbusmeters/wmbusmeters#installing). The connector calls `/usr/bin/wmbusmeters` by default. Set the process environment variable `TP_OMS_DECODER` when it is elsewhere. wmbusmeters is GPL-3.0-or-later. It is an external executable dependency and is not vendored into this Go module. The fleet fixture supplies the Debian arm64 binary and shared-library rootfs under `live/rootfs/`.

### Build and start the connector

```sh
cd connectors/oms
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/oms-connector .
```

The normal startup uses the ThingsPanel SDK environment (`CONNECTOR_SERVICE_IDENTIFIER=oms`, `CONNECTOR_INSTANCE_ID`, runtime token, backend and MQTT settings). Hardware deployments also need the receiver device mapped into the process/container. The manifest and catalog example describe the service integration. No external receiver is accessed by the included tests.

### Check a receiver and meter outside ThingsPanel

First confirm the receiver expression and meter driver using the upstream command. This reads the receiver, so use it only on a host where the operator has authorized access:

```sh
wmbusmeters --format=json --exitafter=60s '/dev/ttyUSB0:im871a:c1,t1' TapWater multical21:c1 12345678 00112233445566778899AABBCCDDEEFF
```

To inspect available drivers, use `wmbusmeters --listdrivers` or `wmbusmeters --listdrivers=water`. Upstream documents the command-line grammar, JSON output, receiver expressions, and meter configuration in its [README](https://github.com/wmbusmeters/wmbusmeters/blob/master/README.md).

## Offline sample and live driver check

[`samples/wmbusmeters-jsonl.txt`](samples/wmbusmeters-jsonl.txt) contains documented sample decoder records. `live/sim.py` serves the upstream README's captured Lansen wM-Bus telegram. The live integration test runs the actual wmbusmeters binary and asserts two repeated Discover/Collect passes with `a_counter=4711`. No physical meter or receiver was used.

## References and dependency licenses

- [OMS Group specification overview](https://oms-group.org/en/specification/)
- [OMS Specification Volume 2, Primary Communication, Issue 5.0.1](https://oms-group.org/wp-content/uploads/2024/10/OMS-Spec_Vol2_Primary_v501_01.pdf)
- [wmbusmeters upstream source and command reference](https://github.com/wmbusmeters/wmbusmeters)
- wmbusmeters: GPL-3.0-or-later. The Dockerfile selects the Trixie backports package. `wmbusmeters --version` is the runtime version check because repository revisions can change.
- ThingsPanel Go SDK: `github.com/thingspanel/device-connector-sdk-go v1.1.0` (module license applies).
- MQTT Go client: `github.com/eclipse/paho.mqtt.golang v1.5.0` (EPL-2.0 / EDL-1.0 as published upstream).

This connector depends on the local platform having a receiver supported by wmbusmeters and a meter with an upstream decoder. It does not implement the full OMS specification itself and does not add unsupported meter drivers.

程序路径由部署方通过环境变量 `TP_OMS_DECODER` 指定，接入点不能指定可执行文件。
