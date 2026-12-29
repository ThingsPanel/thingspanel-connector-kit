# D001 AEW / D004 BKW / D005 CKW / D009 EKZ: 服务配置核权与技术兼容性预检
2026-12-28。均为原 TP-819-v2 免费服务配置，共享 P014（energy-data）。没有可启用的 provider 配置、真实数据、凭据、订阅、设备控制、平台/真机验收或市场提交。只下载正式公开说明及 OpenAPI 描述文件；测试仅临时环回 HTTP synthetic fixture。所有价格是虚构数值，不能用于结算、预测成本或控制负载。

## 查重与既有运行时
原固定清单：D001 tariff/aew（AEW Energie AG Dynamic tariff）、D004 tariff/bkw（BKW Dynamic feed-in remuneration）、D005 tariff/ckw（CKW Netz Home/Business dynamic）、D009 tariff/ekz（EKZ）。固定上游 https://github.com/evcc-io/evcc/tree/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/tariff 仅作任务归属，不复制上游实现/数据。GitHub认证REST仓库与PR搜索 aew/bkw/ckw/ekz 各总数0；Kit现有PR搜索无命中。P014已有D003/D012/D013/D014/D024配置，无此四项；市场公开47插件/16模板无具体名称/描述命中。无需独立插件仓库。测试固定 P014 GitHub main commit 96c90fd0bd86671c1c1de601f02b680fde748b57，无运行时代码修改。

## D001 AEW
正式供应商 https://www.aew.ch/geschaeftskunden/strom/stromprodukte-netznutzung/dynamischer-wahltarif 说明 AEW Classic Dynamic、Power Dynamic 15min电能及网络价，次日前日17:00发布，最早供电2027-01-01，非动态费用及税另计；不同客户实际产品/地区不得混用。试点 https://www.aew.ch/dynamische-tarife 、瑞士能源研究项目 https://www.aramis.admin.ch/Default?DocumentID=73404&Load=true 说明 Swisspower向参与客户HEMS提供个体化接口；https://www.strom.ch/de/perspective/dynamische-tarife-chance-fuer-verteilnetze 说明按计量点分地域。上游文档 https://docs.evcc.io/en/tariffs/aew-energie-ag-dynamic-tariff/ 列客户token/计量点号，不是OEM机器契约。Swisspower https://dynamische-stromtarife.ch/de/abnahmeverguetung 明确 EPEX SPOT 数据许可与token合作方案，单独回购方案不能代替 AEW 消费者合同。
结论：缺已授权客户API/计量点、确切schema、数据权利与限流，新产品未到正式供电生效日。不编造协议或凭据，不申请账号、支付。仅核权阻塞。

## D004 BKW
供应商 https://strom.bkw.com/de/priv/solar-und-eigenstrom/strom-verkaufen/abnahmeverguetung 与 Swagger https://api.bkw.ch/api/dyntariffs/swagger/index.html 机器描述 https://api.bkw.ch/api/dyntariffs/swagger/v1/swagger.json HTTP200（只获取描述，非价格）。GET tariffs 可筛选 feed_in；响应 prices 数组、start_timestamp/end_timestamp、feed_in 数组 unit/value；响应 UTC ISO8601，查询带偏移，缺省 Europe/Zurich 当日，17:00 后切换为次日，最多31天。官方明确瑞士市场 EPEX SPOT 价格仅供个人动态回购用途与信息参考，未经适当授权不得商用、重制或披露给第三方。不能把公开接口当作开放分发权，不自行推断保底/附加费/税和实际账单。
正式 VSE 标准 https://smartgridready.github.io/docs/content/openapi-specifications.html 提供2026 v1及2027 v2，含 CHF_kWh 单位与多组件数组；BKW声明遵循VSE，但其 unit 只声明string、无数组单一元素保证。合成单组件可归一CHF/kWh并保留负数/零、DST重复、空档，不代表实际源可启用。
结论：缺商业/第三方转发权及唯一能量组件判断；P014 无命名 RFC3339日期查询，不能在17:00后使用次日默认响应替代当前；publication_timestamp年龄、组件唯一性无校验。仅合成兼容探针。

