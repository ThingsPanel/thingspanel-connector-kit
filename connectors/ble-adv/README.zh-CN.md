# BLE 广播连接器

正式 Go 连接器通过显式配置的 `bridge_url` 调用独立 BLE 网关，按广播地址发现设备并采集 RSSI、原始厂商/Service Data 和 iBeacon UUID、Major、Minor、Tx Power。真实网关脚本 `live/bluez_gateway.py` 使用 Bleak 调用 Linux BlueZ，独立于 Go 容器部署。`bleak_bridge.py` 保留为主机命令行扫描工具。

| 配置 | 含义 |
| --- | --- |
| `bridge_url` | 必填，外部网关 `/scan` 的完整 HTTP/HTTPS 地址 |
| `adapter` | 传给真实网关的 BlueZ 适配器名，可留空使用默认适配器 |
| `scan_timeout` | 单次扫描时长，1–60 秒，默认 5 |
| `source_id` | 运行时加入的接入点唯一编号，绑定后保持固定 |

远程 ID 使用小写广播地址。真实设备启用隐私地址轮换时，地址变化会影响绑定。iBeacon 仅解析 Apple Company ID `0x004C` 下以 `02 15` 开头的正确长度载荷，通用厂商载荷按十六进制保留，不推断私有字段。

[部署和独立模拟器说明](live/NOTES.md)包含启动命令、网关协议与正式构建复测方法。模拟器独立运行于 `sim-ble-adv:8765`，正式二进制不嵌入模拟数据或 Python 脚本。`fleetlab` 为历史测试专用构建标签。

真实网关依赖 `bleak==0.22.3`（MIT）、Python3.9+、BlueZ >= 5.55 和系统 D-Bus 访问权限。连接器通过标准 HTTP 客户端访问网关，无新增 Go 依赖。

官方参考资料包括 [Bleak 文档](https://bleak.readthedocs.io/en/stable/)、[Linux BlueZ 后端](https://bleak.readthedocs.io/en/latest/backends/linux.html)、[Bluetooth SIG Assigned Numbers](https://www.bluetooth.com/specifications/assigned-numbers/)与 [Bluetooth SIG 广播说明](https://www.bluetooth.com/blog/advertising-works-part-1/)。
