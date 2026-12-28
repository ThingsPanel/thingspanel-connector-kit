# TP-819-v2 首批 10 个设备模板真实验收/资源中心发布门槛
2026-12-28 北京时间。独立只读核查；无生产配置、无真实设备、无市场发布。任务书第34行与任务清单明确首批 P001、T001–T010，HTTP 为 T001/T007，另外八个 Modbus。不是额外插件仓库。现有 Kit PR #2 第一批模板共55个 profile、528字段；来源证据及 MIT 通知保留。原任务全部免费、只读采集，限功率与控制项目不纳入当前交付。

|任务|设备|profiles|既有真实证据|尚缺|
|---|---|---:|---|---|
|T001|APsystems EZ1|1|52159288196 合成实际 v1.4.10 发现/绑定/当前/历史/在线/解绑 PASS；52194533389 精确 P001 1.0.1 公共镜像重复成功|真实 native 模型快照导入与 access template、可移植构建包/安装回归；真实固件未测；公开模板未提交|
|T002|Deye/Sunsynk 3相混合逆变器|12|离线 actual parser/FC03/04/比例/方向/零/异常 + native core PASS|各低压/高压及固件分界、bank1/2、RTU/TCP真实平台；厂商点表、网关生命周期、控制/GEN缺项|
|T003|GoodWe ET/EH/BH/BT/ESA|4|同上离线 PASS|四 bank/transport；浮点/新版uint64/UDP等未支持，优先 SunSpec 已覆盖型号复用，真实平台|
|T004|Huawei/CHINT DTSU666-H Huawei固件|3|同上离线 PASS|同一 RTU 点表三用途；float32、方向、网关生命周期实际平台；不外推其他固件|
|T005|Huawei SUN2000 Hybrid|6|同上离线 PASS|grid/pv/battery×RTU/TCP；SDongle/电池/限功率控制不做，真实平台|
|T006|Huawei SUN2000（无电池）|2|52193921198 真实 stock signed Modbus 安装、两种 profile 模板/绑定、线协议、current/history、子在线 PASS；gateway=offline，cleanup TypeError|真实 gateway online/offline/reconnect、cleanup、native package；不是完整验收|
|T007|IAMMETER WEM3080/WEM2067/WEM3080T/WEM3046T/WEM3050T(1p)|12|52159288196、52194533389 的 Data-ch1-grid 1/12 真实隔离平台 PASS|其余11 exact P001 1.0.1 digest CI 52201414022 (第一次基础镜像拉取失败，原 source 9d90119 重试中)；全 native 包、硬件型号与相数限制|
|T008|Sungrow SH Hybrid|8|离线 PASS|标准/LAN/PV/battery RTU/TCP；旧新固件电池符号/限功率未授权不做|
|T009|Sungrow SG Inverter|4|离线 PASS|grid/pv× RTU/TCP，所对应固件和实际平台|
|T010|Sungrow DTSU666 80A (特定固件)|3|离线 PASS|RTU grid/pv/charge，254默认地址实际网关支持、生命周期及正式模型包|

## 依赖、权益、去重
- 原模板 Kit PR #2 SHA 与 source-evidence.json 对应固定 evcc commit 458a0261… 的 MIT 非受资助映射，所引用源版权通知完整保留；不发布固件、原厂图片、整份手册或控制功能。HTTP 两厂商公开 local GET 只读接口；APsystems EZ1 Local API User Manual §3.2 (https://cdn-reichelt.de/documents/datenblatt/D400/APSYSTEM_API.pdf#page=7)；IAMMETER 官方 open API https://www.iammeter.com/docs/integrate-with-pvoutput 、https://simulator.iammeter.com/WEM3080/interfaces 、https://simulator.iammeter.com/WEM2067/interfaces 。Data 单相、WEM2067 只有 A/B 两路，Datas-ch3 只对应有 C 相/第三通道的硬件。20s 更新频率不可承诺15s真实采样。
- 8个 Modbus 点表依据任务固定 MIT source/replay，不等于每型号原厂认可。尤其 GoodWe uint64、Deye 聚合、Sungrow battery sign 等既有缺口不虚填。发布窄范围免费模板时声明明确只读字段、支持型/固件范围、地址及方向，保留实际设备人工校验。无将读取参数用于控制。
- 2026-12-28 无认证 GET https://r.thingspanel.cn/api/market/templates?page=1&page_size=100 返回 200、16 项；APsystems/EZ1、IAMMETER/WEM3080/WEM2067、Deye/Sunsynk、GoodWe、Huawei/SUN2000、Sungrow/DTSU666 中英文名称/品牌/型号未匹配。已有相关公共插件不重建。私有租户/未审模板只能由拥有授权的发布账号在正常流程查重，本次没有读取/操作。公共查重并非私有名称/版本唯一证据。
- P001 http-poll 1.0.1 市场回执 approved；精确索引 sha256:19a12d71a2304f053565dca6bb71601098677d6561a16878e0b1705693279c7b，已真实隔离安装。其发布 SP 依赖必须采用实际服务标识 http-poll 和经官方契约确认类型/版本；无新仓。Modbus 使用官方 stock signed catalog 和实际 Agent 已安装 modbus 的精确 image config sha256:ed1c187c532c038d4e21dba6d388f7628fca1bc2c0346cbb6e9d03c7f4e4fb52；不替换/私改正式签名。不要把 Modbus 普通 TCP 设备误当网关服务器，现有 plugin 需要实际适配的注册包与网关传输模式。

