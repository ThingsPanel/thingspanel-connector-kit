# ThingsPanel OCPP 监测插件

充电桩通过真实 OCPP WebSocket 接入本目录自带 bridge；ThingsPanel 服务接入点填写 bridge 地址和只读令牌，即可发现桩、绑定设备并采集监测数据。一个二进制支持 SDK 插件、OCPP bridge、离线回放三种运行方式。

## 已实现范围

| 协议 | WebSocket 子协议 | BootNotification / Heartbeat | StatusNotification | MeterValues |
|---|---|---|---|---|
| OCPP 1.6J | `ocpp1.6` | 按 1.6 Schema 校验并回执 | connectorId、status、errorCode | 字符串数值、connectorId、可选 transactionId |
| OCPP 2.0.1 | `ocpp2.0.1` | 按独立 2.0.1 Schema 校验并回执 | evseId + connectorId、connectorStatus | 数字数值、evseId、unitOfMeasure.multiplier |
| OCPP 2.1 | `ocpp2.1` | 按独立 2.1 Schema 校验并回执 | evseId + connectorId、connectorStatus | 数字数值、evseId、unitOfMeasure.multiplier |

这是四类消息的监测子集。三版本均处理标准 `[2,id,action,payload]` CALL，返回 `[3,id,result]` 或 `[4,id,error,description,details]`。没有宣称完整 OCPP 或 OCA 认证。2.1 新增 SEND(6)、CALLRESULTERROR(5)、NotifyEventStream、双向充电、DER、支付等不在范围内；本版只接受 CALL，其他帧关闭连接。未实现的 action 返回 NotImplemented。

2.0.1 使用固定的 FINAL Schema，2.1 使用 Edition 1 Schema；并未验证后续全部勘误或 Edition 2。Schema 在编译时嵌入，不联网加载。

本程序作为监测型 CSMS 接收充电桩主动上报，不能直接读取另一个 CSMS。它占用桩的 CSMS 连接；与既有 CSMS 共存需要另行实现该系统的官方数据 API 或转发。不会主动轮询桩、发 TriggerMessage、授权充电或处理交易。尤其 2.x TransactionEvent 内携带的表值不被采集；需要桩主动发送 MeterValues。

## 构建和离线运行

需要 Go 1.22 或以上。首次获取依赖需要网络，依赖缓存齐备后样本回放只访问本机。

```sh
go mod download
go build -o ocpp .

# 示例凭据只用于本机回放；真实接入应换成独立的高强度令牌、每桩密码。
export OCPP_SNAPSHOT_TOKEN=offline-snapshot-token
./ocpp bridge -listen 127.0.0.1:9220 -stations testdata/stations.example.json
```

另一个终端执行：

```sh
export OCPP_STATION_PASSWORD=offline-station-password
./ocpp replay -url ws://127.0.0.1:9220/ocpp/CP16 \
  -protocol ocpp1.6 -file testdata/ocpp16.jsonl
./ocpp replay -url ws://127.0.0.1:9220/ocpp/CP201 \
  -protocol ocpp2.0.1 -file testdata/ocpp201.jsonl
./ocpp replay -url ws://127.0.0.1:9220/ocpp/CP21 \
  -protocol ocpp2.1 -file testdata/ocpp21.jsonl

curl -fsS -H 'Authorization: Bearer offline-snapshot-token' \
  http://127.0.0.1:9220/api/v1/ocpp/snapshot
```

每次回放输出四条匹配的 CALLRESULT。三桩均产生 1250 Wh 电量、7200 W 功率以及 L1/L2 独立电压。回放程序退出后 `connected` 变为 false，桩仍可发现，最后读数保留。需要观察在线状态可给 replay 加 `-hold 30s`。样本是本项目编写的协议测试数据，并非真实桩抓包。

## 真实充电桩接入

准备 `stations.private.json`，键名必须等于桩连接 URL 的身份和 HTTP Basic 用户名：

