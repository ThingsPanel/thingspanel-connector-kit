# ThingsPanel OPC UA Robotics connector

此独立插件使用 OPC UA TCP 客户端连接机器人控制器，从 Objects 文件夹递归浏览层级引用，发现目标命名空间中的变量节点，并读取变量当前值。它面向 OPC 40010-1 Robotics 信息模型的只读遥测接入。

## 配置

SDK 接入点配置字段如下。ThingsPanel runtime 会补充 `source_id`，驱动不需要 `remote_id`。

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `endpoint` | 是 | OPC UA 地址，例如 `opc.tcp://robot-controller:4840` |
| `username` / `password` | 否 | 用户名认证，留空使用匿名认证 |
| `namespace_uri` | 否 | 默认 `http://opcfoundation.org/UA/Robotics/`，只发现此命名空间下的变量。设为空字符串会发现 Objects 下所有变量 |
| `browse_depth` | 否 | Objects 以下的最大浏览层数，默认 12，允许 1 到 64 |
| `source_id` | 由 runtime 注入 | 相同来源保持固定值，用于生成 ThingsPanel 设备编号 |

`Discover` 返回服务器的 NodeId 字符串作为设备 ID，因此同一服务器地址空间内 ID 稳定。`Collect` 返回与发现 ID 完全一致的键，数据含 `value`、`node_id`、`status_code`，服务器提供时还含 `source_timestamp`。不可读或读失败的节点会从该轮采集结果略过。

## 构建与运行

在此目录独立构建和测试，不依赖仓库根 go.mod。

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ./opcua-robotics .
```

容器镜像可用 `docker build -t opcua-robotics:local .` 构建。运行时至少设置 `CONNECTOR_SERVICE_IDENTIFIER=opcua-robotics`、`CONNECTOR_INSTANCE_ID`、`TP_PLUGIN_RUNTIME_TOKEN`、`THINGSPANEL_BACKEND_URL` 和 `TP_MQTT_BROKER`。SDK 管理绑定与遥测上报，用户和密码在 ThingsPanel 接入点配置内提供。

## 可复现样本

`fixtures/normalized-read.sample.json` 是 Discover / Collect 返回结构的离线示例。集成测试 `TestDiscoverCollectAgainstLocalOPCUAServer` 会启动本机 gopcua OPC UA 服务，再通过驱动真正发出 OPC UA Browse 和 Read 请求验证发现、稳定 ID、读取值。`TestDriverRejectsInvalidEndpoint` 覆盖格式错误和无法连接的失败场景。执行 `GOMAXPROCS=2 go test -p 2 ./...` 可重复运行。

## 协议与范围

- 只执行 OPC UA 浏览和变量值读取，不写值、不调用方法、不订阅、不控制机器人。
- 连接安全模式当前固定为 `SecurityPolicy None` / `MessageSecurityMode None`。用户名和密码只用于 OPC UA 用户身份认证，敏感现场需通过受信网络隔离。证书信任配置和加密通道尚未实现。
- 通过 OPC Foundation Robotics 命名空间 URI 过滤变量，并按服务器实际引用拓扑遍历。服务器必须发布 Robotics NodeSet 和可读变量。当前没有按 `MotionDeviceSystemType` 实例聚合逻辑，每个变量节点在 ThingsPanel 中独立呈现为设备。
- 本地测试只证明协议调用路径与 SDK 驱动函数契约可工作，不代表对特定厂商控制器、真实 Robotics NodeSet 实例、现场权限策略或吞吐表现完成验收。

## 参考与许可

- OPC Foundation, [OPC 40010-1 OPC UA for Robotics](https://reference.opcfoundation.org/specs/OPC-40010-1)，当前发布版 1.02，命名空间 `http://opcfoundation.org/UA/Robotics/`。规范及配套模型遵循 OPC Foundation 页面所列许可条款。
- OPC Foundation, [官方 UA NodeSet 仓库](https://github.com/OPCFoundation/UA-Nodeset)，Robotics 模型文件位于该仓库 Robotics 目录。
- [gopcua/opcua](https://github.com/gopcua/opcua)，依赖版本 `v0.9.5`，MIT 许可。用于 OPC UA client/server 通信与本地协议集成测试。
- ThingsPanel `device-connector-sdk-go v1.1.0` 用于接入点生命周期、服务访问和上报。

