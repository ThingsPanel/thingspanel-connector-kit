# ThingsPanel DALI-2 连接器

本连接器通过 TCP 连接 [daliserver](https://github.com/onitake/daliserver)，由 daliserver 使用 Tridonic DALI USB 适配器访问 DALI 总线。连接器扫描控制齿轮短地址，并读取 IEC 62386-102 的 Query Status 与 Query Actual Level。它不提供灯具控制写命令。

## 接入范围

- 通过 daliserver v2 四字节协议访问一个 DALI 总线，默认 TCP 端口为 `55825`。
- 扫描短地址 `0..63`，发现响应 Query Status 的控制齿轮。设备 ID 固定为 `short-00` 至 `short-63`。
- 遥测包含 DALI Query Status 标志位、短地址，以及控制齿轮支持响应时的实际亮度原始值和百分比。
- 不发现 DALI-2 输入设备实例，不读取 D4i 能耗/诊断内存，不写灯光控制命令，也不承诺特定灯具固件一定支持 Query Actual Level。
- daliserver 项目说明当前适配 Tridonic DALI USB。其他 USB/串口接口不可直接假定兼容。

## 安装与启动

在能够连接 DALI USB 适配器的 Linux 主机上安装并启动 daliserver。项目 README 提供 Debian/Ubuntu 编译依赖和安装流程。比如从源码构建

```sh
git clone https://github.com/onitake/daliserver.git
cd daliserver
autoreconf -i
./configure
make
./src/daliserver
```

若构建产物不在 `./src/daliserver`，按本机 `make install` 位置启动。daliserver 默认监听 `127.0.0.1:55825`。连接器容器和 daliserver 不在同一主机时，需要让 daliserver 监听容器可达的受控网络接口，并设置防火墙限制。daliserver 原生协议没有认证或加密，不要直接暴露到不可信网络。

构建连接器

```sh
cd connectors/dali2
GOMAXPROCS=2 go test -p 2 ./...
go build -o dali2-connector .
```

容器/平台运行时沿用 ThingsPanel Device Connector SDK 配置。DALI 接入点表单参数如下

| 字段 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `bridge_host` | 是 | 无 | daliserver 主机名或 IP |
| `bridge_port` | 否 | `55825` | daliserver TCP 端口 |
| `source_id` | 是 | 无 | 稳定的接入点编号，用于设备编号作用域 |
| `timeout_ms` | 否 | `1200` | 每条 DALI 请求的连接/读写超时，范围 100–10000 |
| `max_short_address` | 否 | `63` | 扫描上限，范围 0–63，可用于小范围验证 |

ThingsPanel 绑定发现结果后，平台负责服务配置、设备绑定和 MQTT 上报。不要把 `source_id` 在绑定后改成另一个值，否则平台设备编号会改变。

## 离线样本与测试

`testdata/daliserver-v2-sample.md` 记录可人工核对的请求/响应帧。`driver_test.go` 启动本地 TCP 假 daliserver，只复现真实协议边界，不连接设备；它验证短地址编码、发现、状态位、实际亮度、无效配置、坏帧和传输失败。该测试不能代替 USB 适配器、总线布线和真实灯具验收。

运行检查

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 参考和许可证

- [DALI Alliance DALI-2 与 DALI v1 对比](https://www.dali-alliance.org/dali2/comparison.html)，说明 DALI 由 IEC 62386 多部分标准定义，DALI-2 覆盖控制齿轮、控制设备等范围。
- [DALI Alliance FAQ](https://www.dali-alliance.org/about-us/faqs.html)，说明 DALI-2 对控制设备的支持范围。
- [python-dali](https://github.com/sde1000/python-dali)，成熟 Python DALI 协议库，当前上游要求 Python 3.10+，LGPL-3.0-or-later。此连接器没有将其作为运行时依赖。
- [daliserver](https://github.com/onitake/daliserver)，本连接器采用其 README 记录的 v2 TCP 帧格式。上游仓库标明 BSD-2-Clause。其硬件实现针对 Tridonic DALI USB 适配器。

Go 连接器直接依赖 ThingsPanel Device Connector SDK `v1.1.0` 与 Eclipse Paho MQTT `v1.5.0`。传递依赖包括 Gorilla WebSocket `v1.5.3`、`golang.org/x/net v0.27.0` 和 `golang.org/x/sync v0.7.0`，精确版本与校验和记录在 `go.mod`/`go.sum`。Paho 上游标注 EPL-2.0/EDL-1.0，Gorilla WebSocket 与 `golang.org/x/*` 上游使用 BSD 许可。SDK 模块缓存中没有随模块提供的 LICENSE 文件，需由发行方确认其许可证。安装前仍应按组织依赖治理流程复核完整传递依赖和许可证。

## 尚待验证

当前环境没有连接真实 DALI 总线。需在目标环境验证 daliserver 适配器权限、总线时序、至少一种控制齿轮的状态/亮度应答、扫描耗时、ThingsPanel 绑定及 MQTT 遥测。daliserver README 记载的设备支持范围有限，其他总线适配器需单独验证兼容性。
