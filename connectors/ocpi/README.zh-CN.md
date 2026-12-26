# ThingsPanel OCPI 2.2.1 连接器

本连接器以 OCPI CPO Locations Sender 的只读 `GET List` 接口为数据源，把每个 EVSE 映射成一个 ThingsPanel 直连设备，并周期读取 Locations 全量分页结果中的 EVSE 状态。

## 接入配置

在服务接入点配置中填写：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `locations_url` | 是 | OCPI 2.2.1 Locations GET List 完整 URL，例如 `https://cpo.example/ocpi/cpo/2.2.1/locations/` |
| `token` | 是 | OCPI access token。请求头格式为 `Authorization: Token <token>` |
| `page_limit` | 否 | 每页条目请求上限，默认 100，允许 1 到 1000。服务端返回 `Link` 时按 `rel="next"` 指定的 URL 继续请求 |
| `timeout_seconds` | 否 | 单页 HTTP 请求超时，默认 15 秒，允许 1 到 120 |
| `source_id` | 平台注入 | 用于设备编号隔离，绑定后应保持不变。驱动不把它传给 OCPI 服务 |

运行方式与 SDK 环境变量沿用服务连接器 SDK。仓库根目录可以执行 `docker build -t thingspanel-ocpi:local connectors/ocpi`。也可以在本目录运行：

```sh
GOMAXPROCS=2 go test -p 2 ./...
go build -o ocpi-connector .
./ocpi-connector
```

服务运行还需要平台 SDK 提供的 `CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID` 及后端/MQTT 环境变量。镜像构建后按 ThingsPanel 设备连接器安装流程导入本目录的 `device-connector.yaml`，并将 `spec.image` 改成目标镜像地址和版本。

## 设备与遥测

一个 Locations 对象可包含多个 EVSE。每个 EVSE 是一个可发现设备，稳定 `remote_id` 为 `Location.id/EVSE.uid`，不依赖数组顺序或名称。Discover 和 Collect 均完整读取同一接入点的全部分页，因此能以同一 ID 发现和返回遥测。

遥测包括 `status`、Location/EVSE 标识、名称、地址、城市、国家、坐标、更新时间、连接器数量及连接器最大额定功率（瓦）。最大功率取该 EVSE 所含 Connectors 的 `max_electric_power` 最大值。OCPI EVSE `status` 是可用/充电状态的协议枚举，不等同于 ThingsPanel 设备在线心跳。

## 范围与限制

- 只实现 OCPI 2.2.1 CPO Locations Sender 的列表 GET。没有实现 Credentials 版本协商、EVSE/Connector 单对象 GET、增量时间窗口、推送接收、Locations 的写入或 Sessions/Tariffs/CDRs。
- 连接器需要调用方提供已经协商好的 Locations URL 和 token。每次采集全量分页，数据量较大时会增加请求和响应时间。
- 翻页按 OCPI `Link` 的 `rel="next"` 目标执行；没有下一页 Link 时视为完成。保护逻辑最多接收 10,000 页，并拒绝循环链接、重复 EVSE ID、无效 HTTP 状态和 OCPI 非成功状态码。
- 测试使用仓库内人工编写的离线协议样本与本地 HTTP 测试服务，不访问真实 CPO，也不证明任意厂商的认证扩展、分页实现或数据质量。
- `token` 是明文配置字段，请使用 HTTPS Locations URL，并通过平台的受控配置机制管理密钥。未实现 OCPI Token A/B 轮换或签名。

## 规范与依赖

- OCPI 2.2.1 Locations 模块定义 CPO GET List、`offset`/`limit` 参数、Location/EVSE/Connector 对象及完整 Location 包含其 EVSEs：[官方 2.2.1 Locations 规范](https://github.com/ocpi/ocpi/blob/release-2.2.1-bugfixes/mod_locations.asciidoc)。
- OCPI 2.2.1 Transport and Format 定义 `Link` 翻页头：[官方传输与格式规范](https://github.com/ocpi/ocpi/blob/release-2.2.1-bugfixes/transport_and_format.asciidoc)。
- 驱动层使用 Go 标准库，不增加第三方协议库。现有运行层依赖 `github.com/thingspanel/device-connector-sdk-go v1.1.0`（该缓存源码未发现 LICENSE 文件，需由发版方确认许可证）和 `github.com/eclipse/paho.mqtt.golang v1.5.0`（EPL-2.0）。间接依赖版本见 `go.mod`/`go.sum`。

可复现离线样本位于 `testdata/locations-page-1.json` 和 `testdata/locations-page-2.json`。正反向驱动测试见 `driver_test.go`。
