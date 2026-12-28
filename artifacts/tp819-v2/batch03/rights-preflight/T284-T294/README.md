# T284–T294 商业候选权益预检（草稿）
全部批次03，11任务，仅权益核查。0代码/0模拟/0平台/0真机/0上线/0收费，无账号/令牌、设备访问、控制、第三方联系。十个唯一 evcc charger 源文件版权头核查为非MIT；不复制受限实现、寄存器表或模板。T294 的 meter 空许可字段不是授权。
[evcc exclusion](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/LICENSES/exclusions.md) 明确赞助模块不受 MIT，赞助令牌非第三方商用许可。公开文档可提供独立事实来源，但不得当作商业软件授权；商业使用与分发、品牌权利、设备权限、版本与无副作用场景仍须核实。
基础自研只读采集/历史免费；已有合法桥接不得再收费；只有新增独立能力经明确权益可作未来收费候选，停订保留基础服务。无定价/实施/上架。现有 Apache Modbus 仅运输层，OCPP 仅监控子集，使用业主授权独立会话或合法已有桥，不能更改现有 CPO 后台，不能用 OCPP 冒充指定 Modbus 验收。T285 禁止重建云/Solar API，T290/T292 不可触碰故障保护/维持会话写入。

## T284 charger/sigenergy-evdc
- 原清单型号：Sigenergy EVDC
- 证据/阻塞：官方 EVDC 为 SigenStor Energy Controller 配套直流模块；官方公开产品/文档中心已见，但独立授权确切 EVDC Modbus 表/控制器和固件版本未核到；不可沿用 T156 meter 或 T283 AC charger 映射。V2X有区域/设备条件，本轮不涉及。
- 免费基础（仅未来）：DC 模块电气测量/状态/历史（核对流向和设备粒度）；不推定 SOC 或反向能力。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://www.sigenergy.com/en/products/dc-charger)；[官方/厂商署名资料 2](https://www.sigenergy.com/en/support/download?product=home-sigen-ev-dc-charging&solution=download-home)

## T285 charger/smaecharger
- 原清单型号：SMA eCharger (Modbus)
- 证据/阻塞：官方 EVC22-3AC-20 手册与 Developer Portal 认可本地 Modbus，但具体设备端点及当前测量寄存器清单未公开验证；不要把 Modbus client/SMA EV Charger Business 的 OMCCI 当 eCharger 服务端映射；禁止重建云、Solar API 或订阅服务。
- 免费基础（仅未来）：本地已授权只读状态、电力和累计量/历史。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://files.sma.de/downloads/EVC22-3AC-20-BE-en-12.pdf)；[官方/厂商署名资料 2](https://manuals.sma.de/EVCxx20/en-US/13086433163.html)；[官方/厂商署名资料 3](https://developer.sma.de/on-site-integration)；[官方/厂商署名资料 4](https://www.sma.de/en/products/e-mobility-charging-solutions/sma-echarger)

## T286 charger/solax
- 原清单型号：Solax X3-EVC、Tigo GO EV Charger、Qcells Q.HOME EDRIVE A
- 证据/阻塞：SolaX G1 X1/X3-EVC 官方手册说明 RS485 通讯；Tigo 官方 GO EV Charger 必须配合其 EI/GO 系统，不能假定可独立读或兼容 X3-EVC；Q.HOME EDRIVE A exact OEM mapping未权核，亦不可与 G2 混用。厂商最新版点表和商业权利未确认。
- 免费基础（仅未来）：按确切供电系统和变体，读取状态、电力、能量历史；不访问云/解除绑定。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://www.solaxpower.com/x1-x3-evchome-series-user-manual-en.pdf)；[官方/厂商署名资料 2](https://uk.solaxpower.com/uploads/file/20240816/320101100901-x1-x3-evc-series-%28for-uk%29-user-manual-240718-en.pdf)；[官方/厂商署名资料 3](https://support.tigoenergy.com/hc/en-us/articles/26656808536339-FAQ-GO-EV-Charger-EU)；[官方/厂商署名资料 4](https://www.tigoenergy.com/documents/installation-manual-go-ev-charger-eu)

## T287 charger/solax-g2
- 原清单型号：Solax X3-HAC、Qcells Q.HOME EDRIVE G2
- 证据/阻塞：官方 X1/X3-HAC 手册明确 OCPP1.6J/Modbus TCP/RTU；Qcells 厂商署名 G2-11T/22T 安装资料由第三方托管，不能确认与 HAC 同表/固件；不得复用 T286 G1。当前授权点表未核。
- 免费基础（仅未来）：每个已核实 G2 变体的状态、电力、能量历史；不处理账户/卡号。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://www.solaxpower.com/uploads/file/x1-x3-hac-series-user-manual-en.pdf)；[官方/厂商署名资料 2](https://nbg1.your-objectstorage.com/avacon-public/media/1b/7c/4e/1773338251/Qcells_Installationsanleitung_Q.HOME_EDRIVE-G2_2025-11_Rev01_DE.pdf?ts=1773338251)

## T288 charger/timxon
- 原清单型号：TIMXON A0、TIMXON D0、TIMXON E0、TIMXON E1、TIMXON G0、TIMXON H0
- 证据/阻塞：TIMXON 官方产品/服务站明确 A0 等产品及通讯能力；未核实 A0/D0/E0/E1/G0/H0 全部精确协议和当前授权点表。不能由联网/智能家居宣传推断Modbus型号范围。
- 免费基础（仅未来）：逐型号只读状态/电量/功率历史，等确切点表。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://timxon.com/en/product-2.html)；[官方/厂商署名资料 2](https://timxon.com/en/service-31.html)

