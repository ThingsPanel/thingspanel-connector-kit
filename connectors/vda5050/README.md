# ThingsPanel VDA 5050 独立接入插件

本地真实 ThingsPanel 验收交接见 [live/NOTES.md](live/NOTES.md)：标准库 MQTT 模拟器、可直接提交的接入点配置和重复发现/重连验证。平台安装、绑定与上报结果由总控写回。

通过真实 MQTT 3.1.1 连接机器人 Broker，订阅 `{interface}/v2/+/+/state` 与 `{interface}/v3/+/+/state`，读取机器人状态、电池、位置、错误，再交给现有 SDK runtime 绑定和上报。无需上游 JSON HTTP 桥接服务，不发送控制指令。

## 安装与启动

本目录是独立 Go module。要求 Go ≥ 1.22；实际验证 Go 1.26.2。构建产物不需要 CGO。

```sh
cd connectors/vda5050
go mod download
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/vda5050-connector .
```

由平台安装时沿用 `device-connector.yaml`、`plugin-catalog-entry.example.json` 和 `Dockerfile`。镜像地址、摘要仍是示例，必须替换成实际构建结果；本次没有构建/发布镜像或部署。也可手工运行插件，环境变量由安装系统提供：

```sh
export CONNECTOR_SERVICE_IDENTIFIER=vda5050
export CONNECTOR_INSTANCE_ID=vda5050-1
export CONNECTOR_LISTEN_ADDR=127.0.0.1:9001
export THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999
export TP_MQTT_BROKER=tcp://127.0.0.1:1883
# TP_PLUGIN_RUNTIME_TOKEN_FILE 指向安装系统生成的只读 token 文件。
export TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/plugin-runtime-token
./bin/vda5050-connector
```

`TP_MQTT_BROKER` 是 **ThingsPanel 上报 Broker**；表单中的 `broker` 是 **机器人 Broker**，两者可不同。`source_id` 由现有 runtime 加入表单，请按接入点填写固定唯一值。不要给 Discover/Collect 传 `remote_id`；它们使用同一份接入点配置，返回整组机器人。完整表单样例见 `access-point.example.json`。

## 接入点参数

| 参数 | 默认值/含义 |
| --- | --- |
| `broker` | 必填，`tcp://host:1883`、`ssl://host:8883`、`tls://host:8883`、`ws://host/mqtt` 或 `wss://host/mqtt` |
| `interface_name` | `vda5050`，单级 MQTT 前缀；厂商前缀如 `uagv` 需明确填写 |
| `major_version` | `both`，也可只选 `v2` 或 `v3` |
| `manufacturer` / `serial_number` | 空为全部；填写后精确过滤，禁止通配符 |
| `username` / `password` | 上游 Broker 认证；不要写入 URL |
| `tls_ca_file` | 自定义 CA PEM 路径；空则使用系统 CA，始终校验证书和主机名 |
| `tls_cert_file` / `tls_key_file` | 可选客户端证书与私钥，需一起填写，并挂载到容器内对应路径 |
| `sample_window_ms` | 每次观察窗口，默认 1000，范围 10–10000 毫秒 |
| `max_age_seconds` | 按机器人原始 timestamp 计算新鲜度，默认 90 秒，范围 1–86400 |

订阅 QoS 0，默认不要求保留消息。连接常驻、断线重订阅；最后一次调用后 5 分钟关闭空闲连接。进程上限 32 组不同连接配置、每组 1024 台机器人、单条应用层状态最多 1 MiB。`source_id` 不改变机器人自身 ID，平台 runtime 再按来源隔离绑定。

首次发现只能看到已经发布过状态的机器人；窗口内没有新鲜有效状态会明确报错，订阅继续保留，等待下一次发现/采集即可。不会用模拟数据补齐。配置变化产生新订阅，旧订阅空闲后释放。程序重启会清空内存缓存。

## 版本处理与遥测

使用随二进制嵌入的官方 **2.0.0 / 2.1.0 / 3.0.0** state Schema 完整校验消息（包括必填字段、类型、枚举与时间格式），接收对应 `2.0.x / 2.1.x / 3.0.x` 版本字符串并使用同 minor 基准 Schema；未另行验证未来补丁的全部语义。未知 minor/major 明确拒绝。

| 协议字段 | 2.0 / 2.1 | 3.0 | 统一遥测 |
| --- | --- | --- | --- |
| 电池对象 | `batteryState` | `powerSupply` | `battery_charge`, `charging`, `battery_voltage`, `battery_health` |
| 荷电量 | `batteryCharge` | `stateOfCharge` | `battery_charge`，% |
| 续航 | `reach` | `range` | `battery_range`，m；2.0 整数、2.1/3.0 可小数 |
| 位置 | `agvPosition` | `mobileRobotPosition` | `position_x/y`，m；`position_theta`，rad；`map_id` |
| 定位有效性 | `positionInitialized` | `localized` | `position_localized` |
| 急停 | `safetyState.eStop` | `safetyState.activeEmergencyStop` | `safety_estop`，保留原枚举；`field_violation` |
| 错误等级 | WARNING / FATAL | WARNING / URGENT / CRITICAL / FATAL | `error_level` 为最高等级，保留原等级含义 |

