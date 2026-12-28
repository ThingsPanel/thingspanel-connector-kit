# TP-819-v2 免费设备模板：T036、T151、T152

本提交将现有经过验收的只读范围从草稿 PR [#16](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/16)（e1fde9f459150ef4df914237addd7877abffb074）和 [#47](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/47)（0208dbb473d7b3477641c502daa4f97a923b3154）独立提取到正常评审 PR。原模板 JSON 字节不变、原路径不变、MIT notice 保留；后续合并草稿时应去除重叠的三项，不另建插件仓库。其他草稿任务不在本提交范围。原任务清单均为第二批免费模板。源 evcc 固定 458a0261dd771587cf944ce4dc2971eade9f9942、每个模板自带厂商链接及许可证/排除列表；不是厂商背书。

## 安装及配置（现有平台/插件）

使用隔离的 ThingsPanel v1.4.10 官方安装包（后端 API 显示 v1.4.9），在插件管理选择官方签名目录中的下列已批准 1.0.1 插件，按相应插件 README 配置管理员允许的设备 IP/CIDR，禁止使用 0.0.0.0/0。只有设备所有者批准的本地网络或已验证 TLS；HTTP 仅限可信隔离 LAN，不接触真实设备/密码。凭证由用户在平台配置，不写入模板、PR、日志。示例 IP 为文档地址，不可直接连接。插件安装不等于模板已发布。

1. 平台建立物模型，用对应 JSON profile 的 `model_draft.fields` 创建只读字段（identifier、kind、unit、valueType、access），或按对应 `legacy_thing_model` 创建传统模型。这里保存的是模型定义和配置草稿，不是已经验证的资源中心原生可导入包；不得把整个 JSON 伪装成市场导入格式。
2. 服务接入选择本表插件，在接入表单填写 profile 中的 `poll_config`（T036，外层同名字段）或 `voucher_example`（T151/T152）；更换示例地址、资产 ID，配置管理员授权的明确 CIDR，保留字段路径和比例。
3. 在设备服务发现后按 profile 绑定实际远端逻辑 ID 至上述物模型。仅绑定表中测量组件，不启用控制、命令、继电器或重置。
4. 核对当前/历史数据和在线状态；断开或无效样本不得伪造零值，恢复后观察新样本。完成后按平台解绑，明确区分插件在线与设备数据新鲜度。

|任务|范围及现成模板|已批准插件/固定版本|
|---|---|---|
|T036 ADA P1 Meter|[raw-import-export](../../batch02/next-meter-templates/public-http/T036-ada-p1-meter.json)，1 profile/9字段；GET :8989/json；进/出功率分别读，kW×1000=>W，进电量 kWh，三相 A/V。不要计算总净功率；未实现已核验的带符号差分。|[HTTP poll 1.0.1](https://github.com/ThingsPanel/thingspanel-connector-http-poll/blob/3f4a5f419ca369aee60238ba561fdfd55ea7d662/README.md)；HTTP_POLL_ALLOWED_CIDRS 以对应 README 的准确设置为准。|
|T151 Sessy P1|[p1-grid](../../batch02/energy-meter-templates-T149-T154/reuse-sessy/T151-sessy-p1.json)，1 profile/16字段（6 BOOL）；P1_OK 且 status ok 才接受，使用 zero-or-unavailable flags 解读相测量，不把缺相当真实零；净功率及原有计数器只读。|[sessy-local 1.0.1](https://github.com/ThingsPanel/thingspanel-connector-sessy-local/blob/e58b0f07a3604f8613b8ec65c097f8170bf45eab/README.md)，SESSY_ALLOWED_CIDRS。|
|T152 Shelly 3EM Gen1|[3 phases](../../batch02/energy-meter-templates-T149-T154/reuse-shelly/T152-shelly-3em.json)，3 profile×6字段；同一 SHEM-3 的 MAC/emeter:0/1/2 三独立逻辑组件，各自绑定；禁止绑定 relay 或推导总/净电量。电流互感器方向和固件由所有者核对。|[shelly-local 1.0.1](https://github.com/ThingsPanel/thingspanel-connector-shelly-local/blob/e6aac8b4d46e82d8143cecf37a305630733cabab/README.md)，SHELLY_ALLOWED_CIDRS。|

版本 1.0.0-offline 是原模板草稿标签，不是已经发布的模板版本。

## 验收记录

- **T036**：既有 [CI 52195537414](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52195537414) stock v1.4.10、原 Agent、Linux 合成设备、发现/绑设备/当前/历史/在线/解绑 PASS；[原始证据](../../batch02/next-meter-templates/T036-linux-ci-52195537414.txt) 中安装的是本地构建 1.0.0，非 1.0.1 正式镜像。补测已批准 1.0.1 exact source 3f4a5f419ca369aee60238ba561fdfd55ea7d662 的实际 stock 解析/采集器，原 fixture（比例、正零与缺测、故障及恢复）PASS，见 [本次记录](T036-approved-source-offline.txt)。不能据此声称 1.0.1 正式镜像的 T036 专用全链路已复验。
- **T151**：[CI 52204879187](https://github.com/ThingsPanel/thingspanel-connector-sessy-local/actions/runs/52204879187)，原 Agent＋已批准 1.0.1 exact AMD64 digest，合成平台 16字段含6 BOOL变动、负净功率、P1_DATAVALIDITY_ERR 拒绝且旧值及时间戳不变、恢复、全部当前/按序历史、在线/解绑 PASS。[证据及测试限制](../../batch02/energy-meter-templates-T149-T154/platform-evidence/T151/evidence.json)。
- **T152**：[CI 52204148291](https://github.com/ThingsPanel/thingspanel-connector-shelly-local/actions/runs/52204148291)，原 Agent＋已批准 1.0.1 exact AMD64 digest，3 个不同相的发现/绑定/当前/历史/在线/解绑 PASS。[证据及测试限制](../../batch02/energy-meter-templates-T149-T154/platform-evidence/T152/evidence.json)。不把未覆盖的真实 CT、缺测/恢复或所有固件行为判为已验。
- [SHA256](sha256.json) 对原样模板、fixture 和验收文本做可复核哈希；本次静态核验 4 个 profile/43 字段，免费、只读、无命令、字段标识与模型一致。原任务书要求的市场原生导入、真机/固件/实际认证、未覆盖的断线/缺测场景和正式发布依然独立待验，不因正常 PR 或插件已批准而自动通过。
