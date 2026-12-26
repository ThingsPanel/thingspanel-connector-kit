# ThingsPanel DLMS/COSEM 独立插件

通过 **Go 插件 → 本机 Python/Gurux 桥接 → TCP WRAPPER → DLMS/COSEM 电表**，真实建立 AARQ/AARE 会话并读取 OBIS。没有外部 JSON 数据服务。设备绑定、平台运行身份与 MQTT 上报沿用 SDK 运行层。

## 已支持范围

- 一个接入点对应一个 WRAPPER Server SAP/逻辑电表，LN 引用，None 或 Low 认证，只发起 AARQ、GET 与 RLRQ，不提供 SET、ACTION。
- `Discover` 建立会话并读取 `serial_obis`（Data class 1 / attribute 2），成功后才返回设备；不扫描网段、不伪造设备、不枚举全量 Association View。
- `Collect` 使用同一接入点配置重新读表号与 1～32 个配置点位。Data class 1 / attribute 2 直接读取；Register class 3 每次先读 attribute 3 的 scaler/unit，再读 attribute 2，由 Gurux 应用 `10^scaler`。
- 原始整数 `12345`、倍率 `-1`、单位代码 `30`（Wh）得到 `1234.5 Wh`。指标 key 应由用户按表的单位命名，插件不会擅自把 Wh 改成 kWh；单位代码不额外作为遥测字段上报。
- 数值、布尔、UTF-8 字符串可作为值；普通 octet-string 输出 `hex:...`，日期、数组、结构、null 拒绝。未缩放整数以 Go `json.Number` 保留，缩放数使用 Gurux/Python 浮点数。
- 支持 GET 分块续读，最多 256 次续块、整个调用累计最多 1 MiB 响应；TCP 分段通过按长度完整读取 WRAPPER 帧处理。

**不支持** HDLC-over-TCP、串口/光电头、IEC 62056-21 Mode E、SN、HLS、加密安全套件、Profile Generic、Extended Register、UDP、主动推送、写表和校时。TCP WRAPPER 与 HDLC-over-TCP 不能混用；仅有 TCP 转串口透明网关而没有 WRAPPER 转换时，不能直接接本插件。None/Low 的会话和 Low 密码未加密，应在设备所有者授权的受控链路上使用；需要加密会话的表计本版本不能接。

## 安装外置桥接与构建

本地需要 Go 1.22+、Python 3.10+。仅在本目录创建 `.venv`，不安装全局 Python 包：

```bash
cd connectors/dlms
sh scripts/install-bridge.sh
export DLMS_PYTHON="$PWD/.venv/bin/python"
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
go build -o dlms-connector .
```

Python 依赖固定 `gurux-dlms==1.0.191`，wheel/sdist 哈希都固定在 `bridge/requirements.txt`。插件把桥接源码嵌入 Go 二进制；移动二进制时只需保留目标环境的 Python/Gurux，并设置 `DLMS_PYTHON` 为目标环境的解释器绝对路径。CGO 关闭的 Go 可执行文件仍需要这个外置运行依赖。未设变量时使用 PATH 中的 `python3`，不会自动使用工作目录 `.venv`。

依赖离线准备（在有网络的环境执行一次）：

```bash
mkdir -p wheelhouse
.venv/bin/python -m pip download --no-deps --require-hashes \
  -r bridge/requirements.txt -d wheelhouse
# 将本目录和 wheelhouse 一起拷至离线机，先确保有 Python 与所需 Go 模块缓存。
sh scripts/install-bridge.sh --no-index --find-links "$PWD/wheelhouse"
# 预先缓存 Go 的依赖，便于之后 GOPROXY=off 离线验证。
go mod download
GOPROXY=off GOMAXPROCS=2 go test -p 2 ./...
```

源码和授权记录见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。使用前选择遵守 GPLv2 或取得适用的 Gurux 商业许可；本次没有取得商业许可。外置进程不是免除许可义务的办法。

## 接入配置

[examples/access-point.json](examples/access-point.json) 可以直接用于本地样本：

```json
{
  "source_id": "meter-room-A",
  "host": "127.0.0.1",
  "port": 14059,
  "client_address": 16,
  "server_address": 1,
  "authentication": "none",
  "serial_obis": "0.0.96.1.0.255",
  "timeout_ms": 10000,
  "points": [
    {"key": "import_energy_wh", "obis": "1.0.1.8.0.255", "class_id": 3}
  ]
}
```

`port` 默认 4059；示例模拟端口是 14059。OBIS 必须是六段规范十进制，且每段 0～255；`class_id` 只接受 1 或 3，点位固定读 attribute 2。表号 OBIS 必须是 Data class 1，可读、非空、最多 128 字节，且在该接入点的表计中唯一、长期不变。实际 OBIS、接口类别、读权限与 SAP 应由表计所有者或厂商提供，默认值不代表所有电表都支持。

Low 认证时设置 `"authentication":"low","password_env":"DLMS_METER_PASSWORD"`，由部署方将授权读密码注入 `DLMS_METER_PASSWORD` 环境变量。密码不放入接入点 JSON、命令参数、遥测或错误日志；不要在 `password_env` 中填密码。变量名只允许 DLMS_ 开头、_PASSWORD 结尾，中间使用大写字母、数字和下划线。变量名不同可以给不同接入点使用不同读密码；本版本只接受 UTF-8 密码，长度 1～64 字节。SDK 自己的平台 token 与电表密码无关。