3.0 电流额外输出 `battery_current`（A）。通用输出还有 `driving`、`operating_mode`、`order_id`、`last_node_id`、`state_timestamp`、`state_age_seconds`、`error_count`、`has_error`、`errors_json`（保留错误类型、描述、参考信息和扩展字段）及可选速度等。可选值缺失时省略，不捏造 0；`position_available=false` 表示本次未提供位置。上层显示必须结合此标记和 `position_localized`，不要延用旧坐标做控制。空错误数组输出 `errors_json="[]"`、`error_count=0`、`error_level="NONE"`。

ID 形式为 `vda5050:{interface}/{manufacturer}/{serialNumber}`（各段 URL 转义），不包含版本。因此同一机器人由 v2 升级 v3 后仍对应同一 remote ID。topic 与 payload 的厂家、序列号和主版本必须一致。按源 timestamp 保留较新消息；重复/乱序旧消息不刷新寿命，允许重启后 headerId 从头计数。机器人时间超过本机 5 秒或消息超龄则拒绝；请同步双方时钟。

## 可复现本地样本与验证

离线解析样本：`testdata/state-2.0.0.json`、`state-2.1.0.json`、`state-3.0.0.json` 为本项目编写的完整 state 消息，无需外网或实物。文件内时间固定，测试和回放器会替换为当前时间。

安装测试工具：macOS `brew install mosquitto`；Debian/Ubuntu `sudo apt-get install mosquitto mosquitto-clients`。本机验证使用 Mosquitto **2.0.18**。也可启动容器样本 Broker（仅发布回环端口）：

```sh
docker compose -f compose.local.yaml up -d
# 另一终端，持续发布三台机器人的非保留消息，Ctrl-C 结束。
python3 scripts/replay.py --port 18884
# 只发布一轮保留消息，方便首次发现；该选项仅用于实验。
python3 scripts/replay.py --port 18884 --count 1 --retain
docker compose -f compose.local.yaml down
```

回放器只向 `127.0.0.1` 发布；无需 Python 第三方库，依赖 `mosquitto_pub` 命令。Broker 本身不需要网络，首次拉取容器镜像/Go 依赖需要网络或预置缓存。插件接入点使用 `access-point.example.json`，预期可发现 R20、R21、R30 三台机器人。

```sh
# 样本校验不启动 Broker，不需要网络。
GOMAXPROCS=2 go test -p 2 -run 'TestOfficial|TestInvalid|TestOptional|TestConfig|TestReceive' ./...
# 实际 MQTT 正反例：自动启动独立回环 Mosquitto、随机端口，并清理进程。
VDA5050_REQUIRE_MQTT_TESTS=1 GOMAXPROCS=2 go test -count=1 -p 2 ./...
GOMAXPROCS=2 go test -race -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

不安装 Mosquitto 时默认跳过 MQTT 集成用例；上面的 `VDA5050_REQUIRE_MQTT_TESTS=1` 会让缺失依赖成为失败，避免将跳过误当验证通过。测试直接走 Discover 和 Collect，覆盖三版本、非保留实时消息、稳定 ID、升级、多机器人、过滤隔离、错误枚举差异、非法 JSON/类型/字段、过期缓存、认证拒绝、取消与并发。绑定生命周期另由既有 runtime 测试覆盖。

## 官方来源、依赖和边界

参考 [VDA 官方项目](https://github.com/VDA5050/VDA5050)、[3.0 官方说明](https://github.com/VDA5050/VDA5050/blob/3.0.0/VDA5050_EN.md) 与 [VDA 发布页](https://www.vda.de/en/topics/automotive-industry/vda-5050.)。Schema 来源分别为 [2.0.0](https://github.com/VDA5050/VDA5050/blob/2.0.0/json_schemas/state.schema)、[2.1.0](https://github.com/VDA5050/VDA5050/blob/2.1.0/json_schemas/state.schema)、[3.0.0](https://github.com/VDA5050/VDA5050/blob/3.0.0/json_schemas/state.schema)，快照位于 `schemas/`，原文未改动，许可 MIT，保留 `schemas/LICENSE.txt`。校验和见 `schemas/SHA256SUMS`。

依赖版本与许可见 [DEPENDENCIES.md](DEPENDENCIES.md)，新增通用 JSON Schema 校验器，复用既有 Eclipse Paho MQTT；未引入另一套 MQTT 协议实现。

这是**只读 state 遥测接入**，不实现 order、instantActions、调度、路径规划、factsheet、connection/LWT 状态或 visualization 专用位置流；不把 Broker 连接状态当机器人健康。`driving` 和错误是机器人上报信息，不能用于安全控制。Schema 验证遵循官方快照，厂商不合规字段/缺失字段会拒绝，不提供宽松旁路。

已验证本地 TCP MQTT 3.1.1；实物/生产 Broker、TLS/mTLS/WebSocket、厂商定制 topic、多租户平台端到端上报和长期断线/规模压力仍待现场验证。SDK v1.1.0 的下载模块未附许可证文件，分发许可需维护者确认；镜像构建和部署仍待执行。
