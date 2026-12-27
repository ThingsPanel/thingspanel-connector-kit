# P035 openWB Pro — reuse P001 (free/read-only)
固定 evcc 458a0261 的 charger/openwb-pro.yaml 指向 openwbpro，源实现在 charger/openwb-pro.go 读 GET /connect.php。openWB 官方接口说明 https://openwb.de/main/inbetriebnahme-openwb-series2/ 核验了串号、总/分相功率 W、电流 A、电压 V、imported/exported Wh、plug/charge 布尔和 timestamp epoch。现有已平台验收 P001 提供 JSON GET、串号识别、时间戳、比例、选填字段及真实布尔；无需重复建设独立仓库。此方案只读，不使用 POST、控制参数、硬件探测，也不采集车辆 MAC/RFID。V2G 功率保留符号，充/放电累计数独立由 Wh 转 kWh。不将缺失或无效计量置零。可选 SoC/分相字段缺失则不产生。官方说明 GET 可能作为设备 heartbeat 使用，正式部署之前须经设备操作员确认，勿在真实充电场景未经授权启动。
安装：使用已验证 P001 HTTP Poll 插件，以操作员允许的设备 CIDR 白名单替换示例地址；创建服务接入、粘贴 P035-openwbpro-local.json 中 poll_config，导入只读 thing model，发现后绑定。无新增插件仓库，无额外收费。仅软件模拟回放；本机无 Docker 或平台环境，本型号未做真实 ThingsPanel 和硬件验收、市场未发布。
查重：公开 GitHub org 146 visible repos/no openwb name, search PR no match, resource center 20 plugins +16 templates no openwb. Mac 私有仓/本地任务表无法读取（离线）；父代理提供当前分工 P035，需在恢复后按任务表复核。本地已有 P001 实现是复用依据。源内容只作协议字段参考；新增测试 fixture 为合成。

2026-12-28 cloud verification: independently downloaded official Go 1.22.12 checksum-verified package; exact P001 cb80cab0 unchanged except added local replay test. Charging/idle/V2G (negative W), expected bool/zero/Wh scaling/phase/timestamp/serial discovery, missing required power, null import total, omitted optional phases: all PASS. Race PASS, vet PASS, existing Go suite PASS. Initial unix_s enum was corrected to actual P001 unix enum before final tests. No Mosquitto or Docker in cloud; this profile has not been run through actual MQTT or official platform. Source docs and synthetic fixtures bundled, no third-party code or credentials.

## 官方 v1.4.10 fresh stack 容量限制
原始完整 21 字段配置 P035-openwbpro-local.json 为扩展点位草稿，fresh 平台凭证长度不足，不能直接安装。请参考 voucher-limit-review.md，五个必需字段精简版 P035-openwbpro-core-five-required.json 等待平台复测；不代表可选扩展字段已验收。
