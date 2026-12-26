# ThingsPanel IEEE 2030.5 连接器

本连接器从配置的 IEEE 2030.5 服务端读取 SEP XML，通过 `DERList` 枚举 DER，并读取每台设备的 `DERStatus` 资源。适用于能通过 HTTP 或 HTTPS 暴露标准 SEP XML 资源的服务端。

## 接入范围

- `Discover` 对 `DERList` 发起 GET。每个 DER 的稳定 ID 优先取 `mRID`，缺少时使用 DER 的 `href`。设备名优先取 `description`。
- `Collect` 重新读取 DER 列表，沿 `DERStatusLink` GET 状态。若列表项没有内嵌状态链接，会先 GET 对应 DER 资源查找链接。
- 输出 `readingTime`、`alarmStatus`、`genConnectStatus`、`inverterStatus` 中服务端实际提供的字段。数值按 XML 原值输出，不进行单位换算或状态语义翻译。
- HTTP Basic 认证可选。HTTPS 可使用系统 CA、额外 CA PEM，或客户端证书和私钥进行双向 TLS。
- ThingsPanel SDK 负责设备绑定与遥测上报。本连接器只读资源，不发送 DER 控制命令。

实现依据 IEEE 2030.5-2018/CSIP v2.0 的 DERList 和 DERStatus XML 形态，兼容 `urn:ieee:std:2030.5:ns` 与常见旧式 `http://ieee.org/2030.5` 命名空间。IEEE 已发布 2030.5-2023，本实现尚未按 2023 版做一致性认证。

目前只接受 UTF-8 XML，不实现 EXI。未覆盖服务端专有认证/签名、订阅推送、分页令牌和 `AssociatedUsagePoint` 电表数据。实际服务端可能有不同的资源根路径或字段扩展，需针对其 SEP 实现做联调。

## 接入点配置

| 字段 | 必需 | 说明 |
| --- | --- | --- |
| `base_url` | 是 | HTTP(S) 服务地址，例如 `https://sep.example.com` |
| `der_list_path` | 否 | DERList 路径，默认 `/edev/1/der`。绝对路径相对于主机根目录 |
| `username` / `password` | 否 | HTTP Basic 凭据 |
| `timeout_seconds` | 否 | 单次请求超时，默认 10 秒，允许 1 到 120 秒 |
| `ca_cert_pem` | 否 | 额外受信任 CA 证书 PEM |
| `client_cert_pem` / `client_key_pem` | 否 | TLS 客户端证书与密钥，必须成对提供 |
| `insecure_skip_verify` | 否 | 跳过 TLS 服务端证书验证，默认 false。仅用于隔离测试 |
| `source_id` | 由运行时表单维护 | 不同接入点填写不同值并保持固定，用于平台设备编号隔离 |

示例配置：

```json
{
  "base_url": "https://sep.example.com",
  "der_list_path": "/sep2/edev/1/der",
  "username": "operator",
  "password": "从安全配置中注入",
  "timeout_seconds": 10,
  "ca_cert_pem": "-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----"
}
```

## 开发与验证

此目录是独立 Go module。离线样本位于 `testdata/`，测试使用本机 `httptest` 服务，不访问外部设备或服务端。

```sh
cd connectors/ieee2030-5
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

本地启动 SDK HTTP 服务的基本命令如下。正式运行时由 ThingsPanel 安装器提供运行时身份和 MQTT 地址。

```sh
CONNECTOR_SERVICE_IDENTIFIER=ieee2030-5 \
CONNECTOR_INSTANCE_ID=local-dev \
TP_MQTT_BROKER=tcp://127.0.0.1:1883 \
go run .
```

已有的 `Dockerfile` 可从本目录构建容器镜像：

```sh
docker build -t ieee2030-5-connector:local .
```

## 协议资料

- [IEEE SA IEEE 2030.5 标准页](https://standards.ieee.org/ieee/2030.5/5897/)，列明 2018 版及其被 2023 版取代的信息。
- [IEEE 2030.5-2018 DER function set 参考条目](https://ieee203052018.kayzhao.com/2030_files/part81.htm)，说明 DER 与 DERStatus 资源关系。
- [CSIP Smart Inverter Implementation Guide v2.0](https://energypedia.info/images/f/fd/022_Common_Smart_Inverter_8_Profile_9_IEEE_2030.5_Implementation_Guide_for_Smart_Inverters.pdf)，示例展示 DERList 中的 `DERStatusLink` 和 DERStatus XML 字段。
- [EPRI IEEE 2030.5 Client](https://github.com/epri-dev/IEEE-2030.5-Client)，成熟的 C 语言客户端，包含协议 XML schema 与 DER 客户端示例。本连接器没有链接该项目，解析通过 Go 标准库完成。

## 依赖与许可

驱动没有新增第三方协议库，使用 Go `encoding/xml`、`net/http` 与 `crypto/tls`。模块保留原有的 ThingsPanel SDK `github.com/thingspanel/device-connector-sdk-go v1.1.0` 和 MQTT 上报依赖 `github.com/eclipse/paho.mqtt.golang v1.5.0`。间接依赖版本由 `go.mod`/`go.sum` 锁定。Paho v1.5.0 采用 EPL-2.0/EDL-1.0 双重许可，Gorilla WebSocket v1.5.3 采用 BSD-2-Clause，`golang.org/x/net` v0.27.0 与 `golang.org/x/sync` v0.7.0 采用 BSD-3-Clause。它们的模块源码包包含许可证文件。SDK v1.1.0 下载模块目录没有随包提供 LICENSE 文件，分发前应向 SDK 上游确认其许可文本。
