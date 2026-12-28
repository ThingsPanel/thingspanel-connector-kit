# TP-819-v2 免费设备模板：T011 / T014 / T015 RTU 已验范围

从原 [Kit 草稿 PR #3](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/3)（`fe09f41e27049d18dbd1b891792abbceae969178`）仅提取已通过实际 v1.4.10 隔离平台的三个 RTU profile，共 8 个字段。原路径不变；T011/T014 完整 JSON 字节原样，T015 仅删除未验收的第二个 TCP profile 与分隔符，首个 RTU profile 序列化字节不变。MIT notice 原样保留，源 evcc 固定 `458a0261dd771587cf944ce4dc2971eade9f9942`，厂商链接为事实核验而非厂商背书。后续合并原草稿需去除已重叠范围、保留尚未验收的任务独立评审，不另创建插件仓库。原 JSON 历史状态与宽泛 OEM 别名是草稿来源原文；本 README 和验收证据仅覆盖以下精确产品/RTU 范围，不正面认定其他别名、固件或传输变种。原模板标签 `1.0.0-offline` 不是已发布版本。

| 任务 / 已验收范围 | 厂商交叉核验、安装约束 |
|---|---|
| [T011 EVSE DIN RS485](../../batch02/templates/T011-evse-din.json) 1 profile / 3字段 | [EV Racing](https://www.evracing.cz/en/evse-din-rs485/)、[2019 厂商数据表](https://www.evmotion.eu/user/related_files/evse-wb-din_20190205.pdf#page=23)。RTU 9600 8N1 默认站号1；FC03 PDU 1002/1000/1005，对应 CP 原始状态、设定电流读回、固件原始字，不把设定值当实测。 |
| [T014 Schrack i-CHARGE CION Home/Semipublic](../../batch02/templates/T014-icharge-cion.json) 1 profile / 2字段 | [厂商寄存器表](https://image.schrack.com/bedienungsanleitungen/a_emcion_homecontroller_modbus.pdf)。RTU 原模板站号1，实际通信设置需现场授权核对；FC03 PDU 139/100 为原始 ASCII CP 状态、许可读回，后者不是充电运行状态或功率。 |
| [T015 OBO Bettermann Ion Basic](../../batch02/templates/T015-obo.json) 1 profile / 3字段 | [2024-11 厂商手册第26页表8](https://www.obo-bettermann.com/out/media/10-100_LIS_MA_Ion%20Wallboxes_EN_2024-11.pdf#page=26)。RTU 19200 8E1 默认站号101；FC03 PDU 11/5/28 对应 CP 原始状态、充电许可读回、通讯超时设定读回。未验 TCP profile 已删除，原 JSON RTU notes 中的 TCP 字样只属历史来源，不是已验证或推荐传输。 |

## 安装配置

1. 对于有权管理员，在隔离 ThingsPanel 官方 v1.4.10 安装已有官方签名 Modbus 插件，使用独立批准网关连接范围，不另装同类插件。该验收采用历史签名 release `plugin-connectors-v1.0.2` 的精确 stock AMD64 归档，不是最新默认 Pages 的专用复验。
2. 仅使用各 JSON 的 `status-rs485` profile，在物模型中按 `legacy_thing_model.telemetry` 创建遥测字段；在平台建立 Modbus RTU 网关及子设备配置，使用 `device_config.protocol_config.CommandRawList` 精确限定读取 PDU。按实际串口参数及站号绑定子设备，网关注册凭据由租户平台生成；不得使用测试凭证或照搬现场地址。此 JSON 是模板模型与配置草稿，不是已经验收的市场原生导入包。
3. 安装人员须确认既有通讯已启用、读轮询不争用控制器、不影响设备通信 watchdog、不会改变现场安全行为。只读白名单网关或代理独立拒绝所有非 FC03 和超批准寄存器范围的帧；模板标只读不代表通用 Modbus 插件全局无写能力。无需且禁止启用控制、修改设定、许可、固件、充电模式、RFID 或其他现场配置；不关闭任何安全功能。原草稿通用异常短 PDU 健壮性问题另行核验，不冒称已修。
4. 核对读取、历史、在线与重连。缺测或故障不能补成 0；真实固件对应与所有者批准是独立前提。完成后仅解绑本次新建设备；有序清理本次子设备、网关、子配置、网关配置、模板，不触碰共享或原有网关。

## 验收与证据

- [CI 52217995111](https://github.com/ThingsPanel/thingspanel-connector-kit/actions/runs/52217995111) attempt 1，job 161477021919，4m39s，test-only source `237d7552c17a9c805371d0e3ce77887dab86a793`，官方 installer v1.4.10 commit `a2c8b50b8caea78b704056494ee2a0445151c03b`（后端 API v1.4.9）。三个独立合成网关经 CRC、站号、功能码、地址、数量严格校验，实际绑定、8 字段当前/历史、子设备在线，正常重连后网关在线、最终断开网关离线、五类资源清理全部 PASS；首次子设备在线时网关尚未建立状态，不当作初次网关在线。
- [原始脱敏验收日志](../../batch02/templates/platform-ci-52217995111/acceptance.txt)，SHA256 `0be2b56d422efa185e89e98da196e7e1bc695e54f0830f166f2cd4c0795866a3`；[原固定源码证据的三项子集](../../batch02/templates/source-evidence.json)。此前原草稿已通过现有插件解析器及原生模型离线测试，T015 TCP 离线结果不属于本次平台验收；本次只验证保留的 RTU 数据与实际测试源的字节/结构完全一致，不重复运行已有真实 CI。
- [来源哈希及缩减依据](sha256.json)。真实设备、具体固件、现场授权/安全、便携市场包/新租户导入和正式资源中心发布仍未验收；正常 GitHub PR 不等同正式发布，不将 T015 计作整个模板/所有变种通过。
