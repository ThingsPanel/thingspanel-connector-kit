# ThingsPanel MassRobotics AMR 接入插件

本插件作为 MassRobotics WebSocket 接收端运行。标准 AMR 作为 WebSocket 客户端连接插件的 9002 端口，并逐条发送 `identityReport` 与 `statusReport` JSON 消息。插件根据标准 UUID 发现设备，并按 UUID 返回最近状态报告。

## 消息范围

- `identityReport` 必须包含标准要求的 UUID、时间、厂商、型号、序列号和机器人外形尺寸。
- `statusReport` 必须包含 UUID、时间、标准枚举中的 `operationalState` 和完整 `location`。位置包含平面基准 UUID 与四元数角度。
- 每条消息必须且只能符合两种标准报告中的一种。
- 状态报告的可选字段原样保留为遥测 JSON，例如 `velocity`、`batteryPercentage`、`errorCodes`、`destinations` 和 `path`。
- 不符合 UUID、报告必填字段或运行状态枚举的消息会被忽略。最后一次状态收到超过两分钟后不再上报，避免把断线前的旧状态当作实时数据。
- `Discover` 的设备 ID 是 MassRobotics 标准 UUID。`Collect` 返回以同一 UUID 为键的最新状态报告。平台运行时负责注入 `source_id`、设备绑定和 MQTT 上报。

MassRobotics 标准本身不定义 WebSocket 身份验证。建议只在受控网络中开放接收端端口，并在网络层限制可连接的 AMR。当前插件缓存报告于进程内存，重启后需等 AMR 再次发送报告才会重新发现和采集。

## 配置与启动

默认监听 `:9002`，可用 `MASSROBOTICS_LISTEN_ADDR` 覆盖。AMR 应连接 `ws://<插件可达地址>:9002/`。独立验证时可运行：

```sh
cd connectors/massrobotics
MASSROBOTICS_LISTEN_ADDR=0.0.0.0:9002 \
CONNECTOR_SERVICE_IDENTIFIER=massrobotics \
CONNECTOR_INSTANCE_ID=massrobotics-local \
TP_PLUGIN_RUNTIME_TOKEN='<ThingsPanel 插件运行时令牌>' \
THINGSPANEL_BACKEND_URL='http://127.0.0.1:9999' \
TP_MQTT_BROKER='tcp://127.0.0.1:1883' \
go run .
```

在部署平台还需把容器 TCP 9002 暴露给 AMR。现有清单的 `httpPort: 9001` 是插件 SDK HTTP 回调端口，`additionalInfo.websocket_port` 记录了 AMR 接收端端口。部署系统是否会按该字段创建额外端口映射，需要在实际平台验证。

## 本地检查

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

`testdata/identity.json` 和 `testdata/status.json` 是离线标准形状样本。驱动测试通过真实 WebSocket 测试服务器向插件接收处理器发送这两种报告，再调用 `Discover` 和 `Collect` 验证 UUID、身份与遥测映射。反例覆盖无效 JSON、无效 UUID、未知运行状态和取消上下文。

## 上游协议与依赖

- 标准项目与消息定义：[MassRobotics AMR Interoperability Standard](https://github.com/MassRobotics-AMR/AMR_Interop_Standard)、[官方 JSON Schema](https://raw.githubusercontent.com/MassRobotics-AMR/AMR_Interop_Standard/main/AMR_Interop_Standard.json)、[官方接收端说明](https://github.com/MassRobotics-AMR/AMR_Interop_Standard/tree/main/MassRobotics-AMR-Receiver)。
- `github.com/gorilla/websocket v1.5.3`，BSD-2-Clause，用于 WebSocket 接收端。
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，ThingsPanel 插件 SDK。模块缓存中未发现随包分发的 LICENSE 文件，发布前需核对其正式许可信息。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，EPL-2.0，由 SDK 运行时上报链路使用。
- 间接依赖 `golang.org/x/net v0.27.0` 与 `golang.org/x/sync v0.7.0`，BSD-3-Clause。
- 上游 MassRobotics 标准仓库根目录没有可访问的 LICENSE 文件，本插件只依据其公开协议 Schema 实现消息结构，未复制上游实现代码。

