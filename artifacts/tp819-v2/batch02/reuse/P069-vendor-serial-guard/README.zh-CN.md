# P069 Zendure SolarFlow 2400 AC / Pro 免费本地模板增量
**配置候选（通过隔离平台合成验收），复用批准 P001 1.0.1，不建新独立插件、不修改 P001/后端、不发布。** 原 P069 raw battery 三字段和平台合成证据已有，见 Kit PR#5。本次新增业主确认序列号报文匹配门禁、两个可选数值字段（电池电压、电池包数），保留旧字段名，不重复绑定旧 profile。

## 官方证据 / 精确范围
- [厂商 zenSDK 固定文档](https://github.com/Zendure/zenSDK/tree/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8)明确支持 SolarFlow 2400 AC、2400 Pro 和只读 GET /properties/report；[字段表](https://github.com/Zendure/zenSDK/blob/9b683892e84b8ffeb905ed52c066ea9b3ebc42c8/docs/en_properties.md)确认放电/充电字段 W、SOC %、BatVolt 0.01 V、packNum 数量。厂商公开文档无明确许可证，仅用接口事实和引用。
- 厂商 MIT [Zendure-HA 固定版本](https://github.com/Zendure/Zendure-HA/tree/0b7b848fbcc77fe6335f2b319cc9930ac7393b8c) 的 [2400 AC/Pro 类](https://github.com/Zendure/Zendure-HA/blob/0b7b848fbcc77fe6335f2b319cc9930ac7393b8c/custom_components/zendure_ha/devices/solarflow2400.py) 均继承 ZenSDK；[状态映射](https://github.com/Zendure/Zendure-HA/blob/0b7b848fbcc77fe6335f2b319cc9930ac7393b8c/custom_components/zendure_ha/device.py)印证 packInputPower 放电、outputPackPower 充电。不复制厂商实现。
- 新 Apache-2.0 [厂商 Python SDK](https://github.com/Zendure/zendure/tree/e0c764e94bd4a27ac0a0018733d8ee669e4583ff) 只支持 2400 AC+ 和 5 Max；+ 是不同型号，不将其当作 AC/Pro 验收，也不扩展其他型号。
- 原 [evcc 固定任务](https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/meter/zendure-solarflow-battery.yaml) 指出原 AC/Pro GET report 的 sn 和净功率差值。仅抽取事实，不复制控制。批准 P001 无逐项带权差值，所以不错误求和、不计算净功率、不使用未合并加权候选。
- 新固件接口可能默认关闭；仅客户已合法开启、授权、确切型号和固件可读取时使用。禁止自行开启 HEMS、改配置、启用导出、写入、扫描、控制、云账户或凭据操作。

## 5 字段模板
| key | 含义 | 规则 |
|---|---|---|
| pack_input_power_w | 厂商原字段电池放电 | W，必需，既有key不变 |
| output_pack_power_w | 厂商原字段电池充电 | W，必需，既有key不变 |
| battery_soc_pct | 原报告平均SOC | %，必需，批准版未作物理范围校验 |
| battery_voltage_v | 电池电压 | 可选 BatVolt×0.01 V，缺/无效省略 |
| battery_pack_count | 报告包数量 | 可选 packNum，scale 1 强制数字，不推定实际包枚举 |

success_path=/sn, success_value=业主确认序列号，是批准 stock P001 单条件字符串匹配，不是加密身份认证、不能同时验证产品字符串。配置前业主必须独立核实确切 AC/Pro 固件和设备，批准具体地址 /32 或 /128，隔离私有局域网。固定 GET /properties/report，无查询、请求体、写入，不跳转、不推断方向。静态资产别名非真实 SN。无效可选值不发布、必需缺测不填零。不可将旧 profile 与新 profile 同时绑定。

## 使用、安装及验收
1. 已批准 P001 1.0.1 source 3f4a5f419ca369aee60238ba561fdfd55ea7d662 保持不变。voucher.example.json 使用 .invalid 域名和占位 SN，不可直接部署。
2. 后续有独立授权才可使用 configure.py --model 'SolarFlow 2400 AC' --host <业主确认RFC1918/ULA地址> --serial <业主确认SN> --alias <资产别名> --out private-voucher.json。仅离线生成0600私有紧凑文件，不发送请求、不覆盖，<=999字节。真实序列号仅在私有配置，不提交GitHub。绝不开放管理/后端网络或扩大租户权限。
3. T-P069-serial-guard-battery.json 含 native draft 与 legacy read-only telemetry。verify.sh 对已存在精确P001及native validator仅使用测试 overlay，不修改源码。实际Go race 通过：错/缺序列号拒绝、正/零、可选缺失及无效、必需SOC缺测、HTTP故障/恢复、stock CIDR guard；native 5 fields PASS。随后官方默认Pages隔离平台合成验收通过；未正式导入资源中心模板、未进行真机或生产操作。

P063/P068 新核权仍阻塞，见 blocked-tasks.md。

## 实际隔离平台补充证据（2026-12-28）
[单次 CI 52219461019](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52219461019) 使用原批准且正式签名 P001 1.0.1 的未修改 AMD64 镜像，官方默认 Pages 取签名目录、从干净状态 on-demand 实装并验证档案 SHA256、UID/GID/CIDR。新模板文件确切 SHA256 b9199c6b2741a2adce45d473835433348657f248f961daaf5a12a0ade6f897a9；五字段均在隔离租户建旧版只读模型、发现/绑定、实际 current/history、online、解绑通过；同一端点仅改预期 SN 的负例拒绝发现，正例复查通过。实际 artifact SHA256 1870033e88b2a822890f67ced7db18412e47e03b5c9ee601933c1546e5e5218b（本目录 platform-52219461019）。不意味着原模型硬件身份/所有固件通过，不是正式模板导入或市场发布。没有修改原 P001/后端、发布镜像、访问真实设备或外部服务；未合并任何安装器测试分支。
