# IO-Link：ifm IoT Core 独立插件

通过 ifm 主站 **IoT 接口的真实 HTTP POST JSON `/getdatamulti` 服务**发现传感器并读取过程输入。支持原始十六进制数据、IODD 1.1 XML 的常用数值布局，以及按设备手册配置的标准位段映射。接入点配置在 Discover / Collect 中完全相同，不需要填 `remote_id`；平台 SDK/runtime 负责发现后的绑定和遥测发送。

## 接入范围

- 目标接口为 ifm **经典 IoT Core**，对照 AL1351、固件 3.1.x 手册中的接口实现。兼容其他提供同一路径/响应语义的主站需现场验证；未声称支持全部 ifm 型号或全部 IO-Link 主站。
- 端口 1..8 可选，默认 1..4。仅发现 `status=2`（OPERATE）的 IO-Link 设备；0、1、3 分别跳过。端口应已通过厂家工具配置为 IO-Link，本插件不改主站和传感器参数。
- 实现的是以太网主站上行读取，不是直接通过串口、USB 或 C/Q 线驱动 IO-Link 物理层。不写 PDOut、不执行 ISDU 参数写入，不处理 IO-Link Safety、无线和厂商私有 HTTP API。
- 已提供可执行驱动和同协议离线回放服务器；当前验收是离线 HTTP/TLS 回放，尚未连接真实主站。

## 本地构建和离线复现

以下命令均在 `connectors/io-link` 目录执行。需要 Go ≥1.22；本次使用 Go 1.26.2。首次下载 `go.mod` 依赖需要网络；依赖已缓存后，回放与测试不需联网。

```sh
./scripts/build.sh
# 终端一：只监听本机，提供真实 ifm 请求/响应形状的离线样本
./bin/ifm-replay -listen 127.0.0.1:18080 -fixture testdata/master.json
```

```sh
# 终端二：直接调用 Discover + Collect，不需要平台、不需要 MQTT
./bin/io-link probe testdata/access-manual.json
```

预期发现两个样本设备：Port 1 的 `counter=16909060`；Port 2 的 `temperature_c=24.2`、`output_1=true`、`output_2=false`。Port 3 断开、Port 4 为 PREOPERATE，均不会被发现。输出遥测以发现结果的 ID 为键。`testdata/master.json`、XML 和设备身份都是**自行构造的协议样本，不是实机抓包**；`03C9` 对应 24.2 °C 的位段计算与 ifm 官方例子一致，但样本设备身份和 IODD 并非该厂真实产品。

### 用 IODD XML 复现

先保持回放服务器运行，再生成包含本机绝对路径的配置：

```sh
python3 - <<'PY'
import json, pathlib
cfg = {"base_url": "http://127.0.0.1:18080/", "ports": [2],
       "decoders": [{"port": 2, "iodd_file": str(pathlib.Path("testdata/demo-IODD1.1.xml").resolve())}]}
pathlib.Path("testdata/access-iodd.local.json").write_text(json.dumps(cfg, indent=2))
PY
./bin/io-link probe testdata/access-iodd.local.json
```

IODD 输出 `pd_1=242`、`pd_2=false`、`pd_3=true`。数值保持设备原始值；本插件不自动推断工程量缩放。若要输出 `24.2 °C`，使用手工位段配置的 `scale: 0.1`，如 `testdata/access-manual.json`。XML 是解析器的最小样本，未经过 IODD Checker 认证。

## 实际接入点配置

最小配置只上报原始过程输入，不猜测传感器物理量：

```json
{
  "source_id": "plant-a-ifm-01",
  "base_url": "http://192.168.1.250/",
  "ports": [1, 2, 3, 4],
  "timeout_ms": 5000
}
```

