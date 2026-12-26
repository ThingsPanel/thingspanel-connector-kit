# ThingsPanel OpenThread 状态连接器

本插件通过 OpenThread Border Router（OTBR）的 REST API 只读发现 Thread 网络设备集合，并采集网络节点状态。它不会读取 Matter cluster，也不提供温度、电量等 Matter 应用层遥测。

## 接入配置

在 ThingsPanel 接入点配置中填写 `endpoint`，例如 `http://otbr-host:8081`。默认请求超时为 8 秒，可用 `timeout_seconds` 设置 1 到 60 秒。

驱动读取 OTBR 的 `GET /api/devices`。如果集合为空或接口出错，会尝试 `GET /api/node`，该接口只代表边界路由器自身。稳定设备 ID 优先取 JSON:API `attributes.extAddress`，缺少时取资源 `id`。运行时会把发现 ID 写入设备配置并在采集时按同 ID 取数。

`/api/devices` 是 OTBR 维护的设备集合。按 OTBR 官方定义，更新该集合需要向 `/api/actions` 提交 `updateDeviceCollectionTask`。本插件刻意保持只读，不创建任务，所以集合可能滞后，低功耗睡眠节点也可能暂时未出现在集合中。

## 前置条件

- 运行中的 OTBR，且启用了 REST API。上游默认 REST 端口为 `8081`，API 由 `otbr-agent` 的 `OTBR_REST=ON` 构建选项提供。
- 从连接器容器到 OTBR REST 地址的网络连通性。
- ThingsPanel Connector SDK 所需的运行时环境和 MQTT 接入配置。

## 本地启动

在有 OTBR 和 ThingsPanel 后端的环境中，从本目录启动连接器：

```sh
CONNECTOR_SERVICE_IDENTIFIER=thread \
CONNECTOR_INSTANCE_ID=thread-local \
THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999 \
TP_PLUGIN_RUNTIME_TOKEN=replace-with-runtime-token \
TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
go run .
```

`THINGSPANEL_BACKEND_URL`、运行时令牌和 MQTT broker 要替换成实际平台值。OTBR 需独立按 [OpenThread Border Router 官方构建说明](https://openthread.io/guides/border-router/build)部署并连接 Thread RCP。本连接器不启动 OTBR，不访问串口或无线硬件。

可先用官方 API 检查只读连通性：

```sh
curl -H 'Accept: application/vnd.api+json, application/json' http://otbr-host:8081/api/devices
curl -H 'Accept: application/vnd.api+json, application/json' http://otbr-host:8081/api/node
```

容器镜像可用本目录的 Dockerfile 构建：

```sh
docker build -t thingspanel-thread-connector:local .
```

## 离线验证

`testdata/otbr-devices.json` 是精简 OTBR JSON:API 设备集合样本，不含 Matter 遥测数据。测试通过本地 `httptest` 服务按 OTBR 路径和响应格式回放此样本，不需要网络、OTBR 或物理设备。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

本地平台验收模拟器和平台网络运行方式见 [`live/NOTES.md`](live/NOTES.md)，稳定设备 ID 与预期状态字段见 [`live/case.json`](live/case.json)。

## 协议、依赖和限制

- REST 资源和 JSON:API 结构参考 [OTBR REST OpenAPI](https://github.com/openthread/ot-br-posix/blob/main/src/rest/openapi.yaml)，上游规范标注 BSD 3-Clause。主要读取 `/api/devices` 和 `/api/node`。
- SDK：`github.com/thingspanel/device-connector-sdk-go v1.1.0`，处理 ThingsPanel 连接器运行时契约。项目仓库为 [ThingsPanel/device-connector-sdk-go](https://github.com/ThingsPanel/device-connector-sdk-go)。当前模块文档未在此 README 中核验其许可证文本，分发前请按所锁定版本仓库中的 LICENSE 复核。
- MQTT：`github.com/eclipse/paho.mqtt.golang v1.5.0`，EPL-2.0 或 EDL-1.0。该依赖由现有运行时使用。
- 其余直接导入只使用 Go 标准库。间接依赖版本锁定在本目录 `go.mod` / `go.sum`，包括 gorilla/websocket v1.5.3、x/net v0.27.0、x/sync v0.7.0，以及 SDK/MQTT 依赖树中的其他模块。
- 接口目前没有认证配置字段，适合由 OTBR 所在内网隔离并提供受控访问的部署。不要将无认证 HTTP REST 端口直接暴露到不可信网络。
- 由于本任务禁止操作外部设备，真实 OTBR 版本差异、拓扑刷新时序、ThingsPanel 实际绑定和 MQTT 在线上报尚未做硬件验收。
