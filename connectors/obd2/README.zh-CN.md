# OBD-II / ELM327 TCP 连接器

此连接器通过 TCP 连接 Wi-Fi 型 ELM327 适配器，使用 ELM AT 命令初始化，并以 SAE J1979 服务 01 查询实时数据。平台发现出的稳定设备编号为 `elm327-tcp:<host>:<port>`。一个接入点对应一个车辆，平台 SDK 负责绑定和遥测上报。

## 配置

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `host` | 是 | — | ELM327 TCP 主机名或 IP |
| `port` | 否 | `35000` | TCP 端口 |
| `timeout_ms` | 否 | `3000` | 每条 ELM 命令等待提示符的上限 |
| `source_id` | 否 | — | SDK 表单使用的接入点标识，不参与车辆 ID 生成 |

TCP 端口必须能从连接器运行环境访问。常见 Wi-Fi ELM327 设备使用 35000 端口，具体值请以适配器说明为准。连接器不会主动操作车辆控制功能，也不发送清码、执行器或写入命令。

## 当前采集项

启动时发送 `ATZ`、`ATE0`、`ATL0`、`ATS0`、`ATH0` 和 `ATSP0`，通过 `>` 提示符界定响应。然后查询 PID 00/20/... 支持位图，只对支持的项目发请求。当前输出字段如下。

| 字段 | PID | 换算 |
| --- | --- | --- |
| `mil_status` | 01 | `mil_on` 与 `dtc_count` |
| `engine_load_pct` | 04 | A × 100 / 255 |
| `coolant_temp_c` | 05 | A - 40 °C |
| `engine_rpm` | 0C | (256A + B) / 4 rpm |
| `vehicle_speed_kmh` | 0D | A km/h |
| `intake_air_temp_c` | 0F | A - 40 °C |
| `maf_g_s` | 10 | (256A + B) / 100 g/s |
| `throttle_pct` | 11 | A × 100 / 255 |
| `engine_run_time_s` | 1F | 256A + B s |
| `fuel_level_pct` | 2F | A × 100 / 255 |
| `control_module_voltage_v` | 42 | (256A + B) / 1000 V |
| `ambient_air_temp_c` | 46 | A - 40 °C |
| `engine_oil_temp_c` | 5C | A - 40 °C |

百分比字段保留浮点数。若 ECU 在发现后暂时拒绝某个已支持 PID，该字段本轮跳过。适配器不返回任何标准遥测值时，采集返回错误。

## 本地验证

需要 Go 1.22 或更新版本。以下 TCP 回放由测试内置，不连接外部设备，可复现完整发现和采集链路。

```sh
cd connectors/obd2
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 构建与部署材料

```sh
cd connectors/obd2
docker build -t thingspanel-obd2:1.0.0 .
```

`device-connector.yaml` 和 `plugin-catalog-entry.example.json` 提供 ThingsPanel 连接器清单和市场登记样例。镜像使用独立 Go 模块，部署时还需按平台环境填入镜像仓库、运行时令牌和服务端地址等连接器运行参数。接入后在连接器服务配置中填写 `host`、`port`，再由平台发现和绑定车辆。

## 协议资料、依赖与边界

- ELM Electronics 官方 ELM327L 数据手册，AT 命令、提示符交互、协议自动选择：[ELM327L Data Sheet](https://www.elmelectronics.com/wp-content/uploads/2017/04/ELM327L_DSB.pdf)
- OBD Solutions 对标准服务 01 响应和 PID 换算的说明：[Reading Real-Time Data](https://www.obdsol.com/knowledgebase/obd-software-development/reading-real-time-data/)
- SAE J1979 定义服务和 PID。本实现仅覆盖表中列明的通用实时 PID，不包含专有 PID、DTC 读取、冻结帧、清码或 Mode 09 车辆识别。
- Go 依赖 `github.com/thingspanel/device-connector-sdk-go v1.1.0` 与 `github.com/eclipse/paho.mqtt.golang v1.5.0`，均按各自上游仓库发布。传递依赖及校验记录见 `go.mod` 和 `go.sum`。运行时代码引用 ThingsPanel SDK 及 Eclipse Paho MQTT 客户端，各自采用 Apache-2.0 许可。没有引入 OBD 协议第三方库，协议命令和标准 PID 解码在本目录实现。
- 通用 PID 的可用性、单位和 ECU 实现会因车型而异。离线回放验证了 TCP 命令流程和换算，真实车辆、适配器兼容性、持续采集稳定性尚未验证。
