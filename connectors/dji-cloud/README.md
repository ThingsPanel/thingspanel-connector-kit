# DJI Cloud API 接入 ThingsPanel

本插件从 DJI Cloud API MQTT Broker 订阅一个已授权机场的 OSD 上报，并把 `data` 对象作为 ThingsPanel 设备遥测发布。每个接入点对应一个机场，设备稳定 ID 为配置的机场 SN。

## 接入前提

- 机场已在 DJI Cloud API 侧完成激活/授权，并已接入对应 Cloud API 服务。
- 你已从 DJI Cloud API 服务端获取 MQTT Broker 地址、用户名和密码，并确认该账号有权限订阅 `thing/product/{gateway_sn}/osd`。
- 网络可从运行插件的主机访问 Broker。插件不负责机场绑定、授权申请、拓扑注册或控制命令。
- 当前版本仅处理机场 SN 对应的 OSD topic。OSD 是设备上报的属性，不代表遥控器、飞行器子设备或 Dock 下所有设备均已接入。

DJI 文档把 `osd` 定义为设备定频属性上报，topic 为 `thing/product/{device_sn}/osd`，JSON 的遥测字段位于 `data`。本驱动按配置的机场 SN 精确订阅该 topic，并原样保留 `data` 字段和值，不假定不同机场型号有相同物模型。[DJI 中文 MQTT Topic 定义](https://developer.dji.com/doc/cloud-api-tutorial/cn/api-reference/pilot-to-cloud/mqtt/topic-definition.html) · [DJI MQTT 基础概念](https://developer.dji.com/doc/cloud-api-tutorial/en/overview/basic-concept/mqtt.html)

## 配置

接入点配置如下，DJI 凭证应按平台的密钥管理要求保存。

```json
{
  "broker_url": "ssl://mqtt.example.com:8883",
  "gateway_sn": "机场设备序列号",
  "username": "DJI 分配的 MQTT 用户名",
  "password": "DJI 分配的 MQTT 密码",
  "client_id": "thingspanel-dji-airport-01",
  "listen_timeout_seconds": 3
}
```

`broker_url` 支持 `tcp://`、`ssl://`、`ws://` 和 `wss://`。`client_id` 可省略，默认前缀为 `thingspanel-dji-{gateway_sn}`，每次连接会追加唯一后缀，避免同时发现和采集时互相挤掉 MQTT 会话。发现等待窗口默认 3 秒，可设为 1 到 30 秒。发现过程会临时订阅并收集窗口内的 OSD，窗口里没有有效 OSD 时返回错误。采集也会打开短连接订阅同一 topic，并以窗口内最后一条有效 OSD 作为本轮遥测。

`source_id` 由 ThingsPanel connector runtime 注入，用于区分多个同型号来源。Discover 的设备 ID 固定使用 `gateway_sn`，Collect 返回键与之相同。

## 本地启动

以仓库根目录为当前目录构建独立插件镜像。

```sh
docker build -t thingspanel-dji-cloud:1.0.0 connectors/dji-cloud
```

在 ThingsPanel 插件服务目录安装镜像，并按 `device-connector.yaml` 和插件目录的安装清单配置 connector runtime 环境变量。运行服务需提供 `CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID`、`TP_PLUGIN_RUNTIME_TOKEN`、`THINGSPANEL_BACKEND_URL` 和 `TP_MQTT_BROKER`。DJI Broker 凭证则通过设备接入点配置传入，不要把它们写进镜像或环境变量文件。

本地编译与验证命令：

```sh
cd connectors/dji-cloud
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

测试内启动本地 MQTT Broker，向真实 DJI topic 发布离线样本，再经 Discover 与 Collect 验证发现和遥测提取。样本见 [`testdata/osd-dock.json`](testdata/osd-dock.json)。此测试证明协议桥接和本地链路，不代表真实 DJI Broker 凭证、ACL、机场在线状态或设备物模型已经验收。

## 依赖与许可

- Go 1.22 module。运行依赖为 Eclipse Paho MQTT Go client `v1.5.0`（EPL-2.0 / EDL-1.0）及 ThingsPanel Device Connector SDK Go `v1.1.0`。SDK module 未附 license 文件，使用者需依其上游仓库许可政策确认分发条件。
- 测试依赖为 mochi-mqtt `v2.7.9`（MIT）。其传递依赖由 `go.mod` / `go.sum` 固定。
- 依赖上游：[Paho MQTT Go](https://github.com/eclipse-paho/paho.mqtt.golang)、[mochi-mqtt](https://github.com/mochi-mqtt/server)、[ThingsPanel SDK](https://github.com/ThingsPanel/device-connector-sdk-go)。

## 能力范围

- 支持：指定单个机场 SN 的 MQTT OSD 订阅、稳定设备发现、`data` 遥测转发、无效 topic/JSON/配置拒绝。
- 未实现：机场授权或注册、设备拓扑扫描、机场下属飞行器与遥控器多设备发现、`state`/事件 topic、DJI 命令、属性控制、消息持久化和离线缓存。
- OSD topic 是否可订阅、实际字段是否出现，取决于 DJI Cloud API 授权、Broker ACL、机场在线情况和对应型号物模型。
