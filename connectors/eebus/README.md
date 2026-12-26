# ThingsPanel EEBUS 独立插件

以原生 EEBUS 接入真实局域网设备：`enbility/eebus-go v0.7.0` 负责 SHIP TLS/WebSocket、mDNS 发现、SPINE 能力协商、MPC 自动订阅和读取；本驱动把符合条件的测量交给已有 ThingsPanel SDK 运行时绑定、上报。没有自定义 HTTP 桥接接口或模拟生产数据。

## 当前范围

- 角色：Monitoring Appliance；用例：`monitoringOfPowerConsumption`（MPC）。只发现已信任、已连接且支持场景 1 的实体，不把配置的 SKI 本身当成已发现设备。
- 实体类型遵循 enbility MPC：电力子表、EVSE、逆变器、热泵、压缩机、电加热器、智能能源设备。设备必须实际声明 MPC，并提供 Measurement/ElectricalConnection 服务端功能。
- 每个实体的稳定 `remote_id` 为 `eebus:<40位小写SKI>:<实体地址数组>`，例如 `eebus:0123456789abcdef0123456789abcdef01234567:[1]`。IP、显示名、SPINE 设备地址变化不影响 ID；换证书或重编号实体会改变 ID。
- `Discover`、`Collect` 接收同一份接入点配置。`source_id` 由运行时添加；设备的 `remote_id` 由发现结果绑定。驱动不要求在采集配置中传 `remote_id`。
- 每进程只运行一个原生 SHIP 接入点，可配多个可信 SKI。变更证书路径、SKI 列表、网卡或端口需要重启。不同接入点应使用独立实例、证书和端口。
- 只采集，不提供电功率限制、开关、充电控制、完整设备状态、EV SoC、MGCP、所有厂商私有字段或 EEBUS 认证声明。

## 遥测

| 字段 | 条件与单位 |
|---|---|
| `power_w` | `acPowerTotal`；W 或 kW 转 W；需 ElectricalConnection 声明正方向为 consume，上游 MPC 能成功读值 |
| `energy_consumed_wh` | `acEnergyConsumed`；Wh 或 kWh 转 Wh |
| `energy_produced_wh` | `acEnergyProduced`；Wh 或 kWh 转 Wh，保留设备/上游的有符号数值，不取绝对值 |
| `frequency_hz` | `acFrequency`；Hz |
| `connected` | 只有至少一个有效测量时附带 `true` |
| `received_at` | 本次返回字段中最早的本机接收时间，UTC；不是重新采样时间 |

`ScaledNumber` 的 number/scale 由上游模型解析，缺少数值、状态非 normal、非瞬时 value、未知/缺失单位、同一 scope 多个歧义测量、错误时间戳和非有限值不报告。场景 1 是发现条件；其余字段按设备实际提供能力出现，缺失时省略。三相分量暂未映射。

每次采集会向上游提交 SPINE Measurement 读取请求（协议栈会合并未收到回复的重复请求），同时可以立即返回有效期内的订阅/响应缓存。每个字段单独计时，其他测量的通知不会延长它的有效期；设备给出时间戳时也检查样本年龄，接收旧样本不会把它变成新样本。未带时间戳时只能判断本机接收新鲜度。设备测量元数据改变会使旧缓存失效。断线即删除其测量；重连需重新完成能力发现。超时且没有有效字段会返回错误，不填零、不合成设备。

## 安装与启动

要求 Go 1.22+，Linux 同网段可访问设备；构建无需 CGO、Avahi 服务或额外桥接进程。生产建议 Linux 主机网络，因为 mDNS 使用 UDP 5353 多播，设备还须能回连本机配置的 SHIP TCP 端口（默认 4715）。SDK 的 HTTP 默认 9001，不能和 SHIP 使用同一端口。

在本目录运行：

```sh
GOMAXPROCS=2 go mod download
GOMAXPROCS=2 go build -p 2 -o eebus-connector .
go run ./cmd/eebus-identity -out ./identity
cp .env.example .env
```

证书工具只在本地生成身份，打印本机 SKI；目标目录已存在时拒绝覆盖。保留证书和私钥，重建身份会导致对端需要重新配对。私钥权限为 0600、目录 0700。正式启动前：

1. 在设备原厂界面开启 EEBUS，取得并核实对端 SKI。
2. 将 [access-point.example.json](access-point.example.json) 的示例 SKI 替换为真实值；多个 SKI 用英文逗号分隔，支持去除冒号/横线并转小写。证书路径须是运行环境中可读的绝对路径。
3. 在 ThingsPanel 为该服务实例设置接入点配置，填写固定且唯一的 `source_id`。不要把示例 SKI 当成真实设备。填写 `.env` 中平台地址、MQTT 地址、运行时 token 和实例编号。
4. 让设备信任证书工具打印的本机 SKI。本插件只预信任配置的 SKI，不开启任意设备自动接受。需要 PIN 的配对模式不在上游支持范围。
5. 启动服务后执行平台“发现设备”，在设备界面完成配对，再刷新发现列表并绑定设备。

裸机启动（`.env` 内容必须由管理员维护）：

```sh
set -a
. ./.env
set +a
./eebus-connector
```

原生端点在首次发现/采集时启动，单次默认等待 5 秒；首次配对常超过此时间，完成配对后重试。后续 SDK 采集沿用同一连接和订阅。`max_age_seconds` 默认 60，可设 1–3600；`wait_seconds` 可设 1–10。`interface` 可填 `eth0` 等主机网卡名，空值使用全部网卡。

可选 Linux Docker 启动材料：

