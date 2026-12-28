# 第二批充电设备：厂商交叉核验及只读平台验收范围

仅复用既有官方 Modbus 插件和原模板 PR #3，不新建仓库，不增加控制和写命令。仍保持免费、evcc 固定 MIT 源码及第三方许可原样；厂商链接仅供复核，未复制手册或厂商软件。2026-12-28 查重：认证 GitHub ThingsPanel 组织仓库 295 项，无与这三个品牌型号精确独立仓；Kit PR #3 为现有交付，不重复开发。OpenEVSE 并非 EVSE DIN。本次三个精确 RTU profile 已完成实际隔离平台合成验收。

## 精确三配置 / 八字段

| 任务 | 来源与限定 | stock 合成测试内容 |
|---|---|---|
| T011 EVSE DIN RS485 | [EV Racing RS485](https://www.evracing.cz/en/evse-din-rs485/)；[2019 厂商数据表](https://www.evmotion.eu/user/related_files/evse-wb-din_20190205.pdf#page=23)；FC03，9600 8N1，默认 ID 1，原配置 PDU 1002/1000/1005；1000 仅读回设定值，不是实测值。 | status-rs485，3字段；合成状态 2→3、设定/固件恒定 |
| T014 Schrack i-CHARGE CION Home/Semipublic | [厂商寄存器表](https://image.schrack.com/bedienungsanleitungen/a_emcion_homecontroller_modbus.pdf)；FC03，原模板 ID 1，按实际手册和授权安装配置确认串口通讯。139 原始 CP ASCII 字；100 是充电许可读回，不是实际充电功率或运行状态。 | status-rs485，2字段；合成 CP 65→66、许可读回恒定 |
| T015 OBO Bettermann Ion Basic | [厂商 2024-11 安装手册第26页表8](https://www.obo-bettermann.com/out/media/10-100_LIS_MA_Ion%20Wallboxes_EN_2024-11.pdf#page=26)；40012/40006/40029 为 4xxxx 持有寄存器编号，PDU 零基 11/5/28，RTU 19200 8E1，默认 ID101。28 是通信超时设定读回，不能视为现场控制确认。 | status-rs485，3字段；合成 CP 0→1、其余读回恒定 |

T015 的原 tcpip profile 暂不验收：厂商手册证实 RTU 接口而不是设备原生 Modbus TCP，实际第三方桥接协议必须另行确认，不将 RTU-over-TCP 字节流与 MBAP 混淆。

T017 openWB 2.x 暂缓真实部署： [厂商 2.4.x API](https://wiki.openwb.de/doku.php?do=index&id=openwb:vc:2.4.x:api) 明确 secondary 模式读请求本身可维持 watchdog heartbeat，因此不能视作无操作影响的被动采集；不启用 secondary 或变更主从关系。厂商目前 LP1 10102 为 signed32，与原参考 uint32 不同；LP1 status 采用 signed16，LP2 offset 的当前厂商版本未证实。不把现有离线草稿当可部署模板，不把 T017 计入本次平台矩阵。

## 安装与安全边界

1. 在隔离 stock v1.4.10 按官方签名目录安装既有 Modbus，由有权管理员按网关连接配置和正式受信任的网络范围授权。仅在合成网关/已获独立现场授权、已启用对应通信且不会争用现有控制器时考虑接入；没有现场授权不得连接真实充电设备。
2. 仅选上表精确 status-rs485 profile，创建物模型遥测和 Modbus RTU 网关/子设备配置，通过实际站号及协议配置绑定。模型不存在属性写入、动作或控制。注册凭证由真实租户生成，不能复制测试凭证。在实际网关/代理层独立拒绝一切非 FC03/超出批准寄存器白名单的帧和写命令，不能仅凭模板 read 标记推断插件已禁所有写功能；短异常帧的通用解析安全门另核。现场读轮询可能改变设备通信 watchdog 等行为，必须由合格安装人员确认其安全性，不为通过测试而更改设备设置或禁用安全功能。
3. 只读合成测试采用合法原始值，经唯一临时网关身份发出实际 RTU 帧，验证 CRC、站号、功能码、地址、数量以及实际平台当前历史值、在线与正常断开重连/清理；不写充电设备、不改变任何现场配置。固件/安装拓扑/真机与新的便携市场包导入尚未验收。
4. 回退只停止合法采集并解除本次新建子设备与网关关联；按依赖顺序清理子设备、网关、配置和模板。不删除共享/已有网关或改变其控制策略。

本次独立 test-only Kit 分支 `tp819-v2/modbus-t011-t014-t015-platform`，commit `237d7552c17a9c805371d0e3ce77887dab86a793`，实际 [Linux CI #52217995111](https://github.com/ThingsPanel/thingspanel-connector-kit/actions/runs/52217995111) 实际 PASS（attempt 1, job 161477021919，4m39s）；官方 installer v1.4.10 a2c8b50b8caea78b704056494ee2a0445151c03b，使用历史签名目录 plugin-connectors-v1.0.2 精确 stock AMD64 Modbus 镜像（不是最新默认 Pages 全量重新安装）。[已归档 CI 原始脱敏日志](platform-ci-52217995111/acceptance.txt) SHA256 0be2b56d422efa185e89e98da196e7e1bc695e54f0830f166f2cd4c0795866a3。三个租户配置/绑定、FC03 wire 完整匹配、八字段当前/历史读取、子设备在线、正常重连后网关在线、最后断开网关离线、五类租户资源有序删除验证均通过；首次子设备在线时网关状态尚未建立，不能当初次网关在线。不宣称硬件验证、可移植市场包或正式发布。
