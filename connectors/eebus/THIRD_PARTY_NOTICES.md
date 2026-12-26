# Third-party dependency notices

以下为当前主程序实际引用的 Go 模块；版本来自 go.mod / go.sum。许可证正文从已下载的对应版本模块中原样保存到 licenses/。此清单不把未见许可文本的包推断为 MIT。测试工具依赖仍由 go.sum 锁定。

| 模块 | 版本 | 许可（按模块文本） | 文件 |
|---|---|---|---|
| `github.com/ahmetb/go-linq/v3` | v3.2.0 | Apache-2.0 | [LICENSE](licenses/github.com__ahmetb__go-linq__v3@v3.2.0/LICENSE) |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | EPL-2.0 / EDL-1.0 (BSD-3-Clause) | [LICENSE](licenses/github.com__eclipse__paho.mqtt.golang@v1.5.0/LICENSE), [NOTICE.md](licenses/github.com__eclipse__paho.mqtt.golang@v1.5.0/NOTICE.md) |
| `github.com/enbility/eebus-go` | v0.7.0 | MIT | [LICENSE](licenses/github.com__enbility__eebus-go@v0.7.0/LICENSE) |
| `github.com/enbility/go-avahi` | v0.0.0-20240909195612-d5de6b280d7a | MIT | [LICENSE](licenses/github.com__enbility__go-avahi@v0.0.0-20240909195612-d5de6b280d7a/LICENSE) |
| `github.com/enbility/ship-go` | v0.6.0 | MIT | [LICENSE](licenses/github.com__enbility__ship-go@v0.6.0/LICENSE) |
| `github.com/enbility/spine-go` | v0.7.0 | MIT | [LICENSE](licenses/github.com__enbility__spine-go@v0.7.0/LICENSE) |
| `github.com/enbility/zeroconf/v2` | v2.0.0-20240920094356-be1cae74fda6 | MIT | [LICENSE](licenses/github.com__enbility__zeroconf__v2@v2.0.0-20240920094356-be1cae74fda6/LICENSE) |
| `github.com/godbus/dbus/v5` | v5.1.0 | BSD（详见原文） | [LICENSE](licenses/github.com__godbus__dbus__v5@v5.1.0/LICENSE) |
| `github.com/golanguzb70/lrucache` | v1.2.0 | MIT | [LICENSE](licenses/github.com__golanguzb70__lrucache@v1.2.0/LICENSE) |
| `github.com/gorilla/websocket` | v1.5.3 | BSD（详见原文） | [LICENSE](licenses/github.com__gorilla__websocket@v1.5.3/LICENSE) |
| `github.com/miekg/dns` | v1.1.62 | BSD（详见原文） | [LICENSE](licenses/github.com__miekg__dns@v1.1.62/LICENSE) |
| `github.com/rickb777/date` | v1.21.1 | BSD（详见原文） | [LICENSE](licenses/github.com__rickb777__date@v1.21.1/LICENSE) |
| `github.com/rickb777/plural` | v1.4.2 | BSD（详见原文） | [LICENSE](licenses/github.com__rickb777__plural@v1.4.2/LICENSE) |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 模块包未附许可文本，待维护方确认 | 未附 |
| `gitlab.com/c0b/go-ordered-json` | v0.0.0-20201030195603-febf46534d5a | MIT | [LICENSE](licenses/gitlab.com__c0b__go-ordered-json@v0.0.0-20201030195603-febf46534d5a/LICENSE) |
| `golang.org/x/net` | v0.29.0 | BSD（详见原文） | [LICENSE](licenses/golang.org__x__net@v0.29.0/LICENSE) |
| `golang.org/x/sync` | v0.8.0 | BSD（详见原文） | [LICENSE](licenses/golang.org__x__sync@v0.8.0/LICENSE) |
| `golang.org/x/sys` | v0.25.0 | BSD（详见原文） | [LICENSE](licenses/golang.org__x__sys@v0.25.0/LICENSE) |

ThingsPanel SDK v1.1.0 为本项目既定 SDK；当前分发模块内未附 LICENSE/NOTICE，也未在 README 声明许可，需由主对话/维护方补充确认；本插件未更换或重新授权该依赖。

enbility 版本与官方参考链接见 README.md。
