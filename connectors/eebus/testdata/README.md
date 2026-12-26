# 离线协议样本

这些是为本插件人工构造的最小 **SPINE 协议样本**，不是现场抓包，不代表真实设备验收。JSON 是 SHIP 层解包后 `spine-go` 解析器接收的对象格式，不是通用遥测接口。测试通过 `DeviceRemote.HandleSpineMesssage` 回放，连接/发送端只在内存中替代，不启动网络服务。

顺序：

1. `01-discovery.json`：一个电力子表实体 `[1]`，Measurement、ElectricalConnection 服务端特性。
2. `02-usecases.json`：`MonitoredUnit` actor，`monitoringOfPowerConsumption` 场景 1–5。
3. `03-electrical-description.json`：正能量方向为 consume。
4. `04-electrical-parameters.json`：总功率 measurementId 0 关联电连接 0。
5. `05-measurement-description.json`：总功率 W、输入能量 kWh、输出能量 Wh、频率 Hz。
6. `06-measurements.json`：1234.5 W、12.5 kWh、-500 Wh、50.01 Hz。

预期驱动值：`power_w=1234.5`、`energy_consumed_wh=12500`、`energy_produced_wh=-500`、`frequency_hz=50.01`。`connected` 和接收时间在驱动处理时附加。测试按本地创建的客户端特性类型修正目的特性编号；测量载荷不改写。首次测量在测试中改为带正确 msgCounterReference 的 reply，以完成上游初始读请求；后续按 notify 回放。原始样本不带测量时间戳，测试另行加入一小时前时间戳验证失效。

反例覆盖：非法配置、缺少私钥、未信任 SKI、无设备、断线、过期字段、部分更新不续期其他字段、错误值状态、错误单位、元数据改变使旧值失效、历史样本、坏 JSON、取消请求、同进程配置冲突。证书工具另外测试合法 SHIP 身份生成与拒绝覆盖。
