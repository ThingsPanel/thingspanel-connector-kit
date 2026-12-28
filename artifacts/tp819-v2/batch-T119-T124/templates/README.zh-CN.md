# TP-819-v2 T119–T124 免费只读设备模板（离线草案）
按原始免费任务书执行这六个设备模板，仅复用既有 stock Modbus/P001，不另建插件仓库。evcc 精确 MIT 版本 458a0261dd771587cf944ce4dc2971eade9f9942，排除条款及源码 SHA-256 见 source-evidence.json；仅独立整理事实、保留 MIT 许可，不嵌入厂商代码/固件，不向设备发送任何请求或控制。厂商文档公开事实与精确哈希（MPM4000 06/2025 PDF、my-PV 开放点表图）已记录。
- T119 Marstek Jupiter C Plus RS485 115200 8N1 unit1 FC03，仅4个独立 MPPT 和 AC 侧输出/SOC, 无跨采样求和或净电池推断。厂家精确固件点表未取得，不能视为兼容所有实际型号。
- T120 Venus A/D RS485 115200 8N1 或已确认原生 Modbus TCP；每 MPPT 原始功率、独立 AC power 和累计放电，不计算 AC 减 MPPT 净电池功率。源 SOC 32104 在公开代际资料中存在冲突，暂不纳入；当前未获得厂家精确固件点表。累计能量/符号/位宽需硬件确认，禁用于计费或控制。
- T121 Venus E/C 按原始 generation 2、generation 3 显式配置，32202 int32 vs 30006 int16。分别原始 AC 侧功率、两方向累计能量，SOC 32104/34002 等代际资料存在冲突，省略；未获厂家精确固件点表。只支持明确选型后确认的链路，不试扫/自动推断/模式切换，计费前现场确认。
- T122 Matismart 厂家 MPM4000 06/2025 正式公开通讯协议，4 回路 X1..4 分别 offset 0/10000/20000/30000，原生 FC03 TCP 或 RTU 9600 8N1/unit1，FLOAT32 ABCD，功率 kW→W（有符号原始功率，业主按真实 CT 接线验证方向/角色）。总功率为设备单寄存器组，不做异步合计；64位能量 Wh 2512/2528 排除，禁止继电器/告警配置。
- T123 my-PV WiFi Meter 官方开放 FC03 TCP 502/unit1。厂方点表明确总功率 32 ，总进/出电能 34/36（÷800 kWh），三相电流/电压 ÷100，保留 signed 功率。仅标配 75A CT，其他 CT 比例须另行核验；不开设设备设置，不碰 T264–T268 收费候选加热器。
- T124 myStrom legacy /report 固定 GET，授权 token header 或明确无 token 模式；报告会改变 Ws 的统计窗口，需独占采集许可，否则不启动，绝不将 Ws 当累计。**现代保护固件未兼容**：官方 CORS 文档，Go stock P001 1.0.1 自动 Accept-Encoding、Origin/Referer 禁止配置；实测模型化保护响应 HTTP403（预期）且没有关闭或规避保护，旧版 fixture 通过并不足以部署。只记录 power/temp, 不访问 relay/charger/control，不读 boot累计；真实固件仍待核。
## 验证边界
23 profiles / 130 fields。实际 stock Modbus bc604b09f31aaeb49a4fe587094c11886f64614b 读取配置/PDU编码响应/符号/零值/SOC无效/NaN/Inf/异常测试 T119–123 通过；只能经隔离受控只读验证链路，已有短 PDU panic 和派生写指令风险，禁止生产直连。真实后端 native ModelDraft/core.ValidateModel 3b1377269b15d02d6ca272e60b5503ca4fc32b8e 六模板均通过。实际已批准 stock P001 1.0.1 精确源码 3f4a5f419ca369aee60238ba561fdfd55ea7d662 loopback 4 legacy variants 通过，现代 CORS 4 variants 均预期拒绝，禁止改变设备保护设置；未连接真实设备。无平台 1.4.10 实际实例验收、无历史/在线状态/真机验证、无市场提交或正式发布。通过 ./verify.sh 复现，默认使用精确源码路径，Go overlay 不修改实际 reader 源码。