## 核心发布缺项：native package，不是现有兼容 JSON
目前平台证据的真实旧兼容 API `/api/v1/device/template`、`/api/v1/device/model/telemetry`、`/api/v1/device_config`、`/api/v1/device/service/access/batch` 并未生成 native 物模型 snapshot ID/revision/checksum；旧 CI 即使 current/history/解绑 PASS 也不等于 native 资源中心可安装包。Horizon 源码 `services/market-service/internal/service/template_publish.go` 明确拒绝新 legacy 包。插件发布 MCP/REST 三工具只操作插件，不代替设备模板 API。官方用户文档 https://docs.thingspanel.cn/zh-Hans/docs/user-guide/tenant-operation-manual/device-mgt/device_template 与 https://docs.thingspanel.cn/zh-Hans/docs/user-guide/tenant-operation-manual/device-mgt/device_config 。本地官方 backend/Horizon 源码与文档可交叉核对，当前实际生产 API 版本/owner auth 不以源码推断为可用。

1. 在独立 v1.4.10 隔离租户，先实际查询 `GET /api/v2/thing-models`、`GET /api/v2/device-access-templates`；如不支持则记录实际版本路径并停止（禁内部路由/数据库绕过）。正常 tenant token/RBAC。用 Kit profile.model_draft 创建 `POST /api/v2/thing-model-commands/create`，接着正常 publish `POST /api/v2/thing-model-commands/publish`，GET /api/v2/thing-models/{id}/versions/{revision} 读取实际 snapshot；精确记录原生 modelId/snapshot/revision/资源版本/checksum，勿编造 UUID。创建 `POST /api/v2/device-access-templates`，正确绑定到发布物模型；POST /{id}/validations；绑定/发现、重连、异常、历史、零值验证。只读 ACL 不以无命令点表等同写权限禁用。
2. 首选产品正常设备模板发布 UI / 受支持 native exporter；以真实绑定的 device_config/access template ID 为入口，授权发布账号；核验其实际请求确为 native contract 而非旧 legacy endpoint。旧本地后端 `POST /api/v1/device/template/market/publish` 源码仍构建 legacy 模型，不能相信旧示例可发布。若原生 exporter 在当前 v1.4.10 不存在，先用精确快照和实际受控原生导出流程适配，未通过前阻塞，不手造来源。
3. Resource Center `POST /api/market/templates/publish` Bearer publisher identity，请求 source_template_id（真实）、name/brand/model/category/author/version/description、device_config（脱敏、无真实 IP/密钥/租户ID）、plugin_dependencies（plugin_name/plugin_type/min_version/required）、template_definition 仅 `native_thing_model_encoding:"raw-json-string-v1"` 及 `native_thing_model`（opaque JSON 字符串，真实 source_model_id/source_snapshot_id/source_revision/source_resources_revision/source_checksum/dependency_checksum/model/resources/assets，contract_version="1"）。从正常出口取得完全原样，校验 canonical checksum，勿重排浮点、伪造资源ID。封面必须自有或实际授权；无版权图使用允许的默认封面，避免发布虚构设备数据。
4. 提交前核验导出包不含真实设备、IP、令牌、密钥、内部地址、写命令及私有资源。使用官方本地 Horizon isolated fixture 或受支持 dry-run 预验（不得对生产做未知副作用）；新租户 native package 安装/绑定/真实数据流成功才可考虑发布。T001优先；先验证 P001 service voucher 与 native access template 的 portable 映射，证明安装后不会丢失 poll_config 与插件依赖，且不泄露目标 IP。产品目前 HTTP P001 service access poll_config 在 voucher 独立，而模板可能只包含 config，需要说明或官方 package 能保存脱敏 schema；不能默认为自动采集即成功。
5. 正式发布由 root 在明确范围下进行，提交后保留真实 market_template_id、version、review receipt/status。当前 Horizon 源码有 protected `GET /api/market/templates/publication-receipts?source_template_id=...&version=...&request_checksum=...` 精确查询（部署状态需现场以只读 GET 验证），返回 confirmed/not_observed/unknown，只有 confirmed 且原 version/checksums + 审核证据才可记入。pending 不代表可安装。丢响应必须对相同冻结请求和源/版本查询，禁止新版本掩盖未知状态。审核同 exact version/checksum/submission ID，状态 approved/published 后验证公开索引与 `GET /api/market/templates/{id}/download?version=...`、contract Header 及新租户安装；不要把相似模板/旧版审核当当前版本证明。

