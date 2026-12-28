# TP-819-v2 免费只读模板 T023/T024/T025/T029（离线交付）
复用已存在官方 Modbus 插件，不另建仓、不实现控制。四任务共 **10 profiles / 23 字段映射**，固定 evcc MIT 来源，仅独立实现厂家公开数据点事实，保留原始许可，排除赞助内容、写入及控制逻辑。以下均为离线配置和合成解释验证，不是可直接部署的便携发布包。
- T023（2 profiles / 3字段）：兼容 ISG 的 LWA/LWZ 与 THZ，FC04 原始 SG 状态和生活热水温度。拒绝厂家缺测码及 LWZ 传感器故障值。
- T024（3 / 7）：WPM 3/3i，FC04 原始 SG 状态、热水/缓冲温度及只读目标值回读；不输出未经证实功耗。仅在运营方合法启用的 ISG Modbus 扩展上适用。
- T025（3 / 7）：WPMsystem 基础温度与状态，**删除**两个未获实际厂家点表证实的 HP1 inverter 功率配置；不能据此解锁或读取其他扩展寄存器。
- T029（2 / 6）：Waveshare Modbus POE ETH IO 8CH 官方文档确认 FC02 输入通道1–8在线地址0–7；仅交付前两路或四路原始0/1。其他原任务厂商、型号、模块地址累积或输入电平语义仍待独立核实，不能宣称兼容。禁止据此进行FNN限电、减载、停机、输出/继电器控制。型号只读操作须由现场人员授权。

## 安装配置（仅说明，现场部署 HOLD）
1. 确认现场型号/固件、厂商合法启用的协议、网关和子设备真实单元ID。实际输入通道或点位必须与厂家文档一致，不能直接照默认slave值配置。
2. 先在隔离测试环境安装现有官方 Modbus 1.0.2，使用连接型 Modbus TCP 网关（网关设备类型2）及子设备（类型3、协议 MODBUS_TCP、连接方式 A、禁自动注册）。普通设备TCP slave 不能直接作为入站网关。现有 direct TCP 模式只支持FC03，本组FC04/FC02不得使用它。
3. 每次只选对应文件中的一个 profile；通过平台支持的正常设备配置/物模型编辑路线应用 `device_config.protocol_config.CommandRawList` 和 `model_draft` 的只读 TELEMETRY 字段。按真实型号确认地址、单位、比例、从站ID和15秒采集周期；未机械拼装成可导入 marketplace 便携包，不能声明模板已经导入或安装。
4. **硬性隔离先决条件**：stock 精确源 bc604b09 的只读模型及采集指令不等于写保护，命令路径可能派生写。必须由独立于ThingsPanel和协议插件的不可绕过、fail-closed 的只读协议网关/代理，禁止全部写与非必要功能码，仅允许该profile列明的设备ID、FC02或FC04、地址、数量、方向；租户服务、设备控制权限及自动化控制全部禁用。防火墙端口白名单本身无法辨别功能码，不足以保障只读，禁止通往原设备的其他直连路径。
5. 代理必须同时校验请求/响应关联、功能码、单元ID、响应长度和读取数量的一致性；对缺数据、异常帧、错误长度与非法状态拒绝放行，不能让 stock 解码器接触不可信帧。此只读代理及异常防护当前未现场/平台验收，不能据本离线成果部署。禁止绕过官方权限、刷写固件、测试实际写入或连接真实设备。
6. 只有通过独立代理安全验证及真实平台合成导入/当前、历史、异常、重连等验收才能转至明确授权的物理测试。任何缺项都保持 HOLD，不能把此次源码测试当作正式平台/市场发布。

## 资料与验收
- 厂家：[Stiebel ISG Modbus 手册](https://www.stiebel-eltron.de/static/ste/docportal/commissioning/DM0000040850-hhc.pdf)、[Waveshare Development Protocol](https://docs.waveshare.com/RS232-RS485-CAN-DALI2/Modbus_POE_ETH_IO_8CH/Development-Protocol)。来源、上游MIT提交及逐字段证据见 source-evidence.json 与 LICENSE.evcc-MIT。
- 查重：Kit main 无相同任务文件；已存在 PR7 唯一同任务匹配，本次直接更新其分支，不重复开仓或PR。保留原查重证据。
- 复验：`MODBUS_REPO=<已授权 stock bc604b09 checkout> ENCORE_DIR=<已授权 native schema checkout>/encore-api bash verify.sh`，仅 Go overlay 离线合成测试（不会部署服务/联网设备，也不修改运行时源）。原12/31 profile测试已完成；排除未核权范围后，本次10/23逐项实际结果见 acceptance.json。
- stock 解码器的异常短PDU边界诊断仅表示已知缺陷复现；绝不代表异常输入全面安全或可部署。仅保留确认后的 read-field 配置。所有平台、真机及市场发布状态仍未验收。