```json
{
  "YOUR-STATION-001": {
    "password": "replace-with-a-unique-station-secret",
    "protocols": ["ocpp1.6", "ocpp2.0.1", "ocpp2.1"]
  }
}
```

启动命令：

```sh
export OCPP_SNAPSHOT_TOKEN='replace-with-a-separate-read-only-secret'
./ocpp bridge -listen 0.0.0.0:9220 -stations stations.private.json \
  -heartbeat 60 -tls-cert /config/server.crt -tls-key /config/server.key
```

桩配置：URL `wss://bridge.example.com:9220/ocpp/YOUR-STATION-001`，Basic 用户名 `YOUR-STATION-001`，密码来自上述文件，子协议按实际版本选择。也可在受控内网使用 TLS 终止代理；代理需要保留 WebSocket 升级头、Authorization 和原始路径。bridge 支持 TLS 1.2 以上和 Basic 认证，未实现 mTLS、证书签发及完整 OCPP Security Profile 状态机。

本版身份限定为 1–48 位 ASCII 字母、数字及 `_.@|+-`，`|` 在 URL 中写 `%7C`。这是标准身份字符范围的子集。连接认证在 Upgrade 前检查；未知桩 404，密码错误 401，同身份并发连接 409。未协商到允许的子协议时，按 Part 4 完成无子协议的升级后立即关闭。密码/快照令牌至少 16 字符，密码允许任意非空字符组合，凭据通过环境变量和文件读取，不在日志输出。凭据变更需重启 bridge。

## ThingsPanel 配置和安装

1. 先运行上述 bridge，并让桩完成 Accepted BootNotification。
2. 使用 `device-connector.yaml` 和 `plugin-catalog-entry.example.json` 安装 SDK 插件实例；默认启动方式仍是 `./ocpp`，需要平台注入托管运行身份。开发环境启动示例见下方。目录中的镜像地址和 image_id 是占位符，发布时必须填入真实构建结果。
3. 新建服务接入点，填写下列内容。`source_id` 由本目录已有 runtime 加入表单，绑定后保持固定。

```json
{
  "source_id": "parking-a",
  "bridge_url": "http://127.0.0.1:9220",
  "api_token": "offline-snapshot-token"
}
```

`bridge_url` 只接受 http(s) origin，不带路径、查询或用户信息；使用本程序提供的固定只读快照 API。容器部署时填 bridge 的容器地址，例如 `http://ocpp-bridge:9220`，不要填插件容器自己的 localhost。不同租户应使用独立 bridge 及独立令牌；当前一个快照令牌可读取该 bridge 的全部桩，不提供桥内多租户隔离。

4. 设备列表中的每一项代表一台桩；稳定 ID 就是 OCPP URL 中的桩身份，重连或协议切换不改变 ID。Discover 和 Collect 都使用同一份接入点配置，不要求 remote_id。绑定后 runtime/SDK 按 remote_id 关联设备，负责对账、设备 MQTT 凭据及遥测上报。

```sh
# 这些值由真实平台安装流程提供，示例不会向外部平台部署。
export CONNECTOR_SERVICE_IDENTIFIER=ocpp
export CONNECTOR_INSTANCE_ID=ocpp-1
export THINGSPANEL_BACKEND_URL=http://backend:9999
export TP_PLUGIN_RUNTIME_TOKEN='<managed-runtime-token>'
export TP_MQTT_BROKER=tcp://mqtt:1883
./ocpp
```

插件运行占 9001 端口，bridge 默认 9220。可运行两个本机进程或同一镜像的两个容器。镜像内 bridge 启动参数为 `bridge -listen 0.0.0.0:9220 -stations /config/stations.json`，需要额外挂载凭据文件并注入 OCPP_SNAPSHOT_TOKEN；SDK 插件容器保留默认参数。当前安装清单仅描述 SDK 容器，不会自动创建 bridge。已有 Dockerfile 可用 `docker build -t thingspanel-ocpp:local .` 构建，容器和安装器实际启动仍待环境验收。