```sh
# 容器以 UID 10001 运行；在宿主机为该 UID 授予 identity 目录及文件读取权。
# 例如，专用部署目录中可执行 sudo chown -R 10001:10001 identity
# 接入点路径使用 /identity/cert.pem、/identity/key.pem。
docker compose up --build -d
```

[compose.yaml](compose.yaml) 使用 Linux host 网络；Docker Desktop 默认桥接网络不等价于局域网 mDNS。`.env`、证书不进入镜像构建上下文。平台安装清单与 catalog 样例保留在本目录，镜像名和摘要是占位值，需按真实构建结果填写。未执行部署或连接任何现场设备。

## 离线复现与检查

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOMAXPROCS=2 go build -p 2 -o /dev/null .
# 仅运行原生驱动的离线协议样本回放：
GOMAXPROCS=2 go test -p 2 -run TestNativeSPINEDiscoverCollect -v .
```

首次下载依赖需要网络；依赖缓存齐全后，上述测试离线运行，不发 mDNS、不创建外部设备连接。样本和预期值见 [testdata/README.md](testdata/README.md)。测试将样本送进真正 `spine-go DeviceRemote.HandleSpineMesssage`，经过能力解析、特性缓存、异步事件处理，再调用公开 `Discover/Collect`；仅 SHIP 传输出口替换为内存收集器。TLS 握手、真实 mDNS、多厂商互通未由离线测试覆盖。

## 已知现场限制与排查

- 未发现：核对对端 SKI、双向配对、UDP 5353、多播网卡、SHIP TCP 端口和设备 MPC 场景声明。不是任意 EEBUS 设备均有 MPC。
- 已发现但无遥测：查看设备是否回复 Measurement 描述/数值，以及单位、valueState 和 ElectricalConnection 元数据；错误或缺失字段不会变成零。
- 上游 `Start()` 没有启动错误返回值；驱动启动前检查端口和网卡，但无法把所有异步监听/mDNS 错误同步返回。运行日志与实际发现结果需共同检查，HTTP 健康端点仅说明 SDK 进程可用。
- 本地身份稳定保存；远端 SHIP ID 由上游当次握手交换，本插件不额外持久化它。断电重启和需固定 SHIP ID 的现场设备待验。
- 固定使用已发布版本，不代表已通过最新固件兼容或 EEBUS 官方认证。硬件配对、断线重连、长时间运行、平台端到端上报仍需现场验收。

## 依赖与官方参考

| 直接依赖 | 固定版本 | 许可 |
|---|---|---|
| [enbility/eebus-go](https://github.com/enbility/eebus-go/tree/v0.7.0) | v0.7.0 | MIT |
| [enbility/ship-go](https://github.com/enbility/ship-go/tree/v0.6.0) | v0.6.0 | MIT |
| [enbility/spine-go](https://github.com/enbility/spine-go/tree/v0.7.0) | v0.7.0 | MIT |
| [ThingsPanel Go SDK](https://github.com/thingspanel/device-connector-sdk-go/tree/v1.1.0) | v1.1.0 | 分发模块未附许可文本，待维护方确认 |
| [Eclipse Paho MQTT Go](https://github.com/eclipse-paho/paho.mqtt.golang/tree/v1.5.0) | v1.5.0 | EPL-2.0 / EDL-1.0 |

完整锁定版本见 `go.mod/go.sum`；生产依赖许可材料见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。协议栈使用 SHIP 1.0.1 与 SPINE 1.3.0，配对限制以 [固定版本 README](https://github.com/enbility/eebus-go/blob/v0.7.0/README.md) 为准。实现依据：[官方 MPC 源码](https://github.com/enbility/eebus-go/tree/v0.7.0/usecases/ma/mpc)、[官方服务 API](https://github.com/enbility/eebus-go/blob/v0.7.0/api/api.go)、[EEBUS 官方白皮书](https://www.eebus.org/wp-content/uploads/2024/01/EEBUS-Whitepaper-Exploring-EEBUS-Solutions.pdf)（MPC/MGCP 的角色与用途）。

## 本地 ThingsPanel 联调材料

`live/case.json`、`live/env.json`、`live/rootfs/` 与 `cmd/labsim/` 已提供隔离网络模拟器和表单配置。模拟器执行真实 TLS/SHIP/SPINE；fleetlab 仅将多播发现替换为容器 DNS，不改变解析、发现、采集、SDK 绑定或上报。复现命令为 `./live/verify.sh`；启动参数、边界和总控分工见 [live/NOTES.md](live/NOTES.md)。本地校验不等同于平台验收，平台结果由总控写回 `live/平台验收.json`。

## 只读容器与显式远端连接

正式默认构建支持在租户接入点配置中成对提供 `certificate_pem`、`private_key_pem`，直接在内存加载，优先于证书文件路径。只读容器可以省略 `certificate_file`、`key_file`。缺少一项或证书私钥不匹配会拒绝连接。私钥表单字段按凭据处理，日志不输出 PEM。

配置可选 `peer_address` 为实际 EEBUS 对端或网关的 `host:port`，同时提供一个可信对端 SKI，可通过原生 TLS/SHIP/SPINE 定向连接。留空则使用原生 mDNS。此模式可由默认构建运行，不依赖实验环境变量。身份与对端配置变化需要重启该实例。

本地 `live/case.json` 含实验凭据，仅本机使用，已从正式 Docker 构建输入排除。默认构建与独立模拟器的复现命令为 `./live/verify.sh`，详情与测试结果见 [发包复核](live/发包复核.md)。
