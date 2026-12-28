# TP-819-v2 T047–T052 免费设备模板，只读候选
同一 Connector Kit 中六项模板任务，复用既有 Modbus 协议插件，无独立插件或新仓库。固定 evcc 458a0261dd771587cf944ce4dc2971eade9f9942 MIT 源与其固定 mbmd af19f17edbe0 BSD-3-Clause 事实点表；保留两份许可与源哈希。厂商协议用于独立核对精确字段和纠正上游偏差，不复制协议正文或设备控制代码。仅 FC03/04。

| 任务 | 型号与配置 | profiles / 字段配置 | 重要范围 |
|---|---|---:|---|
| T047 | Carlo Gavazzi / Victron EM24 RS485 | 3 / 33 | 厂家 EM24 手册总购电 0x003e；修正源 mbmd 的 0x0042（实际为部分电能）。遵守 pinned evcc 移除 export 的约束；PV profile 只有 return_energy。与 E1 不兼容。 |
| T048 | Carlo Gavazzi / Victron EM24_E1 | 3 / 36 | Ethernet 版，TCP 502, unit 1, upstream >=1.8.3；不同总能量寄存器。 |
| T049 | Carlo Gavazzi EM110/111/112、ET112 | 2 / 4 | 源仅 PV/charge，官方标准生产机 low word first，修正 pinned YAML int32 BIG 为 int32 CDAB；按场址确认双向计量、旧 EM110 与早期 engineering samples 区分。 |
| T050 | Carlo Gavazzi ET330/340、EM330/340、EM530/540；Victron ET340、EM530/540；Kostal KEM-C | 6 / 72 | 同一 upstream 家族映射；只选择实物已支持的串口或 Modbus TCP；KEM-C 只得到 pinned alias，厂商精确版型与协议尚待现场核对。各型号电能累计方式不可混同。 |
| T051 | CHINT DTSU666 | 3 / 36 | 标准 3P4W, RTU 默认 9600 8N1, unit 1；IEEE754 与十倍/千倍比例源和厂家一致，非有限值经现有表达式拒绝；不宣称 3P3W、特殊 CT/派生型号可用。 |
| T052 | CHINT ECH10K-TH-EU + CPS ECD500 | 3 / 8 | 仅 pinned EMS-RS485 9600、unit 1，原始 V/I/SOC；不提供异步跨字段乘积，不提供控制或 BMS 其他型号。厂家资料只确认该类产品及 RS485，不是寄存器授权或实机验证。 |

共 20 profiles / 189 字段配置。对 CG24/CG24E/CG300/CG500 厂商资料，signed INT32 low word first 优先于只凭单一上游模板猜测；拒绝厂家说明的溢出值，CG300/500 共用候选按保守高字标记防护。T049 正常 32-bit 最高正数为 overflow sentinel，不填 0；T051 非有限 float 作无效，正负值与有效零值仍保留。

## 查重
认证 GitHub 仓库/PR 检索 18 个精确模型/系列/品牌别名（em24,cg-emt1xx,cg-emt3xx,dtsu666,chint,gavazzi,ech10k,em110,em111,em112,et112,et330,et340,em330,em340,em530,em540,KEM-C）最终均 0；原任务仓库/PR 快照、本机项目名无匹配；现有私有 ThingsPanel/thingspanel-modbus-autoconfig 46 路径无匹配；公开市场 47 plugins/16 templates 无匹配。非私有租户资产的全量搜索。

## 安装和生产前阻塞
仅在隔离的已授权只读网关/设备上，检查设备铭牌、固件、站号、串口参数、方向、传输与字段范围，选择 profile, 用 device_config.protocol_config.CommandRawList 和 model_draft 建立同名字段。禁止切换设备模式、配置、写寄存器或控制。
当前复用 stock Modbus 直接模式仅 FC03，FC04 需要经过实际验证的安全只读网关模式；此前发现 stock gateway 的读配置仍可能派生写功能、短 PDU 异常风险，必须使用已修复且经 v1.4.10 实际验证的只读隔离版本。不能把 JSON 的 read-only 标记当网关运行时 ACL。资源中心发布与正式部署保持阻塞。无市场封套、无租户ID、不宣称真实设备/历史/重连实测；缺测不填零，采集时间为 UTC。

## 验证
python3 build_templates.py 生成配置。python3 verify_sources.py <固定源码与厂家 PDF/pdftotext -layout 提取目录> 检查型号、地址、FC、字序、比例、符号、厂商协议与版本纠偏并生成 source-evidence.json；PDF 文件不附入仓库。verify.sh 是现有 Kit Go overlay 方法，在 stock Modbus 配置实际请求/响应解析与后端 native 模型校验中运行合成值/零值/负值/异常帧、溢出与非有限样本，无生产 SDK 变更。6/6 模板两套均通过，20 profiles/189 字段配置。测试记录见 TEST-RESULTS.txt；实际 v1.4.10 平台导入及在线/历史/重连、真机、市场仍未完成。
