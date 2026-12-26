# ThingsPanel SDI-12 Connector

此插件通过 SDI-12 串口桥的 TCP 透明命令端点读取一条 SDI-12 总线，可发现标准地址、读取传感器标识，并采集 `M!` 测量命令返回的多个数值。

## 接入边界

`bridge_host` 和 `bridge_port` 必须指向真正的 SDI-12 数据记录器或 SDI-12 串口桥的透明命令端点。端点每次接收一条 ASCII 命令，以 CRLF 结束，并返回一条以 CRLF 结束的传感器响应。桥接设备必须负责 SDI-12 电气层、传感器供电、1200 baud 线路时序和至少 12 ms 的 wake-up break。普通 RS-232/TTL 串口转 TCP 设备不具备这些能力时不能直接连接。

插件会按 `addresses` 顺序发送地址确认命令 `a!`，有响应后读取 `aI!` 标识。默认扫描标准支持的 `0-9A-Za-z` 地址，可在单传感器场景设为 `0` 以减少无响应地址等待。采集时发送 `aM!`，等待传感器返回的 `ttt` 秒，再逐条发送 `aD0!` 到 `aD9!`，直到收齐响应声明的数值个数。遥测字段按返回顺序命名为 `value_1`、`value_2` 等。远端设备 ID 是 SDI-12 地址字符。

插件不执行地址变更、校准、厂商扩展命令、CRC 检查或并发测量。平台模板如需有意义的测量名称，应按具体传感器型号把 `value_N` 映射为工程字段。

## 配置

```json
{
  "source_id": "station-west",
  "bridge_host": "192.0.2.20",
  "bridge_port": 2000,
  "addresses": "0",
  "response_timeout_ms": 250
}
```

`source_id` 由运行时加入，用于生成稳定的平台设备编号，绑定后应保持不变。`addresses` 默认是 `0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz`。`response_timeout_ms` 控制单条命令的等待时间，允许范围为 20 至 10000 毫秒。

## 启动

在提供 TCP 透明 SDI-12 命令端点的网关上启用 SDI-12 总线和对应 TCP 端口后，构建并运行插件：

```sh
cd connectors/sdi12
GOMAXPROCS=2 go test -p 2 ./...
go build -o sdi12-connector .
CONNECTOR_SERVICE_IDENTIFIER=sdi12 \
CONNECTOR_INSTANCE_ID=sdi12-01 \
THINGSPANEL_BACKEND_URL=https://thingspanel.example \
TP_PLUGIN_RUNTIME_TOKEN=replace-me \
./sdi12-connector
```

平台设备接入配置中填写网关的 TCP 主机和端口，并配置用于扫描的地址。容器配置见本目录 `Dockerfile` 和 `device-connector.yaml`。网关的电气接线、供电和 TCP 服务启用步骤取决于具体型号，本仓库没有验证具体厂商硬件。

## 离线复现

`testdata/offline-bridge-session.txt` 保存了用于测试的 SDI-12 文本样本。测试会启动本机 TCP 假桥接端点，逐条验证实际驱动命令和解析行为，不会访问外部设备：

```sh
cd connectors/sdi12
GOMAXPROCS=2 go test -p 2 ./...
```

## 依赖与参考

- SDI-12 Specification 1.4，2023-02-20，官方页面说明规范属公有领域。本文实现了标准地址、`a!`、`aI!`、`aM!` 和 `aD0!` 至 `aD9!` 基础交互。https://www.sdi-12.org/specification.php
- SDI-12 官方规范 PDF。https://sdi-12.org/current_specification/SDI-12%20Specification%201.4%20February%202023.pdf
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，ThingsPanel SDK，负责插件回调、绑定和上报。许可信息以该模块发布元数据为准。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，Eclipse Paho MQTT Go 客户端，Eclipse Public License 2.0 或 Eclipse Distribution License 1.0，见模块仓库。https://github.com/eclipse/paho.mqtt.golang

驱动协议实现仅使用 Go 标准库。运行时依赖版本固定在独立 `go.mod` 和 `go.sum`。桥接器型号及其固件未纳入 Go 依赖，也未做实机兼容认证。

## 本地共享验收模拟器

插件目录中的 `live/sim.py` 是纯 Python 标准库 TCP 模拟器。可在本机启动并重复验证：

```sh
cd connectors/sdi12
python3 live/sim.py --host 127.0.0.1 --port 9002
# 另一个终端执行
GOMAXPROCS=2 go test -tags fleetlab -p 2 ./...
```

共享平台使用 `live/case.json` 中的 `sim-sdi12:9002` 服务别名，需将模拟器与插件置于同一 Docker 网络。模拟器只响应真实 SDI-12 格式命令，不替代电气层或平台验收。
