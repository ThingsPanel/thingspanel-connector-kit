# TP-819-v2 T161–T166 免费 SMA Modbus 计量设备模板（离线草案）
六个原始清单免费任务，仅复用已有 stock Modbus，不另建仓库；既有 P046 SMA Speedwire 为已批 **被动**电表，不能冒称主动 Modbus 逆变器；SMA monitoring 与 SunSpec 现有仓库查重，不复建云/Solar API。在明确支持独立 SunSpec 的设备上应复用原插件，不能把旧原生 SMA 固定地址冒认为 SunSpec。evcc 精确 458a0261dd771587cf944ce4dc2971eade9f9942 MIT 及排除条款来源哈希见 source-evidence.json，仅整理厂家公开点表事实，不复制厂家文档、固件或代码。
SMA 官方 SMA-Modbus-TI-en-10 表确认 FC03/FC04 读功能、BIG 高字在前、原生 SMA 十进制 PDU 直接地址、S32 0x80000000/U32 0xFFFFFFFF 不可用值；本草稿用 stock 支持且厂家标准列出的 FC03 读取完整32位值，不推断真实型号每寄存器 FC03 可用性（需现场正式验证）。保守另拒绝 evcc S32nan 的最大值，SOC只允许0..100。只接业主已启用的隔离 Modbus，不扫描、不更改设备或权限。
- T161 Sunny Tripower Smart Energy **STP5/6/8/10-3SE-40 firmware3.01.09.R V11**。官方精确厂家 ZIP 独立解析17字段均 RO/2字/正确类型，30581 U32（修正原 evcc int32nan），30967第三DC输入不在此表，删除；原始输入输出方向功率/相电流/两个PV输入/电池电流电压SOC，禁止异步净功率或乘积/求和。不声称其它混合机型，不复写云/控制。
- T162 SMA 通用 PV 原生 SMA profile，厂家通用 TI-en-14 (厂家PDF公开镜像) 确定30775 S32 W和30531 U32 整kWh，明确不是每型号可用性表。只供型号固件已核验的 Sunny Boy/Sunny Tripower 设备候选；64位累计不入，整kWh非计费，不推断其他型号。
- T163 **SBS2.5-1VL-10 only**。实际厂家精确 MODBUS-HTML_SBS25-1VL-10_GG10_V11 v3.11.12.R ZIP 核实30775/30531/30845 RO计量和类型、整kWh及SOC单位。原任务标题1.5/2.0 Storage未取得真实厂家型号/点表，不套用 PV Sunny Boy 型号。AC功率非电池端、累计总产出不作电池净能量，64位不入。
- T164 SBS3.7/5.0/6.0-10：厂家实际操作手册支持已启用的本地Modbus，MIT source及通用数据类型的两个候选字段，精确固件点表未取得，不借用2.5设备专属总量。SOC/原始AC功率，不能声明真机正常运行；禁止利用其家庭备电/调度设置。
- T165 Sunny Island 厂家官方 SI-Modbus-BA-en-12 §8.2 明确适用12/13系列和30775/30845，只读，缺少该型号精确累计能量表，64位省略。实际多机拓扑和归属、符号、固件待验。
- T166 Sunny WebBox 原生 SMA legacy，TCP UnitID2 厂家明确Plant Parameters（并非网关ID1或单机ID3+）。官方 WEBBOX-MODBUS-TB-EN-19 §5.3 核对30775 W + 30531整kWh，与T160 Data Manager独立，不套用 SunSpec 模型号；如果现场另有明确SunSpec支持则复用已有插件且另行模型验证。原64位30513省略，真正聚合范围/设备固件待验。
## 验收证据
真实 stock Modbus 读取器 bc604b09f31aaeb49a4fe587094c11886f64614b 配置解析、TCP请求/响应转换、正负/零/不可用哨兵/异常通过；实际 backend native ModelDraft/core.ValidateModel 3b1377269b15d02d6ca272e60b5503ca4fc32b8e 全6项通过。8 profiles / 28 fields。另用 verify_source_facts.py 直接解析厂家 ZIP/PDF，T161/T163/T165/T166 型号RO/类型/地址确认；T162/T164型号表待核。真实平台历史/重连、1.4.10平台实例、真机、正式审批/发布均未进行。已有stock缺陷（短PDU panic与写派生风险）要求现场隔离只读网关及端到端权限/传输验收前不得部署。通过 ./verify.sh 指定精确源码、另按source-evidence.json自行获取厂家公开资料运行 verify_source_facts.py；不会改实际源码，厂家文档未重分发。
