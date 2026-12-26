# 第三方来源、版本与许可

## 官方协议依据

- [Eclipse Sparkplug Specification 3.0.0](https://sparkplug.eclipse.org/specification/version/3.0/documents/sparkplug-specification-3.0.0.pdf)：主题、出生/死亡、bdSeq、seq、alias 和指标类型。本文档用于实现范围参考，不代表 TCK 认证。
- [Eclipse Tahu sparkplug_b.proto](https://github.com/eclipse-tahu/tahu/blob/5736e404889d4b95910613040a99ba79589ffb13/sparkplug_b/sparkplug_b.proto)：完整原样复制；固定 commit `5736e404889d4b95910613040a99ba79589ffb13`，不是构建时拉取 master。文件本身声明 EPL-2.0 和原作者版权，保留于 `internal/tahu/sparkplug_b.proto`；同目录 `.pb.go` 是派生生成文件，保留相同声明。
- [Eclipse EPL-2.0 正文](https://www.eclipse.org/org/documents/epl-2.0/EPL-2.0.txt)：原样保留在 `internal/tahu/LICENSE`。该文件取自 Eclipse 许可官网，并非推断 Tahu 仓库根目录中存在 LICENSE。
- [Eclipse Paho Go MQTT v1.5.0](https://github.com/eclipse-paho/paho.mqtt.golang/tree/v1.5.0)：实际 TCP/TLS/WebSocket MQTT 客户端。

## 已固定的 Go 模块

| 模块 | 版本 | 用途 | 模块所附许可 |
| --- | --- | --- | --- |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | 上游 MQTT 订阅与平台发布 | EPL-2.0 / EDL-1.0 双许可，见其 LICENSE |
| google.golang.org/protobuf | v1.36.6 | 官方生成 Go 绑定及二进制解码；同版本 protoc-gen-go | BSD-3-Clause |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 既有 SDK、绑定/回调/身份 | 下载的模块不附许可证文件，未擅自推断；发布授权待主项目确认 |
| github.com/gorilla/websocket | v1.5.3 | Paho 的 WebSocket 传输 | BSD-2-Clause |
| golang.org/x/net | v0.33.0 | Paho/Mochi 间接依赖 | BSD-3-Clause |
| golang.org/x/sync | v0.7.0 | Paho 间接依赖 | BSD-3-Clause |
| github.com/mochi-mqtt/server/v2 | v2.7.9 | 测试及独立 labsim，本地 MQTT broker | MIT |
| github.com/rs/xid | v1.4.0 | 测试及 labsim，Mochi 间接依赖 | MIT |
| gopkg.in/yaml.v3 | v3.0.1 | 测试及 labsim，Mochi 间接依赖 | MIT / Apache-2.0（按文件原文） |

可取得的模块许可证原文保留在 `licenses/`，并随 Dockerfile 进入镜像。Tahu 许可单列在 `internal/tahu/`。模块的完整性记录于独立 `go.mod`、`go.sum`，实际构建无需访问 Tahu。SDK 本次未更换或修改。

生成工具：protoc 3.21.12、protoc-gen-go v1.36.6；Go 绑定和 `.pb` 样本已经提交。仅重新生成时需要安装工具。`scripts/regenerate.sh` 固定插件版本，始终读取已提交的 schema。

## 交付边界

实现并验证了六类 Sparkplug B 主题、节点/设备稳定标识、标量/Bytes/File、出生别名、实时增量缓存、空值、离线、旧遗嘱隔离、断序保护和连接恢复。没有将任意 JSON 视为 Sparkplug。

未实现复杂数据类型、控制下发、Primary Host STATE、自动 Rebirth、持久会话恢复和 TCK 全集。详细运行限制和真实环境待验项见 README；不将本地模拟边缘节点的成功描述为真实设备验收。
