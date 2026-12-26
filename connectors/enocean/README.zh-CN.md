# ThingsPanel EnOcean 插件

本插件通过 TCP 接收串口透传的 ESP3 字节流，校验 ESP3 CRC8H/CRC8D，并解析 ERP1 4BS 设备的 A5-04-01 温湿度或 A5-02-05 温度报文。它只监听上游网关，不发送无线报文。

## 接入方式

插件的接入点配置如下，`source_id` 由 ThingsPanel runtime 加入并参与稳定设备编号计算。

```json
{
  "host": "127.0.0.1",
  "port": 4001,
  "source_id": "building-a-enocean",
  "eep": "A5-04-01",
  "listen_timeout_ms": 1500
}
```

`eep` 是该接入点所有设备共同使用的配置。发现通过监听窗口内出现的 A5 ERP1 sender ID 枚举设备，ID 使用八位大写十六进制。采集按相同 sender ID 返回遥测。TCP 对端需要是透明字节流代理，不能把 ESP3 转成 JSON，也不能剥掉帧头或 CRC。

Linux 串口可以用 socat 暴露只读/透传 TCP 服务，按现场串口名及波特率调整：

```sh
socat TCP-LISTEN:4001,reuseaddr,fork FILE:/dev/ttyUSB0,b57600,raw,echo=0
```

运行时用当前 connector-kit 的构建/部署流程构建此目录镜像。单独本地运行示例：

```sh
cd connectors/enocean
CONNECTOR_SERVICE_IDENTIFIER=enocean \
CONNECTOR_INSTANCE_ID=enocean-local \
TP_PLUGIN_RUNTIME_TOKEN=replace-me \
THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999 \
TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
go run .
```

必须有可用的 ThingsPanel 后端和 MQTT 才能完成运行时绑定与上报。TCP 接入点配置在平台服务凭据中填写。

## 遥测字段

- `A5-04-01`：`temperature_c`、`humidity_percent`、`rssi_dbm`、`eep`。
- `A5-02-05`：`temperature_c`、`rssi_dbm`、`eep`。

A5-04-01 按 EEP 表读取 DB2 湿度和 DB1 温度，原始值 0..250 分别线性换算到 0..100% 和 0..40°C。A5-02-05 读取 DB1，原始值 0..250 由 40°C 线性映射到 0°C。ESP3 收包可选数据中的 dBm 字段输出为负 RSSI。

## 离线样本与验证

`testdata/a5_04_01_radio_20c_50rh.hex` 是单帧、人工构造的 ESP3 十六进制样本，sender ID 为 `A1B2C3D4`，用于离线核对帧校验和解码。测试还会启动本地 TCP fixture，模拟同一帧通过接入点分别进入 Discover 和 Collect。坏 CRC、短帧、无效数值及未知 EEP 都有拒绝测试。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 依赖与许可

| 依赖 | 版本 | 许可信息 |
| --- | --- | --- |
| Go 标准库 | Go 1.22+ | Go 项目许可 |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 模块缓存未包含 LICENSE 文件，需由发布方确认许可 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | EPL-2.0（仓库 LICENSE） |
| `github.com/gorilla/websocket` | v1.5.3，间接 | BSD-2-Clause |
| `golang.org/x/net` | v0.27.0，间接 | BSD-3-Clause |
| `golang.org/x/sync` | v0.7.0，间接 | BSD-3-Clause |

本驱动未引入额外 EnOcean 第三方库。协议参考为 [EnOcean ESP3 v1.58](https://www.enocean.com/wp-content/uploads/Knowledge-Base/EnOceanSerialProtocol3-1.pdf) 与 [EnOcean Alliance EEP 目录](https://www.enocean-alliance.org/products/eeps/)，字段布局参考 [EEP 2.6.7 公共规范](https://www.enocean-alliance.org/wp-content/uploads/2017/05/EnOcean_Equipment_Profiles_EEP_v2.6.7_public.pdf)。

## 范围与待验

当前仅支持 ESP3 packet type `0x01` RADIO_ERP1 中的 A5 4BS，且只实现 A5-04-01 和 A5-02-05。EEP 类型不会在普通 ERP1 4BS 数据帧中携带，因此需由接入点配置选定。Teach-in、ERP2、1BS、VLD、安全报文解密、发送控制、串口直连、TCP 重连缓存及多接入点汇聚均未实现。发现和采集各自建立 TCP 连接并在有限时间内监听，网关必须允许多个客户端连接；真实网关兼容、实际传感器字段、端到端平台绑定及现场 RSSI 均待验。
