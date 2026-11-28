# TCP protocol connector template

Minimal ThingsPanel protocol connector using the Go SDK `v1.1.0`. It serves the SDK HTTP callbacks on port `9001`, accepts newline-delimited JSON device frames on TCP `9002`, and includes a deterministic simulator. The framing approach follows the local `thingspanel-adapter-tcp` delimiter examples; telemetry follows the Home Assistant release MQTT contract.

## Run locally

```sh
go test ./...
CONNECTOR_SERVICE_IDENTIFIER=protocol-go CONNECTOR_INSTANCE_ID=local \
  CONNECTOR_LISTEN_ADDR=:9001 TCP_LISTEN_ADDR=:9002 go run .
```

In another terminal, send sample frames:

```sh
go run ./cmd/device-simulator -addr 127.0.0.1:9002 -device demo-001
```

Check `http://localhost:9001/health`; the connector logs received frames. For an MQTT smoke test, set `TP_MQTT_BROKER` and `DEMO_MQTT_USERNAME` (and `DEMO_MQTT_PASSWORD` if needed). Those DEMO variables are for local validation only. With `THINGSPANEL_BACKEND_URL` set, the connector resolves the frame's device number using SDK `DeviceConfig` and authenticates to MQTT with the bound device voucher. The platform supplies the managed API identity.

## Install sample (platform super administrator)

1. Build and publish the image to a registry reachable by the platform, then update `spec.image` in `device-connector.yaml` to that full image reference.
2. From the ThingsPanel resource center, open the connector entry with its plugin ID and install it into the target platform, after its signed catalog entry is available. See the [installation and publishing guide](../../docs/publish-and-install.md). Installation is a platform-super-admin action; tenant-specific configuration happens after installation.
3. Create and bind a TCP JSON gateway device using connector key `protocol-go`; the sample discovery callback returns `demo-001`. Configure the device/gateway network route to reach the connector's TCP port `9002`.
4. Confirm the device appears and the mapped `temperature`, `humidity`, and `sequence` telemetry values update.

`device-connector.yaml` is a template manifest sample only. Replace its image and plugin identifiers with the identifiers assigned by the target platform before publication. Do not deploy this sample directly.

## Frame contract

Send exactly one JSON object per line, for example:

```json
{"device_number":"demo-001","temperature":23.4,"humidity":51.2,"sequence":1}
```

Optional `values` can carry a custom telemetry map. Frames without `device_number` are rejected. See [`telemetry-mapping.json`](telemetry-mapping.json).

## Provenance

- SDK dependency pinned to `github.com/thingspanel/device-connector-sdk-go v1.1.0` (tag commit `fa39f24ea7bdcbe781029ec515713e7804250134`).
- Framing and simulator design refer to local `thingspanel-adapter-tcp` commit `d490cfc8f004d65bc9f5a065e68a7a335bbfbac5`, paths `internal/codec/frame/delimiter.go` and `cmd/device-simulator/main.go` (Apache-2.0). The JSON-lines sample uses the Go standard-library scanner.
- Install and tenant configuration sequence follows the repository's Home Assistant v1.0.0 baseline. The manifest is illustrative; platform-assigned plugin identifiers and image registry are deployment-specific.

签名目录样例见 [plugin-catalog-entry.example.json](plugin-catalog-entry.example.json)。发布前请按实际环境补齐镜像 ID 和运行地址。
