# ThingsPanel GB/T 32960 车辆状态插件

实现 **GB/T 32960.3-2016 附录 B、T-BOX → 接收端** 的未加密 TCP 报文接入。桥接程序接收真实二进制协议，驱动读取校验后的原始报文；车辆绑定、设备凭证和 MQTT 上报继续使用本目录已有 SDK 运行时。

平台联调也可选用 `tcp_address` 主动读取可信原始报文镜像流，例如 `{"source_id":"lab-gb32960","tcp_address":"sim-gb32960:32960","max_age_seconds":120}`；与 `spool_dir` 二选一。该镜像流方式复用生产协议校验，不是直接拨号连接 T-BOX、不发送车辆控制或登入应答。完整模拟器、启动方式和验收交接见 [live/NOTES.md](live/NOTES.md)，实际平台验收由总控写回结果。

2016 版已被 2025 版代替。本实现明确用于既有 2016 车载终端，不宣称符合现行 2025 版、不接收 `$$` 报文，也不提供公共监管平台认证接入。版本依据见 [REFERENCES.md](REFERENCES.md)。

## 接入路径与范围

```text
2016 T-BOX --原始TCP ##报文--> gb32960-bridge
                                  |
                           VIN.bin 原子更新
                                  |
                    Discover / Collect（同一接入点配置）
                                  |
                      既有 SDK 绑定与 MQTT 上报
```

- 帧：24 字节头、0～65531 字节数据、1 字节 BCC；大端整数。BCC 从命令标识开始，到数据末字节结束，不含 `##`。
- 时间：2000+年，**二进制年月日时分秒，不是 BCD**，GMT+8；检查日历有效性。
- 命令：`01` 登入，`02` 实时，`03` 补发，`04` 登出，`07` 心跳，`08` 校时。登入、登出、心跳、校时回复成功应答；实时/补发不上行应答。成功应答保留登入/登出的其他数据，更新时间并重算 BCC；心跳/校时应答含 6 字节服务器时间。
- 必须先登入，VIN 必须在接收端白名单中；检查登入长度、流水号、20 位 ICCID 数字格式及储能系统编码长度。新连接同 VIN 登入后断开旧连接。180 秒无完整报文则断开，每进程最多 128 个连接。
- `01` 整车、`05` 位置、`06` 极值、`07` 报警解码为遥测。`02` 电机、`03` 燃料电池、`04` 发动机、`08` 储能电压、`09` 储能温度检查结构长度并输出 `block_XX_raw_hex`，**尚未转换这些块的具体测量值**。
- 遇到未知/厂家自定义信息块、重复类型、截断、坏 BCC、无效 VIN、加密方式非 `01` 或 2025 帧头，拒绝整帧并关闭连接，不把部分数据当有效遥测。
- 不实现平台间 `05/06` 登入登出认证、终端参数查询/配置/控制、加密解密、2025 签名/激活，也不实现历史轨迹归档。

## 本机安装与启动

在本目录执行，Go 1.22+；已验证 Go 1.26.2 darwin/arm64。

```sh
go mod download
go build -o ./bin/gb32960 .
go build -o ./bin/gb32960-bridge ./cmd/gb32960-bridge
mkdir -p "$PWD/data"
./bin/gb32960-bridge -listen 127.0.0.1:32960 \
  -spool-dir "$PWD/data" -vins LTEST123456789012
```

真实使用时将 VIN 换成已授权车辆 VIN，多个 VIN 用英文逗号分隔。将终端原始 TCP 上报目标设为接收端的受信任网络地址和端口。白名单只是接收范围限制，**不是车辆身份认证**；本接收端仅适用于受控专网/已有安全隧道，不直接暴露公网。

另一个终端启动 ThingsPanel 插件；地址、凭证由安装系统提供：

```sh
export CONNECTOR_SERVICE_IDENTIFIER=gb32960
export CONNECTOR_INSTANCE_ID=gb32960-1
export THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999
export TP_MQTT_BROKER=tcp://127.0.0.1:1883
export TP_PLUGIN_RUNTIME_TOKEN='替换为安装系统分配的令牌'
./bin/gb32960
```

接入点配置示例（`spool_dir` 是插件进程实际可见的绝对路径）：

```json
{"source_id":"fleet-A","spool_dir":"/absolute/path/to/data","max_age_seconds":120}
```

`source_id` 由运行时加入 Schema，绑定后保持稳定。配置中无需设备级 `remote_id`；Discover 只返回当前有新鲜有效上报的 VIN，Collect 用同一个 VIN 返回遥测，SDK 保存绑定的 VIN。车辆仅登入而未上报数据时不会出现在设备列表中。

每个接入点使用独立目录，一个目录只运行一个接收进程；插件对目录只需读权限，桥接程序需要写权限。本地默认文件权限 0600、目录 0700，因此两进程应以同一系统账号运行。桥接程序用临时文件、同步并原子重命名更新 VIN.bin，驱动忽略临时文件及符号链接。

