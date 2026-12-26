# ThingsPanel UWB 定位连接器

本连接器读取 **omlox Hub v2 HTTP/REST API** 中的 UWB trackable 实时坐标，适用于已由定位系统或厂商网关接入 omlox Hub 的部署。它不直连某款 Anchor/Tag，也不负责 UWB 测距和定位解算。

## 接入对象和数据

- 协议：omlox Hub API v2，`GET /trackables` 与 `GET /trackables/{trackableId}/locations`，使用 HTTP Bearer Token。
- 设备范围：Hub 中已注册的 trackables。设备远端 ID 是 Hub 返回的 trackable ID，发现结果按该 ID 排序，绑定后保持稳定。
- 遥测字段：`x`、`y`、可选 `z`，以及 `crs`、定位 provider、时间、精度和楼层。位置来自 `position.coordinates`，单位及坐标参考由 Hub/zone 配置决定。驱动不擅自换算坐标。
- 每个 trackable 若有多个 provider 位置，选 `timestamp_generated` 最新的一条，无该字段时回退 `timestamp_sent`。没有有效位置时该设备本轮不发布。

配置表单字段为 `base_url` 和 `bearer_token`。`base_url` 可填 Hub 根路径或包含 `/v2` 的 API 地址，例如 `https://hub.example/deephub/v2`。运行时还会加入 `source_id`，供 ThingsPanel 区分多个来源，驱动本身不把它发送到 Hub。

## 本地构建和安装

```sh
cd connectors/uwb
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o uwb-connector .
```

容器构建使用本目录的 `Dockerfile`，构建产物入口为 `/app`，服务端口为 `9001`。将镜像按部署环境推送并在 ThingsPanel 服务插件实例中填写 Hub API 地址和 Token。插件通过 SDK 的 `CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID` 等运行参数启动，绑定后的 ThingsPanel 设备遥测发布仍由 SDK runtime 管理。

离线驱动测试使用 `testdata/` 中的协议响应样本与 Go `httptest`，不需要真实 Hub、标签或锚点。样本只供可重复测试，不代表现场测量数据。

## 协议资料和依赖

- omlox Hub/API 概览与实体说明：[omlox Hub and API](https://omlox.com/omlox-explained/omlox-hub-and-api)
- API 指南，页面明确其公开 API 定义不等同于 PNO 官方 Hub 标准全文：[omlox API guide](https://omlox.com/omlox-explained/omlox-hub-and-api/omlox-api)
- 可公开核对的 OpenAPI 路由和 schema：[Open-Location-Stack `omlox-hub.v0.yaml`](https://github.com/Open-Location-Stack/open-location-hub/blob/main/specifications/openapi/omlox-hub.v0.yaml)
- omlox 是面向 UWB 等定位技术的开放定位标准；厂商系统要通过 Hub 提供统一位置接口：[omlox overview](https://omlox.com/)

连接器 HTTP 驱动部分仅用 Go 标准库。现有 runtime 依赖保持独立 `go.mod` 锁定：`github.com/thingspanel/device-connector-sdk-go v1.1.0`、`github.com/eclipse/paho.mqtt.golang v1.5.0`，以及间接模块 `gorilla/websocket v1.5.3`、`golang.org/x/net v0.27.0`、`golang.org/x/sync v0.7.0`。Paho 模块内含 EPL-2.0 许可证，gorilla/websocket 和 Go x/net、x/sync 模块带 BSD 风格许可文件。SDK v1.1.0 的本地模块缓存未附 LICENSE 文件，需由发行集成方核对该 SDK 上游仓库许可后再分发。

## 边界和现场待验

需要一个兼容对应 API 的 omlox Hub、有效 Token，以及 Hub 中已存在 trackables 和 UWB provider 位置。该驱动只读 Hub API，不注册资产、不创建 provider、不调节 UWB 参数、不执行定位解算。不同 Hub 版本可能对 trackables 列表响应形式、权限和 location 字段有差异，已按公开 OpenAPI 的 string ID 列表及 Location 数组响应实现。现场厂商版本、授权范围、坐标单位/CRS、刷新周期、长期稳定性和实际精度均未在本地测试中验证。
