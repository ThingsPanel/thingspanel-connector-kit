# ThingsPanel MAVLink 独立插件

通过 **UDP 本地监听或 TCP 主动连接**读取真实 MAVLink 1/2 二进制帧，发现飞控，采集心跳、电池、原始 GPS 与融合位置。复用 gomavlib v3.3.5 的帧解析、标准消息定义和 CRC_EXTRA 校验，不发送飞行控制、参数修改、心跳或数据流请求。

## 接入配置

在 ThingsPanel 服务接入点填写：

```json
{
  "source_id": "hangar-a",
  "transport": "udp",
  "address": "0.0.0.0:14550",
  "sample_ms": 3000
}
```

- `transport`：`udp` 在插件所在主机监听；`tcp` 主动连接 `address` 对应的上游服务，例如 `127.0.0.1:5760`。不支持 UDP 主动拨号、TCP 监听或串口直连。
- `address`：必填 `host:port`，端口 1–65535。TCP 必须填写主机；支持 IPv6 的 `[::1]:5760` 写法。
- `sample_ms`：100–10000 的整数，默认 3000 毫秒；需要覆盖上游心跳周期。SDK 当前每 10 秒触发采集并给予 15 秒调用期限。
- `source_id` 由已有 runtime 加入表单，用于区分接入点，绑定后保持固定。驱动不增加第二套绑定机制，不需要 `remote_id` 入参。

`Discover` 与 `Collect` 使用完全相同的接入点配置。发现仅依据当前窗口内 `component_id=1`、`autopilot != MAV_AUTOPILOT_INVALID`、`type != MAV_TYPE_GCS`、`system_id != 0` 的有效心跳。设备 ID 为 `mavlink-system-42` 这样的稳定值；不使用 UDP 来源端口作为设备编号。设备绑定、平台编号和 MQTT 上报继续由本目录既有 runtime/SDK 负责。

## 遥测字段

| 消息 | 输出示例 | 含义/单位 |
| --- | --- | --- |
| HEARTBEAT (0) | `system_id`, `heartbeat_component_id`, `vehicle_type`, `autopilot` | 标识及原始枚举整数 |
| HEARTBEAT (0) | `base_mode`, `custom_mode`, `system_status`, `armed` | 原始模式、状态和解锁布尔值 |
| HEARTBEAT (0) | `heartbeat_received_at` | 插件接收时间，UTC RFC3339Nano；不是飞控时钟 |
| SYS_STATUS (1) | `system_battery_voltage_v`, `system_battery_current_a`, `system_battery_remaining_pct` | V、A、% |
| BATTERY_STATUS (147) | `battery_c1_0_voltage_v`, `battery_c1_0_current_a`, `battery_c1_0_remaining_pct` | 来源组件 1、电池 0 的 V、A、% |
| BATTERY_STATUS (147) | `battery_c1_0_temperature_c`, `battery_c1_0_consumed_mah`, `battery_c1_0_consumed_wh`, `battery_c1_0_remaining_s` | ℃、mAh、Wh、秒；电压含 MAVLink 2 的第 11–14 节扩展 |
| GPS_RAW_INT (24) | `gps_fix_type`, `gps_satellites`, `gps_hdop`, `gps_vdop` | 定位类型、可见卫星数和精度因子 |
| GPS_RAW_INT (24) | `gps_latitude_deg`, `gps_longitude_deg`, `gps_altitude_msl_m`, `gps_speed_mps`, `gps_course_deg` | 度、海拔米、m/s、航迹角度；2D 定位不上报海拔 |
| GLOBAL_POSITION_INT (33) | `position_latitude_deg`, `position_longitude_deg`, `position_altitude_msl_m`, `position_relative_altitude_m` | 融合位置，度/米，独立于原始 GPS |
| GLOBAL_POSITION_INT (33) | `velocity_north_mps`, `velocity_east_mps`, `velocity_down_mps`, `heading_deg` | 北/东/下速度 m/s，航向度 |