只有接收时间和车端采样时间同时未超过 `max_age_seconds` 才采集，默认 120 秒、可配置 1～86400 秒，允许未来时间偏差最多 5 分钟。按采样时间保持最新一帧，旧补发及相同采样秒的重复帧不覆盖当前报文、不刷新有效期。只保存一帧，不合并跨帧字段；相同秒的不同分帧只保留先到的一帧。正常登出删除快照；异常断线保留到有效期截止。目录不存在/配置无效返回错误；目录可读但没有新鲜有效报文返回空集合。沿用运行时当前行为，停止新鲜遥测后不主动发布“离线”，不可把最近一次在线状态作为持续在线证明。

## 容器材料

保留 `device-connector.yaml` 和安装目录条目示例，增加同镜像内 `/gb32960-bridge`，由 [compose.yaml](compose.yaml) 展示两个进程共享报文卷的安装方式。该文件是本机/集成环境示例，不会自动部署。

```sh
cp .env.example .env
# 填写实际后台地址、MQTT 地址、安装系统令牌和 VIN。
docker compose build
docker compose up -d
```

镜像内插件与桥接程序均以 UID 10001 运行，共享 `/var/lib/gb32960`；接入点填写这个路径。示例只把 TCP 32960 和 SDK 9001 映射至本机回环地址；真实终端接入须按专网地址调整端口绑定。安装清单/目录条目的镜像地址和摘要仍是占位符，发布前由主流程替换，并配置插件到后台/MQTT 的实际网络连通性。未执行 Docker 构建或部署。

## 离线复现与测试

[testdata/terminal-session.hex](testdata/terminal-session.hex) 是人工构造、可审计的协议测试样本，**不是实车抓包**，含登入、含全部九类标准信息块的上报、心跳。采样时间为 2026-12-26 10:20:30 GMT+8；不适用于当前新鲜度验证，重放时显式用 `-now` 更新时间并重算 BCC：

```sh
# 先运行上文桥接程序，再在本目录执行：
go run ./cmd/replay -address 127.0.0.1:32960 \
  -file testdata/terminal-session.hex -now
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

测试真正监听本地 TCP、模拟终端登入并上报，再调用生产 Discover/Collect；不依赖外部硬件、后台或 MQTT。覆盖稳定 VIN、字段缩放/偏移、正负经纬度、无效定位、无测量值的制动有效 `0x65`、异常/无效数值、九类块边界、拆包/粘包、旧补发、重复帧、换连接、校时、登出、坏校验、加密、2025、未登入、白名单、坏登入、截断、未知块、陈旧/未来时间、目录隔离与取消。

样本期望值见 [testdata/expected.json](testdata/expected.json)：88.8 km/h、12345.6 km、360 V、-12.3 A、76% SOC、116.397128°E/39.916527°N、最高电池温度 45℃、报警等级 2。

## 遥测字段

| 字段 | 含义 / 单位 |
|---|---|
| `vin`, `protocol_version` | 稳定 VIN、固定 2016 版标记 |
| `sample_time`, `received_at`, `reissued` | GMT+8 采样时间、UTC 本机接收时间、补发标记 |
| `vehicle_state`, `charging_state`, `operating_mode` | 协议枚举值 |
| `speed_kmh`, `odometer_km`, `soc_pct` | km/h、km、% |
| `voltage_v`, `current_a`, `insulation_kohm` | V、A、kΩ；总电流扣除 1000 A 偏移 |
| `dc_dc_state`, `gear_bits` | DC/DC 状态、原始挡位位域 |
| `accelerator_pct`, `brake_pct`, `brake_active` | %、有测量值时的制动 %、制动是否有效 |
| `position_valid`, `position_status`, `longitude_deg`, `latitude_deg` | 定位有效性、位域、角度；南/西为负，无效定位不输出坐标 |
| `cell_voltage_max_v`, `cell_voltage_min_v` | 单体极值 V |
| `battery_temp_max_c`, `battery_temp_min_c` | ℃，原始值减 40 |
| `alarm_level`, `alarm_flags` | 等级与 32 位报警位域 |
| `battery_fault_codes`, `motor_fault_codes`, `engine_fault_codes`, `other_fault_codes` | 四类故障码，8 位十六进制字符串数组 |
| `block_02/03/04/08/09_raw_hex` | 对应块的原始内容（不含类型字节），不是物理量 |

测量异常、无效或超量程时不输出那个物理量，输出对应 `字段名_quality=invalid_or_exception`；不会把 `FFFE/FFFF` 变成正常车速、电流等。上报字段的物模型/界面展示由主流程配置。

依赖版本与许可证、参考标准和待验项目见 [REFERENCES.md](REFERENCES.md)、[RESULT.md](RESULT.md)。
