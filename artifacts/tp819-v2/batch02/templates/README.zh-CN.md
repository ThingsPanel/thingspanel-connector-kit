# TP-819-v2 第二批：7 款充电设备只读模板
本目录为同一 Kit 仓库中的设备模板草案，复用既有 Modbus 协议插件，不单独创建仓库。来源为任务书固定 evcc 源码修订 458a0261dd771587cf944ce4dc2971eade9f9942，MIT 许可保留；仅录入明确只读寄存器、地址、功能码及字序，不使用赞助代码或控制实现。

查重：实时 GitHub 252 仓库、52 open PR、modbus-autoconfig 仓库路径46、公开资源中心16项及本机项目名，关键词无精确匹配。参考 dedup-evidence.json，不等同于已登录私有租户全量设备清单。

安装配置：从实际设备铭牌/手册和安装人员确认现场通讯参数，选用本目录 JSON 的对应 profile；在 ThingsPanel 创建 Modbus TCP/RTU 网关子设备，设备配置参考 device_config.protocol_config.CommandRawList（PDU 零基地址），同时导入/创建 model_draft 中只读遥测字段。绑定子设备实际站号，串口波特率、校验、TCP主机/端口按型号确认。勿把 raw CP 状态当已校验的 IEC 状态或控制反馈，勿把设定电流当实际电流。没有设备 ID、租户发布 ID 或市场发布封套，不能直接声称市场安装完成。

- T011: EVSE DIN, RTU 9600 8N1 slave 1；状态/固件/配置原始值。
- T014: i-CHARGE CION，RTU slave 1；仅状态，不采 RFID。
- T015: OBO 及同款，RTU 19200 8E1/TCP slave 101；遥测原始状态。
- T017: openWB 2.x，TCP 1502 slave 1，已启用 secondary Modbus 才能读；选择 connector 1/2，确认实际索引。
- T019: CHARX，TCP slave 255（必须先确认网关支持），connector 1/2；meter profile 仅实际安装电表时使用；64 位电能不支持，留空而非补零。
- T020: EM-CP-PP-ETH，TCP slave 180；可选电表单独 profile；LSW first CDAB。
- T021: EV-SER，RTU slave 1；仅 CP 状态原始字，未实现 coils。

T018 openWB native 明确需要替换嵌入式软件和 GPIO 等主机硬件，来源警告失去保修，不是普通 Modbus 网关点表。保持阻塞，绝不执行硬件安装或控制。T012/T013/T022 等 HTTP、T016 MQTT 留给后续对应依赖批次。

测试：`python3 build_templates.py`；`python3 verify_sources.py <固定修订源码下载目录>`；`./verify.sh` 复用本机既有 Modbus 插件实际编码/解析及后端 thingmodel core 验证，使用合成字节回放，对每字段检验零值/有符号值/字序/异常响应/只读 FC03/04，不接实物、不修改租户。源码 evidence 为固定 YAML/Go 的 SHA256、常量、解码表达式及行号；source YAML 单纯 driver type 的场景以固定 Go 中实际 Read 路径为依据。实际平台导入/绑定、真实设备、历史、在线、正式发布均待验。
