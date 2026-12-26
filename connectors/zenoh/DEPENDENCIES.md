# 依赖版本、许可与协议依据

本模块独立保留 go.mod/go.sum，没有引入新的 Go 库；Zenoh REST/SSE 客户端由 Go 标准库实现。以下为实际连接器构建所用的直接及间接运行依赖，不包含测试工具链自己的模块。

| 依赖 | 固定版本 | 用途 | 上游许可/依据 |
| --- | --- | --- | --- |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 平台 SDK、服务身份、设备回调与绑定 | 当前 module cache 的发布包未含 LICENSE，README 也未声明许可；**许可待维护方确认**，不能推断为 MIT/Apache |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | 现有 runtime MQTT 上报 | EPL-2.0 / Eclipse Distribution License v1.0，依据发布包 LICENSE 的双许可声明 |
| `github.com/gorilla/websocket` | v1.5.3 | Paho 间接依赖 | BSD-2-Clause，依据发布包 LICENSE |
| `golang.org/x/net` | v0.27.0 | Paho 间接依赖 | BSD-3-Clause，依据发布包 LICENSE |
| `golang.org/x/sync` | v0.7.0 | Paho 间接依赖 | BSD-3-Clause，依据发布包 LICENSE |
| Go 标准库 | 本次 go1.26.2；go.mod 声明最低 1.22 | HTTP、TLS、JSON、SSE 解析、超时 | Go BSD-3-Clause |
| `zenohd` / `zenoh-plugin-rest`（外部运行服务，不链接进本二进制） | 协议参考与启动样例固定 1.7.2 | 真实 Zenoh Get / Subscriber 的 HTTP 网关 | EPL-2.0 OR Apache-2.0，依据该 tag 源码头与 LICENSE |

Go 的模块图可能含 x/crypto、x/sys、x/term、x/text 等额外节点；不等于本二进制导入这些包。依赖版本以本目录 go.mod/go.sum 及 `go list -m all` 为准；没有更改原 runtime 依赖或全局配置。

SDK 许可缺失是当前发布材料的待确认项，不影响本地可运行性证明；对外分发前应由主项目维护方补齐实际授权与通知。此处记录可核对的上游声明，不给没有证据的许可结论。

## 官方参考链接

- [Zenoh 1.7.2 发布](https://github.com/eclipse-zenoh/zenoh/releases/tag/1.7.2)
- [1.7.2 REST 实现](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/plugins/zenoh-plugin-rest/src/lib.rs)：`JSONSample`、`payload_to_json`、`sample_to_json`、`result_to_json`、`query`、`path_to_key_expr`。
- [1.7.2 REST 插件说明](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/plugins/zenoh-plugin-rest/README.md)
- [1.7.2 zenohd 参数](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/zenohd/README.md)
- [Zenoh LICENSE](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/LICENSE)
- [官方 REST 说明](https://zenoh.io/docs/apis/rest/)
- [官方存储和查询示例](https://zenoh.io/docs/getting-started/first-app/)
- [官方 Docker 运行说明](https://zenoh.io/docs/getting-started/quick-test/)
- [SDK v1.1.0 源码入口](https://github.com/thingspanel/device-connector-sdk-go/tree/v1.1.0)
- [Paho v1.5.0 LICENSE](https://github.com/eclipse-paho/paho.mqtt.golang/blob/v1.5.0/LICENSE)
- [Gorilla v1.5.3 LICENSE](https://github.com/gorilla/websocket/blob/v1.5.3/LICENSE)
- [x/net v0.27.0 LICENSE](https://cs.opensource.google/go/x/net/+/refs/tags/v0.27.0:LICENSE)
- [x/sync v0.7.0 LICENSE](https://cs.opensource.google/go/x/sync/+/refs/tags/v0.7.0:LICENSE)

## 验证范围

本次依照固定 tag 的官方协议源码编写客户端，并通过本地模拟官方 REST 上游的正反例测试；人工样本不冒充真实抓包。没有访问外部设备，没有部署服务，没有运行实际 zenohd，也没有完成 ThingsPanel 端到端安装、平台 MQTT 接收或长期运行验收。其他 Zenoh 版本、动态插件 ABI、反向代理鉴权与证书、真实资源规模均需单独确认。
