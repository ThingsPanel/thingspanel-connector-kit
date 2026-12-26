# 依赖与许可记录

以下为当前独立 `go.mod` 固定版本，完整依赖校验由 `go.sum` 保存。许可证正文副本保存在 `licenses/`；官方 Schema 许可见 `schemas/LICENSE.txt`。

| 组件 | 版本 | 用途 | 模块中标示的许可 |
| --- | --- | --- | --- |
| [Eclipse Paho MQTT Go](https://github.com/eclipse-paho/paho.mqtt.golang) | v1.5.0 | MQTT 3.1.1 真实客户端；复用既有依赖 | EPL-2.0 / Eclipse Distribution License 1.0 双许可，保留 LICENSE 与 NOTICE |
| [santhosh-tekuri/jsonschema](https://github.com/santhosh-tekuri/jsonschema) | v5.3.1 | Draft 2020-12 官方 state Schema 校验；新增直接依赖 | Apache-2.0 |
| [ThingsPanel device-connector-sdk-go](https://github.com/thingspanel/device-connector-sdk-go) | v1.1.0 | 平台表单、发现、绑定及运行框架；既有依赖 | 下载到模块缓存的 v1.1.0 未附 LICENSE/COPYING，README 也未标示，需维护者确认 |
| [gorilla/websocket](https://github.com/gorilla/websocket) | v1.5.3 | Paho 的 WebSocket 间接依赖 | BSD-2-Clause |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | v0.27.0 | Paho 间接依赖 | BSD-3-Clause |
| [golang.org/x/sync](https://pkg.go.dev/golang.org/x/sync) | v0.7.0 | Paho 间接依赖 | BSD-3-Clause |
| [VDA5050 官方 state Schema](https://github.com/VDA5050/VDA5050) | tags 2.0.0、2.1.0、3.0.0 | 原样嵌入离线校验；来源和哈希见 README、schemas/SHA256SUMS | MIT；3.0.0 tag 的 LICENSE.txt 已随附 |
| [Eclipse Mosquitto](https://mosquitto.org/) | 本机验证 2.0.18；实验容器 eclipse-mosquitto:2.0.18 | 本地隔离集成测试 Broker、可选回放命令；非 Go 运行时依赖 | EPL-2.0 / EDL-1.0 |
| Python | 3.x（标准库） | 可选样本发布脚本 | Python 软件基金会许可；不随本目录分发 |

生产运行不需要 Mosquitto 命令或 Python，只需要编译后的插件及可访问的上游 MQTT Broker。离线解析测试无需 Broker；真实 MQTT 测试需要本机 Mosquitto，回放脚本需要 `mosquitto_pub`。

安装文件沿用已有镜像基础：`golang:1.26-alpine` 和 `gcr.io/distroless/static-debian12:nonroot`。本次没有拉取、构建或验证镜像，标签尚未固定摘要；正式发布时需按项目流程处理镜像与完整分发依赖。
