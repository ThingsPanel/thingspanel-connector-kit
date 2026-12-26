# 依赖与协议参考

本模块通过成熟的 Gorilla WebSocket 实现 RFC 6455 握手、文本帧、掩码和控制帧；`driver.go` 实现 rosbridge v2 的 ROS 2 主题查询及订阅客户端。没有复制 rosbridge Python 源码，没有依赖原生 DDS 库或 CGO。

| 依赖 | 固定版本 | 许可 | 用途 |
| --- | --- | --- | --- |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause | rosbridge WebSocket 客户端及离线测试上游 |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 下载的该版本模块未包含 LICENSE，发行许可待主项目核实 | 已有平台回调与绑定链路 |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0 双许可 | 已有运行层 MQTT 上报 |
| golang.org/x/net | v0.27.0 | BSD-3-Clause | 间接依赖 |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause | 间接依赖 |
| RobotWebTools/rosbridge_suite（桥外部安装） | 协议及安装源码参考 tag 2.0.0 | BSD，所读源码为 BSD-3-Clause | ROS 2 / DDS 到 rosbridge 的实际桥 |

Go 模块版本及校验和保留在 `go.mod` / `go.sum`；可获得的 Go 依赖许可证保留于 `licenses/`。桥进程由用户 ROS 环境单独安装，不打入本连接器镜像。安装发行版 apt 包时请记录 `dpkg-query` 版本，不能将其当成固定 tag 2.0.0 或真实验收版本。

## 官方参考（2026-12-26 查阅）

- [rosbridge 2.0.0 ROS 2 协议](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/ROSBRIDGE_PROTOCOL.md)：`call_service` / `service_response`、`subscribe` / `publish`、状态与压缩格式。
- [rosapi 2.0.0 Topics.srv](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/rosapi_msgs/srv/Topics.srv)：空请求，返回平行的 `string[] topics`、`string[] types`。
- [rosbridge 2.0.0 subscribe 实现](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/rosbridge_library/src/rosbridge_library/capabilities/subscribe.py)：订阅 type、queue_length、compression 参数以及关闭连接后的订阅清理。
- [rosbridge 2.0.0 DDS subscriber](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/rosbridge_library/src/rosbridge_library/internal/subscribers.py)：由桥创建 ROS 订阅及选择 QoS，并加载消息类型。
- [官方 ROS 2 WebSocket 启动文件](https://github.com/RobotWebTools/rosbridge_suite/blob/ros2/rosbridge_server/launch/rosbridge_websocket_launch.xml)：启动 WebSocket 与 rosapi 节点；[2.0.0 版本](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/rosbridge_server/launch/rosbridge_websocket_launch.xml)。
- [rosbridge_server 2.0.0 依赖及许可](https://github.com/RobotWebTools/rosbridge_suite/blob/2.0.0/rosbridge_server/package.xml)。
- [Gorilla v1.5.3](https://github.com/gorilla/websocket/tree/v1.5.3)、[Paho v1.5.0](https://github.com/eclipse/paho.mqtt.golang/tree/v1.5.0)。

兼容目标为以上未压缩 JSON rosbridge v2 操作的 ROS 2 桥。已验证本地协议上游，未运行真实 rosbridge 2.0.0 或特定 ROS 发行版，不能宣称整套发行版兼容验收通过。
