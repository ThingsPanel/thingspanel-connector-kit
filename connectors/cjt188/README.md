# ThingsPanel CJ/T 188 水表连接器

本驱动通过**串口透传 TCP**连接已有的串口服务器或透明网关，按 CJ/T 188-2004 对每个配置地址发送 `0x901F` 读计量数据命令，并解析水表响应中的 BCD 累积流量和单位。它不负责串口服务器配置、串口电气连接或 RS-485 总线仲裁。

## 接入配置

ThingsPanel 服务接入点配置如下。`source_id` 由连接器运行时注入，用于保持平台设备编号稳定。水表地址是帧内 A0 到 A6 的 7 个字节，使用 14 位十六进制字符串，顺序与线上报文字节一致。地址大小写不影响识别。

```json
{
  "source_id": "plant-a-meter-bus-1",
  "tcp_address": "192.168.1.20:4001",
  "timeout_ms": 1500,
  "meters": [
    { "address": "00000805000001", "name": "一号总表" }
  ]
}
```

接入点的 `meters` 需包含至少一个地址。发现阶段会真实逐表读数，只返回能在超时内回复合法 `0x901F` 报文的地址。发现 ID 是大写的 A0-A6 线序地址，采集也以该 ID 为键，方便 SDK 绑定设备。采集上报字段为 `total_volume`、`unit`、`cjt188_meter_type`、`cjt188_address` 和 `data_identifier`。

帧读数支持常见的两种 `0x901F` 水表响应载荷。分别是 5 字节 BCD 结算量加单位、5 字节 BCD 当前累计量加单位，以及 4 字节 BCD 当前累计量加单位、4 字节辅助量加单位。BCD 最低有效位在低位字节，默认按两位小数解释。单位码 `0x2C` 映射为 `m³`，`0x2D` 映射为 `L`，`0x2E` 映射为 `m³/h`，其余码保留为 `unit_0xNN`。

## 本地运行与安装

在本目录运行：

```sh
go mod download
CONNECTOR_SERVICE_IDENTIFIER=cjt188 CONNECTOR_INSTANCE_ID=cjt188-local \
THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999 TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
go run .
```

以上是连接器进程启动命令。运行时需要配置 ThingsPanel 后端和 MQTT broker 环境变量。生产容器可使用本目录 `Dockerfile` 构建。`device-connector.yaml` 和 `plugin-catalog-entry.example.json` 是安装登记模板，发布时需替换示例镜像地址、摘要和实际平台环境值。

## 离线验证

`driver_test.go` 启动本机临时 TCP 服务，检查驱动发送的真实 CJ/T 188 帧，返回固定协议响应并验证 `Discover` 与 `Collect` 的同 ID 读数路径。无需连接真实水表。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 参考资料与依赖

- 汇中仪表《SCL-61H/61D0 户用超声水表 CJ/T 188 通讯协议》说明 7 字节地址、`0x901F` 读数、累加校验和 BCD 字段。[PDF](https://en.huizhong.co/upload_file/news_file/20210529105820-60b1adcc7bba8.pdf)
- CJ/T 188-2004 标准信息及帧结构参考。[准行天下标准信息页](https://www.bzchaxun.com/view/8042075002000000.html)
- 连接器直接协议依赖为无。ThingsPanel SDK `github.com/thingspanel/device-connector-sdk-go v1.1.0` 提供运行时和绑定上报，本地模块缓存中未附可核验许可证文件，发布前应按 SDK 上游仓库核实许可。
- `github.com/eclipse/paho.mqtt.golang v1.5.0` 用于现有运行时 MQTT 上报，许可证为 EPL-2.0。间接依赖版本见 `go.mod` / `go.sum`，本驱动没有新增第三方协议库。

## 当前边界与待验

- 仅覆盖水表类型 `0x10`、读计量数据 `0x901F`、串口透传 TCP；不支持自动地址扫描、其他表型、厂商私有数据格式或写表操作。
- 不负责 TCP 网关设置串口波特率、校验位、半双工方向控制或总线冲突处理。需由网关按表计手册正确配置，且每条连接可将请求原样送到串口并返回响应。
- 多表共用一个串口总线时，驱动按配置顺序逐表建立 TCP 连接并读数。网关必须支持每次 TCP 会话完整透传；若设备要求持久连接或专有握手，需按设备说明扩展。
- 4 字节响应布局按常见 CJ/T 188 示例解析为两位小数。真实表计型号可能使用不同精度、单位码、异常位或载荷排列，接入现场前须对照该表的厂家协议手册和抓包样本校验。
- 尚未在真实串口服务器、水表、RS-485 总线或 ThingsPanel 部署环境验收。