BATTERY_STATUS 按 `battery_c<component>_<battery_id>_` 命名，防止不同组件或电池互相覆盖；SYS_STATUS 保留独立字段。除 BATTERY_STATUS 外只接收组件 1 的遥测。MAVLink 的 `-1`、`UINT16_MAX` 等未知值按消息定义省略；后续报文变为未知或 GPS 失去定位时会清除本窗口内先前字段。电量 0%、温度 0℃、负电流和坐标 (0,0) 均保留其合法含义。GLOBAL_POSITION_INT 自身没有 fix 标志，因此不会借用 GPS_RAW_INT 的定位状态过滤融合位置。

## 可复现离线验证

样本 `testdata/telemetry.hex` 是确定性的**合成协议样本，并非真实飞行记录**。它含 system 42 的 MAVLink 1 和 system 43 的 MAVLink 2，各自的上述五类消息。`testdata/generate.py` 用 Python 标准库独立完成序列化和 X.25 CRC，避免测试只验证同一 Go 库的编码与解码。

```sh
python3 testdata/generate.py
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

协议测试在本机回环地址模拟真实上游，直接调用 `Discover`、`Collect` 和 runtime 的发现入口，覆盖 UDP、TCP 分段、一个 UDP 包多帧、坏 CRC 后恢复、签名帧拒绝、非飞控心跳过滤、未知值清除、重复系统号、取消、静默、端口占用及 TCP 连接失败。无需飞控、ThingsPanel 或 MQTT 服务；首次编译需下载 go.mod 锁定依赖，之后可在依赖缓存齐备时离线运行。

手动回放 UDP：

```sh
go run ./cmd/replay -transport udp -address 127.0.0.1:14550
```

然后使用上述 UDP 接入点配置进行发现/绑定。TCP 回放（上游监听、插件连接）：

```sh
go run ./cmd/replay -transport tcp -address 127.0.0.1:5760
```

使用 `{"source_id":"offline-tcp","transport":"tcp","address":"127.0.0.1:5760","sample_ms":3000}`。按 Ctrl-C 停止回放。预期发现 `mavlink-system-42` 和 `mavlink-system-43`；各自电压 12 V、电流 3.5 A、电量 75%、温度 25.34℃、坐标 39.9/116.4、GPS 海拔 123.45 m。回放命令只用于测试，不代表已经接入实机。

## 范围限制与待验

- 每次调用只保留该次采样窗口的数据，没有常驻连接或历史缓存。没有有效飞控心跳时返回错误；窗口内有心跳但无 GPS/电池消息时只返回实际收到的字段。TCP 上游正常关闭连接后可返回已收到的数据。
- 飞控或路由器必须预先开启消息流。默认窗口 3 秒，低频消息可能漏采；可增大窗口，仍需保证心跳和期望字段实际发送。插件不会主动触发 ArduPilot/PX4 数据流。
- 同一接入点内系统号必须唯一，修改飞控系统号会改变绑定 ID。同一采样窗口收到多个 UDP 来源的同系统号飞控心跳时返回冲突；路由器已合并的同号设备无法可靠区分。UDP 来自不同端口的冗余同号流也会报冲突。
- UDP 每个报文必须包含完整帧；支持一个包多帧，不跨包拼接残帧。采样窗口外的 UDP 数据不会保留；该端口必须独占，发现与采集同时占用会明确报错。建议在绑定前发现；需要地面站并用时通过 MAVLink 路由器分发到独立端口。
- 仅支持上述 common 消息、标准主飞控组件 1。厂商扩展、第二 GPS、电池信息新消息、任务、命令和参数服务不在本次范围。
- 当前无签名密钥配置，**拒绝 MAVLink 2 签名帧**，不将未验证的签名当作有效遥测。也不支持 TCP TLS；在受信网络或已有安全隧道内使用。
- 未操作实机、外部飞行设备或生产服务。待验：真实 PX4/ArduPilot 流、SITL、长时间稳定性、真实 ThingsPanel/MQTT 端到端与实际镜像安装。

安装见 [INSTALL.md](INSTALL.md)，依赖版本、许可和官方参考见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
