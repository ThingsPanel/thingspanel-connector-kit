# TP-819-v2 D025 D033 D035 D037 — 原免费能源配置
只复用 P014 energy-data，不建立新仓库或新增收费。运行时是 P014 独立 draft PR #1 (80b54237019827f20a7b228f194739a6920b8f0f)，不是已发布版本。实际正式 v1.4.10 合成七配置 CI 已启动：https://github.com/ThingsPanel/thingspanel-connector-energy-data/actions/runs/52195325438。现有4项+新增3个合成 profile；本地 Go test/race/vet 通过。未真机/正式发布；未连接用户账户或订阅。单独配置生成工具仅输出JSON，默认接入合法本地自托管；平台管理员严格限定 HTTPS目标及只读路径，不向共享租户暴露任意网址。真实座标/邮编等数据由设备所有者自愿提供，不收集真实身份。
 
## D025 Forecast.Solar
原任务 solar，公共免费单面、今天和下一日、1h分辨率；官方 https://forecast.solar/pricing 计划、https://forecast.solar/ 开发者部分明确建议交付客户软件默认公共 API，禁止共享付费 key；自托管客户使用独立自己的额度；平台集中宿主企业使用需要对应方案，禁止付费升级或代理分销。2026-12-28 以非用户样例公开位置请求一次（HTTP200，SHA256 782d34b8d0baf0cf366e9c1fb98ae2df1d7db9c56d3b5dc220af8ded7b20e23c），响应中 /result/watts 为带UTC偏移时间键数值对象，/message/code=0，速率信息为12次/3600s/IP。配置3600秒，进程组间隔310秒；同IP多副本必须额外共同按额度节流。无复制实时数据；使用合成测试。W预报区间，零值、空档、错误、重复键 fail closed。其他付费高分辨率、多面/地形高级配置未实现。公开计划没有转售或再分发许可推定。
 
## D033 National Grid ESO / NESO Carbon Intensity
原任务 GB DNO区域或 outward postcode，非整邮编。官方 https://api.carbonintensity.org.uk/ 及 https://github.com/carbon-intensity/terms ，CC BY 4.0 数据许可及 API 特定条款（免费，禁止销售/转授权接口、替代官方产品、暗示背书、超限请求）；仅按来源归因，未使用徽标。实际匿名样例请求 regionid/13 HTTP200 SHA256 13e6737bca23a33605bcdce237e352cc3683cd56499513de2a40c4a08efa5312，以及 outward RG41 HTTP200 SHA256 2b1292e62a0c94d663412162c3af4438dcfa893dba6973cc9fdeeb89a4d70d67（公开演示非用户位置），嵌套 data.data 数组、分钟UTC时间标记、明确区域ID/邮编、预测值 gCO2/kWh；UTC半小时锚点动态路径，48小时预报，缺失不插值，不将预测冒充历史实测。区域/邮编返回不符拒绝。每进程共享60s节流、配置600s间隔，未确认供应商精确全局流量上限，正式部署遵守其限制与退避。GB地域仅限官方范围。
 
## D035 Octopus tariff 两种来源，与 P032 车辆任务无关
官方 https://developer.octopus.energy/rest/guides/endpoints/ (redirect: https://docs.oegb-kraken.energy/rest/guides/endpoints/) price endpoints 明示 Agile 价格查询，https://octopus.energy/smart/agile/ 官方认可消费者第三方公开 API 应用。无共享账号、无市场再发布版权推定。匿名历史公开文档示例 HTTP200 SHA256 06976eaaa3ad0673386333cb4f7b270615b831ef401b4ad293c52643212c21f1；返回 results 逆序、valid_from/to RFC3339、value_inc_vat p/kWh、next=null、payment_method=null。只接受已由用户核对的真实 Agile 单一进口价计划 product/DNO；通过 P014 明确 GBp/kWh ÷100 为 GBP/kWh、UTC日窗、含税价；没有税费重算/外汇推断。两自然日、有 DST 23/25h，page_size=200，若 next 非null、支付方法非null/缺失、区间重复、字段无效则整批拒绝。不声称兼容全部产品、直接扣款/非扣款差异、出口费或不同费率组合。
原 tariff/octopus-api 自动账户识别/多账户/进口/出口仍阻塞：需合法用户本人 API key、当前有效账户与 tariff agreement，按授权方案决定账户/方向。未实现该多阶段账户调用，禁止索要/存储凭据或付费。产品代码变更须重新确认。
 
