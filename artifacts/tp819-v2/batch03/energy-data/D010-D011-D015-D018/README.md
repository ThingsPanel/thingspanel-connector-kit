# TP-819-v2 D010/D011/D015/D018 — 权限及接口预检，禁止投产

四项原任务均为免费服务配置，依赖 P014 energy-data，不是独立插件。证据核对日期 2026-12-28。P014 已有独立仓库，基线 `96c90fd0bd86671c1c1de601f02b680fde748b57`；其 additive draft PR #1 尚未合并/发布。未改运行时或原仓工作树、未申请账号/令牌、未支付、未调用供应商价格/碳强度数据 API、未提交市场。以下仅证据与合成测试，不可作为完成的配置。

## 查重

本地 P014 provider-configs/v1 包含 D003/D012/D013/D014/D024，未见本四项。Kit 本地 artifacts 未见 D011 专属配置。GitHub 组织仓库及 PR 搜索（electricitymaps、elpriser、energyforecast、enever）各 0；P014 唯一开放 PR #1 为 D025/D033/D035 additive。ThingPanel 公开市场插件接口 page=1&page_size=100 返回 JSON 正常，无四名称。保留 P014 复用，不建仓。D011 上游丹麦现有 D013 区域重叠，但数据许可阻塞；D014 Energy-Charts 上游重叠，不替代 D011 整体。

## D010 — Electricity Maps Free + Commercial Carbon intensity

两份原始任务同一供应商；新 API v5 carbon-intensity actual/forecast endpoints，区分已测值/预测值、区域（国家/子区）、流追踪口径、gCO2eq/kWh、UTC，空值不可置零。官方 [API reference](https://app.electricitymaps.com/docs/reference/sustainability/carbon-intensity)；[access categories](https://help.electricitymaps.com/en/articles/13335550-how-can-i-access-the-electricity-maps-api-and-are-there-any-restrictions) 明确个人免费 key 特定 HA 许可，商业 14 天试用，之后商业许可；[Terms](https://help.electricitymaps.com/en/articles/11750446-terms-of-service) 要求授权范围和对外数据归属，免费评估不能外部产品/生产。旧 API/Free 模板不能推断当下 ThingsPanel 免费授权。需要运营方明确授权、本应用适用的 key、区域/端点/速率、实际响应时间戳和单位，再决定配置。商业接口不承诺免费供应商服务。拒绝实际数据探测或 token 申请。

## D011 — elpriser.org Spot prices：上游权利和精确 API 契约未闭环

[供应商 API 文档](https://elpriser.org/api) 的使用条款允许免费商业/个人使用 API，同时明确数据来自 Energinet，适用数据源自身许可。[上游 Energinet 数据条款](https://www.energidataservice.dk/terms-and-conditions) 明确将 Day-Ahead Prices 排除于 CC BY 4.0。不能用中间代理的免费声明推翻上游限制。非丹麦 40 区域中，各区数据路径包含 ENTSO-E、SMARD/Energy-Charts、OMIE、SEMOpx、Elexon 和预测模型；[供应商 OpenAPI](https://elpriser.org/api/openapi.json) 描述按天动态回退路径及 source。并非统一数据授权。[SMARD 数据条款](https://www.smard.de/en/datennutzung) 明确批发价格许可法律问题仍在 HEDWIG 审查中；[ENTSO-E 自由复用数据清单](https://transparency.entsoe.eu/content/static_content/download?path=%2FStatic+content%2Fterms+and+conditions%2F220218_List_of_Data_available_for_reuse.pdf) 不据可检索摘要推断价格授权。英国 GB 是日内 BMRS GBP，不是 day-ahead；不当作 EUR 字段，也不以英国特殊价格作为绕开上游的替代。需具体区域的原始价格权利，实际来源字段/来源切换规则及归属。

原任务 pin `458a0261dd771587cf944ce4dc2971eade9f9942` 的 [elpriser scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/elpriser.yaml) 描述 40 区域、明确货币、已公布/预测区分以及 GET /api/slots。这里只读取原始范围和接口字段，没有复制代码。当前供应商官方 OpenAPI HTTP 200 文档中没有 /api/slots，无法确认生产字段、响应级货币/来源/区域、actual-only 过滤及每段独立时间戳等。文档中的 /api/prices 和 /api/nordic 是日期+本地小时序号/聚合；DST fold 不能凭小时序号重建。/api/shelly/tariff 仅承诺 Tibber-like today+tomorrow，没有完整字段定义且不是精确原始任务的跨区域 15min 实现。故不猜测真实 API，不用 vendor data HTTP probe，不发布配置。

可行技术预检：本目录 Go 测试使用合成 /slots/start/end/price 形状，仅 localhost。P014 原始代码可处理带明确 offset 的区间、跨日、回拨、负值/0、间隙、过期和重复；未检验真实数据契约，无法证明当前固件/API 兼容。P014 仍需精确 response guards 严格防止 currency/region/source/actual-vs-forecast 混淆；需供应商可核验 /slots 文档，来源许可及固定安全速率（原任务 cache 30m；供应商其他 API 要求尊重 Cache-Control、Age、Retry-After，避免过多轮询）。D011 状态：阻塞，合成部分通过，不算配置完成。

复现：在 P014 detached baseline `96c90fd0bd86671c1c1de601f02b680fde748b57` 的隔离工作树复制本目录 d011_slots_preflight_test.go，执行 `go test -race -count=1 -run TestD011SlotsSyntheticPreflight -v .`。test-output.txt 为实际输出。

## D015 — Energy Forecast

[官方 API v2](https://energyforecast.de/api-docs/index.html?urls.primaryName=API+V2) 完整自然日，15min，个人免费 2 日、50 次/日；[官方 FAQ](https://www.energyforecast.de/faq) 和 [Pricing](https://www.energyforecast.de/pricing) 区分 €14.99/年个人 Pro 6 日和 €50/年商业 Business 12 日（核查时官方价格，非购买建议）。[Terms §9](https://www.energyforecast.de/terms_and_conditions?locale=en) 个人/商业分别授权，禁止转发服务；[integration docs](https://energyforecast.de/integrations) 标明 price_ct_kwh 与 total_ct_kwh（分/kWh，不能直接当 EUR/kWh），报价市场仅获权区域，包括 DE-LU 等，不能把预测记为已公布实际价格。需要本应用使用范围授权、明确区域及数据持有/缓存权利、合法 key 和完整 schema。免费产品与商业授权不同；本任务暂缓，不用 demo token、不购买服务、不发布配置。

## D018 — Enever

[供应商价格 feeds](https://enever.nl/prijzenfeeds/) 免费仅私人使用，禁止商业和公开发布，个人 token；250 requests/月，付费 supporter 10,000/月，不借 token、不注册。[Token terms](https://enever.nl/token-aanmaken/) 再次明确禁止商业、多 token 和共享。荷兰 Europe/Amsterdam 本地 offset，电价 EUR/kWh（非 gas EUR/m³），供应商价格含 VAT，交易所不含；默认 60min、明确 resolution=15 才为 15min。today/tomorrow 独立静态日接口，明日通常 14–16h 才提供，不能缺值当零，不应频繁重复查询。合规前需供应商书面允许本用途和现实 key、响应契约。无 live 数据请求、无可投产配置。

## 验收边界

四项都未完成生产配置、真实供应商授权/数据测试、平台验收、真实服务验收或正式发布。D011 只有 P014 baseline native 合成区间预检 PASS。其他三项只权限及文档 preflight。未改已发布镜像、未建立额外插件 repo、未市场提交。
