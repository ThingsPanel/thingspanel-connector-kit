# TP-819-v2 D023/D026/D028/D029 数据权限及接口预检（非上线配置）

2026-12-28。四项均为免费服务配置，复用 P014 energy-data，不创建独立仓库。P014 基线 `96c90fd0bd86671c1c1de601f02b680fde748b57`，additive PR #1 `80b5423` 尚非正式发布。所有测试仅 localhost 和自行构造记录；没有调用供应商真实数据、使用真实账号、购买服务、控制设备或提交市场。四项均阻塞，不计配置完成。

查重：GitHub ThingsPanel 仓库与 PR 分别搜索 ews/frank-energie/groupe-e/gruenstromindex 均 0；P014 provider-configs/v1 已含 D003/D012/D013/D014/D024，未见本四项；Kit artifacts 无对应新增配置。公开资源中心插件 47、模板16的最近返回（本次同会话验证）无四供应商精确关键词。D028 与 D004/D005/D009 共享瑞士动态电价标准及解析问题，但不同供应商区域，复用通用 P014，不误合并来源。未复制 evcc 实现，仅按任务给定 pin 核对范围。

## D023 EWS Elektrizitätswerke Schönau Ökostrom Dynamisch (DE)

[官方动态电价](https://www.ews-schoenau.de/oekostrom/oekostrom-dynamisch/) 的 FAQ 表明：15 分钟含税电价，通常每天当地时间 15–17 时发布下一日，现 API 仍测试阶段，须联系获取权限。普通动态电价合同/智能电表不等于 API 数据授权。官方未提供公开无条件第三方 API entitlement、许可/归属/速率及完整机器契约。

[原任务 scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/ews.yaml) 指向测试接口 GET /v1/dynamicprices/EWS-OEKO-DYN，header X-API-Key；其样例 key 不使用/不复制，必须用户自己获得合法 key。任务参考描述 today + tomorrow、startsAt 和总价以分/kWh 为输入，不能据此认定当前官方 API；应确认 EUR cents、税费口径、offset 与日期拼接、空值和限流。P014 当前只能取一条 JSON records path，不能安全拼接两数组；EURct/kWh 不支持。Draft additive PR #1 仅增加 GBp/kWh，不可替换成欧分或伪造倍率。授权与正式 schema 未闭环，不开发可运行配置。

## D026 Frank Energie (NL)

[官方合同/使用条款入口](https://www.frankenergie.nl/nl/voorwaarden)、[官方应用规则](https://klantenservice.frankenergie.nl/hc/nl/sections/51996948206737-Gebruiksvoorwaarden-van-de-app)、[官方账单数据导出](https://www.frankenergie.nl/nl/export-factuurdata) 提供用户用电服务/本人数据导出，不提供可核验的第三方连续市场价格 API 机器契约、公开商业/再分发授权、费用/限流。第三方 GraphQL 历史 schema 在 2026 年变化，不能当成 OEM 公开承诺；不 introspect/reverse engineer 不支持的应用接口。

[原任务 scope reference](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/frank-energie.yaml) 仅 NL、导入全价和导出裸市场价区分；严禁把裸价格当真实回购价或猜测加价、补贴、电税。P014 GET-only 不支持 GraphQL POST/body、GraphQL 错误语义、动态查询和多组件金额组合；不开发绕行代理，不用第三方历史数据。需要厂商授权的数据接口、精确 scope 及市场区域、货币和税单位、15min/1h 结算日（Europe/Amsterdam DST）、请求预算及缓存政策。保留阻塞。

## D028 Groupe E Vario Plus (CH)

[官方 Vario](https://www.groupe-e.ch/de/strom/vario) 和 [2026 技术说明](https://www.groupe-e.ch/de/sites/default/files/download-items/groupe-e-vario-dynamischer-tarif-option.pdf) 明确客户 EMS 可获取日先 15min 费率，通常最迟 18:00 发布；提供 V2 官方 URL `https://api.tariffs.groupe-e.ch/v2/tariffs/`，采用瑞士 MTD-CH 2025 标准（完整标准付费）。官方客户服务用途支持合法自有 EMS 读取，不等于第三方免费/商业/公开再分发授权。官方 [Azure API docs](https://groupeeapimanagement.developer.azure-api.net/api-details) HTTP 200 返回 JS 页面，未获取完整操作模型/许可或速率；不使用数据 API、购买标准或注册认证获取。官方 2024 文档 [Vario PLUS](https://www.groupe-e.ch/de/blog/vario-dynamische-tarif) 与当前 Vario + REGIO 口径有演进。

官方说明整合电价涵盖电能、当地和全国网络、联邦费用及增值税，但不包含市/州税、固定费用。图表则明确不含增值税，不能以图表值替代 API 真实客户账单。明日未发布时官方具有特定结算回退规则；插件不得自行重复前日或以旧价静默填补 gap。没有已授权合同/数据重发权/限流策略或完整实时 schema。原任务 pin 的 [范围参考](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff/groupe-e.yaml) 描述 V2 start_timestamp/end_timestamp UTC 滚动查询、prices[].integrated 按 CHF_kWh 选取。P014 当前不能形成指定动态 RFC3339 query，不能安全验证唯一的同单位数组组件（D009 先例已验证歧义），不能只读第一个值或默认税费。Draft additive PR #1 即使提供安全命名参数，也未证明 D028 精确 RFC3339 滚动窗口/唯一单位选择。因此不启用配置，保持客户用途权益和商用分发授权核对；不重复 D009 的同形状测试。

## D029 GrünstromIndex (DE)

[官方开发者文档](https://console.corrently.io/gsi.html) 的 [OpenAPI JSON](https://console.corrently.io/assets/js/GruenstromIndex.json) 已读取 HTTP 200，文档 version 1.0.0。GET /v2.0/gsi/prediction，德国 ZIP，token 可选；[官方 console](https://console.corrently.io/index.html) 公布匿名短期 token/邮箱验证 token 及 Bearer header（避免 query credential 泄露），[Fair Use](https://corrently.io/books/stromdao-gmbh/page/fair-use-policy) 要求合理串行请求、失败降频、key 不共享、不得复制/转售 API。[数据来源/授权](https://corrently.io/books/grunstromindex/page/daten-quellen-des-grunstromindex) 免费 Fair Use 数据明确 CC BY-NC-SA 4.0，OpenAPI response 示例 provisioning.license 也明确相同许可，并链接商业服务。OpenAPI metadata MPL 2.0 不是数据许可，不得将其或“Open Source”标识解释为企业商用数据授权。可用商业方案须取得授权，不能作为当前 FREE task 既成事项。未注册账号、未测试真实 token 或操作。

已验证原生字段：forecast[].timeframe.start,end 为毫秒（示例）；co2_g_standard 与 co2_g_oekostrom 分别普通与绿电口径，发布说明是 g CO2/kWh；不能把 gsi 0–100、能源价或 CO2e 直接当该指标。ZIP 必须等于请求，保留来源及数据许可。iat 的 schema 文字说秒、示例使用毫秒，签名机制和 key 管理未核实；无真实签名认证。P014 可匹配 root + record guards、unix_ms、gCO2/kWh、Bearer header，不能可靠核验 forecast 发布时龄、签名，不能把刚取回的旧发布当新鲜。实际模拟显示超旧 iat 被接受。即使合法个人数据已获许可，也必须标明 NC-SA 限制/署名、只供获准范围，解决发布时间、精确签名/货币与区域契约、速率/缓存后再使用。不得在市场发布合成假数据。

实际合成测试：本文件夹 `tariff_preflight_test.go` 在 P014 基线 detached checkout，localhost 自造无真实 token，仅值 120/0 等合成数、无真实 ZIP、无第三方示例数据复制。覆盖普通 CO2 选择（忽略 green mix）、跨日和 UTC epoch ms、DST 回拨、缺失区间、过期非 current、错 ZIP/许可标签、负/null 排除；验证老 iat 未拒绝的缺陷，以及 EWS cents 和 Groupe E 查询参数不足。执行 `go test -race -count=1 -run 'TestD029GsiSyntheticReadOnly|TestD023D028RuntimeGaps' -v .`，实际 PASS 日志 test-output.txt。PASS 表示技术预检及已知缺陷重现，不代表供应商或平台通过。

## 结论

四个阻塞，D029 技术合成部分通过，D023/D028 阻塞已复现，D026 仅权利与契约核查。未生成可运行配置，未真实供应商授权/真实设备/ThingsPanel v1.4.10 平台验收、发布或资源中心请求。下一步只在明确供应商权限与完整 schema 后复用 P014，禁止假数据上线。
