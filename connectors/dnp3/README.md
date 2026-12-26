# DNP3 独立插件

通过 TCP 直接作为 DNP3 主站连接一个已配置的从站，发送 READ g60v1（Class 0），将静态模拟量输入 g30v1..6 和二进制输入 g1v1..2 转为 ThingsPanel 遥测。使用真实 DNP3 链路帧、CRC、传输层重组及应用层响应；没有 JSON 网关或缓存造数。

一个接入点对应一个从站、一个平台设备。Discover 必须读到至少一个支持的输入才返回设备；稳定 ID 为 `outstation:<从站链路地址>`，与主机地址、点位值和响应顺序无关。Collect 接收同一份接入点配置，返回同一个 ID。`source_id` 由 runtime 提供，不在驱动 Schema 中重复定义。SDK/runtime 负责绑定和上报。

## 安装及启动

需要 Go 1.23+；本次使用 Go 1.26.2。DNP3 栈是纯 Go，无 C/C++、动态库或桥接进程。所有构建缓存可限制在本目录：

```sh
cd connectors/dnp3
export GOCACHE="$PWD/.cache/go-build" GOMODCACHE="$PWD/.cache/mod" GOPATH="$PWD/.cache/gopath"
mkdir -p "$PWD/.cache" "$PWD/bin"
export GOTMPDIR="$PWD/.cache"
go mod download
CGO_ENABLED=0 go build -trimpath -o bin/dnp3-connector .
```

按 [device-connector.yaml](device-connector.yaml) 安装并替换镜像地址，也可用本目录 Dockerfile 构建镜像。启动插件进程前配置 SDK 环境（示例平台及令牌需替换）：

```sh
export CONNECTOR_SERVICE_IDENTIFIER=dnp3
export CONNECTOR_INSTANCE_ID=dnp3-local
export THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999
export TP_PLUGIN_RUNTIME_TOKEN='<平台签发的 runtime token>'
export TP_MQTT_BROKER=tcp://127.0.0.1:1883
./bin/dnp3-connector
```

SDK 环境变量的完整定义见 [SDK v1.1.0](https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0)。插件使用初始化时已有的 runtime，驱动不更改平台接口。

接入点配置：

```json
{
  "source_id": "station-a",
  "endpoint": "127.0.0.1:20000",
  "master_address": 1,
  "outstation_address": 10,
  "timeout_ms": 5000
}
```

`endpoint` 必须含端口，IPv6 写作 `[::1]:20000`。链路地址范围 0..65519，主从站地址不能相同。超时默认 5000 ms，可设 100..12000 ms，包含连接及读取全过程；父 context 提前取消也会终止。每次发现或采集建立短连接，完成后关闭，不跨轮保留旧数据；请确认从站允许周期性建立连接。

## 本地离线复现

无需真实设备或平台即可运行真实 TCP 协议对话。首次 `go mod download` 需联网，缓存就绪后测试及样本不需外部网络。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go run ./cmd/sample-outstation -listen 127.0.0.1:20000
```

第二条命令会启动本机模拟从站（从站 10、主站 1），提供 AI0=230.5、AI7=-12.25、BI0=true、BI9=false。使用 [testdata/access-point.json](testdata/access-point.json) 作为接入点配置即可接入；完整期望结果在 [testdata/expected.json](testdata/expected.json)。样本只绑定本机地址，Ctrl+C 退出。

`TestDiscoverCollectRealTCP` 在临时本机端口启动同一个从站，直接调用 Discover 与 Collect 并对照期望 JSON，随后更新从站数据库验证下次采集返回新值及同一 ID。`testdata/*.hex` 为固定协议响应样本（使用该版本的上游编码器离线生成，非现场抓包），原始 TCP 回放测试校验仅发送 Class 0 READ，并验证 IIN 拒绝、CRC 错误和序号错误不会当成采集成功。其余测试覆盖所有支持的输入变体、多应用分片、计数器不误识别、地址错误、连接拒绝、无响应、配置错误、取消、重复点位及非有限模拟量。

## 遥测约定与范围

例如 `analog_input_0` 是数值，`binary_input_0` 是布尔值。每个点附带三个字段：

| 后缀 | 含义 |
| --- | --- |
| `_flags` | 协议原始质量字节（不含二进制状态位）；1=ONLINE，2=RESTART，4=COMM_LOST，其余位按 DNP3 定义保留 |
| `_flags_present` | 该报文变体是否包含质量字节；g1v1、g30v3、g30v4 为 false，不能把其 flags=0 理解成在线或离线 |
| `_variation` | 实际返回的 variation 编号 |

质量异常时保留原始值及标志，不把值替换为零；应用需结合质量字段决定是否采用。浮点 NaN/Inf、重复静态输入、无支持输入、协议错误及超时返回错误，不返回旧数据或部分结果。每轮最多接收 4096 个支持输入（解码完成后校验）。

只读取 Class 0 中的输入；不采集被从站排除在 Class 0 外的点、不支持双位输入、输出状态、计数器、事件流、设备属性、控制、时间同步、UDP、串口、TLS 或 Secure Authentication。没有点位单位、比例和名称自动推断。无设备时间戳的静态值不伪造设备时间。

为保持只读，关闭库默认的 restart-clear WRITE 和自动完整性轮询，不配置启动命令、自动事件轮询或时间同步。主站仍按协议发送必要的响应确认。未做 DNP Users Group 一致性认证；本机同库主从站测试和固定报文回放不等同于第三方设备互通验收。外部真实设备、平台端安装上报、长期运行与 arm64 实机运行仍待验证。

## 依赖、许可与官方参考

直接依赖及固定版本：

| 依赖 | 版本 | 许可 / 用途 |
| --- | --- | --- |
| github.com/otfabric/go-dnp3 | v1.3.1 | MIT；真实 DNP3 主站和本地测试从站，无额外模块依赖 |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 发布模块内未附 LICENSE，需平台维护者确认；初始化已有的 SDK/runtime |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0；初始化已有的 MQTT 上报 |

间接依赖：gorilla/websocket v1.5.3（BSD-2-Clause），golang.org/x/net v0.27.0 和 x/sync v0.7.0（BSD-3-Clause）。精确版本和校验和保存在 go.mod/go.sum。DNP3 依赖许可证随源码保存在 [licenses/otfabric-go-dnp3-LICENSE](licenses/otfabric-go-dnp3-LICENSE)；发行时保留依赖许可声明。

官方资料（固定至实际采用的版本）：

- [协议库 v1.3.1 源码及介绍](https://github.com/otfabric/go-dnp3/tree/v1.3.1)
- [主站、从站 API](https://github.com/otfabric/go-dnp3/blob/v1.3.1/API.md)
- [输入对象定义及支持范围](https://github.com/otfabric/go-dnp3/blob/v1.3.1/OBJECTS.md)
- [MIT 许可证](https://github.com/otfabric/go-dnp3/blob/v1.3.1/LICENSE)
- [库的互操作范围声明](https://github.com/otfabric/go-dnp3/blob/v1.3.1/INTEROPERABILITY.md)（属于上游声明，本插件未复跑其第三方互通套件）
