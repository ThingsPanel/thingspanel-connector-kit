# ThingsPanel 设备接入开发套件

[English](README.md)

用厂商协议或三方 API 开发 ThingsPanel 设备接入插件。套件包含一个 AI 开发 Skill 和两套可独立运行的 Go 项目，每套都有模拟器、Dockerfile、插件清单和安装目录条目样例。

## 套件包含什么

| 组件 | 适用场景 | 包含内容 |
| --- | --- | --- |
| [TCP 协议模板](templates/protocol-go/README.md) | 设备直接向插件发送协议报文 | JSON 行解码、模拟温湿度、配置表单和设备模拟器 |
| [三方服务模板](templates/service-go/README.md) | 通过租户账号或 API 接入并发现设备 | 接入点表单、分页发现、绑定对账、遥测和模拟 HTTP 服务 |
| [AI 开发 Skill](skills/thingspanel-connector-dev/SKILL.md) | 根据厂商资料和报文样本改造模板 | 字段映射、模拟联调和发布准备流程 |
| [安装与发布指南](docs/publish-and-install.md) | 将插件交付给 ThingsPanel 用户安装 | 镜像、签名目录、自动安装、资源中心和验收步骤 |

两套模板各自包含独立的 Go module。示例提供上行遥测。需要下行的项目可实现 SDK 对应能力，并分别验证回执和设备状态。

## 数据走向

- **协议接入**。设备或模拟器 → TCP 插件 → 用托管运行身份查询平台设备绑定 → 用绑定设备的凭据发布 MQTT → ThingsPanel 遥测。
- **三方接入**。租户接入点 → 厂商 API → 发现并绑定设备 → 插件对账 → MQTT → ThingsPanel 遥测。

托管运行身份用于插件调用 ThingsPanel。租户 API 凭据用于访问厂商服务。MQTT 设备凭据用于确定遥测归属。安装到平台后，分别在运行时、租户接入点和设备配置中管理这些凭据。

## 快速开始

本地需要 Go 1.22 或更高版本。构建插件镜像时使用 Docker。

1. 克隆本仓库，或在 GitHub 发布固定版本压缩包后下载并解压。
2. 将完整模板目录复制到自己的项目。设备通过 TCP 接入时选 [protocol-go](templates/protocol-go/README.md)。通过租户凭据调用三方 API 并发现设备时选 [service-go](templates/service-go/README.md)。
3. 在复制后的目录执行 `go test ./...`，再按模板 README 启动连接器和模拟器。两套示例都提供 `http://localhost:9001/health` 健康检查。
4. 用 AI 改造模板时，将 [thingspanel-connector-dev](skills/thingspanel-connector-dev/SKILL.md) 加入 AI 工具，并让工具能读取完整套件。提供厂商资料、报文样本和目标 ThingsPanel 版本，记录每项遥测字段和支持的命令对应的资料出处。

两套模板均固定使用 [ThingsPanel Go SDK v1.1.0](https://github.com/ThingsPanel/device-connector-sdk-go/tree/v1.1.0)。三方模板参考 [Home Assistant 连接器 v1.0.0](https://github.com/ThingsPanel/thingspanel-device-connector-homeassistant/tree/0b3240e060def50e124495f478a79ea9d1809ab0) 的租户配置、设备发现、绑定对账和遥测流程。

## 第一次运行应看到什么

| 检查项 | TCP 模板 | 三方模板 |
| --- | --- | --- |
| 插件健康检查 | 请求端口 `9001` 的 `/health`，确认返回 `status: ok` | 同左 |
| 模拟器 | 向 TCP `9002` 发送设备 `demo-001` 的报文 | 在 `8080` 启动模拟服务，经插件查询设备列表 |
| 预期结果 | 插件收到报文。配置 MQTT 后，可收到 `temperature`、`humidity` 和 `sequence` | 发现天气、液位和泵状态设备。完成平台绑定并配置 MQTT 后，可收到指标和 `observed_at` |
| 平台验收 | 绑定设备并在 ThingsPanel 读回最新数据 | 配置租户接入点，发现并绑定设备，读回遥测并验证解绑生效 |

两个插件默认都使用 HTTP `9001`。可分开启动，或用 `CONNECTOR_LISTEN_ADDR` 分配不同端口。三方模拟服务需能从插件所在网络访问。完整命令和本地演示凭据见各模板 README。

## 改造成自己的插件

- **TCP**。按设备规范替换分帧和解析逻辑，让模拟器、设备查询和平台绑定使用同一个设备标识。更新遥测映射，用一条已知输入核对字段及单位。
- **三方服务**。替换模拟客户端的认证、发现和数据接口。保留稳定的远端设备 ID，验证分页、绑定变化和凭据错误。
- **两类共用**。修改 Go module 名并分配唯一插件 ID，同步更新插件清单与签名目录样例。至少验证一条正常样本、一条异常输入，以及上游不可用或认证失败的场景。

## 安装与发布

按[安装与发布指南](docs/publish-and-install.md)构建镜像、准备签名目录条目并提交资源中心。安装清单、签名目录、安装链接和运行时服务标识使用同一插件 ID。平台超级管理员完成安装后，由租户配置接入点并绑定设备。

## 仓库结构

```text
skills/thingspanel-connector-dev/   AI Skill 入口
templates/protocol-go/            TCP 插件和设备模拟器
templates/service-go/             三方插件和模拟 HTTP API
docs/                             安装、发布和文档迁移
```

SDK 版本是开发基线。发布插件时记录实际验证的 ThingsPanel 版本、安装器版本及 CPU 架构。安装器和资源中心也需要已接入的签名目录条目和对应插件 ID 的安装路由。

## 参与改进

修改模板后，在受影响的 Go module 执行 `go test ./...`。改动通用开发流程或发布步骤时，复查两套模板，并同步更新中英文首页。变更字段映射时附上可复现的输入样本和预期输出。

## 排查与反馈

| 现象 | 先检查 |
| --- | --- |
| 健康检查失败 | 插件进程、启动日志、`CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID` 和 HTTP 端口 |
| 模拟设备无法建立 TCP 连接 | TCP 监听地址和 `9002` 的网络可达性。安装器默认不映射宿主机端口 |
| 三方设备发现失败 | 插件是否能访问服务地址，租户凭据是否正确。本地联调检查模拟器端口和 API Key |
| MQTT 收到消息但平台未更新 | 设备绑定、MQTT 设备凭据、遥测字段名和设备详情时间戳 |
| 安装页找不到插件或启动失败 | Agent 是否信任签名目录、安装主机是否有对应架构和 ID 的镜像、运行时服务标识是否匹配 |

反馈问题时附上 Kit 与 ThingsPanel 版本、模板类型、目标架构、复现步骤、预期及实际结果。日志、报文和截图请先脱敏。

## 发布状态

当前可按候选版发布试用。两套模板已通过干净目录测试和容器构建，使用模拟平台 API 时，MQTT 订阅端均收到遥测。目录样例已用临时密钥签发并验签。

正式版发布前，在隔离的目标平台分别验证两套模板的签名安装、租户配置、设备绑定和页面遥测读回。支持下行的插件还需验证回执和设备状态。发布压缩包后补齐固定下载链接。