## 实施次序
A. T007 剩余11合成隔离平台 CI 52201414022；耗时/额度合理一组，现有 Data-grid 已过不复跑。记录精确 source/image/evidence sha；仍不是物模型 native 市场安装。
B. T001 1/1先走 native 正常创建、发布、脱敏 portable 导出/安装回归。另 T007所有12的 native 模板包格式需明确：每任务一份多 profile 配置；市场可能只能单一绑定模型/配置，必须明确 profile 可选择机制或者仅已验证单 profile 标注实际范围，不把12个模板算成12个任务。
C. Stock Modbus cleanup+online：先修 harness 对 actual empty list 的校验，仅当明确 total=0 且 list 为 null/[] 方可认空，保留有数据分页枚举；按子设备→网关→子配置→网关配置→模板；真实 gateway offline 不可当 online。先以 T006 两个 profile、T004 三个 profile 独立 CI（float32 支持和非负/方向/零/CRC），失败记录故障，按 T010/T005/T009/T008/T002/T003 小批次复用同一 stock 测试，避免每个重复平台安装。对于失败后续包，不改官方生产插件/签名，先把确切 stock 路径的 gateway 状态事件、heartbeat policy 与 MQTT scope 反馈 owner。若 native 生命周期接口不支持有些可移植配置，阻塞而非错误市场提交。
D. 任何模板只有 source/model native snapshot+configuration+真实隔离验证+无权利/去重阻塞+市场平台 exact receipt 才进入市场；全部真机仍未测试，明确不冒充。

证据位置：Kit artifacts/tp819-v2/lab-v1.4.10/ 中 P001-linux-acceptance-52159288196.txt、marketplace-install-P001-20261228/P001-1.0.1-exact-public-candidate-ci-52194533389.txt、template-ci-52193921198/acceptance.txt；P001批准回执位于任务开发进度 publisher-reference/P001/receipt-1.0.1.json；市场契约官方源码 docs/native-template-publication-receipt-v1.md 和 docs/template-version-approval-v1.md。

### 补充：T001 官方原生服务接入正常路径（待实际 CI）
本地官方 `router/apps/device.go` 注册公开 tenant-owner 路由 `POST /api/v1/device/encore-service-access-binding`；`internal/api/device_encore_connector.go` 对 tenant admin、实际设备、已公布 modelId/revision及访问权进行验证，服务端从已注册 service access device 查询实际配置/实例/插件 ID；不直接访问 internal bridge，不构造 tenant ID。原生接入一般 generic create 的 `validateEnterpriseTemplateWithDB` 明确只有 direct MQTT 的 runtime projection，不能把服务采集伪装为 direct MQTT。官方特殊 onboard 能建立实际设备 native access template/shape（仍须实跑）；需验证正常 `GET /api/v2/device-access-templates/{id}`、`POST /{id}/validations`、`GET /api/v2/devices/{id}/thing-model` 回读精确快照/实际服务实例。T001 独立 test-only exact approved P001 1.0.1 image CI [52202186803](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52202186803), source 64be072; 从已有成功隔离 harness 派生，仅测试、无正式签名改动。实际结果待归档。若真实 native snapshot 成功而 native 便携导出缺失，仍不可向市场发布。禁止拿隔离租户实生成但生命周期已销毁的 ID 冒充长期发布者原始身份。需要合法发布者的可重复真实来源及安装回归。
