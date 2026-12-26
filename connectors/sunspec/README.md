# ThingsPanel SunSpec Modbus TCP 插件

通过真实 Modbus TCP FC03 读取 `SunS` 标识、Common 模型和后续模型链；应用比例因子并省略未实现值。接入点对应一个明确的主机、端口、Unit ID。SDK/runtime 负责平台发现列表、绑定、凭证及 MQTT 上报，驱动只实现 `Schema`、`Discover`、`Collect`。

## 已实现的范围

| 模型 | 内容 |
| --- | --- |
| 1 | Common：厂家、型号、版本、序列号、地址；支持长度 65/66 |
| 101/102/103 | 单相、分相、三相逆变器，整数和比例因子 |
| 111/112/113 | 对应逆变器，IEEE 754 float32 |
| 201/202/203 | 单相、分相、三相电表，整数和比例因子 |
| 211/212/213 | 对应电表，IEEE 754 float32 |

模型定义来自 SunSpec 官方仓库，固定到 `90b4a331dcca1d6eac69c1bead952fddcc5852e0`，原始文件存于 `models/` 并嵌入程序。运行期间不下载定义。按设备公布的 `ID,L` 前进，未知模型跳过且在发现描述中列出；只含 Common 或未知模型时明确报错。相同模型多次出现可分别输出。

这是只读实现，支持普通 Modbus TCP，不包含 RTU/串口、TLS/Secure SunSpec、设备控制、设备写入、IP/Unit ID 网段扫描，以及 700 系列、储能和带重复分组的模型。没有进行 SunSpec 认证或硬件互通验收。

## 接入点配置

在平台的接入点表单填写：

```json
{
  "source_id": "solar-site-a-unit-1",
  "host": "192.0.2.10",
  "port": 502,
  "unit_id": 1,
  "base_address": -1,
  "timeout_ms": 3000,
  "max_registers": 125
}
```

上面 IP 为文档示例，需替换成实际设备地址。`source_id` 由 runtime 加到表单，用于隔离不同接入点，绑定后保持不变；驱动不添加该字段。驱动不要求 `remote_id`。`host` 必填，只写主机名或裸 IPv4/IPv6，端口使用独立字段；其余字段省略时使用上例默认值。

- `unit_id`：1–255，不使用广播地址 0。TCP 转串口网关是否允许 248–255 取决于网关；常见串口从站为 1–247。
- `base_address`：**Modbus 报文的零基地址**。默认 `-1` 按 `40000 → 0 → 50000` 查找 `0x5375,0x6e53`；例如手册 1 基编号 40001 通常对应本配置 40000。指定值时只查该地址。候选地址返回 Modbus 异常 02/03 时继续探测；网络错误和其他异常立即报错。
- `timeout_ms`：100–30000，约束连接及每次请求；同时尊重调用者的上下文截止时间。取消立即关闭本次连接。runtime 的采集调用另有 15 秒总时限。
- `max_registers`：1–125，较小值可适应只允许短报文的设备。大模型自动拆分读取。

每次发现、采集都重新连接并扫描模型链，不缓存地址或比例因子。最多扫描 128 个模型项，必须有 `0xffff,0` 结束标记。已知模型长度不足、越界、错误报文、读失败均返回错误，不返回部分遥测；未知模型不尝试解释其数据。

## 设备 ID 和遥测

`Discover` 返回稳定 ID `unit-<unit_id>`，例如 `unit-1`；`Collect` 以同样 ID 为外层键。主机、序列号和实时值变化不会改变该 ID。跨接入点的唯一性由 runtime 的 `source_id` 隔离，避免序列号空白或重复导致冲突。同接入点更改 Unit ID 会更换设备身份；保持 Unit ID 替换硬件会保留逻辑身份。

字段名为 `m<模型ID>_<该模型出现序号>_<官方点名>`：

```json
{
  "unit-1": {
    "m1_1_SN": "FIXTURE-001",
    "m101_1_W": -234.5,
    "m101_1_WH": 123456780,
    "m101_2_W": 1000,
    "m111_1_W": 456.25,
    "m203_1_W": -1234,
    "m213_1_W": 789.5
  }
}
```

完整离线预期见 `testdata/expected-telemetry.json`。点名与单位对应官方模型（如 W 为瓦、WH 为瓦时、Hz 为赫兹，PF 的 Pct 保留百分数单位）；不改换单位。比例计算为 `raw × 10^SF`，SF 必须在 -10…10 内。SF 本身不作为测量上报。

`int16/sunssf=0x8000`、`uint16/enum16=0xffff`、`bitfield32=0xffffffff`、`acc32=0`、空字符串和浮点 NaN/Inf 均省略。关联 SF 未实现或越界时，相关测量也省略；有效的普通零值和零事件位图保留。枚举、事件位图上报原数值，字符串按高字节优先解码并去掉 NUL 尾部。不会补零、伪造数据或把缺失值换成正常读数。原始数值最多为 32 位整数或 float32；遥测使用 float64 数值，比例换算可能产生浮点舍入，特别大的缩放后累加值不能保证整数精度。

读取多个请求不保证同一时刻的硬件快照。若设备重排相同模型的实例，出现序号所代表的测点也可能变化，需要重新核对平台属性映射。已知模型多出的尾部寄存器忽略，但按设备声明长度推进模型链。

