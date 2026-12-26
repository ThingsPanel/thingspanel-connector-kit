# SAE J1939 连接器

本连接器读取 can-utils `candump -L` 文本，按 SAE J1939 29 位 CAN 标识符识别 ECU 源地址，并把支持的广播 PGN 解码为 ThingsPanel 遥测。它不会向 CAN 总线发送报文，也不会发起 J1939 请求。

## 数据来源

配置 `source_type` 为 `candump_file` 时，`file_path` 指向一个 candump 日志文件。读取整个文件，适合离线回放、文件采集和可复现验证。配置 `source_type` 为 `candump_tcp` 时，`tcp_address` 指向输出 `candump -L` 文本的 TCP 服务。每次发现或采集会连接一次，并在 `read_window_ms` 指定的窗口内收集报文。TCP 来源需由现场已有 CAN 主机运行，连接器本身不需要 CAN 设备权限。

实时 Linux CAN 主机示例，需安装 can-utils 和 socat，并按现场接口名替换 `can0`。

```sh
socat TCP-LISTEN:29536,reuseaddr,fork EXEC:'candump -L can0'
```

将连接器接入点配置为：

```json
{
  "source_type": "candump_tcp",
  "tcp_address": "192.0.2.10:29536",
  "read_window_ms": 2000
}
```

离线文件配置示例：

```json
{
  "source_type": "candump_file",
  "file_path": "/data/j1939-sample.log"
}
```

`source_id` 由运行时增加，用于区分不同接入点。设备远端 ID 是 `sa-XX` 格式的 J1939 源地址，源地址相同的 ECU 在该接入点内会保持稳定 ID。

## 当前支持范围

| PGN | 报文 | SPN | 遥测字段 | 编码 |
| --- | --- | --- | --- | --- |
| 61444 | EEC1 | 190 发动机转速 | `engine_speed_rpm` | 第 4、5 字节，小端，0.125 rpm/bit |
| 65262 | ET1 | 110 冷却液温度 | `engine_coolant_temperature_c` | 第 1 字节，1 °C/bit，偏移 -40 °C |
| 65263 | EFL/P1 | 100 机油压力 | `engine_oil_pressure_kpa` | 第 4 字节，4 kPa/bit |
| 65265 | CCVS1 | 84 车轮速度 | `wheel_based_vehicle_speed_kph` | 第 2、3 字节，小端，1/256 km/h per bit |

仅识别 29 位扩展 CAN 帧和上表中的标准广播 PGN。11 位帧、扩展传输协议多包消息、诊断故障码 DM1/DM2、地址声明、命令和厂商私有 PGN 不在范围内。J1939 不可用或错误码不会被发布为数值。连接器按设备源地址聚合测量值，不能区分同一地址在总线上的地址冲突。

## 离线验证

仓库内 `sample/candump-j1939.log` 是人工构造的协议样本，不来自真实车辆，也不代表设备兼容性。它包含上述四个 PGN，源地址为 `00`。本目录独立构建和测试命令：

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

连接器运行由 ThingsPanel Device Connector SDK 提供。作为本地单独启动示例，可在已有 SDK 运行环境中设置平台参数后执行 `go run .`。本模块不包含平台服务端、CAN 硬件或 TCP candump 服务。

## 参考资料与依赖

- [Linux 内核 SAE J1939 文档](https://docs.kernel.org/networking/j1939.html) 说明 Linux J1939 网络层及 CAN 标识符、PGN 等概念。
- [linux-can/can-utils candump 源码](https://github.com/linux-can/can-utils/blob/master/candump.c) 和 [candump 文档](https://github.com/linux-can/can-utils/blob/master/candump.1) 用于确认 candump 日志/输出格式。can-utils 采用 GPL-2.0-or-later，本连接器只消费其文本输出，不链接或复制其代码。
- [CANboat J1939 PGN 参考](https://canboat.github.io/canboat/canboat-j1939.html) 用于核对公开 PGN 字段。CANboat 为独立参考项目，不作为运行依赖。
- SAE J1939-21（数据链路层）和 SAE J1939-71（车辆应用层）是协议规范的权威出版物，SAE 版权内容需从 [SAE 官方目录](https://www.sae.org/standards/content/j1939_202109/) 获取。此实现只采用上表列出的已公开字段，不包含完整标准表。

运行依赖由 `go.mod` 固定：ThingsPanel Device Connector SDK `v1.1.0`、Eclipse Paho MQTT `v1.5.0`。驱动解码只使用 Go 标准库，没有外部 J1939 库或 CGO 依赖。依赖许可请以各模块发布包中的 LICENSE 为准。