## D037 OMIE Iberian ES/PT day-ahead
官方 https://www.omie.es/en/file-access-list 与 https://www.omie.es/en/legal-warning 允许公共免费原始信息原样使用，需尊重内容；不能假设衍生分销许可。原任务 15min 新市场结算文件为 semicolon TXT 不是 JSON，日期、时区、夏令时92/96/100期及两国列位置必须按正式文件说明顺序核查。P014目前只支持JSON；无解析器、无抓取绕过、无伪造等间隔或历史数据。需实际官方字段/时间官方定义、完整文件、衍生规范化权利与独立测试后再开发；不得将该项标记完成。
 
## 安装/测试
```
python3 -m unittest test_configure.py
python3 configure.py solar 51.5 -0.1 30 0 2
python3 configure.py neso --region 13
python3 configure.py neso --postcode RG41
# 历史产品示例仅演示生成，不保证仍在售
python3 configure.py octopus AGILE-FLEX-22-11-25 C
```
须以 draft runtime（未正式发布）与真实同意的用户配置使用，填入 service_access.voucher 之前复核 <1000 字符。不要直接调用公开地址来运行测试套件。本分支所有测试使用合成数据和隔离 API。

查重：本地已有 P014、P032；P032 私有原型只针对 DE/IT 车辆 GraphQL，不含本任务 GB REST 电价。组织 open PR 搜索 forecast-solar/ngeso/octopus-productcode/omie 无独立匹配；市场公开16模板/47插件中无这些来源独立命名匹配。P014 是任务书指定依赖，所有免费基础配置复用该仓，避免重复。
实际本地回放：`python3 replay.py /path/to/draft-p014-binary` 获得四项 PASS（D025、D033区域、D033邮编、D035产品），仅把实际生成的 URL origin 替换为 loopback，其余真实路径/query/schema/guard 不改。对应 voucher 紧凑字符长度 788/823/837/979；更长产品代码如果超过上限明确拒绝。生成和边界测试 2/2 PASS。

D037 补充官方文件结构验证：原任务关联 https://www.omie.es/sites/default/files/dados/NUEVA_SECCION/INT_PBC_EV_H_ACUM.TXT 2026-12-28 HTTP200，UTF-8 text/plain，2,795,812 bytes，SHA256 42c38c778ee88181a2738a1b874d590e1ac0700edff3a3f372dff34aeb64f4df，表头明确日期/期号、西班牙与葡萄牙边际价 EUR/MWh。观察到日期匹配数据的 367 个日期，其中364天96行、各1天92/100行、另1天单行（未解析其业务含义，不能当完整价表）。此文件不仅非JSON，还超过 P014 当前2MiB和512区间边界。必须设计源端限定窗口或流式有界解码/完整性/时钟验证、确认衍生规范化使用权；不宜简单增加全局大小限制。未储存/复制该公开价格数据、不用 sponsor parser；D037 继续明确 HOLD。

### 实际平台验收结果
官方隔离 v1.4.10 运行 52195325438 SUCCESS，确切 P014 新源码 80b54237019827f20a7b228f194739a6920b8f0f。不替换已批准 1.0.0 版本。保存原始经脱敏验收证据 `acceptance-v1410-52195325438.txt` SHA256 95122adaa39ad270caeff57f4fc4cfeeaf9747384c492117a5005c1f99905073。原4个回归和新增 solar-map、NESO region、Octopus product 三种形态实际平台均通过发现/绑定、两阶段当前值、历史、在线及解绑。D033 邮编另有精确配置本地合成回放与公开响应 schema 证据，未单独做平台验收。D025/D033/D035 仍是未合并 draft；D035 自动账号/多费率与 D037 暂缓。真机、正式发布、任何市场变更未做。
