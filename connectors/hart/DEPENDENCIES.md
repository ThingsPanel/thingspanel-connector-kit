# 依赖版本与许可记录

所有实际模块版本由本目录 `go.mod` / `go.sum` 锁定。HART 命令 0/1 的协议实现为本目录代码，没有运行时外部桥接程序依赖。Python 3 只用于可选离线测试上游。

| 生产依赖 | 版本 | 上游许可 / 本地材料 |
|---|---|---|
| go.bug.st/serial | v1.6.4 | BSD-3-Clause；`licenses/go-serial-BSD-3-Clause.txt` |
| github.com/creack/goselect | v0.1.2 | MIT；`licenses/goselect-MIT.txt` |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 预置 SDK；已下载的 v1.1.0 模块包内没有 LICENSE/COPYING 文件，不能从现有材料确认许可；发布环节需由 SDK 所有者补证 |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | 上游 NOTICE 声明 EPL-2.0 OR BSD-3-Clause（EDL-1.0）；本目录保留 EDL 与 NOTICE |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause；`licenses/gorilla-BSD-2-Clause.txt` |
| golang.org/x/net | v0.27.0 | BSD-3-Clause 与附带专利许可；`licenses/x-net-*` |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause 与附带专利许可；`licenses/x-sync-*` |
| golang.org/x/sys | v0.22.0 | BSD-3-Clause 与附带专利许可；`licenses/x-sys-*` |

以上列的是 `go list -deps` 实际编译使用的外部模块；`go list -m all` 还包含串口库的测试依赖 testify、go-spew、go-difflib、yaml.v3 和 Go 扩展模块的未链接模块，不是插件的运行时服务。无需安装 Python HART 库、厂商 SDK 或 C 动态库。Linux ARM64 使用 CGO_ENABLED=0 交叉编译。

协议资料权利归各来源所有，README 只提供参考链接；不随包拷贝付费协议文本，也不声称商标或协议认证。上游链接：

- https://github.com/bugst/go-serial/tree/v1.6.4
- https://github.com/creack/goselect/tree/v0.1.2
- https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0
- https://github.com/eclipse/paho.mqtt.golang/tree/v1.5.0
- https://github.com/gorilla/websocket/tree/v1.5.3
- https://cs.opensource.google/go/x/net/+/refs/tags/v0.27.0:
- https://cs.opensource.google/go/x/sync/+/refs/tags/v0.7.0:
- https://cs.opensource.google/go/x/sys/+/refs/tags/v0.22.0:
