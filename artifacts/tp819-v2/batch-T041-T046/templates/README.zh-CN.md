# TP-819-v2 T041–T046 免费设备模板：只读草案
同一 Connector Kit 中的六款模板；复用既有 Modbus 协议插件，不创建独立插件或仓库。原清单的精确 meter 项、固定 evcc 458a0261dd771587cf944ce4dc2971eade9f9942 MIT 来源；T044 的事实点表另来自固定 mbmd af19f17edbe0 BSD-3-Clause，保留两份许可。仅 FC03/FC04，不复制写路径、赞助代码、控制实现或厂家手册内容。

| ID | 型号与范围 | profile/字段配置 | 限制 |
|---|---|---:|---|
| T041 | Anker SOLIX X1 Hybrid Inverter, grid/pv/battery | 3/13 | TCP 502, unit 1；上游实测仅 1.0.16.1；字序 CDAB 的功率；能量因固件比例变化省略，电池控制省略。|
| T042 | Askoma ASKOHEAT+, meter/aux | 1/1 | FC04 317实际电功率，厂家文档 3.1.1+。charger/askoheat 待核权，完全排除。旧 ASKOHEAT+ 停售，不直接宣称 2.0 适用。|
| T043 | Atmoce MG100 M-gateway, grid/pv/battery | 3/12 | 需安装员已启用 Modbus TCP，固件 >=01.01.00.18.10；现有解码不支持无符号64位计数，能量省略。curtailer 免费但控制未做、不得宣称完成。|
| T044 | Bernecker Engineering MPM3PM, grid/pv/charge | 3/36 | RTU unit 1；mbmd 精确读取、uint32/int32、BIG、真实除数，PV 方向翻转。旧厂家手册未取得；现场核版本/串口参数。|
| T045 | B+GE-TECH DS100, grid/pv/charge | 3/33 | RTU 1200 baud、unit 1；三相点表，PV 功率符号/能量寄存器按用途选择。|
| T046 | B+GE-TECH WS100, grid/pv/charge | 3/6 | RTU 1200 baud、unit 1；单相总功率和能量，不杜撰相值。|

共 16 profiles / 101 字段配置。厂家资料仅作为独立印证，不复制正文；T041、T042 确有官方 Modbus 接口。其余以固定开源读取事实为离线草案依据，硬件版本须现场确认。T044–T046 旧厂家精确点表未独立恢复。

## 查重
认证 GitHub exact-model 仓库和 PR 关键词查询（anker-solix-x1/askoheat/atmoce/mpm3pm/ds100/ws100）均 0，原任务仓库和 PR 快照无匹配；现有私有 ThingsPanel/thingspanel-modbus-autoconfig 46 条路径无匹配；本机项目名/Kit 已有源模板路径无匹配；公开资源中心 47 plugins / 16 templates 检查无匹配。不等同于私有租户资产全量核对。

## 使用与验收
在隔离的授权网络、对应设备/固件及正确站号，使用 Modbus TCP/RTU 网关、创建实际子设备。用 device_config.protocol_config.CommandRawList 和 model_draft 建立同名只读字段；检查数据单位、小数比例、正负号和实际零值。模板内不含租户 ID、市场发布封套、签名目录或设备实测数据。仅允许已授权的本地读；不更改配置、控制、写寄存器、恢复设备或安装软件。缺失/异常时不把无数据换为 0；时间为采集 UTC，不声称厂家时间戳。真机核验前只用合成测试。

## 复现与测试
python3 build_templates.py 由固定任务事实生成 JSON；python3 verify_sources.py <固定源下载目录> 根据实际源码地址/类型/比例/符号和 SHA256 写 source-evidence.json。对照源路径见 evidence。verify.sh 用现有 Modbus 请求编码+响应解析及 backend thingmodel native draft 校验 Go overlay，不修改原插件/后端，隔离合成正值/负值/零值/异常帧。已验 6/6 模板、16 profiles、101 字段配置，两个测试套件全 PASS。测试记录 TEST-RESULTS.txt。没有真实 ThingsPanel 1.4.10 导入/绑定/在线/历史/重连验证，没有真机验收，未发布。
