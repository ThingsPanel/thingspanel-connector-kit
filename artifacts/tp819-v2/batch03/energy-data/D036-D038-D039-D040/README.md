# TP-819-v2 D036/D038/D039/D040 免费服务配置权限预检

2026-12-28。原清单四项均为 service config，依赖 P014，不独立建仓。原 pin 458a0261dd771587cf944ce4dc2971eade9f9942 仅用来核对原任务范围，不复制 evcc 实现。P014 基线 96c90fd0bd86671c1c1de601f02b680fde748b57；additive PR #1 未正式发布。所有四项暂缓，不作生产配置。无供应商数据请求、真实账号、购买、设备访问/控制、正式平台验收、发布或市场提交。

查重：ThingsPanel GitHub repos/PR 分别以 octopus-de、ostrom、primeo、pstryk 检索均为 0，P014 已有五组 provider-configs/v1 D003/D012/D013/D014/D024，不含四项；Kit artifacts 未见本四项专属。P032 Octopus DE/IT 车辆数据的本地私有原型 README 明确排除 D035/D036，不能重复开发成车辆仓或假设其 API 权限适用于费率。D039 与 D028、之前 D004/D005/D009 共用瑞士动态费率框架，仍按各自供应商地域及版本隔离。资源中心公开 plugin/template 清单中未见四项精确名称（此前同会话目录检索，另见本目录 status）。

## D036 Octopus Energy Germany（电价，不是 P032 车辆）

