# 依赖与官方参考

版本以本目录 go.mod/go.sum 为准；协议驱动使用 gomavlib 的 `pkg/frame`、`pkg/dialect` 和 `pkg/dialects/common`，网络连接使用 Go 标准库。未使用 gomavlib 的 Node/串口层，最终运行依赖不包含串口库。样本生成脚本仅用 Python 标准库，回放器仅用 Go 标准库。

| 依赖 | 锁定版本 | 许可/证据 |
| --- | --- | --- |
| github.com/bluenviron/gomavlib/v3 | v3.3.5 | MIT，[上游版本 LICENSE](https://github.com/bluenviron/gomavlib/blob/v3.3.5/LICENSE)，原文保存在 licenses/gomavlib-LICENSE |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | 上游声明 EPL-2.0 / EDL-1.0 双许可，原文保存在 licenses/paho-LICENSE；既有 runtime 的 MQTT 依赖 |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 既有 SDK 依赖；下载的该版本模块未包含 LICENSE，不能确认具体许可，需由主项目核实分发授权 |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause，licenses/gorilla-websocket-LICENSE |
| golang.org/x/net | v0.38.0 | BSD-3-Clause，licenses/x-net-LICENSE |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause，licenses/x-sync-LICENSE |

采用 v3.3.5 的原因：复用成熟的 1.0/2.0 帧解析和标准消息 CRC 校验，并显式锁版本。该版本 go.mod 要求 Go 1.25.0，因此本目录 go.mod 从初始的 Go 1.22 调整为 1.25.0；最低构建版本有变化，SDK 三个驱动函数签名保持不变。

官方资料（本次查阅）：

- [MAVLink HEARTBEAT 与发现协议](https://mavlink.io/en/services/heartbeat.html)：以心跳识别系统与组件。
- [Common 消息集](https://mavlink.io/en/messages/common.html)：HEARTBEAT、SYS_STATUS、GPS_RAW_INT、GLOBAL_POSITION_INT、BATTERY_STATUS 字段、单位及无效值。
- [MAVLink 序列化与 CRC_EXTRA](https://mavlink.io/en/guide/serialization.html)：离线二进制样本的帧格式及校验。
- [gomavlib v3.3.5 API](https://pkg.go.dev/github.com/bluenviron/gomavlib/v3@v3.3.5)：帧解析和标准消息定义。
- [gomavlib 上游](https://github.com/bluenviron/gomavlib)：项目来源。当前上游还存在其他主版本，本插件没有使用未锁定的 latest。

协议样本为本插件独立合成，不包含第三方飞行日志。上述许可记录是依赖来源记录，未将 SDK 的缺失许可推断为开源授权。
