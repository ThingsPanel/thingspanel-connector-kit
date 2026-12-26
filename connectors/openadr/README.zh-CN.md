# ThingsPanel OpenADR 接入插件

此插件作为 OpenADR 2.0b Simple HTTP VEN，以 `oadrRequestEvent` 拉取指定 VEN 的事件，并将 VTN 返回的事件和信号间隔作为 ThingsPanel 遥测上报。

## 接入范围

- 配置项为 VTN `EiEvent` HTTP(S) 地址、已注册的 `VEN ID`、可选 HTTP Basic Auth 和请求超时。
- `endpoint` 填根地址时自动补 `/OpenADR2/Simple/2.0b/EiEvent`，也可直接填写完整 `EiEvent` 地址。
- 每个 OpenADR `eventID` 发现为一个设备。设备 ID 直接取 `eventID`，稳定且和 VTN 事件身份一致。
- 遥测包含事件状态、修改号、创建时间、活动起点与时长，以及每条信号的 ID、名称、类型和区间值。
- 区间值当前读取 OpenADR `payloadFloat`，按响应文本保留。其他 signalPayload 类型会保留信号条目，但区间值字段为空。
- 此驱动只读取事件。它不执行负荷控制、不发送 `oadrCreatedEvent`/opt 响应、不注册 VEN，也不接收 VTN 主动推送。VTN 必须预先登记 VEN，并提供 Simple HTTP pull EiEvent 服务。
- 请求由 Go 标准库完成，未增加 OpenADR 第三方依赖。当前支持 HTTP Basic Auth。需要双向 TLS 的站点应在 VTN 前配置受信任的 TLS 反向代理，或扩展客户端证书配置后再使用。

OpenADR Alliance 将 2.0a/2.0b Profile Specification 与 schema/sample payloads 作为实现依据，见 [OpenADR 2.0 specification 页面](https://openadr.memberclicks.net/specification)。OpenADR 2.0b VEN 的事件拉取使用 `oadrRequestEvent`，事件由 VTN 通过 `oadrDistributeEvent` 返回。驱动用离线 fixture 覆盖了这条交互。

## 本地验证

```sh
cd connectors/openadr
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

`samples/oadr-distribute-event.xml` 是可离线复现的 OpenADR XML 响应样本，测试使用 `httptest` VTN 接口验证 HTTP 方法、请求路径、VEN ID、事件发现、遥测提取及错误响应。

## 构建和安装

从本目录构建镜像：

```sh
docker build -t openadr-connector:1.0.0 .
```

`device-connector.yaml` 是 ThingsPanel Device Connector Manifest 示例。发布前需将镜像地址改成实际镜像仓库，并按平台要求提供 connector service identifier、instance ID 和 MQTT/平台连接配置。接入点的 endpoint 与 VEN ID 在平台配置表单中填写，不放入容器环境变量。

## 依赖与许可

驱动实现本身仅使用 Go 标准库。插件运行骨架沿用仓库既有依赖，版本固定在 `go.mod` / `go.sum`：

| 模块 | 版本 | 许可 |
| --- | --- | --- |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 发布模块缓存未附 LICENSE 文件，需由 SDK 发布方确认 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | EPL-2.0 / EDL-1.0（上游双许可） |
| `github.com/gorilla/websocket` | v1.5.3 | BSD-2-Clause |
| `golang.org/x/net` | v0.27.0 | BSD-3-Clause |
| `golang.org/x/sync` | v0.7.0 | BSD-3-Clause |

后三项属于骨架的直接/间接依赖，本次没有新增。部署前请照组织的依赖许可流程核验 SDK 模块许可。
