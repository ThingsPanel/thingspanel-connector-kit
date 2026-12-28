# TP-819-v2 D045–D048 免费服务配置来源/权益预检

2026-12-28。四项原清单 FREE 服务配置，依赖 P014 energy-data；非独立插件。未修改 P014 代码/镜像，未调用真实 API 价格/功率数据、未授权真实帐号/购买订阅/控制设备、未市场提交。四项均暂缓，不算配置完成。按原 evcc pin 458a0261dd771587cf944ce4dc2971eade9f9942 核对范围而非复制实现。GitHub ThingsPanel repos/PR 按四个供应商关键词搜索均0，本地 P014 provider-configs/v1 无四项；公开资源目录本次重新查询未发现四名称，见 status.json。P014 基线 96c90fd0bd86671c1c1de601f02b680fde748b57，additive PR #1 非已发布运行时。

## D045 Solariance

[官网服务计划](https://www.solariance.de/en/enterprise/api/) 明确自己系统 Free 30 requests/h、两天今天明天；第三方系统及商业产品是 Enterprise。商业自用 Premium for Business（官网 19.99 EUR/月未含 VAT）不等于第三方集成授权。官方 [开发文档](https://developer.solariance.de/) 的 License Agreement及 [业务条款](https://www.solariance.de/terms/) §10 区分自用、商业自有 PV、第三方系统产品/服务；后者要求 Enterprise/明确合同。仅由用户本人创建合法只读 token，不借用共享 key。官方 [authentication](https://developer.solariance.de/doc-2527217) Free 一套系统、15min、30/h，缓存 60 秒且更频繁轮询没有新数据，预算按账户/端点。未调用真实接口或选址。
[原任务模板范围](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/solariance.yaml) 使用 forecast/evcc、data.rates、1h 轮询；官方 [evcc 集成页面](https://www.solariance.de/integrations/evcc/) 明确支持用户自用的既有系统，并启用 read-only key，但当前公开 [OpenAPI](https://www.solariance.de/openapi.json) V1 中无 forecast/evcc 契约，不能猜测该端点单位/字段，不能把仅对 evcc 的文档认定为 ThingsPanel 授权。
一般官方 forecast/power data.forecast 为按本地天嵌套数组，utc_time 无 Z 却是 UTC、local_time 对 DST 不唯一，step 15/60/180 分钟或聚合边缘更短、平均 AC W 与每段 kWh 和每日累计分开，data.generated_utc/forecast_status 区分新鲜和 provisional，当前服务器时区 Europe/Berlin。P014 baseline 不支持安全展开嵌套日数组及逐项时长，且不能可靠检查发布时龄；不得用固定 duration 或把累计能量当功率。保留阻塞：应用授权及端点完整 schema，不替代已存在 D025/D033 的添加模式。

## D046 Solcast

[官方 Free Rooftop 条款](https://solcast.com/free-rooftop-solar-forecasting) 免费仅本人住宅光伏、非商业，禁止未经书面允许分享数据；[一般条款](https://www.solcast.com/terms-of-use) 同样明确个人免费范围。当前 [Hobbyist API reference](https://docs.solcast.com.au/docs/section/rooftop-sites-hobbyist) 免费最多 10 次/UTC 日、同一住宅地址/两阵列、PT30M，resource ID 与合法个人 token；[官方商业计划](https://solcast.com/pricing/energy-data) 另报价，不能把免费试用替代长期应用许可。原 [scope](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/solcast.yaml) 是站点 forecast，默认 3h 并可限定轮询时段。多用户/阵列/重启/失败重试必须按 vendor 日预算，平台共享 limiter 不等价于 UTC 日强配额。禁止使用 unmetered site 或 trial 绕过授权。
官方 GET rooftop_sites/{resource}/forecasts，不使用商业地理查询代替；返回 period_end 为结束时间，PT30M 应向前减 30min，kW 功率换算 W，而不是累计 kWh（须正式核对专属 rooftop 返回字段）。P014 起点+duration 只能向后；将 end 当作 start 产生半小时错位，合成已经重现。官方 [API changelog](https://docs.solcast.com.au/) 有一般商业响应格式 2027-02-01 旧版退休提醒，不能推断全部 hobbyist endpoint 同样迁移；正式发布还须核实当前具体 hobbyist contract 和是否迁移。许可及运行时差距均待解决。

## D047 spotovaelektrina.cz

[官方 API](https://www.spotovaelektrina.cz/api) 免费，无 key，今日/次日（14 时后），2025-10-01 起 15min；GET get-prices-evcc-czk 与 get-prices-evcc-eur 明确各自货币每 kWh，返回裸 JSON array start/end UTC/value，不选择已废弃每小时接口。不含 VAT/配送/其他费用。供应商请设备消费者邮件告知；[官方 API 条款](https://eetplus.cz/smluvni-ujednani-pro-vyuzivani-sluzby-spotovaelektrina-cz/) firm use 有条款，无第三方权利授予、无 IP 权利取得，非无条件商业再分发许可且 no SLA。供应商上游 OTE 官方 [数据网站使用规则](https://webdav.ote-cr.cz/en/documentation/term-of-use) 的 copyright 条款限定未经预先书面同意不得复制内容；公开信息不等于市场数据可再分发。未确认中间商对原始 OTE 价格分发授权及本场景免费商业权利/速率。不能以免费 API 和设备通知代替权利核验；没有联系商家或调用价格接口。
[原任务范围](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/spotovaelektrina.yaml) 选择 CZK/EUR，原缓存 1h。P014 支持 root records path=""，显式时间、负/0/空区间拒绝与过期处理，合成测试通过。但响应无自声明 currency/region；只能从硬性 URL+配置绑定确定币种，不能接受任意 URL 或自动转换。需要上游使用许可、固定 source/endpoint/currency lock、来源说明、限流缓存，禁止未授权的数据读取/分发。D047 不算完成。

## D048 Spotový Radar

官方 [API 文档](https://spotovyradar.cz/dokumentace-api)、[使用条款](https://spotovyradar.cz/podminky)、[商业条款](https://spotovyradar.cz/obchodni-podminky) 和官网价格页已通过公开网页 HTTP 200 阅读（仅文档/条款及公开服务介绍，不调用 data API，不转载其价格数据）。Smart Home 为唯一收费 API 方案：现 CZK69/月、690/年，当前促销仅至 2027-01-31 或供应商提前停止新账户发放，14 日个人试用不是长期免费。条款企业使用仅 Czech domiciled，个人自有设备 key 不共享，每账户最多 3 active keys，每 key 240/h，429 backoff，期满 402；免费网页不能 scraping 替代 API。采购、注册/生成 key、付费措施均未启动。
[原任务 scope](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/spotovyradar.yaml) CZ OTE CZK / SK OKTE EUR / PL PSE RCE PLN（PL PSE RCE 不是用 CZ OTE 结算逻辑），不同市场随账户设置改变。官方 format=spotovyradar-forecast/1、generated_at、forecast_issued_at、official_until、zone、currency、unit、interval_minutes、has_final、vat_included；points.start/end/source=official|forecast、spot/final；实际和预测分开，final 有用户个别税费，不可在缺失时回退 spot。官方 72h 级预测是统计模型非保证实际数据，禁止把 forecast 标作已公布价格。P014 root guards 可检查 zone/currency/unit/has_final，record guards 可拒绝错来源，但无法从同一列表安全分离两类 provenance（会整体拒绝），也没有发布时龄 guard。合成混合记录拒绝及错货币/缺 final 拒绝，通过但原任务完整范围未实现。要有正式方案/数据授权后再实现；上游 OTE 等权利、PL 市场价格口径须逐区确认，不能用数据网页爬虫替代。

## 复现及状态

P014 基线隔离 checkout 复制 provider_preflight_test.go；执行 go test -race -count=1 -run 'TestD047BarePriceArraySynthetic|TestD048RadarSyntheticMixedRejected|TestD046PeriodEndCannotReinterpretAsStart' -v .。三项 synthetic PASS，含 D046 已知错位重现，不代表修复或平台验收。所有数字独立合成并未复用公开网页实际价格、真实站点、真实凭证。D045 只核查未测试；D046 期末时间语义缺口已重现；D047 技术部分通过但权益未清；D048 guards 部分通过但权益及混合来源未清。0 完成配置；平台、真机/真实供应商验收、正式发布、市场提交均否。
