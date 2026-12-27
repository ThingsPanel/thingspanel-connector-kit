# Go 三方服务接入模板

这是一个可独立复制的 ThingsPanel service-access 连接器示例。连接器连接到一个独立运行的模拟云服务，提供服务地址与租户 API Key 表单、设备发现、绑定对账，以及 MQTT 遥测上报。业务 API 与 ThingsPanel 管理 API 使用不同凭据：前者由租户填写，后者由平台注入托管运行身份。

## 目录

- `main.go`、`service.go`：SDK 服务、租户接入表单、发现、绑定缓存和 MQTT 遥测。
- `reconcile.go`：使用 SDK v1.1.0 托管身份读取服务接入点，启动、收到通知或周期到达时应用绑定/配置变更并清理已解绑设备。
- `cmd/mock-service`：独立运行的第三方 API 模拟器。默认 API Key 为 `demo-token`，生产中请自行替换。
- `device-connector.yaml`：安装清单样例；发布前替换 connectorKey、镜像地址和资源配置。
- `Dockerfile`：`APP=connector` 构建连接器，`APP=mock-service` 构建模拟服务。

## 本地运行

需要 Go 1.22+ 和可选的 MQTT broker。先分别启动模拟服务与连接器：

```bash
go run ./cmd/mock-service
CONNECTOR_SERVICE_IDENTIFIER=example-service \
CONNECTOR_INSTANCE_ID=local-demo \
CONNECTOR_LISTEN_ADDR=:9001 \
go run .
```

连接器即使没有 ThingsPanel 后端也可以启动并提供表单和健康检查；此时绑定对账会关闭，遥测需有 MQTT broker 与平台分配给设备的访问令牌才能发送。

```bash
curl http://localhost:9001/health
curl "http://localhost:9001/api/v1/form/config"
curl "http://localhost:9001/api/v1/plugin/device/list?voucher=%7B%22base_url%22%3A%22http%3A%2F%2Flocalhost%3A8080%22%2C%22api_key%22%3A%22demo-token%22%7D"
```

本地调用设备发现时，`voucher` 是租户保存的接入点 JSON。默认模拟服务包含天气、液位和泵状态三个示例设备。可用 `MOCK_API_KEY`、`MOCK_LISTEN_ADDR` 修改模拟服务密钥和监听地址。

## 接入与遥测流程

1. 租户在平台的服务接入表单填写 `base_url` 和 `api_key`。密钥保存在租户接入点，不放入安装清单。
2. 平台把该接入点作为 `voucher` 传给 `/api/v1/plugin/device/list`。连接器请求第三方 `/api/devices`，返回稳定外部 `device_number`、`protocol_config.device_number`（必须与发现的外部编号完全一致）、`remote_id` 与指标类型。ThingsPanel v1.4.10 的后端会为绑定后的平台设备编号加租户/接入点命名空间；发现绑定状态匹配读取协议配置中的原外部编号。对账勿用平台生成的外层编号覆盖它，且连接地址、凭据只取接入点 voucher。已有已绑定实例的迁移须单独验证，不应直接改库。
3. 托管运行身份由 SDK 读取环境变量或只读文件，连接器调用 `ServiceAccessList` 对账。新绑定和配置变化写入本地缓存；被解绑的设备会从缓存和 MQTT 客户端中清理。
4. 每 10 秒读取当前远端设备数据并向设备 MQTT 凭据对应的 `devices/telemetry` 发送扁平的指标字段与服务 `observed_at`。`devices/status/<device_id>` 标记在线。没有运行时身份、MQTT broker 或设备 MQTT 凭据时不会匿名上报。

示例第三方契约为 `GET /api/devices`，返回 `{"devices":[{"id":"weather-01","name":"Rooftop weather","type":"temperature","value":22.4,"unit":"C","updated_at":"..."}]}`，使用 `Authorization: Bearer <api_key>`。替换成真实云 API 时，只需修改 `serviceClient` 的认证和响应映射。

## 构建与安装

```bash
go test ./...
docker build --build-arg APP=connector -t registry.example.com/example-service-connector:1.0.0 .
docker build --build-arg APP=mock-service -t example-service-mock:local .
```

将 `device-connector.yaml` 中的 `connectorKey`、版本和镜像改成你的插件信息，按[安装与发布指南](../../docs/publish-and-install.md)提交签名目录，由平台超级管理员安装。安装后租户配置自己的三方服务地址与 API Key。平台应为连接器注入以下运行身份，实例标识和托管 token 不能由租户表单提供：

- `CONNECTOR_SERVICE_IDENTIFIER`：与平台 connectorKey 一致。
- `CONNECTOR_INSTANCE_ID`：平台分配的连接器实例 ID。
- `THINGSPANEL_BACKEND_URL`：ThingsPanel 后端地址。
- `TP_PLUGIN_RUNTIME_TOKEN` 或 `TP_PLUGIN_RUNTIME_TOKEN_FILE`：托管运行身份。
- `TP_MQTT_BROKER`：遥测 MQTT 地址。

可用 `SERVICE_SYNC_INTERVAL=60s` 设置绑定对账周期（至少 5 秒）。SDK v1.1.0 的心跳、健康检查和平台客户端负责托管身份传输；连接器负责对账与第三方 API 重试。

## 来源与适配记录

- HA 接入结构参考 [`thingspanel-device-connector-homeassistant` 固定提交 `0b3240e060def50e124495f478a79ea9d1809ab0`](https://github.com/ThingsPanel/thingspanel-device-connector-homeassistant/tree/0b3240e060def50e124495f478a79ea9d1809ab0)：参考 `handler.go`、`startup_sync.go`、`telemetry.go` 和 `device-connector.yaml` 的租户服务凭据表单、设备列表、绑定配置对账、MQTT 遥测和容器安装清单的分层方式；发布提交没有许可证文件，本模板按接口和行为独立实现。
- ThingsPanel SDK 固定 [`device-connector-sdk-go v1.1.0`](https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0)：使用可选能力接口、`DeviceLister`、`PlatformClient.ServiceAccessList`、`ConnectorInfo.MQTTBroker`。
- 模拟 API 是本模板定义的教学契约，不代表任一真实厂商 API。用于真实服务前，需要根据厂商文档确认认证、分页、字段、限流与遥测时间语义。

签名目录样例见 [plugin-catalog-entry.example.json](plugin-catalog-entry.example.json)。发布前请按实际环境补齐镜像 ID 和运行地址。