- `source_id` 由公共 runtime 加入表单，用于平台编号隔离，绑定后保持固定。驱动自己的 Schema 不重复声明它。
- `base_url` 是可达的 IoT HTTP/HTTPS 接口完整地址；请根据设备网络配置填写端口和路径。示例地址不能证明设备现场地址。
- 启用安全模式时填 `username` / `password`，并使用 **HTTPS**。驱动将二者分别 Base64 编码放入 JSON `auth.user` / `auth.passwd`，遵循 ifm 协议；不会当成普通 HTTP Basic Auth。
- TLS 保持证书验证。自签证书应在运行环境配置信任，例如以只读方式挂载 CA，并在启动前设置 `SSL_CERT_FILE=/certs/ifm-ca.pem`；不提供跳过校验选项。回放服务器可用 `-tls-cert`、`-tls-key` 和 `IFM_REPLAY_USER` / `IFM_REPLAY_PASSWORD` 验证安全模式。
- HTTP 单次超时 100..30000 ms，默认 5000 ms；运行时另有采集总超时 15 秒，约每 10 秒启动一次采集。一个接入点每次采集通常两次 POST：读身份与过程值，再复查身份。

增加手工位段解析时，必须填写期望的 `vendor_id` / `device_id`、整个过程数据 `bit_length` 及 `fields`。身份不匹配会失败，避免热插拔后按旧布局解释新传感器。

```json
{
  "port": 2,
  "vendor_id": 65535,
  "device_id": 1001,
  "bit_length": 16,
  "fields": [
    {"name":"temperature_c","type":"IntegerT","bit_offset":2,"bit_length":14,"scale":0.1},
    {"name":"output_1","type":"BooleanT","bit_offset":0,"bit_length":1}
  ]
}
```

该对象放在接入点 `decoders` 数组中，示例身份仅供离线样本使用。**生产必须换成传感器实际 ID 和厂家布局，不能照抄。**

### IODD 与位段语义

| 项目 | 行为 |
| --- | --- |
| XML | IODD 1.1 namespace `http://www.io-link.com/IODD/2010/10`；本地绝对路径，最多 4 MiB，无网络下载、DTD 或外部实体 |
| 支持类型 | `UIntegerT` / `IntegerT` 1..64 位，`BooleanT` 1 位，`Float32T` 32 位；一个标量或一层平坦 `RecordT` |
| 类型引用 | 当前 XML 的 `DeviceFunction/DatatypeCollection` 内 `DatatypeRef` / `SimpleDatatypeRef`；外部标准类型不自动加载 |
| 字段编号 | IODD RecordItem 的 subindex 变成 `pd_1`、`pd_2` 等；标量为 `pd_value`。名称稳定，不依赖 XML 翻译文本 |
| 多/条件布局 | 多个 ProcessData 必须填 `process_data_id`；有条件的单布局同样要显式选择。操作者负责确认它与设备当前参数一致；插件不自动读条件变量 |
| 数值处理 | 按 IO-Link 网络字节顺序读取，bit 0 在最后一个字节最低位；有符号数作补码扩展；手工映射可做 `raw * scale + offset` |
| 长度/保护 | 过程输入 1..32 字节，必须与所选布局字节数吻合；越界、重叠、错误身份、未知类型、非有限浮点数直接报错 |
| JSON 精度 | 超出 ±(2^53−1) 的整数输出十进制字符串，禁止对其作浮点缩放，避免精度损失 |

不解析 ArrayT、StringT、OctetStringT、嵌套 RecordT、时间类型、自动单位换算、枚举文本或设备专有无效值哨兵。需要这些功能时，应先依据实际 IODD 扩展并补测。不能把可读取 IODD 子集等同于完整 IODD 实现或 IO-Link 认证。

原始与解析后的数据一起上报：`iol_pdin_hex`、`iol_pdin_bytes`、`iol_port`、`iol_status`、`iol_vendor_id`、`iol_device_id`、`iol_serial` 及自定义字段。自定义字段不能以 `iol_` 开头。未经布局配置时只有原始/身份字段。

### ID 与故障处理

远端 ID 是 `[主站序列号, 端口, vendorID, deviceID, 传感器序列号]` JSON 的 SHA-256，带 `ifm-iol-` 前缀。更改 URL 不影响它；换端口、换主站或更换有不同序列号的传感器会产生新 ID。主站序列号必需；传感器允许空序列号，但同端口同型号替换无法区分，发现描述会明确标注。

