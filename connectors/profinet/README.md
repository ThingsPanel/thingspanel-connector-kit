# PROFINET IO：通过 Siemens S7 主站映射接入

本插件通过 S7 ISO-on-TCP，只读现成 Siemens PROFINET IO 主站的 I/Q 过程映像以及 M、非优化 DB 中的映射数据。适合现场已经完成 PROFINET 组态、希望把 IO 和工程映射的诊断值接入 ThingsPanel 的场景。

这不是通用 PROFINET IO 控制器：没有 DCP 扫描、设备组态、GSDML 解析、RT/IRT 周期控制、写输出、PROFINET 原生告警或 Record Read。不能直接连接任意 PROFINET IO Device；ET200 等从站必须先由已有主站接管。S7-1200/1500 是目标适配场景，具体 CPU、固件和地址可读性仍需现场验证。

## 链路和设备编号

```text
PROFINET IO Device → 已有 Siemens IO Controller → I/Q 或映射 DB
                                            ↓ S7 TCP/102，只读
                                    本插件 → SDK/runtime → ThingsPanel
```

接入点填写一台 S7 主站及其映射设备列表。`Discover` 读取列表中全部点位，全部成功后返回配置中的 `devices[].id`；`Collect` 用同一份接入点配置读取并返回以相同 ID 为键的遥测。驱动不需要 `remote_id`。runtime 加入 `source_id` 表单项，并处理平台设备号、绑定和上报。

`id` 是配置中的固定身份，不是自动查询出的硬件序列号，不能随意改名；`source_id` 标识独立接入点，也应保持固定。修改显示名称或点位地址不改变设备 ID。两个接入点应填写不同的 `source_id`。

**读取过程映像成功只说明主站地址可读，不能证明下游 PROFINET 设备在线。** 主站可能保留断线前数据或替代值。需要在线状态时，先由 PLC 工程将有效性、站故障等诊断映射到明确的 DB/M 点位，配置后作为普通遥测读取。本样本的 `station_ok` 是合成映射字段，不是自动获得的 PROFINET 诊断结论。

## 安装和本地离线复现

要求 Go 1.22+；验证环境为 Go 1.26.2 / macOS arm64。独立 `go.mod`、`go.sum` 已锁定协议依赖，无 C 库、无 cgo、无需原始以太网权限。

从本目录执行：

