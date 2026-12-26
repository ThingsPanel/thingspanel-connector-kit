# 依赖、来源与许可

运行时没有 Python 或外部 OCPP 服务依赖，bridge 为本插件实际实现，复用成熟 WebSocket 库和 JSON Schema 校验库。评估了 [lorenzodonini/ocpp-go](https://github.com/lorenzodonini/ocpp-go)：公开代码提供 1.6/2.0.1，实现本次 2.1 统一监测时不直接依赖该协议库。避免将 2.0.1 报文当作完整 2.1 实现。

| 依赖 | 固定版本 | 许可 / 状态 | 用途 |
|---|---|---|---|
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 下载模块内没有 LICENSE；发布前需由主项目确认许可 | 原有 SDK、托管身份、回调 |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0 双许可，参见所附 LICENSE/NOTICE | 原有 MQTT 上报 |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause | WebSocket 握手、帧、客户端及服务端 |
| github.com/santhosh-tekuri/jsonschema/v5 | v5.3.1 | Apache-2.0 | draft-04 / draft-06 校验，启用 date-time 格式断言 |
| golang.org/x/net | v0.27.0 | BSD-3-Clause | 原有间接依赖 |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause | 原有间接依赖 |
| mobilityhouse/ocpp 所带 OCA JSON Schema | tag 2.1.0；只复制 24 个原始文件 | 库代码 MIT；OCA 协议和 Schema 独立按 CC BY-ND 4.0 保留署名、原文及许可链接 | 三版本四类请求及对应响应 |

依赖校验由独立 go.mod/go.sum 固定。已随目录保留可取得的依赖许可原文，位于 `licenses/`；mobilityhouse MIT 原文在 `schemas/mobilityhouse-LICENSE`。SDK 许可未确认属于发布材料缺口，不影响本地已通过的功能验证，不将其描述为已批准发布。

Schema 的来源路径、版权及逐文件 SHA-256 见 [schemas/NOTICE.md](schemas/NOTICE.md) 和 [schemas/SHA256SUMS](schemas/SHA256SUMS)。Schema 未改写、裁剪、重命名或去掉版权声明；不同协议版本单独加载。无需访问在线 Schema；外部 $ref 加载被禁用。

参考项目：

- [Gorilla WebSocket v1.5.3](https://github.com/gorilla/websocket/tree/v1.5.3)
- [jsonschema v5.3.1](https://github.com/santhosh-tekuri/jsonschema/tree/v5.3.1)
- [mobilityhouse/ocpp 2.1.0](https://github.com/mobilityhouse/ocpp/tree/2.1.0)
- [OCA 官方协议下载](https://openchargealliance.org/my-oca/ocpp/)
- [CC BY-ND 4.0 许可原文](https://creativecommons.org/licenses/by-nd/4.0/legalcode)
