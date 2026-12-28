# TP-819-v2 T241–T250 商业候选权益预检（草稿）

均为批次03收费候选设备模板，不是独立插件。本轮只有官方资料、许可和查重预检，0代码、0测试、0发布、0收费；无账号、密钥、真实设备、现场控制或第三方联系。禁止复制受限 evcc 实现。

## 权益与复用边界

[evcc exclusions](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSES/exclusions.md) 明确 sponsor-required 模块不属于 MIT；八个唯一源文件头均复核为保留权利。赞助令牌不构成第三方商用集成授权。只记录头部哈希/链接，不包含实现代码。公开文档并不自动授予软件、完整点表复制、服务或商标授权。

任务书要求自研基础只读采集/历史免费；已有合法桥接不重复收费；仅另行授权/独立实现的真实新增高级功能可收费，停止订阅保留基础采集/历史。本轮不定价、不设计/实现高级功能；下列增量仅为下一阶段审核边界。

现有 Apache-2.0 Modbus stock 与 OCPP 监控子集（见去重证据）。Modbus 仅为现有运输层，必须另核准确型号/固件点表和安全性；OCPP 仅兼容且业主授权的独立会话或现成桥接，非完整 CSMS、不能读取其他 CSMS、不得重定向正在工作的 CPO、不得联机测试。不能以替代协议冒充原 Modbus 验收。E.G.O heater 非 EVSE。通用 PR#3 是七个不同免费任务，不重复。

## 逐项核验

