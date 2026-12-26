# 依赖版本与许可

本插件未新增 Go 模块依赖，保留初始化的 go.mod / go.sum。协议通信与有限 IODD XML 解析使用 Go 标准库，不依赖 Python、Node 或本地动态库。

| 依赖 | 固定版本 | 许可/核查结果 | 用途 |
| --- | --- | --- | --- |
| Go 标准库 | go.mod 最低 1.22；实测 1.26.2 | BSD-3-Clause（Go LICENSE） | HTTP/TLS、JSON/XML、过程数据 |
| github.com/thingspanel/device-connector-sdk-go | v1.1.0 | 当前下载的发布模块未包含 LICENSE，README 未声明；不能自行假定为 MIT/Apache，分发前需维护方确认 | 公共平台 SDK |
| github.com/eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0 双许可，模块 LICENSE 已核对 | 公共 runtime MQTT |
| github.com/gorilla/websocket | v1.5.3（间接） | BSD-2-Clause，模块 LICENSE 已核对 | Paho 间接依赖 |
| golang.org/x/net | v0.27.0（间接） | BSD-3-Clause，模块 LICENSE 已核对 | Paho 间接依赖 |
| golang.org/x/sync | v0.7.0（间接） | BSD-3-Clause，模块 LICENSE 已核对 | Paho 间接依赖 |

SDK 发布模块来源：[ThingsPanel/device-connector-sdk-go v1.1.0](https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0)。当前模块缓存只含 Go 源码、go.mod 和 README，没有许可文件；此项保留为明确的分发待确认项，不把功能测试通过描述为许可已解决。

`go list -m all` 还会显示 x/crypto v0.25.0、x/sys v0.22.0、x/term v0.22.0、x/text v0.16.0 的模块图条目；本插件构建依赖包的实际模块为上表五项（以 `go list -deps` 为准）。

回放 JSON、最小 XML、映射样本和驱动测试为本任务新增的合成材料，没有复制厂商完整 IODD。官方文档链接用于接口核验，不作为源码依赖。
