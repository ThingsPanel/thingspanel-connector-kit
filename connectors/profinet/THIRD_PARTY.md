# 依赖与参考资料

检查日期：2026-12-26。版本以本目录 `go.mod` / `go.sum` 为准；未采用浮动版本安装命令。

| 依赖 | 锁定版本 | 许可及材料 | 用途 |
| --- | --- | --- | --- |
| [robinson/gos7](https://github.com/robinson/gos7/tree/df9d9b03d23d) | `v0.0.0-20261127075228-df9d9b03d23d` | BSD-3-Clause；`licenses/gos7-BSD-3-Clause.txt` | 纯 Go COTP、S7 协商、Read Var、PDU 引用匹配及报错处理 |
| [ThingsPanel SDK](https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0) | `v1.1.0` | 下载到的模块未附 LICENSE，也未在 README 声明许可；沿用预置依赖，需上游补充许可确认 | 平台发现、绑定回调、运行身份 |
| [Eclipse Paho MQTT](https://github.com/eclipse-paho/paho.mqtt.golang/tree/v1.5.0) | `v1.5.0` | EPL-2.0 / EDL-1.0 双许可，上游原文 `licenses/paho-mqtt-LICENSE.txt` | 预置 runtime 的 MQTT 上报 |
| [gorilla/websocket](https://github.com/gorilla/websocket/tree/v1.5.3) | `v1.5.3` | BSD-2-Clause；`licenses/gorilla-websocket-BSD-2-Clause.txt` | Paho 间接依赖 |
| [golang.org/x/net](https://cs.opensource.google/go/x/net/+/refs/tags/v0.27.0:) | `v0.27.0` | BSD-3-Clause；`licenses/golang-x-net-BSD-3-Clause.txt` | Paho 间接依赖 |
| [golang.org/x/sync](https://cs.opensource.google/go/x/sync/+/refs/tags/v0.7.0:) | `v0.7.0` | BSD-3-Clause；`licenses/golang-x-sync-BSD-3-Clause.txt` | Paho 间接依赖 |

本次只新增 gos7 协议依赖，未改动共享 SDK 或其他连接器。`go list -m all` 还列出 x/net 的模块图依赖 `x/crypto v0.25.0`、`x/sys v0.22.0`、`x/term v0.22.0`、`x/text v0.16.0`；当前二进制未引用这些模块中的包。测试和离线 S7 样本服务器只使用 Go 标准库。

## 官方依据和实现边界

- [Siemens S7-1200 V20：GET/PUT 读写远程 CPU](https://docs.tia.siemens.cloud/r/simatic_s7_1200_manual_collection_enus_20/communication/s7-communication/get-and-put-read-and-write-from-a-remote-cpu?contentId=9F2fBTYvki2lr0gIBd7XMQ)：远程访问要求 CPU 允许对应连接，远程 DB 使用绝对地址，优化 DB 不适用。本插件只发送读请求；需要什么访问权限由现场工程师按具体 CPU/固件核对，插件不会修改 PLC 设置。
- [Siemens S7-1200 V20：数据存储、I/O 和寻址](https://docs.tia.siemens.cloud/r/simatic_s7_1200_manual_collection_enus_20/plc-concepts/data-storage-memory-areas-i/o-and-addressing)：用于确认 I/Q 过程映像、M、DB 的区分。物理 PROFINET IO 到这些地址的映射由已有主站工程决定。
- [Siemens S7-1200 / S7-1500 S7 通信应用资料，82212115](https://cache.industry.siemens.com/dl/files/115/82212115/att_1039292/v2/82212115_S7_communication_S7-1500_S7-1200_en.pdf)：对应连接机制和非优化 DB 的工程前提；该资料是现场准备参考，不代表本插件已经过这两系列全部硬件验证。
- [gos7 锁定提交 README](https://github.com/robinson/gos7/blob/df9d9b03d23d/README.md)、[TCP 实现](https://github.com/robinson/gos7/blob/df9d9b03d23d/tcpclient.go)、[读取实现](https://github.com/robinson/gos7/blob/df9d9b03d23d/client.go)：复用成熟实现；本目录不另造 PROFINET 栈。

没有使用通用 HTTP/JSON 数据服务代替真实协议。JSON 文件只表达点位配置和离线合成字节；实际采集链路是 TCP → TPKT/COTP → S7 协商 → Read Var。
