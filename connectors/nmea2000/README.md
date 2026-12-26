# ThingsPanel NMEA 2000 插件

本插件通过 Signal K 的标准 HTTP REST 接口读取已经由 NMEA 2000 网关或 Signal K Server 解码的数据，并按船只映射到 ThingsPanel 设备遥测。插件本身不连接 CAN 适配器，也不解码 NMEA 2000 PGN。

## 接入方式

接入点配置字段如下。

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `signal_k_url` | 是 | Signal K Server 根地址，例如 `http://192.168.1.10:3000` |
| `bearer_token` | 否 | 需要认证时发送为 HTTP Bearer token |
| `timeout_seconds` | 否 | 单次请求超时，默认 8 秒，范围 1–60 秒 |

发现和采集均通过 `GET {signal_k_url}/signalk/v1/api/vessels` 请求当前船舶模型。发现结果使用 Signal K `vessels` 对象的原始键作为稳定设备 ID，显示名取船舶 `name`，为空时回退为 ID。运行时会将该 ID 作为 `remote_id` 保存，采集时以同一 ID 返回遥测。

采集的路径与 ThingsPanel 属性名如下。Signal K 数值按标准单位保留，不做单位换算。

| Signal K 路径 | 遥测属性 | 单位 |
| --- | --- | --- |
| `navigation.position.value.latitude` | `latitude` | 度 |
| `navigation.position.value.longitude` | `longitude` | 度 |
| `navigation.position.value.altitude` | `altitude_m` | 米 |
| `navigation.speedOverGround.value` | `speed_over_ground_mps` | 米/秒 |
| `navigation.speedThroughWater.value` | `speed_through_water_mps` | 米/秒 |
| `navigation.courseOverGroundTrue.value` | `course_over_ground_true_rad` | 弧度 |
| `navigation.courseOverGroundMagnetic.value` | `course_over_ground_magnetic_rad` | 弧度 |
| `navigation.headingTrue.value` | `heading_true_rad` | 弧度 |
| `navigation.headingMagnetic.value` | `heading_magnetic_rad` | 弧度 |
| `navigation.rateOfTurn.value` | `rate_of_turn_rad_s` | 弧度/秒 |
| `navigation.depth.value` | `depth_m` | 米 |

上游没有提供的字段会省略。原始 `navigation.position.value` 对象只在经纬度或高度为数字时纳入对应字段。设备零值会保留。

## 本地构建和启动

在本目录运行。

```sh
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/nmea2000-connector .
```

正式运行需要 ThingsPanel SDK 运行时环境提供 `CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID`、后端地址和运行时令牌。容器镜像入口为 `/app`，监听端口为 `9001`。镜像可在本目录构建。

```sh
docker build -t thingspanel-nmea2000:1.0.0 .
```

把镜像部署到 ThingsPanel 后，在插件服务接入点表单中填写 Signal K 地址和令牌，再发现并绑定船舶。插件每 10 秒轮询并发布采集到的遥测。此工作仅完成驱动和本地验证，没有连接真实船舶设备、部署镜像或验证平台运行时。

## 离线样本和测试

`testdata/signalk-vessels.json` 是基于 Signal K Full Model 结构编写的固定样本，不来自真实船舶。`driver_test.go` 通过本地 `httptest` HTTP 服务提供该样本，检查实际 REST 路径、Bearer 头、发现 ID、`remote_id` JSON 往返和采集结果。另有无效 URL、未授权响应、无效 JSON、错误根类型和空设备 ID 的负例。

## 依据和许可

- Signal K 1.8.4 规范说明了 Full Model、导航数据模型和 HTTP REST API。REST 示例规定 `GET /signalk/v1/api/vessels` 返回 `vessels` 容器内容。本插件按该接口读取，不依赖私有插件端点。
- Signal K 规范内容为 CC BY-SA，Signal K 源代码为 Apache-2.0。规范链接见 [Signal K Specification](https://signalk.org/specification/) 和 [REST API](https://signalk.org/specification/1.8.4/doc/rest_api.html)。
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`：SDK 源码版本固定在 `go.mod`。该模块归档未包含 LICENSE 文件，本目录未据此推断其许可，发布前需由 SDK 维护方确认。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`：EPL-2.0 / EDL-1.0，实际许可文本随 Go module 源码提供。
- 间接依赖由 `go.mod` / `go.sum` 锁定，包括 `github.com/gorilla/websocket v1.5.3`（BSD 2-clause）、`golang.org/x/net v0.27.0`、`golang.org/x/sync v0.7.0` 及其依赖。Go x 系列模块通常采用 BSD-3-Clause，分发时应保留对应模块上游许可文本。

Signal K 为海事数据模型和传输格式，不保证输入一定来自 NMEA 2000。接入是否确实采自船上的 NMEA 2000 总线，需要在具体网关、Signal K 数据源和船载设备上另行核验。
