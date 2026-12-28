# 免费只读充电设备模板 T012/T022

本次仅接受任务书第二批免费 T012 EVSE-WiFi、T022 smartWB 已验范围（2 profile / 15 字段），来自 [Kit #6](https://github.com/ThingsPanel/thingspanel-connector-kit/pull/6) exact 41a0a0f9708eed0a23a4bd06825ebaff5d5d9718；原模板/fixture 文件及路径不变、MIT notice 和厂商接口/evcc 固定来源保留。合并后 #6 重叠模板无需重复开发或合并。T039 需要尚未发布的 P001 typed integer gate 候选且只 grid profile 平台通过，故不在本 PR。

## 安装配置和使用

1. 安装官方 ThingsPanel v1.4.10 与既有 [P001 HTTP poll 1.0.1](https://github.com/ThingsPanel/thingspanel-connector-http-poll/blob/3f4a5f419ca369aee60238ba561fdfd55ea7d662/README.md)（已批准）；无独立新插件仓库。通过插件管理配置精确管理员授权的 `HTTP_POLL_ALLOWED_CIDRS`（禁用 /0），且**必须**在可信隔离网络/经过验证的 TLS 入口配置固定只读路径代理，仅允许 GET /getParameters，无 query，拒绝全部其他方法及路径。P001 CIDR 本身不提供路径约束，绝不能直接把可写 GET 接口暴露给通用采集。设备所有者确认真实固件/授权；无授权或不能保证路径限制时停止配置。
2. 按 [T012 模板](../../batch02/http-templates/T012-evsewifi.json) 或 [T022 模板](../../batch02/http-templates/T022-smartwb.json) profile 的 `model_draft.fields` 或 `legacy_thing_model` 创建只读物模型。不把草稿 JSON 当作经过资源中心兼容性验证的可直接导入发行包。
3. 在服务接入表单使用相应 profile 的 `poll_config`，更换文档 IP 为上述受限代理、固定资产 ID 为自己已授权的稳定 ID；保持路径及比例不变。压缩后的 voucher（外层 {"poll_config": ...}）示例字符数 T012=549、T022=942。修改实际地址及 ID 后再次计算 minified JSON，必须 <=999 字符，不截断、不删除必需字段。若无法满足，停止并评审独立配置。
4. 确认 `type=parameters` 且只有一个记录；发现固定逻辑 ID 后绑定，查看当前/历史/在线状态。T012 仅三项状态、最大电流设定值**读回**及充电时间（ms→s），非实际计量；T022 仅实际配有电表且公开固件 API 提供所有12个字段的设备（kW→W、kWh、三相 A/V等），不得用假零填缺测。原始数值状态不是安全/充电判定，不把 maxCurrent 读回当实际电流。禁止 RFID/用户标识、充电/限流/模式控制或其他写入。测试完成解绑。
5. [原说明](../../batch02/http-templates/README.zh-CN.md) 与 [来源记录](../../batch02/http-templates/source-evidence.json) 保留；原说明早期未验平台阶段的文字是历史记录，以后续同文实际 PASS 及下述证据为准。

## 验收分层

- 原 [CI 52194401565](https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52194401565)，head 46c55f23fadd6efac132be1e66840c0baa162ac5，实时核验 GitHub success；官方 v1.4.10 installer、原 Agent、隔离 Linux amd64 合成环境，P001 本地构建 1.0.0（实验签名，非当前正式 1.0.1 镜像）。两项实际安装/启用、发现、模型/绑定、当前/历史、在线/解绑 PASS。原 [验收文本](T012-T022-linux-ci-52194401565.txt) SHA256 090bfd59751e695735a753046515b4ecba569a5ecbaeeafe7c75827c322d7d1b。
- 本次单独核对原 [acceptance](../../batch02/http-templates/acceptance.json) 模板 SHA 一致、免费、所有字段只读、无命令、模型字段标识一致、voucher 字符数满足硬限制；用批准 1.0.1 exact source 3f4a5f419ca369aee60238ba561fdfd55ea7d662 原 stock HTTP driver 接回环 fixture（原比例、正常/零/负数、缺测/null、错误 success gate、0/2 records、503/恢复）两项 PASS，见 [本次日志](approved-source-offline.txt)。负数 fixture 仅证明数值符号不被擅改，不代表真实负充电或状态码合理。原 native schema overlay 已通过；本次不碰后端或重复CI。
- 1.0.1 当前正式镜像的 T012/T022 专用全链路不等同于这次补测；没有真机/现场固件认证、生产环境或资源中心模板原生导入验收。正常 PR 是代码评审，不是模板正式发布。
