# ThingsPanel NMEA 0183 TCP 连接器

此独立 Go 连接器从一个 TCP 字节流读取 NMEA 0183 GGA 与 RMC 句子，校验 XOR 校验和后提供定位、定位状态和导航遥测。它只主动连接用户配置的 TCP 地址，不扫描网络，也不向接收器发送指令。

## 配置

平台接入点凭证使用以下 JSON。`source_id` 由运行时表单加入，用于区分多个接入点并保持平台设备编号稳定。

```json
{
  "host": "127.0.0.1",
  "port": 10110,
  "read_timeout_ms": 3000,
  "source_id": "dock-gps-1"
}
```

`host` 和 `port` 必填。`read_timeout_ms` 可选，范围 100 至 30000，默认 3000。TCP 服务必须输出以 CRLF 或 LF 分隔的标准 NMEA ASCII 句子。

驱动只接受校验和正确的 `$??GGA` 和 `$??RMC`，允许 GP、GN、GL 等两字符 talker ID。发现时需至少收到一条有效句子。采集会在首条有效句子后最多再等 150 毫秒，以合并接连到达的 GGA/RMC。返回字段按可用数据包含 `latitude`、`longitude`、`fix_valid`、`fix_quality`、`satellites`、`hdop`、`altitude_m`、`speed_knots`、`course_deg`、`utc_time` 和 `utc_date`。空或格式错误的可选字段会省略。位置以十进制度输出，南纬和西经为负数。

一个 TCP 接入点作为一个设备，稳定 `remote_id` 是规范化的 `tcp://host:port`。因此同一主机端口上的多条 NMEA 句子被视为同一个 GNSS 接收器。驱动不解析其他句型，也不把位置映射为 ThingsPanel 地图或地理围栏对象。

## 离线验证

在本目录执行以下命令，启动只在本机监听的可复现样本源。

```sh
go run ./cmd/nmea-fixture -listen 127.0.0.1:10110
```

样本每秒循环发送 `testdata/sample.nmea` 中的 GGA/RMC 数据。另开终端可构建并启动连接器。平台运行时环境仍需由 ThingsPanel 提供。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/nmea0183 .
```

TCP 接入点测试配置为 `host=127.0.0.1`、`port=10110`、`read_timeout_ms=1000`。可以在本地单独启动连接器进程作健康接口检查，运行时还要求平台 URL、服务标识、实例标识及令牌等环境变量，具体见 [ThingsPanel Go SDK](https://github.com/ThingsPanel/device-connector-sdk-go)。容器构建入口为本目录 `Dockerfile`，平台清单为 `device-connector.yaml`。

## 验收与边界

- 正例覆盖已知 GGA/RMC 句子、坐标转换、`Discover`、`Collect` 以及 SDK handler 的 `ListDevices` 路径。
- 反例覆盖缺失 `$`、错误校验和、错误校验和格式和未支持句型。
- 测试只使用本地 TCP listener，不访问外部设备或平台。
- 这是 TCP 客户端，不提供串口、UDP、TLS、认证、流复用、GGA/RMC 时间对齐或设备命令能力。
- 一个采集调用只连接一次并返回该时间窗口里收到的有效数据。若服务端只以低于 150 毫秒以外的间隔依次发送 GGA 与 RMC，单次采集可能只包含其中一种句型。

## 资料与依赖

- GGA/RMC 字段布局、坐标格式和 NMEA XOR 校验范围参照 [Microchip GNSSDO NMEA Reference Manual](https://ww1.microchip.com/downloads/aemDocuments/documents/VOP/ProductDocuments/ReferenceManuals/GNSSDO_NMEA_Reference_Manual_RevA.pdf)。手册依据 NMEA 0183 v4.10 描述相关句型。NMEA 正式标准本身由 NMEA 发布，本连接器不替代标准合规认证。
- NMEA 句型参考交叉核对 [gpsd NMEA Revealed](https://www.gpsd.io/NMEA.html)。
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，平台 HTTP/运行时接口，授权信息以其上游仓库发布为准。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，MQTT 上报客户端，EPL-2.0 / EDL-1.0 双许可。
- 间接依赖及固定版本完整记录于 `go.mod` 和 `go.sum`。NMEA 解析及 TCP 驱动本身只用 Go 标准库。
