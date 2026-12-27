# TP-819-v2 首批设备模板（T001–T010）

本目录提供十个同仓、独立版本化的配置草稿，每个任务 ID 对应一份 JSON；内部 profiles 是可选型号/连接方式/业务用途配置，不是额外开发任务或独立仓库。55 个 profile、528 个字段映射已通过离线回放与当前后端的 native ThingModel 草稿校验。免费，只读，无收费开关；未创建远程仓库、未发布、未部署或写设备。实际物模型 ID、发布快照、租户 ID 和绑定 revision 未生成。

## 使用及导入预备

1. 先读相应 Txxx JSON 的 source_items、profiles、notes、blockers。按设备铭牌、实际固件、主机接入方式和用途选择一个匹配 profile；不要同时应用不同变体。源引用为 TP-819-v2 固定 evcc commit；HTTP 两款另有厂商接口原文链接。所有连接地址和设备凭据由操作者提供。
2. native ThingModel：profile.model_draft 对应本机后端 encore-api/thingmodel/transport.go 的 ModelDraft（name、descriptionI18n、fields、valueType、access），离线已通过真实 coreModel 和 ValidateModel；legacy_thing_model 为兼容导入字段映射（不用于绕过现行 native 流程）。在授权测试租户创建、发布原生物模型，取得实际快照 ID/revision，再绑定设备配置；未完成此前不要把 JSON 宣称为已安装 marketplace package。真实平台发布需要 native-thing-model-v1 绑定/溯源与校验，禁止生成伪 ID。
3. Modbus：沿用 existing modbus-protocol-plugin 及其 gateway/child 合约。创建匹配协议网关（设备类型 2），按现场传输方式使用现有 MODBUS_RTU 或 MODBUS_TCP 网关，不混淆串口和网络。用对应 profile.device_config 作为网关子设备配置（设备类型 3，protocol_config.CommandRawList 为真实结构参数）；如 API 接受 JSON string 则序列化 protocol_config 单项，勿整体改结构。实际从站地址填在子设备地址（默认地址参考 default_slave，配置不硬编码 SlaveID，运行时使用真实子设备地址）。TCP profile 要求已有匹配网关能力、不得假定网关可直接轮询任意设备。将 native 物模型发布修订绑定到设备配置后，从隔离测试环境验证；不对生产做配置。点表功能码只含 03/04，0 基地址由上游 RegisterOperation 直接传给 Modbus 线协议证实，采集周期 15 秒作为初始值，按设备限流调节；BIG = ABCD，CDAB = 低字在前。各字段的 scale 是显式倍率，负数表示按来源归一化的方向。不存在或故障数据不补零；有 NaN sentinel 的字段使用已通过 go test 的 govaluate 条件表达式触发错误并阻止该值发布。浮点 NaN/Inf 现有 MQTT JSON 序列化会拒绝。平台应配置只读访问/禁用下行控制；现有网关写命令能从读配置推导，不能仅凭此配置宣称 ACL 已禁写。
4. HTTP：沿用 P001 HTTP poll 服务插件；将对应 profile.poll_config 放在服务配置的 poll_config 中（按部署表单实际格式），替换示例主机；T001 用设备返回 deviceId 并要求 message=SUCCESS；T007 使用单相 Data 或多通道 Datas 固定路径并替换 static_device_id 为站点/通道稳定标识，WEM2067 只应选有对应硬件的通道，不要将 WEM3080 当三相。接口凭证不得保存到模板或源码。APsystems 可按两个通道求和；IAMMETER PV 用途中归一化功率方向并互换正反向逻辑电量。15 秒为初始可配置轮询，按设备刷新频率/限流调整。
5. 历史、在线状态、重连和异常：在隔离网关、插件和平台测试中继续验证报文错误、断开重连、上报绑定、MQTT 权限、最新值与历史记录。合法 0 必须可见，缺失或无效值不得代替成 0。现场需对照设备屏幕验证倍率和方向。模板不包含写命令；有控制需求请取得授权后仅在单独的安全测试环境完成命令回执和独立读回，再评估是否启用。

## 验收与限制

- acceptance.json：逐 ID、profile/字段数、SHA256、测试结果和阻塞点；TEST-RESULTS.txt 记录真实测试运行。
- source-evidence.json：每个唯一寄存器地址/编码/功能码匹配的 source YAML 行号、固定链接和 SHA256；HTTP 保存对应源路径标记。原始 MIT 版权文件 LICENSE.evcc-MIT 保留。verify_sources.py 可对下载的 pinned upstream 文件重新核验。8 个 Modbus 配置源是任务书指定固定 evcc 实现，不是厂商硬件认证；现场应另拿对应厂商点表版本和实机确认。
- dedup-evidence.json：公共资源中心实时 16 份模板的列表/关键词计数、GitHub 251 仓与逐品牌开放 PR 结果。SunSpec 已覆盖读取模型 1、101–103、111–113、201–203、211–213；其电池和700系列未实现。GoodWe 非标准寄存器按独立型号映射，在兼容的 SunSpec 场景直接复用已有插件。thingspanel-modbus-autoconfig 静态代码树无设备表，未读取私有数据库或租户资产，导入前仍需租户侧查询重名。
- 现有 Modbus 解码器不支持 GoodWe 扩展 64 位无符号 NaN 计数，相关新版固德威不得误用标准电量计数；Deye GEN 端口/复杂聚合、Sungrow 旧/新固件电池符号跨寄存器修正都只保留缺口，不输出未验证的聚合值。Deye 与 GoodWe 多路 PV 原始通道而非假称已完成聚合。控制/限功率从源中识别但未配置，有计划的写入仍需单独验证。
- 离线实际代码测试不是网络实机：Go overlay 从现有插件读配置并构造真实 FC03/FC04 RTU/TCP 请求、用合成响应回放，校验地址、大小端、倍率、符号、零值、已知 sentinel 和异常；覆盖当前 native transport/core。P001 模拟 HTTP 采用本机回环 mock。未测试现场 CRC、实际网关互通、在线/历史实时状态、平台安装/绑定和发布；现有网关 RTU CRC/长度处理仍需独立平台测试，严禁宣称已验收。
- 复现：执行 MODBUS_REPO=/path/to/modbus-protocol-plugin ENCORE_DIR=/path/to/backend/encore-api P001_REPO=/path/to/http-poll ./verify.sh。本脚本使用临时 Go overlay，不修改现有插件/后端源码、不启动网络服务（HTTP mock 测试内部回环除外）、不调用租户 API。生成 JSON：python3 build_templates.py，需原 TP-819-v2 任务清单位于指定相对路径。核源：python3 verify_sources.py /path/to/pinned-upstream-files。
