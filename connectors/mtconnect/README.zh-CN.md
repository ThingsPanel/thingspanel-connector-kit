# ThingsPanel MTConnect 连接器

本连接器通过 HTTP GET 读取 MTConnect Agent 标准 XML，使用 `/probe` 发现 DataItem，并按 `/current` 中的 `dataItemId` 采集最新值。它只读 Agent，不会向机床或 Agent 写入命令。

## 配置

在 ThingsPanel 的接入点凭证中填写：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `endpoint` | 是 | Agent 的 HTTP(S) 根地址，可带反向代理前缀，例如 `http://agent:5000/mtconnect`。连接器追加 `/probe` 和 `/current`。 |
| `username` / `password` | 否 | HTTP Basic Auth 凭据。 |
| `timeout_seconds` | 否 | 单次请求超时，1 到 120 秒，默认 10 秒。 |
| `source_id` | 建议 | 接入点稳定标识，用于 ThingsPanel 设备编号生成。不同 Agent 应填写不同值，绑定后不要更改。 |

ThingsPanel 设备列表中的每个 MTConnect `DataItem` 是一个可绑定项。驱动返回 DataItem 的 `id` 作为 `remote_id`，绑定运行时会保留它。遥测以该 ID 为键，数据格式为 `{"value": 值}`，并尽可能附带 `timestamp`、`sequence` 以及 Condition 的类型和原生代码。可解析成数字的 XML 文本会转为 JSON 数值，其他内容保留字符串。

## 本地运行

```sh
cd connectors/mtconnect
go test ./...
CONNECTOR_SERVICE_IDENTIFIER=mtconnect \
CONNECTOR_INSTANCE_ID=mtconnect-local \
TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
go run .
```

接入 ThingsPanel 还需按部署环境设置 SDK 使用的运行时令牌、后端地址，并为已绑定设备提供 MQTT 用户名令牌。容器构建使用本目录的独立 `go.mod` 和 Dockerfile：

```sh
docker build -t thingspanel-mtconnect:local .
```

`device-connector.yaml` 是连接器清单示例，`plugin-catalog-entry.example.json` 是目录条目示例。部署镜像地址和目录镜像摘要需由实际发布流程填写。

## 离线验证

`testdata/probe.xml` 和 `testdata/current.xml` 是可复现的标准结构 XML 样本，不含真实设备数据。测试用本地 HTTP 测试服务器提供 `/probe`、`/current`，实际经过公开的 `Discover`、`Collect` 驱动入口。覆盖稳定发现 ID、数值和字符串采集、Condition 元数据、Basic Auth，以及空发现、HTTP 错误、错误 XML 和 JSON 假响应。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 协议资料和边界

- [MTConnect 标准下载页](https://mtconnect.squarespace.com/standard-download20181)，说明标准版本及 Agent 资源。
- [MTConnect Part 1 Overview v1.3](https://docs.mtconnect.org/mtc_part_1_overview_v1.3.pdf)，说明基于 HTTP GET 的 Probe、Current 及 XML 响应约定。
- [MTConnect Part 3 Streams v1.3.1](https://docs.mtconnect.org/MTC_Part_3_Streams_1%2B3%2B1_FINAL.pdf)，说明 Streams 响应及设备数据项关联。

实现针对 MTConnect Agent 的 `/probe` 和 `/current` XML，不支持 `/sample` 持续流、资产端点、命令写入、代理/自定义响应格式或非 HTTP Agent。发现依赖 Probe 中存在有值的 DataItem `id`。采集时只发布本次 Current 中包含值的项，不对缺失项伪造值，也不在多台 Agent 之间协调 ID 冲突。最大接受 XML 响应为 16 MiB。

## 依赖和许可

- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，ThingsPanel SDK。模块缓存副本未包含独立 LICENSE 文件，发布前应按 SDK 上游仓库确认授权条款。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，Eclipse Public License 2.0（EPL-2.0）。
- `github.com/gorilla/websocket v1.5.3`，BSD 2-Clause，SDK 的间接依赖。
- 其余 Go 标准库依赖随 Go 工具链提供。

驱动的 XML/HTTP 实现使用 Go 标准库，没有引入 MTConnect 解析库。
