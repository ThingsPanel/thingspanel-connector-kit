> 正式发包补充：当前支持显式远程只读桥接，完整协议、部署命令和测试见 [live/发包复核.md](live/发包复核.md)。`live/case.json` 已切换到独立 `live/sim.py` 服务，旧 fleetlab 进程内模拟已移除。下文本机 D-Bus 安装方式继续有效，关于“仅支持本机”的历史限制由本补充更新。

# Wi-SUN FAN：Silicon Labs wsbrd 接入

插件在边界路由器所在 Linux 主机上，通过原生 D-Bus 读取正在运行的 Silicon Labs `wsbrd`，发现边界路由器和 `Nodes` 中的节点，并按稳定 EUI-64 采集网络及射频信息。没有通用 HTTP JSON 中转，也不读取业务传感器数据。

## 实现边界

- 服务：`com.silabs.Wisun.BorderRouter`；对象：`/com/silabs/Wisun/BorderRouter`；接口同服务名。
- 只通过 `org.freedesktop.DBus.Properties.Get` 逐项读取白名单。不会调用配置、入网控制或密钥方法，也不使用会包含密钥的 `GetAll`。
- 以 **wsbrd v2.11** 的官方 D-Bus 文档及源代码为依据，Git 提交为 `cd6874cd829bade971258b721df513103127ed9b`。兼容旧版 `rssi` 的有符号整数形式，以及存在时的 `parent`、`ipv6` 字段；未宣称所有历史版本均已真机验证。
- 只连接文件系统 Unix socket，支持 system bus 和以具体 socket 路径指定的 user bus；不支持远程 TCP、抽象 Unix 地址、SSH 或浏览器 GUI。
- 每轮先解析并固定 wsbrd 的唯一服务所有者，避免进程重启时混读两个实例。各个属性不是原子快照。默认整轮 10 秒超时，覆盖连接、EXTERNAL 认证和所有读取；平台轮询另有 15 秒上限。
- wsbrd v2.11 的 `Nodes` 与 `RoutingGraph` 是不同属性。当前不读取 `RoutingGraph`，不把认证记录视为可达性，不凭 EUI-64 猜 IPv6，也不补全路由关系。节点不再出现在上游时，本轮不返回其遥测；运行框架不会因此主动发离线状态。

## Linux 安装和启动

