# TP-819-v2 T251–T261 收费候选权利、复用、基础与增量评审
11项原清单收费候选；全部9个固定 evcc 实现许可头明确不在MIT范围内（T252/253共用 go-e.go、T259/260共用 keba-modbus.go）。仅查许可头和公开厂商文档事实，不复制代码、寄存器表、厂商全文，也未获取账号、密钥、付费、编写代码或操作设备。
- 官方独立只读接口依据相对明确（仍需权利/实施审批）：T253 go-e v2、T255 Heidelberg Energy Control RTU（rebrand待核）、T257 eBOX、T259 KEBA P30 c/x（P20/OEM待核）、T260 P40、T261 KSE wBX16。
- 部分或冲突/资料约束：T251 FoxESS Gen2 FAQ 与新 A/C 系列官方支持差异，不混用；T252 HOMEfix 和 PRO 不假定 v1 共用（PRO使用官方 v2路径，共用T253）；T254 GoodWe HCA G2 第三方点表原厂授权未证；T256 Hesotec 仅公开协议存在，精确点表待核；T258 Kathrein firmware 2.8.0 之后增加 Modbus Server v1.5认证，禁止降级/绕过。
- 复用既有 stock Modbus、批准 P001 HTTP-poll、已有合法 OCPP。T077–079 FoxESS 光储、P018 GoodWe AA55、T003/T084、T083 go-e Controller、T109 KEBA 外置表保留免费，不混用充电协议；T237/T238 Amperfied connect TCP 和 T255 Heidelberg RTU 区分；T242/T243 Compleo Duo/Solo 与T257 eBOX 共享权利评审但不能视为同型号。T252/253、T259/260 分别共用 family，不新建仓。
- 基础只读合规数据及历史免费；只可能对自研新增高级服务，在获得商业使用/独立实现与安全权限并另行批准后收费。不能对已购厂商设备功能、合法已有桥接或免费基础再次收费。没有厂家商业授权承诺。厂商现有负荷管理/EMS、用户设备安全配置均不得改动。
- 本评审没有提供任何可执行映射、代码、仿真测试、平台/真机验收、生产部署、正式发布或市场投稿。具体证据、原任务模型和后续门槛见 review.json；复用查重见 dedup.json。
