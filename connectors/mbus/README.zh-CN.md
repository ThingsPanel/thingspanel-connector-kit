# ThingsPanel 有线 M-Bus TCP 透传连接器

连接器通过 TCP 访问支持“原始字节透传”的 M-Bus 主站/串口服务器。它按配置的主地址发送 M-Bus `REQ_UD2` 请求，校验仪表 `RSP_UD` 可变数据长帧，并将解析值按稳定设备 ID 返回给 ThingsPanel SDK。

## 接入配置

- `host`：透传服务器主机名或 IP。
- `port`：透传服务器 TCP 端口。
- `addresses`：需要轮询的 M-Bus 主地址列表，范围 0–250。每个地址对应一个 ThingsPanel 设备。
- `timeout_ms`：单个地址请求超时，默认 3000 毫秒，允许 100–30000 毫秒。
- `source_id`：由连接器运行时的 ThingsPanel 表单添加，用于同一平台中区分接入点。绑定后请保持固定。

每个地址使用一个 TCP 连接，发送 C 字段 `0x4B`（REQ_UD2，FCV 清零）和目标地址，等待一个完整 `RSP_UD` 长帧后关闭连接。FCV 清零让每次请求不依赖进程内 FCB 状态，适合独立轮询单帧数据的 TCP 网关。要求网关把 TCP 字节透明转发到 M-Bus 主站串行接口，且每次连接允许完整请求/响应事务。

连接器依据响应中的主地址、仪表 ID 和厂商代码生成 `remote_id`，形式为 `mbus-地址-仪表编号-厂商十六进制代码`。SDK 负责绑定、认证凭据和遥测上报。

## 数据解析范围

支持 M-Bus 变量数据 `CI=0x72`，主数据头，普通 DIF/DIFE、VIF/VIFE 字段边界，整数/二进制数、32 位浮点、BCD 和普通长度字符串记录。已映射常用电能、体积、质量、功率、质量流量、体积流量、运行时长和温度 VIF，并保留单位字段。遇到错误校验和、地址不符、截断、厂商自定义数据、文本 VIF、特殊 DIF、非明文 CI 或不支持的 LVAR 编码时返回错误，不把原始字节伪装成遥测。

**当前边界**：只读一个 RSP_UD 长帧，不实现多帧 FCB 续读、从地址扫描、二次寻址、REQ_UD1、SND_NKE 初始化、AES/OMS 解密、制造商自定义负载或完整 VIF/VIFE 语义。实际仪表、网关时序、FCV 清零兼容性及字段单位仍需在目标设备上验收。当前 TCP 会话和帧解析在本地离线测试，不会访问外部设备。

## 构建和运行

```sh
cd connectors/mbus
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o mbus-connector .
```

用容器构建：

```sh
docker build -t mbus-connector:local .
```

运行需要 ThingsPanel SDK 使用的环境变量。常见值包括 `CONNECTOR_SERVICE_IDENTIFIER=mbus`、`CONNECTOR_INSTANCE_ID=mbus-1`、`THINGSPANEL_BACKEND_URL`、`TP_PLUGIN_RUNTIME_TOKEN`、`TP_MQTT_BROKER`。容器内 TCP 网络还需可达配置表单中的 M-Bus TCP 透传端点。部署需按项目的连接器目录流程提供镜像与 `device-connector.yaml`，本目录工作未执行部署。

## 总控平台验收模拟器

`live/sim.py` 可在 TCP 端口 9002 模拟一个有线 M-Bus 地址 1，从 REQ_UD2 回应固定的 RSP_UD 体积记录。`live/case.json` 是接入点 voucher、预期 remote_id 和确定遥测字段。`live/Dockerfile` 可构建 Python 3.12 Alpine 模拟服务，启动和网络别名约定见 [`live/NOTES.md`](live/NOTES.md)。连接器与模拟服务需处于同一 Docker 网络，配置主机别名为 `sim-mbus`。

## 可复现离线样本

`samples/rsp_ud_water.hex` 是按长帧格式构造的十六进制样本。它包含主地址 1、ID 12345678、厂商码 012d、介质水和一条体积记录 `DIF=04, VIF=13, data=39 30 00 00`，其解析值为 `12.345 m3`。校验和为 C/A/CI/用户数据的字节和低 8 位。`driver_test.go` 通过本机 loopback TCP 模拟透传设备，检查驱动实际发送 REQ_UD2，并以同一接入点配置验证 Discover 和 Collect 返回相同 ID。负向测试覆盖非法地址配置、错误校验和、地址错配和截断记录。

## 依赖

直接依赖来自独立 `go.mod`：`github.com/thingspanel/device-connector-sdk-go v1.1.0`、`github.com/eclipse/paho.mqtt.golang v1.5.0`。Paho 的模块依赖为 `github.com/gorilla/websocket v1.5.3`、`golang.org/x/net v0.27.0` 和 `golang.org/x/sync v0.7.0`。M-Bus 链路帧和常用记录解析使用 Go 标准库，没有引入第三方 M-Bus 库。SDK 用于平台 connector HTTP/MQTT 生命周期，Paho 用于 MQTT 发布。许可证核对结果是 Paho 使用 EPL-2.0 / EDL-1.0 双许可证，Gorilla WebSocket 使用 BSD-2-Clause，`x/net` 与 `x/sync` 使用 BSD-3-Clause。SDK v1.1.0 模块目录未包含许可证文件，仓库页面也未显示许可证，本次无法确认其许可证，发行前需向 SDK 维护方确认。

## 协议参考

- [M-Bus Usergroup 有线 M-Bus 数据链路层](https://m-bus.com/documentation-wired/05-data-link-layer)：短帧/长帧结构、校验和、地址、REQ_UD2 与 RSP_UD、FCB/FCV 和多帧应答说明。
- [M-Bus Usergroup 有线 M-Bus 应用层](https://m-bus.com/documentation-wired/06-application-layer)：变量数据头、DIF/VIF 数据记录及多帧提示。
- [EN 13757-3:2025 标准目录与公开摘要](https://ecommerce.sist.si/catalog/standards/cen/e90eb802-b9d6-49a6-b305-b33628c6424d/en-13757-3-2025)：应用层数据记录结构、DIF/VIF 和编码类型摘要。标准全文受版权保护，本实现参考公开摘要和 M-Bus Usergroup 公开说明。
- [ThingsPanel Device Connector SDK Go](https://github.com/ThingsPanel/device-connector-sdk-go)：本项目 SDK API 与连接器生命周期。
- [Eclipse Paho MQTT Go v1.5.0](https://github.com/eclipse-paho/paho.mqtt.golang/tree/v1.5.0)：MQTT 客户端和许可证。