先按 [Silicon Labs v2.11 安装指南](https://github.com/SiliconLabs/wisun-br-linux/blob/v2.11/README.md) 安装 wsbrd、匹配的 RCP 固件及 D-Bus 支持。这些是外部前提，本插件不安装或启动无线网络。启动命令示例（实际串口和网络配置由现场决定）：

```sh
sudo env DBUS_STARTER_BUS_TYPE=system wsbrd -F /etc/wsbrd.conf -u /dev/ttyACM0
```

确认插件运行账户能读取上游（以下均为只读诊断）：

```sh
busctl --system get-property com.silabs.Wisun.BorderRouter /com/silabs/Wisun/BorderRouter com.silabs.Wisun.BorderRouter HwAddress
busctl --system get-property com.silabs.Wisun.BorderRouter /com/silabs/Wisun/BorderRouter com.silabs.Wisun.BorderRouter WisunNetworkName
busctl --system get-property com.silabs.Wisun.BorderRouter /com/silabs/Wisun/BorderRouter com.silabs.Wisun.BorderRouter Nodes
```

从本目录构建独立模块。源码声明 Go 1.22，现有 Paho v1.5.0 依赖要求 Go 1.20+；本次使用 Go 1.26.2 验证。

```sh
go mod download
CGO_ENABLED=0 go build -trimpath -o wisun-connector .
# 跨编译给 Linux ARM64 主机时使用：
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o wisun-connector .
```

`install/connector.env.example` 是运行环境模板。使用安装器分配的实例编号、后台地址、MQTT 地址和运行身份；将配置保存为本地 `connector.env` 后启动：

```sh
set -a
. ./connector.env
set +a
./wisun-connector
curl http://127.0.0.1:9001/health
```

生产常驻可参考 `install/wisun-connector.service`：二进制放 `/opt/thingspanel-wisun/wisun-connector`，环境文件和 token 分别放 `/etc/thingspanel-wisun/connector.env` 与 `/etc/thingspanel-wisun/runtime-token`，账户名为 `thingspanel-wisun`。模板未自动安装；需要管理员按现场路径安装、赋予账户读取 token 与 D-Bus 的权限，再启动服务。

如果上游策略拒绝该账户，可由管理员评审 `install/dbus-read.conf.example`，作为系统 D-Bus 配置的补充读取授权。该规则只补充允许 `Properties.Get`，不会撤销系统其他已有授权。系统服务模板启用了 `ProtectHome`；若使用 home 目录下的自定义 socket，需要按实际位置调整。

容器构建和启动示例（在已运行 wsbrd 的 Linux 主机执行）：

```sh
docker build -t thingspanel-wisun:1.0.0 .
docker run --rm --name thingspanel-wisun \
  --user "$(id -u):$(id -g)" \
  --env-file ./connector.env \
  -v /run/dbus:/run/dbus:ro \
  -v /etc/thingspanel-wisun/runtime-token:/etc/thingspanel-wisun/runtime-token:ro \
  -p 9001:9001 thingspanel-wisun:1.0.0
```

容器 UID 必须对应主机上拥有 D-Bus 读取权限的账户；socket 所在目录挂载保持路径一致。镜像不含 wsbrd、RCP、libsystemd 或 `busctl`；驱动是纯 Go，运行时无需 C 库。镜像保留第三方许可证。

## ThingsPanel 接入点

参考 `examples/access-point.json`，在平台创建服务接入点，填入：

| 配置 | 含义 |
| --- | --- |
| `source_id` | 由共用运行框架加入表单；每个来源保持唯一，绑定后固定 |
| `bus_socket` | 默认为 `/run/dbus/system_bus_socket`；user bus 可填 `/run/user/1000/bus` 等实际路径 |
| `timeout_seconds` | 1–60 的整数，默认 10；平台遥测轮询的 15 秒上限仍有效 |

发现和采集都接收同一接入点配置，均不要求 `remote_id`。驱动 ID 为 `eui64:` 加 16 位小写十六进制，例如 `eui64:0011223344556601`。列表顺序、网络名和 IPv6 变化不改变该 ID。边界路由器以 `HwAddress` 作为同格式 ID，独立出现，即使 `Nodes` 为空也可读取网络信息。共用运行框架按 `source_id + remote_id` 生成平台设备编号，保存绑定、获取设备 MQTT 凭据并上报。

访问发现接口的本机示例：

```sh
curl --get --data-urlencode voucher@examples/access-point.json \
  --data-urlencode page=1 --data-urlencode page_size=10 \
  http://127.0.0.1:9001/api/v1/plugin/device/list
```

`device-connector.yaml` 与 `plugin-catalog-entry.example.json` 保留安装目录模板，镜像地址为占位值，需换成实际构建发布的镜像。本次没有发布或安装插件。

## 遥测与错误处理

边界路由器：`eui64`、`is_border_router`、`network_name`、`pan_id`、`node_count`（本轮 Nodes 中除 BR 的记录数，包含未认证记录）、`neighbor_count`（除 BR 外，明确 `is_neighbor=true` 的数量）。可选网络字段为 `network_size`、`regulatory_domain`、`operating_mode`、`operating_class`、`phy_mode_id`、`channel_plan_id`、`fan_version`；上游不支持时不补零。

节点：上游存在时返回 `node_role`、`is_authenticated`、`is_neighbor`、`rssi_raw`、`rssi_dbm`、`lqi`、`rsl`、`rsl_adv`、`phy_modes`、`mdr_cmd_capable`、`eapol_target`。其中 v2.11 的字节型 RSSI 按上游实现减 174 得到 dBm，旧版整数型直接作为 dBm；RSL 单位 dBm。`phy_modes` 输出 JSON 数字数组。旧版 `parent` 输出为 `parent_eui64`，旧版 `ipv6` 输出字符串数组。没有的节点指标不捏造；未知属性不透传。

必需属性是 `HwAddress`、`Nodes`、`WisunNetworkName`、`WisunPanId`。可选网络属性仅在上游明确返回 `UnknownProperty` 时省略；权限错误、错误类型、重复/错误长度 EUI-64、错误 IPv6 长度都会让本轮失败，不上报半份数据。既有运行框架会在下一轮重试，日志不会打印接入点凭据。

## 离线复现与检查

`testdata/wsbrd-v2.11.json` 是依据官方契约构造的样本，**不是实际设备采集记录**。测试启动本目录临时 Unix socket，完成 EXTERNAL 握手和 D-Bus 二进制方法/Variant 收发，再让真实 `Discover`、`Collect` 与 SDK 设备列表流程读取它；不替换驱动连接函数，不依赖本机 dbus-daemon，不触碰无线网络。首次下载 Go 依赖后可断网复现：

```sh
GOPROXY=off GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go test -race -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

覆盖现代/旧版字段、稳定 ID、SDK 绑定编号、空网络和消失节点、未知字段过滤、认证拒绝、服务不存在、权限错误、必需属性缺失、坏类型/地址/重复节点以及认证/读取阶段取消。物理 RCP、真实 wsbrd 系统策略、真实平台 MQTT 上报及长期运行仍需现场验收。

## 依赖、许可与官方依据

| 依赖 | 固定版本 | 许可/状态 |
| --- | --- | --- |
| `github.com/godbus/dbus/v5` | v5.1.0 | BSD-2-Clause，新增协议库，许可证随附 |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 既有依赖；该 tag 的 `LICENSE` URL 返回 404，许可需主项目确认 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | 既有依赖，EPL-2.0 / EDL-1.0，按上游 LICENSE |
| `github.com/gorilla/websocket` | v1.5.3 | 既有间接依赖，BSD-2-Clause |
| `golang.org/x/net` / `golang.org/x/sync` | v0.27.0 / v0.7.0 | 既有间接依赖，BSD-3-Clause |
| 外部 wsbrd | v2.11，提交见上文 | 不随插件分发；Silicon Labs MSLA，原 ARM/Pelion 部分 Apache-2.0，详见上游 LICENSE |

依赖由本目录独立 `go.mod` / `go.sum` 锁定，许可副本见 `licenses/`。`go list -m all` 还可列出 x/net 模块图中的 x/crypto v0.25.0、x/sys v0.22.0、x/term v0.22.0、x/text v0.16.0；它们不是本驱动新增的协议实现。

- [wsbrd v2.11 D-Bus 契约](https://github.com/SiliconLabs/wisun-br-linux/blob/v2.11/DBUS.md)
- [wsbrd v2.11 D-Bus 实现：节点类型、RSSI 与属性签名](https://github.com/SiliconLabs/wisun-br-linux/blob/v2.11/app_wsbrd/app/dbus.c)
- [wsbrd v2.11 RSSI 归一化常量](https://github.com/SiliconLabs/wisun-br-linux/blob/v2.11/common/specs/ws.h)
- [Silicon Labs 边界路由器入门](https://docs.silabs.com/wisun/2.11.1/wisun-linux-border-router/wsbrd-getting-started)
- [wsbrd 许可](https://github.com/SiliconLabs/wisun-br-linux/blob/v2.11/LICENSE)
- [godbus v5.1.0 文档](https://pkg.go.dev/github.com/godbus/dbus/v5@v5.1.0)、[许可](https://github.com/godbus/dbus/blob/v5.1.0/LICENSE)
- [ThingsPanel SDK v1.1.0 运行契约](https://github.com/thingspanel/device-connector-sdk-go/blob/v1.1.0/README.md)
