# ThingsPanel DL/T 698.45 透明 TCP 读表驱动

该驱动对一个已可达的 TCP 接入点发送明文 GET-Request-Normal，读取配置的 OAD，并把 GET-Response-Normal 中的值交给 ThingsPanel。当前帧实现针对 DL/T 698.45—2017 的无分帧读路径。DL/T 698.45—2026 于 2026-12-26 实施并替代 2017 版，因此本驱动当前不能宣称符合 2026 版。

## 配置

```json
{
  "host": "192.0.2.10",
  "port": 4059,
  "server_address": "000000000001",
  "logical_address": 0,
  "client_address": 0,
  "timeout_ms": 3000,
  "points": [
    { "name": "active_power", "oad": "00100200", "scale": 0.1 },
    { "name": "forward_energy", "oad": "00100201", "scale": 1 }
  ]
}
```

`server_address` 是 6 字节十六进制地址，按透明 TCP 线上字节顺序写入。`logical_address` 范围为 0–7。驱动每个点建立一次 TCP 连接，发起单个 GET-Normal，再关闭连接。`Discover` 用第一个 OAD 做实际探测，设备稳定 ID 为 `dlt698-<server_address>`。`Collect` 返回同一个 ID 下各点名称和值，SDK 负责绑定与上报。

当前支持 GET-Normal 成功结果的 A-XDR `boolean`、`double-long`、`double-long-unsigned`、`integer`、`long`、`unsigned`、`long-unsigned`、`long64`、`long64-unsigned`、`enum`、`octet-string` 和 `null`。数值倍率仅用于数值点。响应中若有 DAR 错误、跟随上报、未知数据类型、分帧数据或任一帧校验失败，采集会返回错误。

## 构建与运行

在此目录执行：

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ./dlt698 .
```

ThingsPanel 管理运行时需要 `TP_PLUGIN_SERVICE_IDENTIFIER=dlt698`、`CONNECTOR_INSTANCE_ID`、`THINGSPANEL_BACKEND_URL`、`TP_PLUGIN_RUNTIME_TOKEN` 和 `TP_MQTT_BROKER`。本地仅有前两项时可编译，但 SDK 无法完成平台心跳。容器镜像可在本目录构建：

```sh
docker build -t dlt698-connector:1.0.0 .
```

设备本身的 TCP 网络连通性、地址字节顺序和 OAD 要由现场接入资料确认。驱动不探测网段、不访问外部设备，离线测试只使用本机 TCP listener。

## 版本和范围

- 支持明文、点对点、已可达透明 TCP 通道上的单 OAD GET-Normal。无需也不会伪造登录、认证、MAC、安全关联或密钥字段。
- 当前帧布局按 DL/T 698.45—2017 实现。2026 版增加管理域及其他协议能力，需另行对照标准更新并做真实终端互操作测试。
- 没有实物电表或上游网关抓包，因此离线 fixture 是可复现的协议帧样本，不是现场采集记录。
- 不覆盖串口/RS-485、电表地址扫描、多 OAD 单报文、GET-List/记录读取、分帧、加密、安全认证、重连策略或 2026 版兼容性。

## 依赖及许可

| 模块 | 版本 | 用途 | 许可核对 |
| --- | --- | --- | --- |
| `github.com/thingspanel/device-connector-sdk-go` | `v1.1.0` | ThingsPanel SDK、HTTP/MQTT 运行时契约 | 已下载模块无 LICENSE 文件，需由 SDK 发布方确认许可 |
| `github.com/eclipse/paho.mqtt.golang` | `v1.5.0` | MQTT telemetry 上报 | EPL-2.0 / EDL-1.0，随模块 LICENSE 提供 |
| `github.com/gorilla/websocket` | `v1.5.3` | SDK 间接依赖 | BSD-2-Clause |
| `golang.org/x/net` | `v0.27.0` | SDK 间接依赖 | BSD-3-Clause |
| `golang.org/x/sync` | `v0.7.0` | SDK 间接依赖 | BSD-3-Clause |

DL/T 698.45 开源 Go 库 `github.com/vedrlabs/go-dlt698-45` v0.0.1 标注 Apache-2.0，但其 `go.mod` 要求 Go 1.25，与该插件 Go 1.22 模块基线不一致，故驱动未依赖它；本目录自行实现并测试限定范围内的帧编码/解码。

## 参考

- [全国标准信息公共服务平台：DL/T 698.45-2017](https://std.samr.gov.cn/hb/search/stdHBDetailedCNF?id=8B1827F24DEEBB19E05397BE0A0AB44A)
- [DL/T 698.45-2017 官方范围说明（国家能源局政府信息公开 PDF）](https://zfxxgk.nea.gov.cn/auto83/201807/P020180720489961914807.pdf)
- [DL/T 698.45—2026 标准文本（标准信息公共服务平台）](https://hbba.sacinfo.org.cn/portal/download/f1085cbb4484e0d320e65537e13b89a841984bccf9cbdf637c42d54452e2f02e)
- [DL/T 698.45-2017 GET-Normal 报文逐字段示例](https://www.sohu.com/a/517910492_120241779)（非官方说明，用于交叉核对 APDU 字段）
- [go-dlt698-45 源码及 API](https://github.com/vedrlabs/go-dlt698-45)（非本驱动依赖）
