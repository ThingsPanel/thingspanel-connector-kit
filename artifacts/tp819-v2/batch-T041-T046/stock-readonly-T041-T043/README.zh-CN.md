# TP-819-v2 T041、T042、T043 厂商点表限定的免费只读离线模板

复用既有官方 Modbus 插件，不新建独立插件仓库。本 PR 仅从原 [Kit PR11](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/11)（0d3150ed3f2c8454c374404ebbdac8a8cd69b3dd）提取有公开厂商依据及固定开源许可的只读范围，共 5 profiles / 14 字段；原路径、evcc MIT 许可和固定源码 458a0261dd771587cf944ce4dc2971eade9f9942 保留，原测试已经覆盖全部字段，本次针对实际保留字段重新运行 stock 请求/响应解码和 native core schema 离线 overlay。T042/T043 原 JSON 字节不变，T041 精确缩减为仅电池 SOC，保留该字段的 command/native/legacy 记录不变；[精确字段和哈希](scope.json)、[固定源码子集证据](source-evidence.json)。厂家文档只引用事实，不复制手册或厂家程序。去重：认证组织 295 仓无精确型号新仓，现有主分支无 T041/T042/T043 路径；原 PR11 是唯一对应交付，后续不得重复合并重叠范围。未核权、未明确厂家点表或未证实字段不纳入可部署范围。

| 任务 | 精确限定 profile 与字段 | 依据/条件 |
|---|---|---|
| [T041 Anker SOLIX X1](../templates/T041-anker-solix-x1.json) | battery-tcpip，FC04 PDU 10014 UINT16，比例1，SOC % | [官方协议下载页](https://support.ankersolix.com/s/download-preview?urlname=Anker-SOLIX-X1-Series-Modbus-Protocol)，[V1.0.0 2025-08-07](https://salesforce-knowledge-download.s3.us-west-2.amazonaws.com/000029136/en_US/000029136.pdf)，Summary 显示集成 SOC，TCP 502，默认1。精确设备/固件先确认，原上游证据仅 1.0.16.1；不能把未安装电池读数当真实值。所有 32 位 CDAB、meter方向、未核 firmware 能耗和控制均不交付，其他电池功率/PV/grid 配置剔除。 |
| [T042 ASKOHEAT+](../templates/T042-askoheat.json) | aux-tcpip，FC04 PDU 317 UINT16，W，比例1 | [ASKOMA Modbus Energy Manager block](https://www.download.askoma.com/askofamily_plus/modbus/askoheat-modbus.html)，3.1.1+ 厂商明确此读寄存器、实际电加热负荷与 FC04，旧型号 [ASKOHEAT+](https://www.askoma.com/en/products/products-for-the-pv-market/askoheat.html) 已停售，不推定2.0兼容。仅原免费 meter 功率；读回状态不是安全温控反馈，不作控制。其他 charger 冻结待核权，不访问。 |
| [T043 Atmoce MG100](../templates/T043-atmoce.json) | grid-tcpip 7、pv-tcpip 2、battery-tcpip 3 字段，FC03，BIG，TCP 502 默认1 | [厂商 Atmoce Gateway Modbus V1.0, 2025-02-25（公开伙伴 Loxone 所载）](https://api.library.loxone.com/downloader/file/2322/Atmoce%20Gateway%20Modbus_Protocol%20Interface%20Description_en.pdf)，明确 MG100、FC03、BE 类型，功率 60069/71/73、相 V/A 60089–94、SOC 60095、额定 PV 功率 60027、额定电池容量 60031 与原比例一致；额定量不代表实际生产/储能。厂商值 kW /1000 换算 W，额定容量 kWh /1000；现场方向、实际相数、MG100 固件≥01.01.00.18.10 仍须授权验证。curtailer/所有控制/64位累计能耗完全排除。 |

T044–T046 仍是开源点表离线草稿，未取得精确厂商表，不在本 PR；原 BSD-3-Clause 来源及许可仅留原 PR11，未复制任何其代码/数据。

## 安装配置与约束

1. 只在隔离的合成实验网关上按现有 ThingsPanel Modbus 已有安装方式，管理员提供精确授权的站号、设备地址范围与受信网关。正式设备实装、实际租户配置流程、物模型发布与绑定仍未验；此处无 tenant ID/凭据、无市场原生封套，不是可直接导入发布的市场包。
2. 使用表中精确 profile 的 model_draft / legacy_thing_model.telemetry 建只读物模型，再以 device_config.protocol_config.CommandRawList 建对应网关子设备读取配置；以真实安装员确认站号、已启用的授权协议、固件和相数为前提。不能把网关子设备 TCP profile 改称独立 TCP provider。不要变更设备控制、充放电、网络和安全设置、温度设定或切换主从；只读取。
3. 必须独立经只读代理/网关按目标、站号、FC03/04、地址、数量严格白名单化；拒绝一切其它帧、写函数、短异常帧、越界/畸形或未经授权请求与响应。stock 通用插件并非全局禁写，直接 FC04 和短 PDU/派生写限制未修。不验证台架/代理实际设置之前禁止生产直连。MODBUS TCP 未加密版本只许隔离授权 LAN；不得公网暴露。
4. 确认真实物理拓扑、导线/相数及器件在位、厂商明确运行状态，并用外部有效性机制排除离线、故障、非法值、陈旧和缺测；SOC 限定实际电池与0–100，ASKOHEAT+ 需区分厂家状态条件与负荷读回，不把0当热安全证明；Atmoce功率符号/状态按实物核对。原模板不负责此额外 gate，缺失时不得启用现场采集或以其驱动其它动作。无自动写入或控制。记录真实当前/历史、正常断开、重连和有序清理，再另行评估便携包，不捏造现场证据。

## 验收边界

[本次 scoped-offline-test.txt](scoped-offline-test.txt) 对 3 个模板 5 profiles / 14 fields 的现有 stock Modbus 请求编码/响应解析（合法正/负/零、明确异常响应）及 native core 物模型校验均 PASS；stock source bc604b09f31aaeb49a4fe587094c11886f64614b，native core source 3b1377269b15d02d6ca272e60b5503ca4fc32b8e，原 overlay 测试逻辑仅改测试 fixture 数量 6→3。未更改插件/后端或公开其私有源码。原 6 项16 profiles/101 fields 完整离线日志无损压缩留作出处，不等于对未纳入任务给出认可。没有实际 v1.4.10 平台导入/绑定/current/history/online/重连、native provider、便携市场包或真实设备验收；无市场提交及正式发布。此正常 PR 仅是已离线验证的有限源模型与配置交付，不宣称平台验收已通过，更不宣称整个模板或原组完成。