发现不依赖 PDIn 读取成功。采集任何活动端口出现错误码、无效 hex、错布局等问题时，整个接入点本轮返回错误，由 runtime 跳过发送，不返回局部成功。断开或非 OPERATE 端口不返回遥测，不伪造零值。公共 runtime 当前不会凭这一情况主动发送设备离线状态，需平台超时策略处理。

`getdatamulti` 为顺序读取，第二次身份检查能捕获可观察到的热插拔，但不能保证物理上的原子采样，也不能检测两次读取间完成的换出又换回。生产验收需包含热插拔和现场采样要求。

## 接入 ThingsPanel 与安装材料

保留独立 `go.mod`、`go.sum`、Dockerfile、`device-connector.yaml` 和 `plugin-catalog-entry.example.json`。目录内原有公共 runtime/reconcile 继续承担平台回调、绑定同步和 MQTT 发送；本次未修改它们的契约。

```sh
# 本机运行；后端、MQTT 地址及运行时身份由你的安装环境提供
CONNECTOR_SERVICE_IDENTIFIER=io-link \
CONNECTOR_INSTANCE_ID=io-link-1 \
CONNECTOR_LISTEN_ADDR=:9001 \
THINGSPANEL_BACKEND_URL=http://backend:9999 \
TP_MQTT_BROKER=tcp://mosquitto:1883 \
TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/plugin-token \
./bin/io-link
```

不要把接入点传感器配置放进平台设备的 `remote_id` 字段；平台从发现结果生成并保存该值。`probe` 不会与平台或 MQTT 连接。

```sh
# 仅构建本地镜像；不部署
# 以实际构建出的 digest/目标平台替换 catalog 中的全零占位值再安装
 docker build -t thingspanel/io-link:local .
# Linux ARM64 原生静态二进制
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOMAXPROCS=2 go build -p 2 -o bin/io-link-linux-arm64 .
```

用 IODD 的容器需只读挂载 XML 到配置中的绝对路径，并保证 nonroot UID 10001 可读，例如 `-v /actual/iodd:/iodd:ro`。Dockerfile 未内置任何真实传感器 IODD。镜像与 catalog 仍是安装材料，不代表已上传、发布或部署。

## 验证

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOMAXPROCS=2 go build -o /dev/null .
```

覆盖真实协议形状的 Discover/Collect、位顺序与负数、IODD 类型引用、TLS/请求体认证、错误身份/长度/类型、HTTP 和主站错误码、超时取消、重定向、响应体大小及热插拔。回放通过不能替代真实主站/传感器、现场网络、平台绑定与 MQTT 端到端验收。

## 官方依据与依赖

- [ifm AL1351 官方手册，80284129/04，固件 3.1.x](https://media.ifm.com/dam/01a0a273-35bb-7d4d-9373-0b1cc953aedc/Original/80284129_DE.pdf?contentdisposition=inline)：§9.2.1、§9.2.3、§9.2.7、§9.2.11、§9.2.14 与附录 IoT 服务。用于确认 HTTP JSON、认证、数据路径和 PDIn 格式。
- [IO-Link 官方 Interface and System Specification V1.1.4](https://io-link.com/fileadmin/user_upload/Downloads/Package_2024/IOL-Interface-Spec_10002_V114_Jun24.pdf)：附录 F 的整数、记录和位偏移定义；测试使用公开例子的 0x32F1 位图。
- [IO-Link 官方规格与 IODD XML Schema 下载入口](https://io-link.com/downloads)：实现限定 IODD 1.1 常用输入子集，不复制/分发厂商 IODD，不声称 XSD 完整验证。
- HTTP、TLS、JSON、XML 都复用 Go 成熟标准库。评估过 [nautilus IODD 包](https://pkg.go.dev/github.com/joyautomation/nautilus/iolink/iodd)，其近期版本尚不能作为本任务成熟度依据；本实现采用可审计的有限类型映射，不引入新的 IO-Link 第三方库。

精确依赖和许可见 [DEPENDENCIES.md](DEPENDENCIES.md)。
