# TP-819-v2 T095–T100 免费设备模板（离线草案）
本批只使用既有 ThingsPanel Connector Kit/P001/Modbus/Hoymiles 连接器，不建独立插件仓库，不发布、不配置任何真机、不发送控制请求。严格按原始任务清单 6 个免费条目，2 个 curtailer 子项仅记录未完成；保留 MIT / Apache-2.0 上游署名与许可。原始 evcc 精确提交为 458a0261dd771587cf944ce4dc2971eade9f9942，排除条款及映射源文件 SHA256 在 source-evidence.json。源材料事实独立整理，不嵌入厂商程序、设备标识或凭据。所有配置地址为示例 TEST-NET，实际站点须业主批准，使用固定 GET 和明确授权 CIDR；禁止扫描、广域放行、云 API、设备写操作。
## 范围
- T095 Hoymiles HMS 经 ESP32 dtuGateway（不是 OpenDTU 或 AhoyDTU）。源码已核定 GET /api/data.json 中 grid.p、grid.tE；确切固件把真实 0W 表示为字符串 "--"，拒绝而非假报 0。固件有数值 uptodate，但批准的 P001 字符串成功标志与样本新鲜度策略不能验证它；离线候选，生产禁用直到新鲜度校验完善。源数据能量单位及固件现场版本待核验。
- T096 Hoymiles HM/HMS OpenDTU，市场已有批准 Hoymiles-DTU 1.0.0（精确源码 3c383a998f1d9b42c9717bca51d3f929dff9ffd4）直接复用，每个 inverter 独立绑定，确认单位、数据年龄 <=120s、缺测不补零。现有插件不提供 all-inverter station aggregate 与额定功率；不另造连接器。
- T097 Huawei EMMA、T098 Huawei SmartLogger：只读 FC03 TCP unit 0，不在 RTU 上使用广播地址。均仅已知点表范围；64位累计总量不纳入，EMMA 电池特殊无效值拒绝，禁止限功率、储能控制、云方案、自动转发探测。厂商精确固件点表及连接时序待核，T098 1s connect delay 未被单字段配置表达。
- T099 IAMMETER WEM3080T/3046T/3050T，官方 NEM 说明及 JSON 定义，固定 /api/monitorjson，三相前三行、第四行只用聚合功率及双向能量。NEM 必须由业主确认开启，本模板不修改配置；PV 符号反转、进出能量互换需实际 CT 安装验证。无四行结构拒绝。T007 单相另有任务不复写。
- T100 IBC Solar HomeOne：RJ45-7 原生 TCP unit 3，外接电表已安装方可读每相电网功率。FC04 地址按 pinned source 零基协议地址，L1–L3 CDAB，PV/BAT BIG，SOC 超界拒绝。不计算异步相加，不纳入 RS485（串行接口/参数待确认）。厂商使用手册验证 Ethernet，但未获得厂商精确公开点表；固件/映射硬件待验。
## 安全及测试边界
实际现有 Modbus 读取配置/请求/解码测试使用 bc604b09f31aaeb49a4fe587094c11886f64614b；本批 FC03/FC04 草案仅给受控只读现场网关/经验证的链路使用：stock direct mode FC03 only，FC04 需要验证网关，短 PDU 可能 panic、现有插件字段存在写命令派生风险，禁止在生产激活直到修复和只读权限端到端验收。旧批准 P001 1.0.0 cb80cab0f874824e4af2f2d309614c023914072f 的实际 loopback fixtures；1.0.1 未假设功能扩展。HTTP P001 不验证新鲜度或历史，当前仅具备模型和模拟采集测试。现有 Hoymiles DTU 1.0.0 实际 reader 内测单台逆变器 6 字段、零值、错误单位、过期、断线恢复；不等于平台验收。native ModelDraft/core.ValidateModel 使用 backend commit 3b1377269b15d02d6ca272e60b5503ca4fc32b8e，真实校验字段为 TELEMETRY/read/observe，无 write。
13 profiles / 70 fields, 3 Modbus tasks / 2 P001 HTTP tasks / 1 existing Hoymiles reusable task and all six native schema tests PASS. 所有真实设备、1.4.10 平台实例完整验收、历史、重连状态、生产、审核/正式发布均未进行。测试失败/断线不代表真实设备。
复现：设 MODBUS_REPO、ENCORE_DIR、P001_REPO、HOYMILES_REPO 至上述精确源码，运行 ./verify.sh；Go overlay 不修改现有源码。TEST-RESULTS.txt 为实际终端概要。
