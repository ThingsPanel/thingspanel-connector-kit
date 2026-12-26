# 三菱 FX Serial 独立连接器

本连接器通过串口服务器的 TCP 透传口，使用三菱 FX Computer Link 专用协议格式 1 的 `WR` 命令读取 D 字寄存器。`Discover` 会连到真实 PLC 并读取配置的寄存器作为连通性校验，`Collect` 再按相同稳定 ID 采集遥测。它不扫描设备，也不执行写寄存器、运行/停止控制或本机串口配置。

## 接入边界

- 设备侧须有串口服务器或网关提供透明 TCP 端口，TCP 数据须原样转发到 FX PLC 串口。
- PLC 串口侧须已设置为 FX Computer Link 专用协议格式 1。串口服务器波特率、数据位、校验位和停止位须与 PLC 一致。连接器只配置 TCP 地址和端口，不会配置这些串口参数。
- 支持读取 D0–D7999，每项最多连续 64 个字。单字遥测字段输出整数，多字字段输出整数数组。
- `checksum` 须与 PLC 通信参数中的和校验开关一致。站号范围为 0–15。每个接入点只返回一个稳定设备 ID，来源键为配置的 `source_id` 和站号。
- 一次读取建立一次 TCP 连接。透明串口服务器须允许连接后直接收发 Computer Link 字节流。多站点共享一个半双工串口、服务器需要特定登录握手或有其他封装协议的设备不在当前范围。

## 配置

| 字段 | 必填 | 默认 | 说明 |
|---|---:|---:|---|
| `host` | 是 | — | 串口透传服务器地址 |
| `port` | 是 | 4001 | TCP 端口 |
| `station` | 是 | 0 | FX 站号，0–15 |
| `checksum` | 否 | `false` | PLC 开启 Computer Link 和校验时设为 `true` |
| `timeout_ms` | 否 | 3000 | 请求超时，100–30000 毫秒 |
| `message_wait` | 否 | 0 | 报文等待，0–15 个 10 毫秒单位 |
| `registers` | 是 | — | 读取项数组，每项包含唯一 `name`、`address`、可选 `count` |
| `source_id` | 由 runtime 提供 | — | 用于形成稳定设备 ID，已绑定后请保持不变 |

例子：

```json
{
  "host": "192.0.2.20",
  "port": 4001,
  "station": 5,
  "checksum": true,
  "timeout_ms": 3000,
  "registers": [
    {"name": "temperature_raw", "address": 100},
    {"name": "energy_words", "address": 200, "count": 2}
  ]
}
```

## 本地验证

```sh
cd connectors/fx-serial
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

测试不会连接外部设备。`driver_test.go` 在本机回环 TCP 上模拟真实格式 1 的 ACK 和数据帧，并检查驱动发出的 WR 请求。`testdata/wr-read-sample.txt` 给出同一可复现帧样本。

## 构建与运行

目录包含独立 `go.mod`、`go.sum`、Dockerfile 和 DeviceConnector manifest。制作镜像：

```sh
cd connectors/fx-serial
docker build -t fx-serial-connector:1.0.0 .
```

将生成的镜像地址写入 `device-connector.yaml` 中的 `spec.image` 后，再由 ThingsPanel 插件安装流程使用 manifest。容器运行依赖 SDK 所需环境变量，详情见上级连接器仓库说明和 SDK README。此次任务不构建镜像、不安装或部署。

## 协议依据和依赖

- 三菱《FX Series PLC User's Manual – Data Communication Edition》说明 FX Computer Link 格式 1 的帧、和校验及 WR 字读取命令。`WR` 读取每个字用 4 个十六进制 ASCII 字符表示，单次最多 64 字。 [官方手册，协议格式与校验](https://dl.mitsubishielectric.com/dl/fa/document/manual/plc_fx/jy997d16901/jy997d16901r.pdf#page=290) · [官方手册，WR 命令和示例](https://dl.mitsubishielectric.com/dl/fa/document/manual/plc_fx/jy997d16901/jy997d16901r.pdf#page=291)
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`：ThingsPanel 生命周期和 HTTP 适配。该 tag 的仓库未提供 LICENSE 文件，本目录没有推断其许可。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`：Eclipse Paho MQTT Go 客户端，EPL-2.0 / EDL-1.0。
- 间接依赖 `github.com/gorilla/websocket v1.5.3`（BSD-2-Clause）、`golang.org/x/net v0.27.0` 与 `golang.org/x/sync v0.7.0`（BSD-3-Clause）。

版本固定记录在 `go.mod` 和 `go.sum`。协议命令使用官方说明自行实现，未引入未经核验许可的 PLC 协议库。