## T289 charger/versicharge
- 原清单型号：Siemens Versicharge GEN3
- 证据/阻塞：Siemens 官方 GEN3 Modbus Map A5E52200882-AB 02/2023，适用于 fw V2.120+，区分 TCP/RTU、官方称 OCPP 工作时 Modbus 主要监测用途；公开点表支持未来独立事实映射，仍须核产品地域版本/固件/条款；不复制表。
- 免费基础（仅未来）：已核版本本地表计电量/电气测量与状态历史；不更改现有 OCPP。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://cache.industry.siemens.com/dl/files/359/109814359/att_1129076/v1/109814359_versicharge_wallbox_modBus_map_en-US.pdf?download=true)；[官方/厂商署名资料 2](https://cache.industry.siemens.com/dl/files/040/109989040/att_1329737/v1/versicharge_wallbox_operating_instructions_es-ES_es-ES.pdf)

## T290 charger/vestel
- 原清单型号：Ampure Unite、Vestel EVC04 Home Smart、Vestel Connect Plus、Webasto Unite、E.ON Drive vBox
- 证据/阻塞：Vestel 官方 EVC04/AC Rhea 安装文档明确本地 Modbus TCP 负载管理具时限/故障保护；不能假定开连接或监控无影响；官方版权保留。Ampure/Webasto Unite 官方支持站列出型号但 Connect Plus/E.ON vBox 与 EVC04/Unite 共用映射无法凭民间资料证明；确切每型号点表/只读无副作用与商业权利冻结。
- 免费基础（仅未来）：若不影响现有控制会话，逐型号只读电气和状态历史；无心跳写入。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://vestelmobility.com/Content/files/uploads/462/AC%20Rhea_IG_EN_V1.pdf)；[官方/厂商署名资料 2](https://help.ampure.com/documentation)

## T291 charger/voltie
- 原清单型号：Voltie
- 证据/阻塞：Voltie 匈牙利官方 Pro 资料确认 OCPP1.6 JSON、HTTP API、Modbus RS485，智能家居站提供协议下载入口；当前确切通信版本/下载协议版权未核，勿把同名美国 VoltiE 或展会 TCP 宣传等同。
- 免费基础（仅未来）：确切型号的本地读数和状态历史，不使用账号/API密钥或替换后台。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://www.voltie.eu/en/solution)；[官方/厂商署名资料 2](https://www.voltie.eu/okos-otthon)

## T292 charger/webasto-next
- 原清单型号：Ampure NEXT、Webasto NEXT
- 证据/阻塞：Webasto NEXT 厂商署名 1.00 external V2 Modbus PDF 第三方 Loxone 镜像；Ampure 官方支持列 Next/Unite 欧洲不同产品，非美国 Turboconnect。镜像不能证明当前官方授权、固件或读连接无副作用；与 T290 Unite 不同，不复用映射。
- 免费基础（仅未来）：确认授权的 NEXT 版本及无干预读通路后，基础状态/电量与历史。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://api.library.loxone.com/downloader/file/687/Webasto_NEXT_Modbus_Register_1-00_external_V2.pdf)；[官方/厂商署名资料 2](https://help.ampure.com/documentation)；[官方/厂商署名资料 3](https://www.ampure.com/manuals-and-guides/turboconnect-firmware-update)

## T293 charger/weidmueller
- 原清单型号：Weidmüller AC Smart
- 证据/阻塞：Weidmüller 官方 AC SMART 产品目录提供 Modbus registers 与 tag-list；官方手册区分 ECO/VALUE/ADVANCED 及 TCP/RTU，固件不同；可作为独立事实核验来源，不意味着许可分发整个点表或商用使用，须逐型号确定适用性。
- 免费基础（仅未来）：只读状态、功率/电量和历史，支持的变体才承诺。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://eshop.weidmueller.com/en/ch-w-s-a22-s-e/p/2863080000/downloads)；[官方/厂商署名资料 2](https://www.weidmueller.com/int/solutions/industries/e_mobility/e_mobility_service/index.jsp)；[官方/厂商署名资料 3](https://assets.dam.weidmueller.com/assets/api/4e0436d8-7283-4e57-a002-77d4d73e6db9/Original/2984390000_04_05-2024_OPIN_AC-SMART_en.pdf)

## T294 meter/cfos
- 原清单型号：cFos Power Brain、cFos Power Brain Solar；cFos PowerBrain Meter
- 证据/阻塞：原清单同一 T294 含 Power Brain/Power Brain Solar charging + PowerBrain Meter 两子项，meter license 字段为空不等于授权已完成。cFos 官方本地 Modbus 寄存器表区分附带计量、EVSE 与接入 S0/Modbus meter；HTTP读需要管理员，写可能损耗闪存，不能用作无凭据测试或泛化读取。厂商软件/服务和具体 meter 权利继续待核。
- 免费基础（仅未来）：未来合法读取 EVSE/独立 meter 电量、功率、状态和历史；不能重复计费或将估算值冒充实测。
- 收费边界（未授权）：仅真正额外的独立站级分析和规划服务经单独权利、验收确认后评估；不收费重复供应商或既有合法基础功能、不做设备控制/写入/付款。
- 来源：[官方/厂商署名资料 1](https://www.cfos-emobility.de/en/cfos-power-brain/modbus-registers.htm)；[官方/厂商署名资料 2](https://www.cfos-emobility.de/en/cfos-charging-manager/documentation/http-api-power-brain.htm)；[官方/厂商署名资料 3](https://cfos-emobility.de/files/cfos-power-brain-technisches-datenblatt.pdf)

## 下一步
T289 Siemens、T293 Weidmüller、T294 cFos 有公开厂商点表或官方下载入口，优先核具体固件/使用许可及只读安全。T291 有官方协议入口但尚未核当前文档。其余缺确切点表与权利。全部保持收费暂缓，不计开发完成。
