# ThingsPanel HART 独立插件

通过 HART modem 串口或原始 TCP 串口透传读取 HART 5–7 设备的主变量。真正发送二进制短帧命令 0 读取身份，再用五字节长地址命令 1 读取主变量；没有 JSON 上游接口，也没有运行时假数据分支。

## 已实现范围

- 串口：复用 `go.bug.st/serial v1.6.4`，固定 **1200 / 8 数据位 / 奇校验 / 1 停止位**。需要 HART FSK modem；普通 USB 转串口不能直接连接 4–20 mA 回路。
- TCP：`host:port` 上直接传输含前导字节、地址、命令、状态和 XOR 校验和的 HART 帧。适用于网关已经提供原始 HART 串口透传的情况；网关需自行处理 modem 方向控制和串口参数。
- 单个主站、关闭 burst 的回路，配置轮询地址 **0–15**（HART 6/7 的地址 16–63 暂未实现）。每次命令前等待 310 ms；不实现双主站仲裁、载波侦听或 burst 调度。
- `Discover` 读取命令 0，返回 `hart-` 加五字节归一化长地址，例如 `hart-1234001122`。主站/burst 标志不进入 ID。地址顺序和轮询地址变化不改变硬件身份。
- `Collect` 接收**相同接入点配置**，重新识别设备后读取命令 1，以相同 ID 为键返回遥测。不需要 `remote_id`；`source_id` 由 runtime 加入表单并用于 ThingsPanel 设备编号。
- 遥测：`primary_variable`（IEEE754 大端 float32 转 JSON 数值）、`unit_code`（HART 原始单位码，未猜测单位或换算）、`device_status`（原始状态位）、`hart_revision`、`poll_address`。
- 校验前导、帧格式、长度、地址、命令、校验和、响应码；支持 TCP 分片和本地请求回显。非零响应码、设备故障位 0x80、NaN/Inf、截断帧直接失败，不返回零值或伪造值。其余设备状态随遥测保留，使用者可据状态位判断质量。
- 配置地址无设备响应（包括只有完整请求回显）时可以跳过；全部无响应时报错。收到半帧或已识别设备的命令 1 无响应则整次失败，避免把错误当空设备。重复身份也失败。同一进程内同一端点互斥读取；其他进程/端点别名需由安装方避免并发。

不包含 HART-IP 会话、WirelessHART 路由、私有网关封装、DD/EDD、写配置/校准、命令 2/3/9、扩展 delimiter 字节和设备厂商专用命令。响应前导支持 2–20 字节，请求 5–20；设备要求超过 20 个请求前导时明确报错。

## 编译与安装

从本目录执行，Go 1.22+；首次需下载 go.mod/go.sum 锁定的依赖：

```sh
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
go build -trimpath -o ./hart-connector .
```

保留原有 `Dockerfile`、`device-connector.yaml`、`plugin-catalog-entry.example.json`。镜像名、摘要和平台地址仍为安装模板，发布前由主流程填入。串口安装需把 modem 映射进容器，并给容器用户 `10001:10001` 对该设备的读写权限；TCP 接入不需要设备映射。不要把 HART modem 和另一个轮询工具同时打开。

作为 ThingsPanel 服务启动（实际值由已通过的 SDK/安装流程注入）：

```sh
CONNECTOR_SERVICE_IDENTIFIER=hart \
CONNECTOR_INSTANCE_ID=hart-1 \
THINGSPANEL_BACKEND_URL=http://backend:9999 \
TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/plugin-runtime-token \
TP_MQTT_BROKER=tcp://mosquitto:1883 \
./hart-connector
```

默认 HTTP `:9001`、健康检查 `/health`。绑定、令牌同步和 MQTT 上报沿用已有 SDK runtime。当前 runtime 每 10 秒尝试采集，每接入点超时 15 秒；多地址扫描最坏耗时约为 `地址数 × (310ms + timeout_ms)`，采集有设备时每台再加一条命令。按 15 秒预算控制地址数/超时，或分接入点；`-probe-timeout` 只影响本地探测，不更改 runtime 契约。

## 接入点配置

串口示例在 `examples/serial.json`：

```json
{"transport":"serial","serial_port":"/dev/ttyUSB0","poll_addresses":[0],"preambles":20,"timeout_ms":1500,"rts_mode":"auto","dtr":false}
```