## D005 CKW
正式技术说明 https://www.ckw.ch/energie/strom/dynamischer-tarif-fuer-privatkunden-und-unternehmen/dynamischer-tarif-technische-voraussetzungen 描述CKW瑞士供电区域，Home dynamic 年消费低于50MWh、Business dynamic 高于50MWh，边界依合同。grid_usage 动态网络费、grid 含国家相关附加费、electricity、integrated 不同；官网2027年起部分费率变化，均未含VAT，不自行叠加。15min数据，次日曲线12:00起；HTTPS GET JSON、个人入口 MyCKW、查询 tariff_name/tariff_type/start_timestamp/end_timestamp 带ISO8601偏移。官网示例 prices 的 minute-only timestamp 无秒，含电网/电能等数组，单位CHF_kWh、publication_timestamp。不得使用网络流传的客户URL。
结论：缺授权个人入口/数据权利与免费额度；P014 RFC3339解析拒绝官网 minute-only 格式，且动态query、数组单位唯一性及数据新鲜度缺口。合成测试证实文档格式被P014拒绝，不人为补秒再假称原始解码成功。未来需有合法权利和独立明确时间契约，不用其他CKW回购产品代替。

## D009 EKZ
官方技术说明 https://www.ekz.ch/dam/ekz/privatkunden/strom/tarife-und-agb/Tarifdokumente/tarife-2026/EKZ_Dynamischer-Tarif-2026_technischer-Beschrieb.pdf ：EKZ及EKZ Einsiedeln 15min/次日前日18:00，合同条件费用另计。公开索引 https://api.tariffs.ekz.ch/ 与Swagger https://api.tariffs.ekz.ch/swagger/index.html 正式指向 https://api.tariffs.ekz.ch/openapi/swagger_future.yaml （描述HTTP200，v1.0.0）。公开 /v1/tariffs 可指定 tariff_type/name/start_timestamp/end_timestamp，默认当日，次日需指定；带_E为Einsiedeln，integrated_400D对应2026动态电能、电网及全国附加费，非最终含地域费用及VAT账单。保护 /v1/customerTariffs 是官方推荐的实际客户价入口，需要批准 OIDC client、用户 myEKZ consent及计量点绑定、access/refresh token；P014不支持完整流程且无授权。公开目录不要求token但不等于客户真实适用价/完整再分发权；文档要求缓存及尊重quota，无明确公共免费再分发范围，不访问实际价格或保护端点。
OpenAPI array PriceEntry unit含 CHF_kWh、CHF_kW、CHF_kW_m、CHF_kVarh、CHF_m、CHF，不能固定索引0默默丢弃或误读其他成分；现有P014不验证能量组件唯一性。DST春92/秋100个15min、区间具偏移；现有命名RFC3339动态日期查询与publication_timestamp年龄校验缺失。仅合成单成分URI、单位、DST预检。

## 实际现有 P014 测试
在 exact 96c90fd0bd86671c1c1de601f02b680fde748b57 的独立临时 checkout 将本目录 swiss_preflight_test.go 与 swiss-preflight/ 复制到仓根，运行 go test -race -run TestSwissTariffPreflightBlockedCompatibility -count=1 -v .。测试通过表示边界/阻塞得到证实，不表示供应商配置通过。
- D004/D009单成分 fixture 实际HTTP decoder归一：秋回拨UTC、CHF/kWh、D004负值零值、非连续区间空档及过期无 current_value，错误首成分单位拒绝。
- D005官网 minute-only offset 时间戳：实际 decoder 报 invalid start。
- D004/D009反证：多条同单位组件只取首项，旧publication_timestamp没有年龄校验，命名RFC3339动态查询未支持。P014不把过期区间当当前价，但不等于完整供应商freshness校验。
- D001不制作假契约；无任何实际供应商调用。
原测试输出 test-output.txt。待明确真实许可/授权、Zurich day-boundary查询（23/25h）、唯一合法能量单位及价种、响应publication时间契约/缺失/重复/缓存/限流/凭据隔离之后，才创建实际配置并独立官方v1.4.10验收。禁止控制及市场提交。
