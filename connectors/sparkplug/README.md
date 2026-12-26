# Sparkplug B 接入插件

本地真实平台联验入口见 [live/NOTES.md](live/NOTES.md)；`cmd/labsim` 提供独立 MQTT/Protobuf 源，`live/case.json` 提供总控可直接提交的接入配置和读回期望。平台结果以总控回写为准。

通过真实 MQTT 3.1.1 长连接订阅 `spBv1.0` 六类遥测主题，使用 Eclipse Tahu 原始 Protobuf 定义解析节点/设备出生、数据、别名和死亡消息。ThingsPanel 的 SDK 运行时继续管理绑定、设备身份和遥测上报。

本插件是**被动接收器**：必须在订阅建立后收到 NBIRTH，设备还必须收到 DBIRTH。首次启动、进程重启、MQTT 重连或消息断序后，需要上游主动重生或人工重启其连接。本插件不发送 NCMD/Rebirth，不发布 Primary Host STATE，不宣称通过 Sparkplug TCK 认证。

## 安装与启动

在本目录执行，Go 1.22+，已验证 Go 1.26.2。运行无需 Python、protoc 或额外桥接程序。

```sh
go mod download
CGO_ENABLED=0 go build -trimpath -o sparkplug-connector .
CONNECTOR_SERVICE_IDENTIFIER=sparkplug \
CONNECTOR_INSTANCE_ID=sparkplug-1 \
CONNECTOR_LISTEN_ADDR=:9001 \
THINGSPANEL_BACKEND_URL=http://backend:9999 \
TP_MQTT_BROKER=tcp://platform-mqtt:1883 \
TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/runtime-token \
./sparkplug-connector
```

以上 token 文件和平台地址由现有安装器提供；`TP_MQTT_BROKER` 是 **ThingsPanel 平台**的 broker，不是采集源。在 ThingsPanel 服务接入点填写上游配置，示例见 [voucher.example.json](voucher.example.json)。Schema 的 `source_id` 由 runtime 加入，绑定后应保持固定。Discover 和 Collect 接收同一份接入点配置，不需要 `remote_id`；绑定记录中的 `remote_id` 由 SDK/runtime 维护。

容器材料已提供：`docker build -t sparkplug-connector:local .`。`device-connector.yaml` 和 `plugin-catalog-entry.example.json` 的镜像名/digest 是占位值，打包时替换为实际镜像。未执行部署。

上游配置：

| 字段 | 用途 |
| --- | --- |
| `broker` | 必填，`tcp://`、`ssl://`/`tls://`、`ws://`、`wss://`；用户名密码独立填写 |
| `group_id` | 一个实际组名；留空订阅所有组；不接受 `/`、`+`、`#` |
| `username`、`password` | 上游 MQTT 认证，密码按原样使用 |
| `ca_file` | 可选 PEM CA 文件；TLS 默认验证系统 CA、主机名，最低 TLS 1.2 |
| `cert_file`、`key_file` | 可选 mTLS PEM 文件，须成对提供；容器内只读挂载可读路径 |
| `discovery_wait_ms` | 发现时的收集窗口，0–10000，默认 2000；Collect 立即返回最新缓存 |

上游 MQTT ACL 需允许读取下列六类主题，插件不要求上游写权限：

```text
spBv1.0/<group>/NBIRTH/+
spBv1.0/<group>/NDATA/+
spBv1.0/<group>/NDEATH/+
spBv1.0/<group>/DBIRTH/+/+
spBv1.0/<group>/DDATA/+/+
spBv1.0/<group>/DDEATH/+/+
```

## 设备、数据与离线语义

稳定 ID 为 `spBv1.0/<转义组名>/<转义节点名>[/<转义设备名>]`，节点和设备均可发现。不同接入点的最终设备编号由 runtime 的 `source_id` 隔离。仅出生消息能创建设备；已有设备离线后仍保留原 ID，便于绑定稳定。

出生消息重新建立名称、别名、数据类型和当前值。数据消息可仅含 alias，datatype 可省略；节点和设备分别维护别名表。NDATA/DDATA 只修改携带的指标，未变化指标保留；历史值与 transient 值不写入实时缓存。支持带符号/无符号 8/16/32/64 位数、Float、Double、Boolean、String、Text、UUID、DateTime、Bytes、File、显式 null。

**数值契约**：Int64、UInt64、DateTime 输出十进制字符串以保留全部 64 位精度（DateTime 是毫秒值）；Bytes/File 输出 base64；其余标量按原类型输出，`is_null=true` 输出 JSON null。保留 `_sparkplug_` 前缀供下列状态字段使用，具有同前缀的业务指标会被拒绝。

