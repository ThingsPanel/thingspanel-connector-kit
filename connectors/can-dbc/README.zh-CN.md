# ThingsPanel CAN + DBC 插件

本插件从 candump 文本文件或 Linux SocketCAN `CAN_RAW` 套接字接收真实 CAN 帧，依据配置内的 DBC 解码信号，并通过 Connector SDK 的发现、绑定和遥测流程接入平台。

## 接入方式

接入点配置包含以下字段。

- `source_type` 选择 `candump`、`socketcan` 或 `gateway`
- `dbc` 填完整 DBC 文本，至少包含 `BO_` 和 `SG_` 定义
- `candump_path` 在 candump 模式下填写日志文件路径
- `interface` 在 SocketCAN 模式下填写 Linux 网络接口名，例如 `can0`
- `gateway_addr` 在 `gateway` 模式下填写 TCP 帧网关地址，例如 `sim-can-dbc:9100`
- `read_timeout_ms` 控制 SocketCAN 单次采集等待时长，默认 200 毫秒

插件把每个在输入中实际出现且存在于 DBC 的 CAN 消息作为一个设备。设备 ID 为规范化后的 CAN ID，例如 `0x123`，对同一报文稳定。每次 Collect 对同一 ID 返回该帧解码出的信号名和值。SDK 运行时负责绑定和遥测上报。

### 离线运行样本

仓库自带 `testdata/sample.dbc` 和 `testdata/sample.log`，不需要 CAN 设备即可运行解析和驱动测试。

```sh
cd connectors/can-dbc
GOMAXPROCS=2 go test -p 2 ./...
```

独立命令行直接调用驱动的最小方式是运行 Go 测试。正式运行时由平台启动插件，并在接入点配置里复制 DBC 内容，设置 `source_type=candump` 和 `candump_path`。candump 文本支持 `can0 123#112233` 及 `can0 123 [3] 11 22 33` 这两种常见格式。

### SocketCAN 运行

运行环境必须是 Linux，且容器能访问宿主机 CAN 网络接口。容器还需要 `CAP_NET_RAW`，部署环境须允许该能力和 CAN 接口可见。插件仅读，不发 CAN 帧。

```sh
# 在宿主机确认已有 can0，或按设备/驱动文档配置接口
candump -L can0 > /var/log/can0.log
```

`candump` 模式读取给定文件的当前内容，每次 Collect 从头读取文件。因此可用普通文件做离线回放，也可将日志采集器轮转后的完整文件挂载进容器。该方式不是实时跟随日志尾部。

SocketCAN 由插件打开 `AF_CAN / SOCK_RAW / CAN_RAW` 并绑定 `interface`。部署时映射 CAN 网络命名空间或接口，并授予原始套接字能力。不要把 `CAP_NET_ADMIN` 给插件，除非部署侧另有管理接口的需求。

也可使用 `gateway` 模式主动连接 TCP 网关，读取每条 16 字节 Linux 经典 CAN `struct can_frame`。仓库 `live/sim.py` 是离线平台接入模拟器，镜像构建材料为 `live/Dockerfile`，默认服务别名应为 `sim-can-dbc`，端口 9100。它只发送真实帧结构，不处理平台 API 或 MQTT。

## DBC 支持边界

- 支持常见 `BO_`、`SG_` 定义，Intel `@1` 和 Motorola `@0` 位序，1 至 64 位信号，有符号/无符号，factor、offset、单位，以及 `M` / `mN` 基本多路信号。
- 信号以数字值上报，因 SDK 遥测结构只携带信号名和值，DBC 单位不随值上报。
- 只支持经典 CAN 的最多 8 字节负载。CAN FD 结构不在本版本范围内。TCP gateway 模式以小端 Linux `can_frame` 结构传输记录，不是标准 SocketCAN 远程协议。
- 不解释 DBC value table、发送节点、周期/超时、J1939 PGN、信号选择扩展语法或错误帧。DBC 的扩展帧 ID 高位标志会在解析时规范化掉。
- candump 收集会一次读取整个文件，超大日志会增加内存和响应时间。应使用有界文件或轮转文件。
- SocketCAN 接口和总线权限需由宿主机负责配置。未在真实硬件、总线负载及目标部署平台验证。

## 本地验证与构建

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

独立 `go.mod` 位于本目录。容器构建材料为 `Dockerfile`，服务清单为 `device-connector.yaml`。实际部署需将清单中的示例镜像地址替换为已构建镜像，并按上述方式暴露 CAN 接口和能力。

## 参考与依赖

- Linux SocketCAN 官方文档 <https://docs.kernel.org/networking/can.html>
- ThingsPanel Connector SDK 指南 <https://thingspanel.io/docs/developer-guide/developing-plug-in/connector-sdk>
- cantools DBC 位序说明 <https://cantools.readthedocs.io/en/stable/>，本插件自行实现必要解码逻辑，没有引入 cantools 或其他 DBC 解析器
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，平台 SDK；该模块 v1.1.0 源码分发目录未附 LICENSE 文件，许可证需另行核实
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，EPL-2.0 或 EDL-1.0
- `golang.org/x/sys v0.27.0`，BSD-3-Clause，用于 Linux SocketCAN 系统调用
- 其余间接依赖版本由 `go.mod` / `go.sum` 固定，许可证以各依赖发行版本为准