稳定 ID 规则是 `dlms-<server_address>-<表号原始字节 SHA-256 的前 16 字节十六进制>`。相同表号和 Server SAP 在发现与采集之间得到相同 ID；IP/端口改变不会改变 ID，换表、改表号或改 Server SAP 会改变 ID。字符串与字节表号按相同 UTF-8/原始字节处理，整数表号按十进制文本处理。`source_id` 由通用 runtime 加入表单并用于平台设备编号隔离，驱动不自行添加 `source_id`；`Discover`、`Collect` 都不依赖 `remote_id`。采集再次读表号能防止换表后的读数被默默写给旧表绑定。

任一点位或倍率读取被拒绝、会话失败、空表号、非法帧、断流或超时，整个调用返回错误和空结果，不上报部分遥测或零值替代。`timeout_ms` 限制整个外部进程调用，包括连接、读表和关闭；通用 runtime 还设置了 15 秒采集上限，所以把此项调大不意味着平台每轮会等待更久。

## 不接硬件的离线复现

样本全部在本目录，安装依赖后无需互联网或外部设备。它是合成 DLMS 二进制样本，不是现场抓包。先在终端一启动只监听回环地址的样本电表：

```bash
python3 -B examples/replay_meter.py --port 14059
```

终端二运行插件；不提供后端和 MQTT 配置时，可检查表单、健康与发现：

```bash
export DLMS_PYTHON="$PWD/.venv/bin/python"
CONNECTOR_SERVICE_IDENTIFIER=dlms \
CONNECTOR_INSTANCE_ID=dlms-local \
CONNECTOR_LISTEN_ADDR=127.0.0.1:19001 \
./dlms-connector
```

终端三：

```bash
curl http://127.0.0.1:19001/health
curl http://127.0.0.1:19001/api/v1/form/config
curl -G http://127.0.0.1:19001/api/v1/plugin/device/list \
  --data-urlencode 'voucher@examples/access-point.json'
```

直接复现桥接读数（内部 JSON 只走本机 stdin；网络上是 WRAPPER/AARQ/GET 二进制）：

```bash
python3 -c 'import json; c=json.load(open("examples/access-point.json")); c.update(version=1,mode="collect"); print(json.dumps(c))' \
  | .venv/bin/python -B bridge/gurux_bridge.py
```

期望含 `"serial_hex":"54502d444c4d532d30303031"` 和 `"import_energy_wh":1234.5`。完整驱动与 SDK 发现测试无需另启样本进程，测试内部会启动临时回环端口的上游：

```bash
GOMAXPROCS=2 go test -p 2 -v ./...
```

测试覆盖实际 `Discover`/`Collect`、Register 倍率与零倍率、GET 分块续读、Data 的 uint64/布尔/字符串/浮点数、数字表号、稳定 ID、Low AARQ 密码字段、SDK 设备列表匹配、拒绝关联、拒绝读值、拒绝倍率、地址错误、断包、空表号、非标量、NaN、超时和取消；不以测试替代物理电表验收。

## 平台运行与安装材料

宿主机启动例（具体值由平台注入）：

```bash
export DLMS_PYTHON="$PWD/.venv/bin/python"
export CONNECTOR_SERVICE_IDENTIFIER=dlms
export CONNECTOR_INSTANCE_ID=dlms-1
export THINGSPANEL_BACKEND_URL=http://backend:9999
export TP_MQTT_BROKER=tcp://mosquitto:1883
export TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/dlms-runtime-token
./dlms-connector
```

运行层每 10 秒采集已绑定设备；无后端、MQTT、设备 token 时不会自行匿名上报。电表网络必须从插件容器/宿主机可达。`device-connector.yaml`、`plugin-catalog-entry.example.json` 是独立安装样例，镜像地址和零值 digest 需要发布方替换，当前没有部署或发布。

```bash
docker build -t registry.example.com/dlms-connector:1.0.0 .
```

Dockerfile 使用 Python 3.12 运行镜像并安装固定 Gurux，非 root 运行；同时保留 Gurux 对应 sdist。镜像构建与真实 arm64 运行仍需实际验证；本次 Go 的 arm64 检查只证明 Go 侧能交叉编译，不证明目标机已有正确 Python/Gurux。

## 需要现场验收

确认 WRAPPER/LN 与地址、授权读密码、真实表号对象、每个 OBIS 的 class 与单位、拒绝访问行为、慢链路下的轮询时间、断线重连和并发读取限制，再验证平台绑定后的真实 MQTT 上报。本次未接触外部电表，未验证厂商 Profile、串口、加密会话或长期性能。

## 本地真实 ThingsPanel 验收

独立电表模拟器、真实 voucher、固定预期遥测和统一 Alpine/ARM64 镜像所需的私有 Python/Gurux 运行依赖已放在 `live/`。启动及分工见 [live/NOTES.md](live/NOTES.md)，本地驱动验证结果见 `live/local-check.json`。资源中心安装、配置、发现、绑定及 MQTT 读回由总控统一执行，以总控写入的 `live/平台验收.json` 为准；本地协议测试不能替代平台验收。