## 遥测字段和时间语义

每台桩包括：`ocpp_version`、`connected`、`last_seen`、`age_seconds`、`vendor`、`model`、`serial_number`、`firmware_version`。`last_seen` 是 bridge 接受该桩有效 CALL 的服务端时间，电表和状态字段保留桩提供的原始时间。`age_seconds` 只表示会话最近消息年龄，不能代替各测点时间。

状态示例：1.6 为 `connector/1/status`、`connector/1/error_code`；2.x 为 `evse/1/connector/2/status`。每项有 `status_timestamp`。

电表示例：

```text
connector/1/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/value = 1250
connector/1/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/unit = Wh
connector/1/meter/Energy.Active.Import.Register/all/Outlet/Sample.Periodic/Wh/timestamp = 2026-12-26T01:01:00Z
```

2.x 前缀变为 `evse/1/meter/`。后续各段依次为 measurand、phase、location、context、unit；保留这些维度以免相位或采样上下文互相覆盖，单段特殊字符做 URL 转义。缺省为 Energy.Active.Import.Register / all / Outlet / Sample.Periodic / Wh。kWh→Wh、kW→W、kvarh→varh、kvar→var、kVA→VA、kVAh→VAh；2.x 先乘 10 的 multiplier 次方，再进行单位换算。其他单位保留，不猜测。遥测使用 float64，不能用于法定计费。模型属性标识应填写这些完整字段名；平台对这些属性的保存和展示仍待实测。

同一个维度只保留时间最新的一条，批次内乱序和跨 CALL 延迟均不会回滚值。无效数值、溢出、非法 ID、非法日期、版本错误字段、缺失必需字段会被拒绝，整条 CALL 不写入缓存。1.6 的 SignedData 不作明文数字解析，返回 PropertyConstraintViolation；2.x 带 signedMeterValue 的数字仍可监测，但不验证签名，不能作计费证明。

断线保留最后数据并标 `connected=false`，本目录 runtime 对这种数据上报设备离线状态 0；WebSocket 未察觉的静默断连最长约为 max(3×heartbeat,60) 秒。重新 Boot 时清空上一会话测点，避免旧版本和旧读数混用。进程重启清空内存缓存，桩重新 Boot 后恢复发现；无历史数据库、重放队列或磁盘持久化。

## 验证和限制

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go test -race -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

自动测试走真实本地 WebSocket 服务，再调用 Discover/Collect，覆盖三版本全部四类报文、版本专属 Schema、缩放、多相、默认值、乱序、稳定 ID、断线、重复 CALL、身份认证、无协商协议、错误帧、未启动 Boot、未知 action、数值/日期/字段错误、桥接快照异常与取消。

单帧最多 1 MiB；最多 1024 个配置桩、每桩 4096 个遥测字段；快照客户端最多接收 8 MiB；单连接最近 128 个请求 ID 缓存用于重复请求回执，跨连接不持久化去重。只读接口 10 秒超时、拒绝重定向，快照生成时间与插件时钟差不得超过 30 秒；两进程应同步系统时间。

实际桩互通、TLS/代理、安装器、ThingsPanel 模型、MQTT 遥测读回、多租户部署和长期压力均未验收。已验证内容、依赖及许可见 [RESULT.md](RESULT.md)、[DEPENDENCIES.md](DEPENDENCIES.md)、[协议资料](references/README.md)。

## 本地真实平台验收队列

本目录现已提供 `cmd/labsim/` Go 模拟器和 `live/case.json`，用于总控统一跑本机 ThingsPanel 安装、发现、绑定和数据读回。模拟器包含同一生产 OCPP bridge，三版本充电桩通过真实 WebSocket 连入并持续发送表值；插件主动访问 `http://sim-ocpp:9220`。启动及限制见 [live/NOTES.md](live/NOTES.md)。排队就绪和本地协议测试不等于平台验收，平台结果以总控写入文件为准。