```sh
go mod download
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

终端一启动本地合成 S7 协议服务，仅监听 loopback：

```sh
GOMAXPROCS=2 go run ./cmd/s7-fixture -listen 127.0.0.1:1102 -sample testdata/process-image.json
```

终端二通过真实 TCP 协议执行驱动的发现和采集：

```sh
GOMAXPROCS=2 go run . -probe-config testdata/access-point.json
```

输出包含 `drive-01`、`et200sp-01` 两个设备；遥测应与 `testdata/expected-telemetry.json` 一致：温度 `23.5`、转速 `1200`、诊断码 `4660`，布尔值均为 `true`。`-probe-config` 不注册平台设备、不连接 MQTT。离线服务只用于复现；不是实际设备测试，也没有实现 PROFINET 控制器。

首次 `go mod download` 需要网络；依赖已缓存后可断网运行以上样本与测试。原始合成字节位于 `testdata/process-image.json`：I2 的 `00eb` 是有符号整数 235，乘 0.1；DB100.DBD4 的 `44960000` 是 IEEE754 大端 REAL 1200。

## 现场工程准备和配置

先由现场工程师确认主站已经控制目标 PROFINET 站点，再从 TIA Portal 的 IO 地址表确定每个点位的区域、字节、位及数据类型。无需本插件修改 PLC 程序；如果只在优化 DB 暴露数据，则需工程师准备可绝对寻址的标准 DB。远程读取权限和连接类型必须符合现场 CPU 设置。插件不修改安全设置，不自动启用 GET/PUT；这类 S7 连接本身没有 TLS/口令认证，应放在已有隔离工业网或授权隧道中使用。

复制 `testdata/access-point.json`，把 `host` 改成已授权主站地址、`port` 改为 102，逐项替换为真实工程映射。样本中的设备与点位不能作为真实工程配置直接套用。对已获现场授权的目标，可先使用 `-probe-config` 验证读取，之后将相同配置填入 ThingsPanel 服务接入点。

| 配置 | 含义 |
| --- | --- |
| `host` | 主站 IP 或 DNS，不带协议或端口；IPv6 使用裸地址 |
| `port` | 默认 102；本地合成服务用 1102 |
| `rack` / `slot` | 默认 0 / 1，必须以 CPU 工程为准；范围 0..7 / 0..31 |
| `connection_type` | 1=PG、2=OP、3=Basic，默认 2，按主站允许的连接类型选择 |
| `timeout_ms` | 单次请求超时，默认 1000，范围 50..5000 |
| `devices[].id` / `name` | 固定编号 / 显示名称；名称缺省用编号 |
| `points[].key` | ThingsPanel 遥测字段，同一设备内唯一；以字母开头，仅字母、数字、下划线，最长 64 字符 |
| `area` | `I`=输入映像、`Q`=输出映像（只读）、`M`=中间存储、`DB`=数据块 |
| `db` | 仅 DB 区填写 1..65535 |
| `byte` / `bit` | 绝对字节偏移；bool 必填 bit 0..7，bit 0 为最低位 |
| `type` | `bool`、`uint8`、`int8`、`uint16`、`int16`、`uint32`、`int32`、`float32` |
| `multiplier` / `addend` | 数值换算：原值 × multiplier + addend，默认 1 / 0；bool 不支持换算 |

多字节值按 S7 大端解码，整数为补码。输入地址例如 IW2 填 `area=I, byte=2, type=int16`；DB100.DBX0.0 填 `area=DB, db=100, byte=0, bit=0, type=bool`。工程实际无符号值应选 uint，不能根据变量名称猜类型。

每接入点最多 64 个映射设备、每设备最多 64 点、合计最多 256 点。一次采集使用一条短连接，重复的区域/DB/偏移/长度读取在本轮合并；不同轮不复用历史值。点位按顺序读，不提供跨点位或跨 PLC 扫描周期的原子快照。实时循环仍由已有 IO Controller 执行。

任一点读取失败，整轮返回错误及空结果，不补零、不输出部分遥测。NaN、Inf、缩放溢出会被拒绝。断线下一轮重新连接。取消在点位间检查；正在等待的读请求最多等本次 `timeout_ms`，已拨号连接的握手最多执行两次有界请求。父 context 的截止时间会压缩各请求预算。

## 运行插件

构建和启动（环境变量值由实际平台提供）：

```sh
CGO_ENABLED=0 go build -trimpath -o profinet-connector .
CONNECTOR_SERVICE_IDENTIFIER=profinet \
CONNECTOR_INSTANCE_ID=profinet-1 \
CONNECTOR_LISTEN_ADDR=:9001 \
THINGSPANEL_BACKEND_URL=http://backend:9999 \
TP_MQTT_BROKER=tcp://mosquitto:1883 \
./profinet-connector
```

运行身份沿用 SDK 的 `TP_PLUGIN_RUNTIME_TOKEN` 或 `TP_PLUGIN_RUNTIME_TOKEN_FILE`，由平台托管注入；无需写进点位配置。可用本目录 Dockerfile 构建：`docker build -t profinet-connector:local .`。镜像包含依赖许可材料，使用普通非 root 用户。目录中的 catalog 是安装示例，`image_id` 全零占位值必须替换成实际构建产物，不能作为已发布镜像使用。

默认 runtime 每 10 秒采集已绑定设备，单组调用总预算 15 秒。SDK 负责平台注册与绑定；本次新增的探测命令仅用于人工核对读取结果。既有 runtime 的状态上报表示采集成功，不等同于底层 PROFINET IO 站点在线，站点状态请以映射诊断字段为准。

## 验证范围

`driver_test.go` 启动本地 TCP S7 上游，实际走 COTP、PDU 协商、Read Var，再调用 Discover/Collect；覆盖全部区域和类型、多个设备、缩放、缓存只限本轮、固定 ID、SDK 列表、命令行探测，以及拒绝访问、无映射地址、截断数据、错误 PDU、错引用、超时、取消、NaN/Inf 与配置错误。测试上游拒绝任何写入或控制指令。

未连接外部设备，未部署，未验证真实主站/PROFINET 从站、物理断线诊断、现场固件权限、平台 MQTT 交付或长期负载。依赖版本、许可和官方参考见 [THIRD_PARTY.md](THIRD_PARTY.md)，本次验收记录见 [RESULT.md](RESULT.md)。