`rts_mode=auto` 用于 modem 自行控制收发的设备；`high_tx` 发送前拉高 RTS，写完并 Drain 后拉低接收；`low_tx` 电平相反。DTR 按 modem 手册选择。Unix 打开端口时可能短暂改变控制线电平，这是串口库注明的系统限制。硬件流控未开启，modem 的 RTS/CTS、接线、回路供电及负载需按硬件手册验收。

TCP 示例在 `examples/tcp.json`，把地址改为实际**原始 HART 透传**端口即可。请求前导默认 20；命令 0 返回更高的最低前导数时会遵从设备要求。默认扫描 `[0]`，可填不重复的 0–15 整数数组。

不绑定、不发布的现场只读探测（会对所配置接入点发送命令 0/1）：

```sh
./hart-connector -probe-config examples/serial.json -action both -probe-timeout 15s
```

`-action discover` 只读身份，`-action collect` 读身份及主变量。失败以非零退出码返回。

## 无硬件离线复现

样本 `testdata/hart5.json` 是**手工构造的协议样本，不是真机抓包**：类型 0x1234、ID 0x001122、主变量 25.5、单位码 32、设备状态 0x40。测试上游验证驱动发送的精确二进制请求，再分片发送响应；生产驱动没有模拟开关。

终端 A（Python 3 标准库，无额外依赖）：

```sh
python3 scripts/hart_fixture.py --port 15094
```

终端 B：

```sh
go run . -probe-config examples/tcp.json -action both
```

应发现 `hart-1234001122`，并返回以该 ID 为键的 `primary_variable: 25.5`、`unit_code: 32`、`device_status: 64`。把终端 A 依次换成以下模式，终端 B 相同命令应失败且不输出成功遥测：

```sh
python3 scripts/hart_fixture.py --port 15094 --mode bad-checksum
python3 scripts/hart_fixture.py --port 15094 --mode device-error
python3 scripts/hart_fixture.py --port 15094 --mode silent
```

每次先停止前一个样本进程。样本只监听 127.0.0.1，不连接真实设备。缓存已准备后，`GOPROXY=off GOSUMDB=off GOMAXPROCS=2 go test -p 2 ./...` 可离线运行；本仓库未 vendor 全部模块，因此首次空缓存编译仍需网络。

## 资料和依赖

- [FieldComm：HART 工作方式](https://www.fieldcommgroup.org/technologies/hart/hart-technology-explained)、[字符格式与时序](https://support.fieldcommgroup.org/support/solutions/articles/8000040648-how-is-character-time-calculated-)：物理链路、1200 baud、8O1 和主站安静时间。
- [TI：SLAAEH0，2023-11，第 5–9 页](https://www.ti.com/lit/an/slaaeh0/slaaeh0.pdf)：寻址、帧结构、状态、XOR 和命令分类。
- [ABB：HART 协议，命令 0/1](https://library.e.abb.com/public/c125698f006840e9c1256a7f003a840f/B108u02.pdf)、[Knick：HART Command Specification](https://www.knick-international.com/de/preview/d2tm13pkml5lpa7ivga3mhp518)：命令数据字段的设备厂商资料。
- [FieldComm 规格入口](https://www.fieldcommgroup.org/hart-specifications)：实现范围不是完整规范实现或 FieldComm 认证结论。
- 串口复用成熟 [go.bug.st/serial v1.6.4](https://pkg.go.dev/go.bug.st/serial@v1.6.4)。评估过 [jszumigaj/hart](https://github.com/jszumigaj/hart)，其串口主站与载波接口耦合、Parse 路径部分切片在长度校验之前，无法直接承担本驱动的任意 TCP 分片和恶意截断检查；未复制其源码。这里仅实现所需两条命令的有界流式解析。
- 依赖版本、许可及副本见 [DEPENDENCIES.md](DEPENDENCIES.md)。安装方仍需核对已存在的 ThingsPanel SDK 发布物未附许可证的问题。

## 待硬件验收

本轮没有连接 modem、回路、外部网关或生产平台。需要真机确认 modem 的自动/手动 RTS 与 DTR、网关是否保留 HART 原始帧、回显、时序、实际厂商单位码/状态位、多个设备的轮询配置，以及平台绑定后真实 MQTT 上报。离线通过不代表完成这些验收。
