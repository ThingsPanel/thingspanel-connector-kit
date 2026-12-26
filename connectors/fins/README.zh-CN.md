# 欧姆龙 FINS 接入插件

该插件通过 FINS/UDP 或 FINS/TCP 连接欧姆龙 PLC，使用 Memory Area Read（0101）读取 DM、CIO 字寄存器。插件是只读的，平台绑定和 MQTT 遥测仍由 ThingsPanel Device Connector SDK 管理。

## 配置

接入点配置示例

```json
{
  "source_id": "line-a-plc-01",
  "host": "192.0.2.10",
  "protocol": "udp",
  "port": 9600,
  "local_node": 0,
  "remote_node": 0,
  "network": 0,
  "unit": 0,
  "timeout_ms": 2000,
  "points": [
    {"name": "tank_level", "area": "DM", "address": 100, "words": 1},
    {"name": "run_state", "area": "CIO", "address": 0, "words": 1}
  ]
}
```

`protocol` 默认是 `udp`，端口默认 9600。TCP 使用 FINS/TCP 节点地址握手，PLC 节点号 `remote_node` 可留 0 以采用握手返回节点。点地址是 0 起始字地址，`words` 为 1 到 128 的连续字数。DM/CIO 的具体可用地址范围取决于 PLC 型号和配置。为避免地址语义歧义，本版本只读字，不读位、扩展 DM、其他区域或结构化数据。

每个配置点产生一个稳定远端 ID，例如 `dm-100`、`cio-0`。采集结果包含 `area`、`address`、`words`，单字点还包含数值 `value`。`source_id` 由平台运行时注入并用于设备编号，不要在绑定后修改。

## 本地构建和运行

```sh
cd connectors/fins
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o fins-connector .
```

接入 ThingsPanel 时按仓库服务插件的运行环境提供 `CONNECTOR_SERVICE_IDENTIFIER=fins`、`CONNECTOR_INSTANCE_ID`、后端地址、运行时令牌和 MQTT broker 环境变量。可使用本目录 Dockerfile 构建镜像。运行时每 10 秒采集一次已绑定配置。

离线测试启动本机 UDP 假 PLC 并让真实 FINS 驱动执行 Discover、Collect，测试数据由测试代码响应，不访问外部设备。它验证 UDP 报文、地址、稳定 ID 和 PLC 错误响应。FINS/TCP 代码按官方 W421 节点协商格式实现，当前没有 TCP 离线模拟测试，也未接真实 PLC 验收。

## 协议资料、依赖与许可

- 欧姆龙《CS/CJ/CP/NSJ 系列通信命令参考手册 W342》，Memory Area Read `0101` 命令格式、响应和字数限制：[官方手册 PDF](https://www.myomron.com/downloads/1.Manuals/PLCs/CPUs/W342-E1-14%20CS_CJ_CP%2BHostLink%20FINS%20ReferenceManual.pdf)。手册指出一个请求最多 128 字，具体区域和地址支持范围由 PLC 型号决定。
- 欧姆龙《CS/CJ 系列 Ethernet Units 操作手册 W343》，FINS/UDP 示例帧和端口 9600：[官方手册 PDF](https://www.omron.co.id/data_pdf/mnu/w343-e1-07_cs1w_cj1w-etn.pdf?id=16)。
- 欧姆龙《CJ1W/CS1W-ETN21 Ethernet Units 应用构建操作手册 W421》，FINS/TCP 节点协商、命令 0/1 和帧封装：[官方手册 PDF](https://files.omron.eu/downloads/latest/manual/en/w421_cj1w-etn21_cs1w-etn21_ethernet_units_-_construction_of_applications_operation_manual_en.pdf?v=1)。
- FINS 报文由 Go 标准库编码和解析，没有新增 FINS 协议库依赖。SDK 依赖 `github.com/thingspanel/device-connector-sdk-go v1.1.0`，上游公开仓库文件清单未列出许可证文件，当前无法确认其许可证，打包分发前需核实；它管理平台运行生命周期。`github.com/eclipse/paho.mqtt.golang v1.5.0` 使用 EPL-2.0 和 Eclipse Distribution License 1.0，提供 MQTT 客户端。完整版本锁定见 `go.mod` 与 `go.sum`。

## 限制

目前没有连接真实 PLC 验证不同系列的节点路由、FINS/TCP 兼容差异和地址范围。没有写寄存器功能。测试样本离线且可复现。
