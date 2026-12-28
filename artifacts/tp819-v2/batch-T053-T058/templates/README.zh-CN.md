# TP-819-v2 T053–T058 免费设备模板只读候选
六个原始任务，同一 Connector Kit，复用已有已批准 HTTP poll 1.0.0/P001 及现有 Modbus 协议插件；不创建独立插件仓库，不改任何运行时或生产。固定 evcc 458a0261dd771587cf944ce4dc2971eade9f9942 MIT 事实，DDM 的 fixed mbmd af19f17edbe0 BSD-3-Clause，Cozify API Apache-2.0 与 Aandewiel MIT 固件公开协议事实。保留参考许可文本，厂商手册/数据/实际凭据不提交。

| 任务 | 型号和范围 | profiles / 字段配置 | 边界 |
|---|---|---:|---|
| T053 | Cozify HAN | 1/10 | 厂家当前 OpenAPI GET /meter（旧 /meter/data 未列入当前文档），合法无认证 LAN read，独立进口/出口功率、电能、可选相电压/电流。保留 HAN receipt timestamp（P001浮点转换亚微秒误差，不保证精确毫秒）。 |
| T054 | DDM18SD | 2/4 | FC04 0x0012 raw instantaneous；厂商说明扫描表存在 W/kW/kWh语义冲突，不标单位或计算。0x0100 kWh 总计量。保留合成 float finite 校验，无继电器/参数写入。 |
| T055 | Deye/Bosswerk/Anker/Sunsynk Micro inverter | 2/6 | 标准 Modbus，只读三点 86/63/16。真实 Solarman V5 TCP8899 需复用已批准 P048，不创建/重复 proprietary connector。 |
| T056 | Deye/Sunsynk Storage (hybrid) inverter | 6/24 | 仅来自 single-phase protocol family；T002 三相混合另项，不混用；78/80 非连续购电计数无法保证跨字段一致，省略；各 PV input 单独字段，不合成总功率；实际只选实物已支持的通道。 |
| T057 | Deye/Sunsynk String inverter | 2/6 | 与 T055 共用同一事实三点逻辑与字段名，但原任务确指定不同型号，保留独立模板，不建插件。仅实际兼容标准 Modbus。 |
| T058 | Aandewiel DSMRloggerAPI | 1/14 | 开发者明确保留兼容 GET /api/v0/sm/actual，稳定具名 JSON map；v1/actual 动态具名数组 stock P001 无选择器功能，禁猜固定索引。独立方向功率，phase 可选。 |

共 14 profiles / 64 字段配置。T053/T058 使用已经批准 P001 1.0.0 exact cb80cab0f874824e4af2f2d309614c023914072f，并未使用尚未合并发布的 weighted_terms P050 51e6da76；净功率不推断，方向分别采集，缺测不填零。T053 的官方 /meter 是不同固件协议选择，原 /meter/data 未验证，T058 是文档明确保留的 v0 兼容版本，不宣称 v1 动态数组已支持。HTTP 只能在所有者授权的隔离局域网经固定 GET 路径、禁止查询和其他方法的代理；P001 destination allowlist 不等同于路径ACL。禁调用 OTA、token、设备配置、控制、telegram，仅采集本模板白名单数字，不接收身份证明/原始用电报文入模型。T058 的 DSMR 时间格式不在现有 P001 解析范围，只使用插件观察UTC时间；T053/T058 均无样本时效强校验，仍需实际现场验证。

T054 原 mbmd 意图将 power 作为 W，但厂家扫描数据表瞬时功率标签在能量单位处不明确。不能声称 W/kW 的真实倍率，只提供 raw 和总电能；禁止自动化/结算使用 raw。T055/T056/T057 厂商单相协议镜像用于独立核点，不代表所有 OEM、固件、微逆、组串、混合型号接口相同；只部署在已确认支持相同原生Modbus或标准授权 Modbus TCP gateway 的模型，logger cloud/其他专用封装不在此。T056 SOC 超过100拒绝，CT方向以厂家及实际测量核对。写入、控制、固件、配置一律不实施。

## 查重
认证 GH 仓库/PR 关键词 cozify/ddm18sd/deye/sunsynk/bosswerk/dsmrlogger/aandewiel 均0（按原任务 GitHub/PR 快照、本机、私有 ThingsPanel/thingspanel-modbus-autoconfig 46路径核查无对应模板），公开 47 plugins/16 templates 无同名；匹配到已批准 P048 Solarman V5 1.0.0 已有同三读点，但 transport 是非标准 V5 封装，T055 复用完全相同字段语义、遇实物 V5 直接使用 P048。T002 三相混合、P072 收费充电器不重复。没有其他同名公开资产，不等于已检查全量私有租户模板。

## 部署门槛
使用隔离授权环境内正确实际设备、固件、站号、串口参数、网关通道、物模型配置和现场对照；所有配置仅 FC03/04，无任何写路径。stock Modbus 直接模式只覆盖 FC03，FC04需安全网关；现有短帧/读配置派生写功能风险必须先修复并经平台隔离验证，模板只读标识不是运行时访问控制。未做真机和实际 v1.4.10 平台安装、在线/历史和重连，也未提交市场，不能直接宣称发布。

## 验证
build_templates.py 生成配置。verify_sources.py <固定源码和厂家/开发者资料目录> 用源码事实和厂商/开发者公开合同、SHA256 记录证据：Cozify /meter schema，DSMR API docs v0 map 及 MIT router+serializer，DDM厂商扫描页和固定mbmd，Deye read register 地址参考。无源手册正文外泄。verify.sh 通过当前 stock Modbus 请求/响应、批准 P001 真实 parser/loopback HTTP GET 与后端原生 thingmodel Go overlay 运行，未修改生产。三套合成测试分别 4/4、2/2、6/6 PASS；14 profiles、64 个字段配置。HTTP 模拟正常/真实零值/单相缺失/异常/错误结构/离线恢复均通过；Modbus 正负/零、非有限、超范围 SOC、异常响应全通过，未声称短帧/写派生风险已解决。