## 不接硬件的完整复现

需要 Go（模块声明 1.22；本次实测 Go 1.26.2）。首次构建需访问 Go 模块源下载 `go.sum` 锁定的依赖，依赖缓存齐备后样本和测试可断网运行。

在本目录打开终端 A：

```sh
go mod download
go run ./cmd/simulator -listen 127.0.0.1:15020 -fixture testdata/sunspec-registers.json
```

另一个终端在同目录执行：

```sh
go run . -probe-config testdata/access-point.json
```

探测命令直接运行生产驱动的 `Discover` 与 `Collect`，输出设备和遥测后退出，不要求平台/MQTT 凭证。样本服务是真实 MBAP/FC03 TCP 服务，驱动不读取样本 JSON，也没有 HTTP/通用 JSON 数据桥接接口。按 Ctrl+C 停止样本服务。

`testdata/sunspec-registers.json` 是明确标记的**人工合成离线寄存器样本**，不是现场抓包。476 个寄存器包含 Common、一个未知厂商模型、两份 101、111、203、213，覆盖负数、正负比例、32 位累加量、合法零及各种未实现值；整数以十进制保存，按高字在前编码到 Modbus 响应。`expected-telemetry.json` 为完整预期输出。

## 安装与平台运行

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o sunspec-connector .
```

将二进制放到运行平台后，通过现有安装流程注入下列环境变量。runtime 通过 SDK 与平台对接，普通运行不传 `-probe-config`：

```sh
CONNECTOR_SERVICE_IDENTIFIER=sunspec \
CONNECTOR_INSTANCE_ID=sunspec-1 \
CONNECTOR_LISTEN_ADDR=:9001 \
THINGSPANEL_BACKEND_URL=http://backend:9999 \
TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/plugin-runtime-token \
TP_MQTT_BROKER=tcp://mosquitto:1883 \
./sunspec-connector
```

`TP_PLUGIN_RUNTIME_TOKEN_FILE` 指向安装器提供的真实只读凭证文件，不能用样例字符串替代。可用 `TP_PLUGIN_RUNTIME_TOKEN` 替代文件。设备 MQTT token 由平台绑定流程提供。

本目录保留 `Dockerfile`、`device-connector.yaml`、`plugin-catalog-entry.example.json`。镜像构建示例：

```sh
docker build --platform linux/arm64 -t your-registry/sunspec-connector:1.0.0 .
```

发布时替换清单的 `registry.example.com`、目录条目的全零镜像摘要、后端/MQTT 地址，按现有平台安装器流程登记真实镜像；这些是安装材料模板，未构建、推送、安装或部署镜像。健康检查为 `/health`，默认 HTTP 端口 9001。镜像携带 `/licenses` 的第三方许可文件。

## 验证命令

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

测试在回环 TCP 上模拟上游，实际调用两个驱动入口，还经 SDK `ListDevices` 验证发现映射：覆盖全部 12 个测量模型、65/66 Common、三种标准基址、Unit 126、1/16/23 寄存器拆包、重复模型、负比例、未实现/越界 SF、NaN/Inf、未知模型、模型链缺失/越界/上限、报文长度/事务号/协议号/Unit/功能码/字节数错误、Modbus 异常、超时及取消。测试不访问外部设备。原有绑定生命周期测试保留。

## 官方参考与依赖

- [SunSpec 官方规范入口](https://sunspec.org/specifications/)
- [SunSpec Device Information Model Specification 1.2.1](https://sunspec.org/wp-content/uploads/2025/01/SunSpec-Device-Information-Model-Specificiation-V1-2-1.pdf)：模型链、FC03、类型、比例和未实现值。
- [SunSpec 官方模型固定版本](https://github.com/sunspec/models/tree/90b4a331dcca1d6eac69c1bead952fddcc5852e0/json)：具体字段布局；原件、来源与摘要见 `models/`。
- [goburrow/modbus v0.1.0](https://github.com/goburrow/modbus/tree/v0.1.0)：成熟的 Modbus 编解码、事务/协议/Unit 校验、异常处理。通过 `NewClient2` 接入支持上下文取消及长度边界的本地 TCP transport，只调用 FC03。

| 依赖 | 固定版本 | 许可/说明 |
| --- | --- | --- |
| github.com/goburrow/modbus | v0.1.0 | BSD-3-Clause |
| github.com/goburrow/serial | v0.1.0 | BSD-3-Clause；Modbus 库的间接依赖，插件不启用串口 |
| SunSpec 官方模型定义 | commit 90b4a331… | Apache-2.0；`models/LICENSE`，未修改 JSON |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 沿用初始模块版本；下载的模块包未包含 LICENSE，未据此认定许可，分发前由主项目确认 |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0 双许可，沿用 runtime 依赖 |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause，间接依赖 |
| golang.org/x/net | v0.27.0 | BSD-3-Clause，间接依赖 |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause，间接依赖 |

除 SDK 模块中未提供的许可外，上表第三方许可副本存于 `licenses/`。所有 Go 依赖固定在独立 `go.mod/go.sum`。当前结果证明本地真实 Modbus TCP 链路和交叉编译可用；真实逆变器/电表、网关行为、平台端到端上报、长时稳定运行仍待验收。