| 状态字段 | 含义 |
| --- | --- |
| `_sparkplug_online` | bool，当前出生会话是否有效 |
| `_sparkplug_state` | online / ddeath / ndeath / mqtt_disconnected / awaiting_birth_after_connect / awaiting_dbirth / sequence_gap_awaiting_birth / invalid_message_awaiting_birth |
| `_sparkplug_timestamp` | 最后接受的出生/数据/设备死亡 payload 时间戳（毫秒）；NDEATH 遗嘱时间不用于新旧判断 |
| `_sparkplug_last_seen` | 本机最后接受出生/数据/设备死亡的时间（毫秒），不是超时判据 |
| `_sparkplug_rejected_messages` | 本 MQTT 会话拒绝的消息累计数（全组汇总） |
| `_sparkplug_last_error` | 最近拒绝原因；诊断保留至会话销毁，恢复后也可存在 |

DDEATH 仅使对应设备离线；bdSeq 与当前 NBIRTH 匹配的 NDEATH 使节点及所有设备离线，旧 bdSeq 的死亡消息被忽略。每个节点跨 NDATA、DBIRTH、DDATA、DDEATH 检查 seq，支持 255→0；重复、断序、未知别名、类型冲突或非法数据会令该节点及设备等待新出生，不返回旧业务值。NBIRTH 会使其旧设备等待新 DBIRTH。MQTT 断连时，Collect 仍返回已知设备的离线状态；重连重新订阅，不把旧值恢复成在线。

本目录 runtime 已按 `_sparkplug_online` 向平台 `devices/status/<platform_device_id>` 发送 `1`/`0`。离线时仅上报状态字段，不把旧测量值作为新遥测；平台历史数据的已有值不会被本插件删除。

## 本地验证与可复现样本

测试在 `127.0.0.1` 动态端口启动 Mochi MQTT broker，由真实 Paho publisher 向实际驱动发布二进制 Protobuf，走 Discover/Collect；不连接外部设备。包含真实 broker LWT、平台离线状态上报、重连后等待出生、无效 alias、消息断序、JSON 冒充 Protobuf、类型冲突、null、64 位精度等。

```sh
GOMAXPROCS=2 go test -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
# 只读取本地二进制样本，不启动 broker（Go 依赖需已缓存）
GOPROXY=off GOSUMDB=off GOMAXPROCS=2 go test -p 2 -run TestOfflineFixturesAndRejectInvalid -count=1 .
```

[testdata](testdata) 同时提交 `.textproto` 和 protoc 独立编码的 `.pb`，不依赖驱动的编码代码生成测试输入。`nbirth` 的 load=-4，`dbirth` 的 temperature=20、count=18446744073709551615，`ddata` 仅含 alias=1 并更新 temperature=25.5。完整顺序：NBIRTH(seq0) → DBIRTH(seq1) → DDATA(seq2) → NDATA(seq3) → 旧 NDEATH(bdSeq6，被忽略) → DDEATH(seq4) → NDEATH(bdSeq7)。

如已在本机启动独立 MQTT broker 并把平台接入点指向该 broker，先点击发现建立订阅，再在另一终端执行 `sh scripts/replay.sh`；然后再次发现并绑定。脚本默认只发出生/数据，设置 `INCLUDE_DEATH=1` 才继续发送死亡消息。需要本机 `mosquitto_pub`；测试本身不需要安装它。

重新生成 Go 绑定和二进制样本：需要 protoc 3.21.12 或兼容版本、`protoc-gen-go v1.36.6`，执行 `sh scripts/regenerate.sh`。上游 schema 完整原样保留于 [internal/tahu](internal/tahu)，绑定已提交，正常构建不需要生成工具。

## 范围限制与待验

- 不支持 Sparkplug A、压缩 body/扩展封装、DataSet、Template、PropertySet、数组；不解释元数据属性、多段文件、历史回放。遇到不支持的数据类型时整条消息失败，节点等待新出生，不能只丢掉未知指标后声称完整接入。
- 不实现 Primary Host STATE、控制命令、自动 Rebirth、TCK 全集、broker 故障转移集群；同节点消息需按序到达，不缓冲乱序。不提供 HTTP/JSON 替代协议入口。
- 最多 16 个上游配置会话；15 分钟未被 Discover/Collect 使用会关闭。每会话最多 4096 个已知节点/设备，每条 payload 最多 1 MiB、4096 个指标，Protobuf 递归限制 64；缓存仅在本进程内，不提供持久化。长期运行容量与压力测试未验证。
- 无任意“多久没数据即离线”的计时器，因为 Sparkplug 允许数据无变化时不发报；真实边缘离线依赖其正确配置 MQTT 遗嘱/主动死亡。上游长期漏发死亡无法由本插件推断。
- 尚未用物理 Sparkplug 节点、生产 broker/TLS/mTLS/WebSocket、真实 ThingsPanel 服务链路验收；TLS/WebSocket 配置路径已实现，本地集成测试只覆盖 TCP。

依赖版本、许可与官方参考见 [THIRD_PARTY.md](THIRD_PARTY.md)。SDK v1.1.0 模块内未附许可证，发布分发前需由主项目确认其授权。
