# TP-819-v2 T143–T148 免费计量设备模板（离线草案）
严格按原始免费任务6项，四份只读草案、两个阻塞记录，无独立插件仓库、不连接真实设备、不市场发布。复用已有 stock Modbus 读取器；原始 evcc MIT 精确 458a0261dd771587cf944ce4dc2971eade9f9942、mbmd BSD-3-Clause 精确 af19f17edbe0、排除条款与来源哈希可查 source-evidence.json。仅独立整理设备公开点表事实，不转发/复制厂家原文或代码。
- T143 SBC ALE3D5FD10（单向）/ALE3B5FD00（双向）/AWD3D5WD00。厂家 ALE3 2025年11月表及 AWD3 2017年5月表实际核实；R-1 才是 PDU，RTU 9600 8E1 示例（现场已授权实际配置优先）。ALE3D 的 R28/32 为两费率累计（不是通用进口/出口）；ALE3B 双向累计确认，功率/电流符号线端编码不明省略；AWD3 R32/33 未使用，功率、能量各10倍 ALE3倍率；电流 5:5 CT 0.1A/原值，其它 1A/原值，分别配置。绝不自动写 CT、地址、计数器，不推断 PV 功率方向，16位功率/电流单向量，故双向实时功率仍待验。
- T144 Schneider iEM3150/3250/3350 及 iEM3155/3255/3355 Modbus 专属，DOCA0005EN-16 厂家表。PDU hex 0x0BF3 等 Float32 kW，转换 W；RMS 不随 PV 反转，PV 仅双向模型且实际 CT 符号需核，基本型号不可输出反向电能。厂家另有浮点 0xB02B / 0xB02D kWh 精确替代，64位未配置，浮点累计精度受限，不作计费依据。精确固件/串口/中性点/实际设备待验。
- T145 Schneider MicroLogic E/P/H/X：厂家 common dataset 只读取电流、电压、功率。TCP IFE/EIFE unit255；IFM RTU 设备已授权地址1–247，示例1（决不使用RTU255）。有效中性点/系统类型40/41及功率符号由具备资质的现场专家验证，禁止设备配置、控制、跳闸、复位。单字段读取不能替代原84点同块，绝不异步合计；能量 uint64 排除。NaN/Inf、负RMS及不合规功率/电压量程拒绝，但设备状态/权限/硬件未验，禁止生产。
- T146 SENEC.Connect 官方 developer portal 允许已订阅客户的密钥用于第三方工具，但必须关联账户及产品，公开页未提供已验证收费/使用许可/数据权限/额度/schema；免费开发任务先记录阻塞，不建立配置、不调用真实 API、不使用账户。现有 P001 可候选复用，需厂方确认许可和稳定每设备身份后验证；不等于完成。
- T147 SENEC.Home 本地 lala.cgi 无厂家批准公共文档、需 POST+hex IEEE数值、旧来源含不安全 TLS；现有 P001 GET / 严格 TLS 不支持。阻塞，需合法明示本地 API/版本及鉴权/证书说明，不绕过安全，不复制控制项。
- T148 Senergy SE 4/5/6KTL-S1/G2 / SolarMax SP：仅原 MIT 己知 FC03 TCP unit1 PAC 4151 和 Total 4129 的 uint32 raw 数据，厂家 exact 点表/比例/字序/LAN 模式未取得，单位为空，严禁用于真实功率、电能、计费与控制。相邻 T149/T182/T183 独立，不重建。
## 验证
实际 stock Modbus bc604b09f31aaeb49a4fe587094c11886f64614b 配置/PDU/零/符号/比例/异常/float 非有限值和范围测试四任务通过；实际 backend native ModelDraft/core.ValidateModel 3b1377269b15d02d6ca272e60b5503ca4fc32b8e 四任务 12 profiles / 119 fields 通过（另2项未配置、未测试）。短PDU异常和写指令派生已知风险，实际激活前必须安全隔离只读网关和专门权限/传输验证；不得直连生产。Go overlay 用测试路径不改 reader 源码。平台1.4.10实例、实际历史/重连、真机、审核、发布均未进行。通过 ./verify.sh 指定 exact repo 可复现。
