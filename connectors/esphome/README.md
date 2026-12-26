# ThingsPanel ESPHome Native API 连接器

本连接器通过 ESPHome Native API 的 Protobuf TCP 协议读取节点实体状态，并由 ThingsPanel SDK 管理设备绑定和 MQTT 上报。每个数值传感器、二进制传感器和文本传感器会映射为一个 ThingsPanel 逻辑设备。实体 ID 使用 ESPHome 的实体类别和 32 位 key，例如 `sensor:41`，在同一节点重新发现时保持稳定。

## 支持范围

- 读取 ESPHome `sensor`、`binary_sensor` 和 `text_sensor` 当前状态。
- 连接 ESPHome Native API，默认端口为 `6053`，支持明文和 Native API 加密密钥。
- 只支持主动连接到一个配置的主机地址。连接器不会扫描局域网。
- 不发送开关、灯、风扇等控制指令，也不读取其他实体类别。
- 节点必须启用 `api:`。启用了加密的节点需要填写 `api.encryption.key` 对应的 Base64 密钥。
- `source_id` 用于 ThingsPanel 侧接入点标识，由运行时注入绑定配置，需在绑定期间保持固定。

## 接入点配置

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `host` | 是 | 节点主机名或 IP，可写 `node.local` 或 `192.168.1.20:6053`。未写端口时使用 6053。 |
| `encryption_key` | 否 | ESPHome Native API Noise 加密密钥的 Base64 值。未设置时尝试明文连接。 |
| `source_id` | 是 | 接入点唯一编号，由 ThingsPanel 配置流程使用。 |
| `timeout_seconds` | 否 | 连接及实体列表等待时间，范围 1 到 30 秒，默认 8 秒。 |

## 本地运行

需要 Go 1.26.1。连接器使用父仓库提供的 ThingsPanel Go SDK，但维护独立的 `go.mod` 和 `go.sum`。

```sh
cd connectors/esphome
go mod download
CONNECTOR_SERVICE_IDENTIFIER=esphome \
CONNECTOR_INSTANCE_ID=esphome-local \
TP_PLUGIN_RUNTIME_TOKEN=local-runtime-token \
TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999 \
go run .
```

运行时需要能访问 ThingsPanel 管理端和 MQTT Broker。单独验证构建与离线测试可以使用以下命令。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 离线样本

`driver_test.go` 建立本地 ESPHome 实体注册表，使用与真实协议对应的 `ListEntities*Response` 和 `*StateResponse` Protobuf 消息走过驱动的 `Discover` 和 `Collect` 入口。样本包含 `sensor:41` 温度 22.5 °C、`binary_sensor:77` 布尔状态 true、`text_sensor:91` 文本状态 `open`。它不需要设备、网络或密钥。

负向测试覆盖缺少主机、连接失败和节点无可读传感器的情况。当前离线模拟用于验证驱动映射和错误路径，未替代连接真实设备的现场验收。

## 协议和依赖

- ESPHome Native API 组件文档说明实体 API、加密配置和 Python 参考实现。<https://esphome.io/components/api/>
- ESPHome 开发文档说明 API 使用 Protocol Buffers。<https://developers.esphome.io/architecture/api/>
- 协议细节文档说明明文和 Noise 加密传输帧。<https://developers.esphome.io/architecture/api/protocol_details/>
- 上游 Protobuf 定义。<https://github.com/esphome/esphome/blob/dev/esphome/components/api/api.proto>
- Go Native API 客户端 `github.com/richard87/esphome-apiclient v1.1.0`，MIT。<https://github.com/richard87/esphome-apiclient>
- Protobuf Go 运行时 `google.golang.org/protobuf v1.36.11`，BSD-3-Clause。<https://github.com/protocolbuffers/protobuf-go>

本连接器只依赖该 Go 客户端完成 Native API 握手、加密传输、实体枚举和状态订阅，没有额外 ESPHome 桥接服务。上游 API 会随 ESPHome 版本演进，已验证范围以依赖版本支持的消息为准。密钥应作为 ThingsPanel 接入点凭据保存，不要提交到仓库或放入日志。
