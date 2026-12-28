# TP-819-v2 T007 IAMMETER 免费只读单相/独立通道模板

原任务第一批 T007（meter/iammeter-1p）；只接受 [Kit PR #2](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/2) exact 7ae512dee0bbe3044890bf4f58e355d9f92a22ca 的单项原样 [模板](../../batch01/templates/T007-iammeter-1p.json)，SHA256 f204dcbb794f30470db428a0b3ddad4ab247d4417d90b4a34cd7be729bf58e70。12 个候选配置、36 个字段实例均只读；不是12个真实设备或12种不同型号。复用已合并的 [evcc MIT notice](../../batch01/templates/LICENSE.evcc-MIT)、[固定来源事实](source-evidence.json) 和模板的厂商链接；不复制上游执行代码，不建立独立仓库。原 PR #2 与 #46 对本项交付和验收的重叠部分勿重复合并。

## 安装及配置

1. 仅使用已批准的 [P001 HTTP poll 1.0.1](https://github.com/ThingsPanel/thingspanel-connector-http-poll/blob/3f4a5f419ca369aee60238ba561fdfd55ea7d662/README.md)，正式签名目录可安装，ThingsPanel 官方 v1.4.10 installer（后端 API v1.4.9）。由运维在可信隔离 LAN/经过验证 TLS 中配置精确设备的 `HTTP_POLL_ALLOWED_CIDRS`，不得 /0，也不得把平台管理、容器、后端或云元数据地址加入允许列表。为确保只读，应将采集入口限制到 GET /api/monitorjson（无 query），禁止其他接口，禁止写入或参数修改。必须由设备所有者确认型号、实际 JSON 结构、固件、通道、采集授权和电流方向。
2. 选择一个真实设备/逻辑通道所需的配置；不得把三种角色或通道当成自动发现的全部设备、或无条件同时绑定并重复统计。每个确实独立的通道设不同且稳定的 `static_device_id`。
   
   |设备范围|配置选项|
   |---|---|
   |WEM3080 单相|实际 `Data` 一路；Data-ch1-grid/pv/charge，根据角色三选一|
   |WEM2067 双通道|实际 `Datas` 通道1/2（A/B）；只选对应 Datas-ch1/ch2-grid/pv/charge，不能配置通道3|
   |WEM3080T、WEM3046T、WEM3050T|仅确认实际三通道 `Datas` 的固件才能选择 Datas-ch1/ch2/ch3-grid/pv/charge，按角色/实际接线独立配置；不推导三相合计|
   
   JSON 形状不符合对应型号时停止并核对厂商文档，不猜测缺失数据。grid/charge 保留 active_power 原符号、正向能量和反向能量；pv 使用反向功率符号和反向累计量作为 energy，另一计数器为 return_energy，真实安装方向必须核实。每个配置 3 个字段 active_power (W)、energy/return_energy (kWh)，不补造相电压/电流、总功率或其他字段。
3. 根据 profile 的 `model_draft.fields` 建立只读物模型，或用 `legacy_thing_model` 对应字段定义创建传统模型；这份结构化草稿不是已经验证的资源中心可导入包。按 profile `poll_config` 设置服务接入（外层同名参数），将文档 IP 换为真实获授权的入口、静态 ID 换成自己的稳定资产/通道标识。不改字段路径/单位/比例。服务发现后绑定对应逻辑设备和物模型。
4. 确认当前和历史读数、在线状态；真实零值要保留，缺测/无效不能写零。采集时钟是收集时间，不宣称源设备时间戳。根据场景配置合理 offline timeout（如3个轮询周期），完成后解绑。禁止控制、复位或修改设备。真机验证仍需另行完成。

## 验收记录（不重复跑 CI）

- [原离线验收](initial-offline-acceptance.json)：12 配置/36 字段实际 P001 HTTP fixture + native model core PASS。静态复核原模型字段 identifier 对应、无命令、免费、只读。历史 JSON 内 platform:not_performed 属原草稿快照，不被改写；以下是后来新增的真实平台验收。
- [CI 52159288196](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52159288196)，实时核验 SUCCESS exact cb80cab0f874824e4af2f2d309614c023914072f；本地构建 P001 1.0.0，实验签名，原 Agent/官方 v1.4.10 Linux；Data-ch1-grid 1/12 合成发现/绑定/current/history/online/unbind PASS。[原报告](acceptance-52159288196.txt)
- [CI 52201414022 attempt2](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52201414022/attempts/2)，实时核验 SUCCESS exact 9d901198a61c4d81760fcc166892dd32ade1502f；12 配置完整 Kit JSON 与实际 harness 文件字节一致，剩余 11 配置在 v1.4.10 原 Agent、实验签名、精确公开 1.0.1 AMD64 镜像（官方后来批准的相同 index sha256:19a12d71a2304f053565dca6bb71601098677d6561a16878e0b1705693279c7b / amd64 child sha256:3b5e608027fb53d5dc68c3e838751742bf941b8e0dda9d30bd68ce1de283c140）发现/绑定/current/history/online、缺测 offline、503 后零值恢复、解绑 PASS。[报告](acceptance-52201414022-attempt2.txt) SHA256 b60c18bd8544a230ebace4ed0fd879ac4b73bc9eee6d060e4ba6e92cd77b8e5b。
- [官方正式默认 Pages CI 52209369956](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52209369956) exact 412bc8988f2e13b54edd9679da76c6cfd01ab336 原 Agent/目录 1.6.0/plugin-connectors-v1.0.4 清洁环境 on-demand 安装上述正式 P0011.0.1，精确 Linux AMD64 镜像 ID、安全运行形态、必填 CIDR、Data-ch1-grid 发现/绑定/current/history/online/解绑通过；这是正式默认目录的1个配置，不是其余11项均经正式 Pages 逐个实装。[报告](acceptance-52209369956-pages.txt)、[归档](pages-proof-52209369956.json)。
- [本次 identity comparison](profile-identity-proof.json) 验证上述 1/12 的现场 harness poll config/legacy model 与 Kit 第一个 profile 完全一致，另 11/12 的 harness 包含原始完整模板字节，且记录含逐项解绑；[哈希](sha256.json) 保持证据可核对。综合 12/12 隔离合成平台数据流 PASS，三组不同证据不混同；真实 native 模型快照、新租户市场可移植包、真实固件/硬件/CT方向、正式模板市场提交或发布均未验。没有生产或平台核心修改。