[官方 dynamicOctopus API 指南](https://octopusenergy.de/wissen/alles-zu-deinem-vertrag/dynamisch-sparen-per-api) 明确要求 active dynamicOctopus 计费合同及已装 smart meter、本人账号；API 仅个人使用、密码不可共享。GraphQL 授权 token 有效约一小时，通过官方本人登录流程获取；查询本人 account 的物业/电力计量点/有效协议与 time-of-use gross rate forecast，不是公开市场数据。价格单位 euro cents/kWh (gross vs net)，15min、Germany/Europe/Berlin，下一日通常下午才可用；空列表不等于零电价。官方提醒数据结构可能改变。原任务 [Scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/octopus-de.yaml) 同样要求本人 email/password/accountNumber；不复制示例凭证，不实现自动录入密码、token 续期或他人 account probe。P014 GET-only 无 GraphQL POST、合法 token refresh、嵌套多协议过滤、欧分转换、价格口径防错。P032 已有的独立私有车辆 GraphQL 原型不支持 tariff，明确不能复用其授权。D035 英国 tariff 也不同地域和价格口径；即使已有实现不得迁用凭证/逻辑。须合法应用级授权/客户同意、最低权限 durable token、明确 rate/cache 权利及范围；个人可用不等于本市场免费商用。

## D038 Ostrom

[官方合作与开发者项目](https://www.ostrom.de/en/partners) 表明客户及正式合作伙伴可集成 API；[官方 developer portal](https://developer.ostrom-api.io/) 须与电价合同相连的客户账号登录，企业伙伴正式 onboarding；[Dynamic terms](https://www.ostrom.de/en/terms-and-conditions-simply-dynamic) 说明动态费率、批发价格与税费、有效合同/智能电表计费。开发者 portal 没有可匿名核验的生产机器契约或免费企业 entitlement；第三方 API 镜像仅线索，不作为官方数据授权依据。原任务 [Scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/ostrom.yaml) 要求 Production Client ID/secret 及可选合同编号；不能借 credentials、混用 sandbox/production、以官网宣传代替合法授权。P014 现有 bearer 静态输入不完成正式 OAuth client-credentials grant/refresh 及合同/region 参数/欧分转换。须正式 client、许可条款（含缓存/展示/再分发），官方实际 schema/单位价/税口径、rate limits 和 API 区域/合同绑定；未申请或使用真实账号。

## D039 Primeo Energie NetzDynamisch (CH)：2026/2027 合同和接口迁移

[官方当前产品页](https://www.primeo-energie.ch/privatkunden/strom-beziehen/dynamisch.html) 明确 2026 年年底原 NetzDynamisch 只有动态网络费版本终止，2027 起客户自动转为 Primeo Dynamisch（网费+电能均动态），不得把旧版声称为跨年可用。官方产品页说明 2027 每小时电价、次日 18h 发布，但 2027 技术 PDF 的例子仍是 15min，不能静态假设每段长度。双方都是支持合法客户 EMS 查询的方案，尚无费用/再分发、第三方商业数据权利和请求限额完整证据。

- [官方 2026 API PDF](https://www.primeo-energie.ch/magnolia/dam/jcr%3A2a776feb-30aa-481b-8bc0-7f157c00d955/FS_Merkblatt_Wahltarif%20Primeo_NetzDynamisch.2025-12-12-08-58-47.pdf) API v1、ISO8601 带 offset，tariff_type 指定 grid_usage/grid/electricity/integrated，tariff_name 为 NetzDynamisch/NetzDynamischAVAG/NetzDynamischELAG。root tariff_name, publication_timestamp，prices[].grid 单元数组示例 CHF_kWh。原 [任务范围](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/primeo.yaml) 需要 integrated（不能把 grid 当总价）。
- [官方 2027 API PDF](https://www.primeo-energie.ch/magnolia/dam/jcr:efef1687-8f03-4f70-b301-7d94400716db/FS_Merkblatt_Wahltarif%20Primeo_Dynamisch.c427f778d790031ab91451a95523655a.pdf) 从官网链接实际下载并读取两页，PDF SHA256 6de94cf910176aa505dd34c6c1020ce634f6187d2053f389362db2aa914ce2b2。已更改 /api/v2/tariffs、仍用三区 tarif_name，新增 dso 独立组件、integrated = dso + electricity。示例 grid 变为对象，分离 grid.tariff_name、standard_basegroup、base.unit CHF/m 与 energy.unit CHF/kWh；不能合并固定月费和单位电量费。2027 PDF 只给 grid 响应示例，并未给 integrated 响应契约，不能猜测。官方明确 VAT 未含、地区税未含；明日缺失时供应商账单采用最近有效费率，插件不能自行复制/补零或错误报告为新鲜。publication_timestamp 2027 PDF 示例本身有空格而非日期分隔，需官方澄清。
- P014 基线可以解析明确 offset 与不同 JSON 路径，但不能动态安全生成指定 query date-time、唯一数组内单位选择、发布时龄检查；additive PR#1 不是正式已发布版本，也没有证实 V1/V2 integrated 处理。不得使用错误的 grid-only 测试作为集成验收。
- 实际 native P014 合成测试：原 2026 V1 grid array 与 2027 V2 grid object 分别用自行构造数值，V2 不被错误 V1 解析接受，DST 回拨，固定月费隔离，保留 0，拒绝缺失 integrated。不是原任务 integrated 真实配置，不作为配置完成。见 test-output.txt；在 detached P014 baseline 复制 primeo_preflight_test.go，`go test -race -count=1 -run TestD039PrimeoVersionBoundarySynthetic -v .`。需新旧 API 许可/完整 integrated schema与各费率时间版本明确，再开发，不冒充2027上线。

## D040 Pstryk.pl

[官方 API 条款](https://www.pstryk.pl/regulamin-api) §1–4 免费 key 仅有效消费合同本人私人非商业使用，§4.2 明确第三方集成即使免费也不允许绕过授权（免费方案不等于权利免费），非正式合作伙伴可能阻断；§5 禁止逆向、自动申请 key、抓取/超限缓存；§6 绑定 Pstryk meter，重负载端点每小时 3 次，无每日/月限，429 限制。不同于另行收费的 Connect 服务。无权发起真实访问；须正式供应商伙伴许可，再确认具体授权业务和价格展示/缓存/再分发权利。

[官方 Swagger](https://api.pstryk.pl/integrations/swagger/) 的 [公开接口定义](https://api.pstryk.pl/integrations/schema/) 文档 HTTP 200，OpenAPI 3.0.3 version 1.0.0，文档 SHA256 4facdad3466ce091b8ae2d044ee276282c977a8326c04b18a3017cc300dd3373（该文档含相对当前时间例子，日后 hash 可能变化）。只读取文档，无 API data call。GET /integrations/meter-data/unified-metrics/；Authorization API-key header，metrics=pricing；UTC window_start/end、hour 不允许 for_tz，temporal=range 返回 frames 数组与 summary，latest 返回 map 而非 series。官方 schema 对 range frames items 未详细声明 nested 价格字段，不能认定 price_gross / price_prosumer_gross 的稳定单位/contract。原 [scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/pstryk.yaml) 需购入与 prosumer 费率分开，原缓存 1min 不可作为当前生产限流；应按授权至少尊重 3/h、未知/缺失/错误不得置零。PL 市场，PLN/kWh 与 PLN/MWh 必须按正式 schema 验证，Europe/Warsaw DST 使用真实明确 UTC 区间。因条款直接限制免费第三方产品，本项不创建模拟 API 客户端或可部署配置。

## 单任务状态

| 任务 | 查重 | 官方权利/接口 | 原生技术预检 | 平台/正式发布 |
|---|---|---|---|---|
| D036 | 已核，非 P032 | 个人限定 + GraphQL/授权未满足 | 未执行，P014能力缺项 | 否/否 |
| D038 | 已核 | 须正式客户/partner app，schema/费用未明确 | 未执行 | 否/否 |
| D039 | 已核 | 客户 EMS，第三方权利未证；2026 V1 即将退休、2027 V2 契约变化 | V1/V2 grid 合成 PASS，原 integrated 未完成 | 否/否 |
| D040 | 已核 | 明确禁止免费/付费第三方集成，官方数据许可缺失 | 未执行 | 否/否 |

四项均 BLOCKED，0 完成服务配置，0 新仓库。不修改 P014 主线、已有镜像或共享进度表。