### T241 charger/chargex
- 原清单：[{'source': 'charger/chargex', 'model': 'ChargeX Aqueduct、ChargeX Connect', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/chargex.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/chargex.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Aqueduct V1/V2 vendor public protocol; Connect exact mapping and access rights unverified
- 免费基础（仅未来待核权）：Future free Aqueduct system and module status/power/current/history only
- 收费增量边界（未授权、未开发）：Genuinely new site planning/optimization only after independent rights review
- 来源：[官方/厂商资料 1](https://chargex.de/help-center/handbuch-aqueduct)；[官方/厂商资料 2](https://blog.chargex.de/hubfs/Customer%20Support/ChargeX%20Modbus%20TCP%20documentation.pdf)

### T242 charger/compleo-duo
- 原清单：[{'source': 'charger/compleo-duo', 'model': 'Compleo Duo', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/compleo-duo.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/compleo.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：DUO variants P4/P5 and dual MID; vendor public Modbus TCP/OCPP capability but no exact authorized point table
- 免费基础（仅未来待核权）：Separate connector electrical measurements/status/history
- 收费增量边界（未授权、未开发）：Independent site scheduling policy only after rights review
- 来源：[官方/厂商资料 1](https://www.compleo-charging.com/en/products/ac-charging-station/ac-product/compleo-duo)；[官方/厂商资料 2](https://www.compleo-charging.com/fileadmin/Documentcenter/DUO/25-01-01_DUO_ServiceRCD_Compleo_Datasheet_overview_EN.pdf)

### T243 charger/compleo-solo
- 原清单：[{'source': 'charger/compleo-solo', 'model': 'Compleo Solo', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/compleo-solo.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/compleo.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：SOLO smart/advanced/premium variants; exact mapping missing; do not assume shared DUO register map
- 免费基础（仅未来待核权）：One connector power/energy/status/history per verified variant
- 收费增量边界（未授权、未开发）：Independent load planning policy only after rights review
- 来源：[官方/厂商资料 1](https://www.compleo-charging.com/fileadmin/Documentcenter/SOLO/12235818__SOLO_Compleo_datasheet_EN.pdf)；[官方/厂商资料 2](https://www.compleo-charging.com/unternehmen/presse/pressedetail?cHash=33b72754e8733b9120fa2b48d7eaa042&tx_news_pi1%5Baction%5D=detail&tx_news_pi1%5Bcontroller%5D=News&tx_news_pi1%5Bnews%5D=248)

### T244 charger/dadapower
- 原清单：[{'source': 'charger/dadapower', 'model': 'Dadapower Premium Wallbox', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/dadapower.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/dadapower.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Station family Modbus TCP/IP claimed; exact wallbox sheet OCPP1.6/LAN/RS485. Not equivalent; exact variants and authorized point table missing
- 免费基础（仅未来待核权）：Per-connector power/energy/status/history, no RFID/payment
- 收费增量边界（未授权、未开发）：Verified independent higher-level site operations only
- 来源：[官方/厂商资料 1](https://www.dadapower.de/downloads/DADAPOWER%20Wallbox_deu.pdf)；[官方/厂商资料 2](https://dadapower.de/downloads/dada-single-wallbox_datenblatt.pdf)；[官方/厂商资料 3](https://www.dadapower.de/downloads/dada-dual-wallbox_datenblatt.pdf)；[官方/厂商资料 4](https://dadapower.de/products/station)

### T245 charger/delta
- 原清单：[{'source': 'charger/delta', 'model': 'Delta AC MAX Basic、Delta AC MAX Smart、Delta SLIM Charger、Delta Ultra Fast Charger', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/delta.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/delta.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Basic vs Smart distinct; SLIM and UFC DC variants distinct. Exact model/firmware mapping and rights unverified; no assumed Basic OCPP
- 免费基础（仅未来待核权）：Separate AC/DC connector electrical readings/history only
- 收费增量边界（未授权、未开发）：Verified independent site planning, no hardware-limit/payment changes
- 来源：[官方/厂商资料 1](https://support.delta-es.com.au/knowledgebase/ac-max-installation-manual/)；[官方/厂商资料 2](https://www.delta-singapore.com/en-SG/products/EV-Charging/AC-MAX)；[官方/厂商资料 3](https://filecenter.deltaww.com/Products/download/08/Products-202310251628474020.pdf)；[官方/厂商资料 4](https://www.deltaww.com/en-US/products/EV-Charging/SLIM100)；[官方/厂商资料 5](https://www.deltaww.com/en-US/products/EV-Charging/5691)；[官方/厂商资料 6](https://filecenter.deltaww.com/Products/download/21/2111/Catalogue/DeltaGrid%20ELM_Brochure_WW_20241021.pdf)

### T246 charger/ego-smartheater
- 原清单：[{'source': 'charger/ego-smartheater', 'model': 'E.G.O. Smart Heater', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/ego-smartheater.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/ego.go', 'category': '供热', 'cloud': False}]
- 官方资料与未决：Vendor-authored older RTU protocol publicly mirrored; current firmware, variants TCP vs RTU, current license/commercial rights unverified; no OCPP
- 免费基础（仅未来待核权）：Temperature/status/power/history only, no setpoints or protection changes
- 收费增量边界（未授权、未开发）：Independent energy efficiency planning policy only
- 来源：[官方/厂商资料 1](https://www.tq-group.com/filedownloads/files/products/automation/manuals/EM210_heizstab/de/AUT_Smart_Heater_Manual_A6.pdf)；[官方/厂商资料 2](https://elbe.co.at/documents/206135/206135%20-%2020150703_EGO_Smart_Heater_Modbus_Protokoll.pdf)；[官方/厂商资料 3](https://ego-shop.net/download/C3e6c8a8eX15a6ace9b61X3798/EGO_Smart_Heater_klein.pdf)

### T247 charger/enovates
- 原清单：[{'source': 'charger/enovates', 'model': 'Enovates ENO、Enovates SingleWallBox、Shell Recharge Home Advanced、NewMotion Lolo', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/enovates.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/enovates.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Vendor Apache-2.0 enovates-modbus ENO one API>=1.2/fw>=2.13; monitoring vs control distinct. Access requires authorized installer/CPO, supported EMS; legacy Shell Recharge/NewMotion exact mapping not verified
- 免费基础（仅未来待核权）：Existing authorized ENO one monitoring/history; preserve genuine free baseline
- 收费增量边界（未授权、未开发）：Only genuinely additional independent site optimization, no repackaging vendor baseline or HA/OCPP
- 来源：[官方/厂商资料 1](https://www.enovates.com/faq/)；[官方/厂商资料 2](https://www.enovates.com/products/single-wallbox/)；[官方/厂商资料 3](https://www.enovates.com/wp-content/uploads/2026/02/Leaflet-Single-Wallbox-ENG.pdf)；[官方/厂商资料 4](https://github.com/enovates/enovates-modbus/tree/cf516a23f5cb882a8957f0edb3ef33a16dc40007)；[官方/厂商资料 5](https://pypi.org/project/enovates-modbus/)；[官方/厂商资料 6](https://github.com/enovates/home-assistant-enovates)；[官方/厂商资料 7](https://assets.ctfassets.net/ulfvrpf1itxm/2eqHMUET8Au6kmyOQMASQc/4c5b0299f2f58bbe680b52586ffc2cd8/installation-manual-home-advanced-20.pdf)

### T248 charger/eprowallbox
- 原清单：[{'source': 'charger/eprowallbox', 'model': 'Free2Move eProWallbox、Free2Move eProWallbox Move', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/eprowallbox.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/eprowallbox.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Official dual model datasheet TCP/RTU; RTU protocol on request; no authorized exact register map or commercial terms confirmed
- 免费基础（仅未来待核权）：Connector power/status/energy/history, no RFID/SIM personal data
- 收费增量边界（未授权、未开发）：Authorized independent incremental planning only
- 来源：[官方/厂商资料 1](https://www.esolutions.free2move.com/eu/wp-content/uploads/2026/02/PKM.000015_07-ePro-Datasheet-F2M-Charge.pdf)；[官方/厂商资料 2](https://www.esolutions.free2move.com/eu/wp-content/uploads/2024/03/eProWallbox-_-UK-Smart-Charge-2021-Declaration-1.pdf)；[官方/厂商资料 3](https://free2movecharge.zendesk.com/hc/en-us/articles/24855281508764-What-is-the-difference-between-eProWallbox-and-eProWallbox-Move)

### T249 charger/etrel
- 原清单：[{'source': 'charger/etrel', 'model': 'Etrel INCH、Sonnen sonnenCharger', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/etrel.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/etrel.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Vendor public INCH and DUO protocol supports independent factual mapping but not explicit commercial software permission; sonnenCharger manufacturer Etrel does not establish exact Modbus firmware/map
- 免费基础（仅未来待核权）：Per-connector electrical status/power/energy/history (no account/identity)
- 收费增量边界（未授权、未开发）：Independent site planning rights only, no double charges
- 来源：[官方/厂商资料 1](https://etrel.atlassian.net/wiki/spaces/EKC/pages/3485665834/Modbus%2BCommunication%2Bwith%2BINCH%2Bproducts)；[官方/厂商资料 2](https://etrel.atlassian.net/wiki/spaces/EKC/pages/3485665393/OCPP%2Bcommunication)；[官方/厂商资料 3](https://media.sonnengroup.com/66781997-883f-4ef4-8d49-5226af130106-de)；[官方/厂商资料 4](https://media.sonnengroup.com/63610afc-a06c-4204-a0da-8ae0d49348ba-de-download)

### T250 charger/etrel-duo
- 原清单：[{'source': 'charger/etrel-duo', 'model': 'Etrel INCH Duo', 'policy': '收费候选', 'method': 'Modbus 点表', 'link': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/charger/etrel-duo.yaml', 'license': 'https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/charger/etrel.go', 'category': '充电与负载', 'cloud': False}]
- 官方资料与未决：Public official INCH DUO document; distinct firmware, connector vs cluster scope, commercial terms not explicit. Share family rights evidence only
- 免费基础（仅未来待核权）：Separate connector status/power/energy and history, no signed billing or cluster inference
- 收费增量边界（未授权、未开发）：Independent verified site policy only
- 来源：[官方/厂商资料 1](https://etrel.com/inch-duo/)；[官方/厂商资料 2](https://etrel.atlassian.net/wiki/spaces/EKC/pages/3558342657/INCH%2BDUO%2BProduct%2Bbasic%2Bdescription)；[官方/厂商资料 3](https://etrel.atlassian.net/wiki/spaces/EKC/pages/3485665834/Modbus%2BCommunication%2Bwith%2BINCH%2Bproducts)

## 下一步
T241 Aqueduct、T247 ENO one、T249 INCH、T250 DUO 有较明确独立资料或厂商 Apache 替代来源；不得把这一核验当作商业上线授权。其余先补具体厂商型号/固件/当前可授权协议和使用条款。所有十项收费功能继续暂缓，未经独立权益、实际合成测试、平台验收与真机授权不得声称完成。
