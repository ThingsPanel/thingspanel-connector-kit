# TP-819-v2 T101–T106 免费只读设备模板（离线草案）
范围按原任务 6 个免费 T101–106 编号，使用既有 P001/Modbus/P021 连接器，不建独立仓库。未连接实际设备、不控制、不上架、不发布。evcc 精确提交 458a0261dd771587cf944ce4dc2971eade9f9942，MIT 许可及排除条款，mbmd BSD 3-Clause 保留。第三方软件不嵌入；仅选取公开事实，所有站点示例为 TEST-NET，实际站点待授权。
## 设备映射与阻塞
- T101 Indevolt SolidFlex/PowerFlex 六个原型号，复用现有已批准 P021 1.0.1 精确 a60e711f3d3e7735ab21adb0eef10bc37c0e4d4e，只支持 grid/battery 共七个字段，固定 GetData 只读 POST, Digest/无凭据按授权设备；PV 未实现，六个实际固件/CT/电池极性需确认。不得新增读写方法或发现广播。
- T102 INEPRO PRO380-MOD RTU FC03/9600 8E1/unit1，Float ABCD。厂家 V2.18 附录3标注 5012/14/16/18 为 kW；固定 mbmd 的缩放与原始源单位存在冲突，绝不假设 W，保留无单位的原始功率、PV 按原始方向反转。电能 600C/6018 kWh，V/A 各相；NaN/Inf 拒绝。功率不能自动化/计费，现场校准必需。
- T103 INTILION V05.04 官方点表纠正 evcc：6010/6011/6012 对应三相有功；6014 是 L2 视在功率，严禁作为 L3 有功。明确限此固件版本 FC04，三相分开无异步求和；5040 负值充电，5002 SOC 0–100% 护栏。无控制，不启用写点。
- T104 ioBroker REST-API（非 simple-api），官方公开 exact swagger/handler c7c28577330eec0d1a62ddf9232a1df82fa77241；使用 JSON GET /v1/state/{id} 而不是 /plain；GET 有 value/toggle 即可能写入，禁止任何查询参数、仅固定编码的单状态路径，必须由业主配置严格只读 account ACL 及 HTTP 网关路径白名单，在验证之前不激活。每个数字态独立绑定，确认单位和极性、HTTPS 证书校验；只读功率/SOC/电量，禁止充电控制、ABC 状态转换、自动发现。/rest-api web extension 由已授权安装方明确确认。user/password 示例为替换占位符；实际保密值仅 AccessPoint。样本 ts 校验保持，P001 不检查数据年龄。
- T105 IOmeter 官方 LAN flat /v1/json 避免 /v1/reading 动态 OBIS 数组；Wh→kWh，输入/输出分开，功率符号保留，agePower 仅遥测不构成新鲜度检查；厂家会对未提供的 L2/L3 补零，故不输出相功率。仅隔离 LAN，缺字段拒绝/不补零，生产待新鲜度门槛。
- T106 IoTaWatt 官方 /query?select=[series.watts]&begin=s-10s&end=s&group=all&format=json&header=yes&missing=null&limit=1 单序列短区间均值，显式不将缺值变为0；更换 series 要同时更换 success_value（响应 labels[0] 必须按授权设备确认）。累计能量、三相求和、不安全长窗口历史均未接入，当前不是瞬时功率；旧 P001 不能强制所有行数/时间范围/新鲜度验证，禁止生产直到补齐。
## 证据
source-evidence.json 保存精确源码哈希与 authenticated GH/市场查重数量。真正旧 Modbus 读取器 bc604b09f31aaeb49a4fe587094c11886f64614b 解析、编码、响应转换、异常、符号、零值验证；直接模式 FC03 only，T103 FC04 必须独立验证隔离只读网关。已知短 PDU panic 与写命令派生风险，禁止生产直连。旧批准 P001 1.0.0 cb80cab0f874824e4af2f2d309614c023914072f 实际 loopback HTTP fixture 固定路径和 query，ioBroker basic fixture、时间戳、缺值、断线恢复，通过；P021 approved exact source 实际 GetData/Digest mock 及全七字段恢复通过。native backend 3b1377269b15d02d6ca272e60b5503ca4fc32b8e ModelDraft/core.ValidateModel 六份全部通过，未修改后端/协议源码。./verify.sh 通过设定各精确源码路径可复现。此为离线合成测试，不等同正式平台验收、历史入库测试、真机验收、审批或正式发布。
