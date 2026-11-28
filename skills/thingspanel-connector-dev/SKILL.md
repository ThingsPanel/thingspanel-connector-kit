---
name: thingspanel-connector-dev
description: Build or adapt a ThingsPanel device connector from a vendor protocol specification, device captures, or third-party API documentation. Use for selecting a Go template, mapping telemetry and commands, running a simulator, and preparing ThingsPanel automatic installation and Resource Center submission.
---

# ThingsPanel 设备接入插件开发

1. 确认设备或服务型号、固件/API 版本、目标平台版本和验收设备。设备直接通过协议通信时选 `templates/protocol-go`，需要租户账号或 API 凭据并发现设备时选 `templates/service-go`。从同版本 Connector Kit 复制整个模板目录到新项目，保留 Go SDK `v1.1.0`。如果手头只有 Skill，先取得完整 Kit。
2. 从厂商资料和实测样本提取帧边界、认证、字段、单位、缩放、时间语义、设备 ID 和错误码。把字段、命令、参数、回执和状态变化逐项映射到资料页码、接口或样本；给缺失证据标「待确认」，保留原始输入与预期输出的可复现场景。只暴露有明确语义并能验证的命令。
3. 按模板修改表单、解析或服务客户端、设备发现和遥测映射。使用 SDK 可选接口，运行启动对账并让平台通知触发重新读取绑定。以上游设备标识关联平台设备，更新及移除绑定时同步清理连接。平台 API 使用托管运行身份，设备 MQTT 使用绑定设备的凭据，厂商凭据由租户在安装后的接入点填写。
4. 在干净目录运行模板 README 中的命令。分别验证健康检查、表单、原始输入到映射结果，以及适用的发现、绑定新增/变更/解绑。支持下行时验证请求回执、实际动作或模拟状态变化，以及平台读回。记录启动命令、输入、预期和实测结果。
5. 按 Kit 的 `docs/publish-and-install.md` 生成镜像和安装材料。使用同一个插件 ID 核对安装清单、签名目录、资源中心条目和平台安装链接。记录目标平台的安装版本、健康状态、租户配置和遥测读回，将本地结果与平台验收结果明确标记。
